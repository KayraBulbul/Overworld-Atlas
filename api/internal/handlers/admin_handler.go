package handlers

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/KayraBulbul/Overworld-Atlas/api/internal/auth"
	database "github.com/KayraBulbul/Overworld-Atlas/api/internal/database/generated"
	"github.com/KayraBulbul/Overworld-Atlas/api/internal/mojang"
	"github.com/KayraBulbul/Overworld-Atlas/api/internal/respond"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type MojangLookup interface {
	LookupProfile(ctx context.Context, username string) (mojang.Profile, error)
}

// TxStarter opens a PostgreSQL transaction (or nested savepoint in tests).
type TxStarter interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

type AdminHandler struct {
	queries   *database.Queries
	txStarter TxStarter
	mojang    MojangLookup
	logger    *slog.Logger
	now       func() time.Time
}

type AdminPlayerOption struct {
	PlayerID     string      `json:"playerId"`
	MinecraftID  pgtype.UUID `json:"minecraftId"`
	Username     string      `json:"username"`
	LinkedUserID *string     `json:"linkedUserId"`
}

func NewAdminHandler(queries *database.Queries, txStarter TxStarter, mojangClient MojangLookup, logger *slog.Logger) *AdminHandler {
	return &AdminHandler{
		queries:   queries,
		txStarter: txStarter,
		mojang:    mojangClient,
		logger:    logger,
		now:       func() time.Time { return time.Now().UTC() },
	}
}

func roleRank(role string) int {
	switch role {
	case auth.RoleAdmin:
		return 2
	case auth.RoleMember:
		return 1
	default:
		return 0
	}
}

func profileFromUserRow(
	userID pgtype.UUID,
	discordID, discordUsername string,
	globalName, avatar pgtype.Text,
	role string,
	themePref pgtype.Text,
	playerID, minecraftID pgtype.UUID,
	playerUsername pgtype.Text,
) AccountProfile {
	p := AccountProfile{
		UserID:            auth.FormatUUID(userID),
		DiscordID:         discordID,
		DiscordUsername:   discordUsername,
		DiscordGlobalName: pgTextPtr(globalName),
		DiscordAvatarURL:  buildDiscordAvatarURL(discordID, pgTextPtr(avatar)),
		Role:              role,
		ThemePreference:   pgTextPtr(themePref),
	}
	if playerID.Valid && minecraftID.Valid && playerUsername.Valid {
		p.Player = &AccountPlayer{
			PlayerID:    auth.FormatUUID(playerID),
			MinecraftID: minecraftID,
			Username:    playerUsername.String,
		}
		p.CanAuthor = role == auth.RoleMember || role == auth.RoleAdmin
	}
	return p
}

func (h *AdminHandler) ListMembersHandler(w http.ResponseWriter, r *http.Request) {
	users, err := h.queries.ListUsersWithPlayers(r.Context())
	if err != nil {
		serverError(w, h.logger, "error listing members", err)
		return
	}

	players, err := h.queries.ListAllPlayersForLinking(r.Context())
	if err != nil {
		serverError(w, h.logger, "error listing players for linking", err)
		return
	}

	memberItems := make([]AccountProfile, 0, len(users))
	for _, u := range users {
		memberItems = append(memberItems, profileFromUserRow(
			u.UserID, u.DiscordID, u.DiscordUsername,
			u.DiscordGlobalName, u.DiscordAvatar,
			u.Role, u.ThemePreference,
			u.PlayerID, u.MinecraftID, u.PlayerUsername,
		))
	}

	playerItems := make([]AdminPlayerOption, 0, len(players))
	for _, p := range players {
		var linked *string
		if p.LinkedUserID.Valid {
			s := auth.FormatUUID(p.LinkedUserID)
			linked = &s
		}
		playerItems = append(playerItems, AdminPlayerOption{
			PlayerID:     auth.FormatUUID(p.PlayerID),
			MinecraftID:  p.MinecraftID,
			Username:     p.Username,
			LinkedUserID: linked,
		})
	}

	respond.WithJSON(w, http.StatusOK, struct {
		Members []AccountProfile    `json:"members"`
		Players []AdminPlayerOption `json:"players"`
	}{
		Members: memberItems,
		Players: playerItems,
	})
}

type adminCreateMemberRequest struct {
	DiscordID         string  `json:"discordId"`
	DiscordUsername   *string `json:"discordUsername"`
	Role              string  `json:"role"`
	PlayerID          *string `json:"playerId"`
	MinecraftUsername *string `json:"minecraftUsername"`
	MinecraftID       *string `json:"minecraftId"`
}

type adminUpdateMemberRequest struct {
	Role              *string `json:"role"`
	PlayerID          *string `json:"playerId"`
	MinecraftUsername *string `json:"minecraftUsername"`
	MinecraftID       *string `json:"minecraftId"`
	UnlinkPlayer      bool    `json:"unlinkPlayer"`
}

type preparedPlayerSpec struct {
	hasLink       bool
	playerID      pgtype.UUID
	mcUsername    string
	mcUUID        pgtype.UUID
	hasManualUUID bool
}

// preparePlayerSpec validates player-link inputs and performs any outbound Mojang lookup
// BEFORE opening a database transaction so network calls never hold DB locks.
func (h *AdminHandler) preparePlayerSpec(
	ctx context.Context,
	w http.ResponseWriter,
	playerIDRaw *string,
	mcUsernameRaw *string,
	mcUUIDRaw *string,
) (preparedPlayerSpec, bool) {
	hasPlayerID := playerIDRaw != nil && strings.TrimSpace(*playerIDRaw) != ""
	hasMCUsername := mcUsernameRaw != nil && strings.TrimSpace(*mcUsernameRaw) != ""

	if hasPlayerID && hasMCUsername {
		respond.WithError(w, http.StatusBadRequest, "validation_error", "Provide either playerId or minecraftUsername, not both.")
		return preparedPlayerSpec{}, false
	}

	if !hasPlayerID && !hasMCUsername {
		return preparedPlayerSpec{}, true
	}

	if hasPlayerID {
		parsedID, err := auth.ParseUUID(*playerIDRaw)
		if err != nil {
			respond.WithError(w, http.StatusBadRequest, "validation_error", "playerId must be a valid UUID.")
			return preparedPlayerSpec{}, false
		}
		return preparedPlayerSpec{hasLink: true, playerID: parsedID}, true
	}

	username := strings.TrimSpace(*mcUsernameRaw)
	if !mojang.ValidateUsername(username) {
		respond.WithError(w, http.StatusBadRequest, "validation_error", "Minecraft username must be 3-16 letters, numbers, or underscores.")
		return preparedPlayerSpec{}, false
	}

	spec := preparedPlayerSpec{hasLink: true, mcUsername: username}
	if mcUUIDRaw != nil && strings.TrimSpace(*mcUUIDRaw) != "" {
		parsedMC, err := auth.ParseUUID(*mcUUIDRaw)
		if err != nil {
			respond.WithError(w, http.StatusBadRequest, "validation_error", "minecraftId must be a valid Minecraft UUID.")
			return preparedPlayerSpec{}, false
		}
		spec.mcUUID = parsedMC
		spec.hasManualUUID = true
		return spec, true
	}

	// Check if username already exists locally before calling Mojang.
	existingPlayer, err := h.queries.GetPlayerRecordByUsername(ctx, username)
	if err == nil {
		spec.mcUUID = existingPlayer.MinecraftID
		spec.mcUsername = existingPlayer.Username
		return spec, true
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		serverError(w, h.logger, "error looking up player by username", err)
		return preparedPlayerSpec{}, false
	}

	if h.mojang == nil {
		respond.WithError(w, http.StatusBadRequest, "validation_error", "minecraftId is required when Mojang lookup is unavailable.")
		return preparedPlayerSpec{}, false
	}
	profile, lookupErr := h.mojang.LookupProfile(ctx, username)
	if errors.Is(lookupErr, mojang.ErrNotFound) {
		respond.WithError(w, http.StatusNotFound, "minecraft_player_not_found", "No Minecraft Java account was found for that username. You can also provide a manual UUID.")
		return preparedPlayerSpec{}, false
	}
	if lookupErr != nil {
		h.logger.Warn("mojang lookup failed", "username", username, "error", lookupErr)
		respond.WithError(w, http.StatusBadGateway, "mojang_unavailable", "Unable to reach Mojang right now. Try again or enter the Minecraft UUID manually.")
		return preparedPlayerSpec{}, false
	}
	spec.mcUUID = profile.ID
	spec.mcUsername = profile.Name
	return spec, true
}

// resolveOrCreatePlayerInTx resolves or inserts the player inside an active DB transaction.
func resolveOrCreatePlayerInTx(
	ctx context.Context,
	w http.ResponseWriter,
	q *database.Queries,
	logger *slog.Logger,
	spec preparedPlayerSpec,
	targetUserID pgtype.UUID,
	now pgtype.Timestamptz,
) (pgtype.UUID, bool) {
	if !spec.hasLink {
		return pgtype.UUID{}, true
	}

	var resolvedPlayerID pgtype.UUID

	if spec.playerID.Valid {
		player, err := q.GetPlayerByID(ctx, spec.playerID)
		if errors.Is(err, pgx.ErrNoRows) {
			respond.WithError(w, http.StatusNotFound, "player_not_found", "Selected Minecraft player was not found.")
			return pgtype.UUID{}, false
		}
		if err != nil {
			serverError(w, logger, "error looking up player by id", err)
			return pgtype.UUID{}, false
		}
		resolvedPlayerID = player.PlayerID
	} else {
		existingPlayer, err := q.GetPlayerRecordByUsername(ctx, spec.mcUsername)
		switch {
		case err == nil:
			if spec.hasManualUUID && existingPlayer.MinecraftID.Bytes != spec.mcUUID.Bytes {
				respond.WithError(w, http.StatusConflict, "player_uuid_mismatch", "That Minecraft username already exists with a different UUID.")
				return pgtype.UUID{}, false
			}
			resolvedPlayerID = existingPlayer.PlayerID
		case errors.Is(err, pgx.ErrNoRows):
			byMC, mcErr := q.GetPlayerByMinecraftID(ctx, spec.mcUUID)
			if mcErr == nil {
				resolvedPlayerID = byMC.PlayerID
			} else if !errors.Is(mcErr, pgx.ErrNoRows) {
				serverError(w, logger, "error checking player by minecraft id", mcErr)
				return pgtype.UUID{}, false
			} else {
				newPlayerID, idErr := auth.NewUUID()
				if idErr != nil {
					serverError(w, logger, "error generating player id", idErr)
					return pgtype.UUID{}, false
				}
				createdPlayer, createErr := q.CreatePlayer(ctx, database.CreatePlayerParams{
					PlayerID:    newPlayerID,
					MinecraftID: spec.mcUUID,
					Username:    spec.mcUsername,
					CreatedAt:   now,
					UpdatedAt:   now,
				})
				if createErr != nil {
					if isUniqueViolation(createErr) {
						respond.WithError(w, http.StatusConflict, "player_conflict", "That Minecraft player already exists.")
						return pgtype.UUID{}, false
					}
					serverError(w, logger, "error creating player record", createErr)
					return pgtype.UUID{}, false
				}
				resolvedPlayerID = createdPlayer.PlayerID
			}
		default:
			serverError(w, logger, "error looking up player by username", err)
			return pgtype.UUID{}, false
		}
	}

	if resolvedPlayerID.Valid {
		owner, err := q.GetUserByPlayerID(ctx, resolvedPlayerID)
		if err == nil && (!targetUserID.Valid || owner.UserID.Bytes != targetUserID.Bytes) {
			respond.WithError(w, http.StatusConflict, "player_already_linked", "That Minecraft player is already linked to another account.")
			return pgtype.UUID{}, false
		}
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			serverError(w, logger, "error checking player link", err)
			return pgtype.UUID{}, false
		}
	}

	return resolvedPlayerID, true
}

func (h *AdminHandler) guardAdminDemotion(ctx context.Context, w http.ResponseWriter, q *database.Queries, actor *auth.SessionUser, targetUserID pgtype.UUID, currentRole, nextRole string) bool {
	if currentRole != auth.RoleAdmin || nextRole == auth.RoleAdmin {
		return true
	}
	if actor.UserID.Valid && targetUserID.Valid && actor.UserID.Bytes == targetUserID.Bytes {
		respond.WithError(w, http.StatusBadRequest, "cannot_demote_self", "You cannot remove your own admin role.")
		return false
	}
	count, err := q.CountAdmins(ctx)
	if err != nil {
		serverError(w, h.logger, "error counting admins", err)
		return false
	}
	if count <= 1 {
		respond.WithError(w, http.StatusBadRequest, "last_admin_required", "At least one admin account must remain.")
		return false
	}
	return true
}

func beginHandlerTx(ctx context.Context, w http.ResponseWriter, txStarter TxStarter, queries *database.Queries, logger *slog.Logger) (*database.Queries, func() error, func(), bool) {
	if txStarter == nil {
		return queries, func() error { return nil }, func() {}, true
	}
	tx, err := txStarter.Begin(ctx)
	if err != nil {
		serverError(w, logger, "error starting database transaction", err)
		return nil, nil, nil, false
	}
	committed := false
	commit := func() error {
		if err := tx.Commit(ctx); err != nil {
			return err
		}
		committed = true
		return nil
	}
	rollback := func() {
		if !committed {
			_ = tx.Rollback(context.Background())
		}
	}
	return queries.WithTx(tx), commit, rollback, true
}

func (h *AdminHandler) beginTx(ctx context.Context, w http.ResponseWriter) (*database.Queries, func() error, func(), bool) {
	return beginHandlerTx(ctx, w, h.txStarter, h.queries, h.logger)
}

// CreateMemberHandler pre-registers a new community account by Discord ID (create-only; 409 if already exists).
func (h *AdminHandler) CreateMemberHandler(w http.ResponseWriter, r *http.Request) {
	if _, ok := auth.UserFromContext(r.Context()); !ok {
		respond.WithError(w, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
		return
	}

	var req adminCreateMemberRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	discordID := strings.TrimSpace(req.DiscordID)
	if !isValidDiscordID(discordID) {
		respond.WithError(w, http.StatusBadRequest, "validation_error", "discordId must be a valid 15-22 digit Discord user ID.")
		return
	}

	role := strings.TrimSpace(req.Role)
	if !isValidRole(role) {
		respond.WithError(w, http.StatusBadRequest, "validation_error", "role must be one of: applicant, member, admin.")
		return
	}

	playerSpec, ok := h.preparePlayerSpec(r.Context(), w, req.PlayerID, req.MinecraftUsername, req.MinecraftID)
	if !ok {
		return
	}

	q, commit, rollback, ok := h.beginTx(r.Context(), w)
	if !ok {
		return
	}
	defer rollback()

	if _, err := q.GetUserByDiscordID(r.Context(), discordID); err == nil {
		respond.WithError(w, http.StatusConflict, "member_already_exists", "An account with that Discord ID already exists. Update their role or player link in the list below.")
		return
	} else if !errors.Is(err, pgx.ErrNoRows) {
		serverError(w, h.logger, "error looking up user by discord id", err)
		return
	}

	now := pgtype.Timestamptz{Time: h.now().UTC(), Valid: true}
	nextPlayerID, ok := resolveOrCreatePlayerInTx(r.Context(), w, q, h.logger, playerSpec, pgtype.UUID{}, now)
	if !ok {
		return
	}

	newUserID, idErr := auth.NewUUID()
	if idErr != nil {
		serverError(w, h.logger, "error generating user id", idErr)
		return
	}

	displayUsername := ""
	if req.DiscordUsername != nil {
		displayUsername = strings.TrimSpace(*req.DiscordUsername)
	}
	if displayUsername == "" && playerSpec.mcUsername != "" {
		displayUsername = playerSpec.mcUsername
	}
	if displayUsername == "" {
		displayUsername = "Discord " + discordID
	}

	created, createErr := q.CreateUser(r.Context(), database.CreateUserParams{
		UserID:          newUserID,
		DiscordID:       discordID,
		DiscordUsername: displayUsername,
		Role:            role,
		PlayerID:        nextPlayerID,
		CreatedAt:       now,
		UpdatedAt:       now,
	})
	if createErr != nil {
		if isUniqueViolation(createErr) {
			respond.WithError(w, http.StatusConflict, "member_conflict", "A member with that Discord ID or linked player already exists.")
			return
		}
		serverError(w, h.logger, "error creating member", createErr)
		return
	}

	fullRow, err := q.GetUserByID(r.Context(), created.UserID)
	if err != nil {
		serverError(w, h.logger, "error loading saved member", err)
		return
	}

	if err := commit(); err != nil {
		serverError(w, h.logger, "error committing member creation", err)
		return
	}

	respond.WithJSON(w, http.StatusCreated, struct {
		Member AccountProfile `json:"member"`
	}{
		Member: profileFromUserRow(
			fullRow.UserID, fullRow.DiscordID, fullRow.DiscordUsername,
			fullRow.DiscordGlobalName, fullRow.DiscordAvatar,
			fullRow.Role, fullRow.ThemePreference,
			fullRow.PlayerID, fullRow.MinecraftID, fullRow.PlayerUsername,
		),
	})
}

func (h *AdminHandler) UpdateMemberHandler(w http.ResponseWriter, r *http.Request) {
	actor, ok := auth.UserFromContext(r.Context())
	if !ok {
		respond.WithError(w, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
		return
	}

	targetUserID, err := auth.ParseUUID(r.PathValue("userId"))
	if err != nil {
		respond.WithError(w, http.StatusBadRequest, "validation_error", "userId must be a valid UUID.")
		return
	}

	var req adminUpdateMemberRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	if req.Role != nil && !isValidRole(strings.TrimSpace(*req.Role)) {
		respond.WithError(w, http.StatusBadRequest, "validation_error", "role must be one of: applicant, member, admin.")
		return
	}

	var playerSpec preparedPlayerSpec
	if !req.UnlinkPlayer {
		playerSpec, ok = h.preparePlayerSpec(r.Context(), w, req.PlayerID, req.MinecraftUsername, req.MinecraftID)
		if !ok {
			return
		}
	}

	q, commit, rollback, ok := h.beginTx(r.Context(), w)
	if !ok {
		return
	}
	defer rollback()

	if h.txStarter != nil {
		if err := q.LockAdminRoleMutation(r.Context()); err != nil {
			serverError(w, h.logger, "error locking admin role mutation", err)
			return
		}
	}

	existing, err := q.GetUserByIDForUpdate(r.Context(), targetUserID)
	if errors.Is(err, pgx.ErrNoRows) {
		respond.WithError(w, http.StatusNotFound, "member_not_found", "Member not found.")
		return
	}
	if err != nil {
		serverError(w, h.logger, "error loading member", err)
		return
	}

	nextRole := existing.Role
	if req.Role != nil {
		nextRole = strings.TrimSpace(*req.Role)
	}

	if !h.guardAdminDemotion(r.Context(), w, q, actor, existing.UserID, existing.Role, nextRole) {
		return
	}

	if existing.Role == auth.RoleApplicant && nextRole != auth.RoleApplicant {
		hasPending, pendingErr := q.HasPendingApplicationByUserID(r.Context(), existing.UserID)
		if pendingErr != nil {
			serverError(w, h.logger, "error checking pending application before role promotion", pendingErr)
			return
		}
		if hasPending {
			respond.WithError(w, http.StatusConflict, "pending_application_exists", "This applicant has a pending whitelist application. Approve or deny it in the Applications queue instead.")
			return
		}
	}

	now := pgtype.Timestamptz{Time: h.now().UTC(), Valid: true}
	nextPlayerID := existing.PlayerID
	if req.UnlinkPlayer {
		nextPlayerID = pgtype.UUID{}
	} else if playerSpec.hasLink {
		resolved, ok := resolveOrCreatePlayerInTx(r.Context(), w, q, h.logger, playerSpec, existing.UserID, now)
		if !ok {
			return
		}
		nextPlayerID = resolved
	}

	if _, err := q.UpdateUserAdminFields(r.Context(), database.UpdateUserAdminFieldsParams{
		UserID:    existing.UserID,
		Role:      nextRole,
		PlayerID:  nextPlayerID,
		UpdatedAt: now,
	}); err != nil {
		if isUniqueViolation(err) {
			respond.WithError(w, http.StatusConflict, "player_already_linked", "That Minecraft player is already linked to another account.")
			return
		}
		serverError(w, h.logger, "error updating member", err)
		return
	}

	// Revoke all active sessions on any role downgrade (admin->member, admin->applicant, member->applicant).
	if roleRank(nextRole) < roleRank(existing.Role) {
		if err := q.DeleteSessionsByUserID(r.Context(), existing.UserID); err != nil {
			serverError(w, h.logger, "error revoking sessions on role downgrade", err)
			return
		}
	}

	fullRow, err := q.GetUserByID(r.Context(), existing.UserID)
	if err != nil {
		serverError(w, h.logger, "error loading updated member", err)
		return
	}

	if err := commit(); err != nil {
		serverError(w, h.logger, "error committing member update", err)
		return
	}

	respond.WithJSON(w, http.StatusOK, struct {
		Member AccountProfile `json:"member"`
	}{
		Member: profileFromUserRow(
			fullRow.UserID, fullRow.DiscordID, fullRow.DiscordUsername,
			fullRow.DiscordGlobalName, fullRow.DiscordAvatar,
			fullRow.Role, fullRow.ThemePreference,
			fullRow.PlayerID, fullRow.MinecraftID, fullRow.PlayerUsername,
		),
	})
}
