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

type AdminHandler struct {
	queries *database.Queries
	mojang  MojangLookup
	logger  *slog.Logger
	now     func() time.Time
}

type AdminPlayerOption struct {
	PlayerID     string      `json:"playerId"`
	MinecraftID  pgtype.UUID `json:"minecraftId"`
	Username     string      `json:"username"`
	LinkedUserID *string     `json:"linkedUserId"`
}

func NewAdminHandler(queries *database.Queries, mojangClient MojangLookup, logger *slog.Logger) *AdminHandler {
	return &AdminHandler{
		queries: queries,
		mojang:  mojangClient,
		logger:  logger,
		now:     func() time.Time { return time.Now().UTC() },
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

type adminUpsertMemberRequest struct {
	DiscordID         string  `json:"discordId"`
	DiscordUsername   *string `json:"discordUsername"`
	Role              string  `json:"role"`
	PlayerID          *string `json:"playerId"`
	MinecraftUsername *string `json:"minecraftUsername"`
	MinecraftID       *string `json:"minecraftId"`
	UnlinkPlayer      bool    `json:"unlinkPlayer"`
}

type adminUpdateMemberRequest struct {
	Role              *string `json:"role"`
	PlayerID          *string `json:"playerId"`
	MinecraftUsername *string `json:"minecraftUsername"`
	MinecraftID       *string `json:"minecraftId"`
	UnlinkPlayer      bool    `json:"unlinkPlayer"`
}

// resolveOrCreatePlayer resolves an existing playerId or looks up/creates a player by Minecraft username (+ optional manual UUID).
func (h *AdminHandler) resolveOrCreatePlayer(
	ctx context.Context,
	w http.ResponseWriter,
	playerIDRaw *string,
	mcUsernameRaw *string,
	mcUUIDRaw *string,
	targetUserID pgtype.UUID,
	now pgtype.Timestamptz,
) (pgtype.UUID, bool) {
	hasPlayerID := playerIDRaw != nil && strings.TrimSpace(*playerIDRaw) != ""
	hasMCUsername := mcUsernameRaw != nil && strings.TrimSpace(*mcUsernameRaw) != ""

	if hasPlayerID && hasMCUsername {
		respond.WithError(w, http.StatusBadRequest, "validation_error", "Provide either playerId or minecraftUsername, not both.")
		return pgtype.UUID{}, false
	}

	var resolvedPlayerID pgtype.UUID

	if hasPlayerID {
		parsedID, err := auth.ParseUUID(*playerIDRaw)
		if err != nil {
			respond.WithError(w, http.StatusBadRequest, "validation_error", "playerId must be a valid UUID.")
			return pgtype.UUID{}, false
		}
		player, err := h.queries.GetPlayerByID(ctx, parsedID)
		if errors.Is(err, pgx.ErrNoRows) {
			respond.WithError(w, http.StatusNotFound, "player_not_found", "Selected Minecraft player was not found.")
			return pgtype.UUID{}, false
		}
		if err != nil {
			serverError(w, h.logger, "error looking up player by id", err)
			return pgtype.UUID{}, false
		}
		resolvedPlayerID = player.PlayerID
	} else if hasMCUsername {
		username := strings.TrimSpace(*mcUsernameRaw)
		if !mojang.ValidateUsername(username) {
			respond.WithError(w, http.StatusBadRequest, "validation_error", "Minecraft username must be 3-16 letters, numbers, or underscores.")
			return pgtype.UUID{}, false
		}

		existingPlayer, err := h.queries.GetPlayerRecordByUsername(ctx, username)
		switch {
		case err == nil:
			resolvedPlayerID = existingPlayer.PlayerID
		case errors.Is(err, pgx.ErrNoRows):
			var mcUUID pgtype.UUID
			canonicalName := username

			if mcUUIDRaw != nil && strings.TrimSpace(*mcUUIDRaw) != "" {
				parsedMC, parseErr := auth.ParseUUID(*mcUUIDRaw)
				if parseErr != nil {
					respond.WithError(w, http.StatusBadRequest, "validation_error", "minecraftId must be a valid Minecraft UUID.")
					return pgtype.UUID{}, false
				}
				mcUUID = parsedMC
			} else {
				if h.mojang == nil {
					respond.WithError(w, http.StatusBadRequest, "validation_error", "minecraftId is required when Mojang lookup is unavailable.")
					return pgtype.UUID{}, false
				}
				profile, lookupErr := h.mojang.LookupProfile(ctx, username)
				if errors.Is(lookupErr, mojang.ErrNotFound) {
					respond.WithError(w, http.StatusNotFound, "minecraft_player_not_found", "No Minecraft Java account was found for that username. You can also provide a manual UUID.")
					return pgtype.UUID{}, false
				}
				if lookupErr != nil {
					h.logger.Warn("mojang lookup failed", "username", username, "error", lookupErr)
					respond.WithError(w, http.StatusBadGateway, "mojang_unavailable", "Unable to reach Mojang right now. Try again or enter the Minecraft UUID manually.")
					return pgtype.UUID{}, false
				}
				mcUUID = profile.ID
				canonicalName = profile.Name
			}

			// If this Minecraft UUID already exists under an older username, link that existing player record.
			if byMC, mcErr := h.queries.GetPlayerByMinecraftID(ctx, mcUUID); mcErr == nil {
				resolvedPlayerID = byMC.PlayerID
			} else if !errors.Is(mcErr, pgx.ErrNoRows) {
				serverError(w, h.logger, "error checking player by minecraft id", mcErr)
				return pgtype.UUID{}, false
			} else {
				newPlayerID, idErr := auth.NewUUID()
				if idErr != nil {
					serverError(w, h.logger, "error generating player id", idErr)
					return pgtype.UUID{}, false
				}
				createdPlayer, createErr := h.queries.CreatePlayer(ctx, database.CreatePlayerParams{
					PlayerID:    newPlayerID,
					MinecraftID: mcUUID,
					Username:    canonicalName,
					CreatedAt:   now,
					UpdatedAt:   now,
				})
				if createErr != nil {
					if isUniqueViolation(createErr) {
						respond.WithError(w, http.StatusConflict, "player_conflict", "That Minecraft player already exists.")
						return pgtype.UUID{}, false
					}
					serverError(w, h.logger, "error creating player record", createErr)
					return pgtype.UUID{}, false
				}
				resolvedPlayerID = createdPlayer.PlayerID
			}
		default:
			serverError(w, h.logger, "error looking up player by username", err)
			return pgtype.UUID{}, false
		}
	}

	if resolvedPlayerID.Valid {
		owner, err := h.queries.GetUserByPlayerID(ctx, resolvedPlayerID)
		if err == nil && (!targetUserID.Valid || owner.UserID.Bytes != targetUserID.Bytes) {
			respond.WithError(w, http.StatusConflict, "player_already_linked", "That Minecraft player is already linked to another account.")
			return pgtype.UUID{}, false
		}
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			serverError(w, h.logger, "error checking player link", err)
			return pgtype.UUID{}, false
		}
	}

	return resolvedPlayerID, true
}

func (h *AdminHandler) guardAdminDemotion(ctx context.Context, w http.ResponseWriter, actor *auth.SessionUser, targetUserID pgtype.UUID, currentRole, nextRole string) bool {
	if currentRole != auth.RoleAdmin || nextRole == auth.RoleAdmin {
		return true
	}
	if actor.UserID.Valid && targetUserID.Valid && actor.UserID.Bytes == targetUserID.Bytes {
		respond.WithError(w, http.StatusBadRequest, "cannot_demote_self", "You cannot remove your own admin role.")
		return false
	}
	count, err := h.queries.CountAdmins(ctx)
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

func (h *AdminHandler) UpsertMemberHandler(w http.ResponseWriter, r *http.Request) {
	actor, ok := auth.UserFromContext(r.Context())
	if !ok {
		respond.WithError(w, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
		return
	}

	var req adminUpsertMemberRequest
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

	now := pgtype.Timestamptz{Time: h.now().UTC(), Valid: true}
	existing, err := h.queries.GetUserByDiscordID(r.Context(), discordID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		serverError(w, h.logger, "error looking up user by discord id", err)
		return
	}

	exists := err == nil
	var targetUserID pgtype.UUID
	if exists {
		targetUserID = existing.UserID
	}

	var nextPlayerID pgtype.UUID
	if exists {
		nextPlayerID = existing.PlayerID
	}
	if req.UnlinkPlayer {
		nextPlayerID = pgtype.UUID{}
	} else if (req.PlayerID != nil && strings.TrimSpace(*req.PlayerID) != "") || (req.MinecraftUsername != nil && strings.TrimSpace(*req.MinecraftUsername) != "") {
		resolved, ok := h.resolveOrCreatePlayer(r.Context(), w, req.PlayerID, req.MinecraftUsername, req.MinecraftID, targetUserID, now)
		if !ok {
			return
		}
		nextPlayerID = resolved
	}

	statusCode := http.StatusOK
	if exists {
		if !h.guardAdminDemotion(r.Context(), w, actor, existing.UserID, existing.Role, role) {
			return
		}
		if _, err := h.queries.UpdateUserAdminFields(r.Context(), database.UpdateUserAdminFieldsParams{
			UserID:    existing.UserID,
			Role:      role,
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
		if existing.Role != auth.RoleApplicant && role == auth.RoleApplicant {
			if err := h.queries.DeleteSessionsByUserID(r.Context(), existing.UserID); err != nil {
				h.logger.Warn("failed to revoke sessions on role downgrade", "error", err)
			}
		}
	} else {
		newUserID, idErr := auth.NewUUID()
		if idErr != nil {
			serverError(w, h.logger, "error generating user id", idErr)
			return
		}
		displayUsername := ""
		if req.DiscordUsername != nil {
			displayUsername = strings.TrimSpace(*req.DiscordUsername)
		}
		if displayUsername == "" && req.MinecraftUsername != nil {
			displayUsername = strings.TrimSpace(*req.MinecraftUsername)
		}
		if displayUsername == "" {
			displayUsername = "Discord " + discordID
		}

		created, createErr := h.queries.CreateUser(r.Context(), database.CreateUserParams{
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
		targetUserID = created.UserID
		statusCode = http.StatusCreated
	}

	fullRow, err := h.queries.GetUserByID(r.Context(), targetUserID)
	if err != nil {
		serverError(w, h.logger, "error loading saved member", err)
		return
	}

	respond.WithJSON(w, statusCode, struct {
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

	existing, err := h.queries.GetUserByID(r.Context(), targetUserID)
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
		trimmed := strings.TrimSpace(*req.Role)
		if !isValidRole(trimmed) {
			respond.WithError(w, http.StatusBadRequest, "validation_error", "role must be one of: applicant, member, admin.")
			return
		}
		nextRole = trimmed
	}

	if !h.guardAdminDemotion(r.Context(), w, actor, existing.UserID, existing.Role, nextRole) {
		return
	}

	now := pgtype.Timestamptz{Time: h.now().UTC(), Valid: true}
	nextPlayerID := existing.PlayerID
	if req.UnlinkPlayer {
		nextPlayerID = pgtype.UUID{}
	} else if (req.PlayerID != nil && strings.TrimSpace(*req.PlayerID) != "") || (req.MinecraftUsername != nil && strings.TrimSpace(*req.MinecraftUsername) != "") {
		resolved, ok := h.resolveOrCreatePlayer(r.Context(), w, req.PlayerID, req.MinecraftUsername, req.MinecraftID, existing.UserID, now)
		if !ok {
			return
		}
		nextPlayerID = resolved
	}

	if _, err := h.queries.UpdateUserAdminFields(r.Context(), database.UpdateUserAdminFieldsParams{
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

	if existing.Role != auth.RoleApplicant && nextRole == auth.RoleApplicant {
		if err := h.queries.DeleteSessionsByUserID(r.Context(), existing.UserID); err != nil {
			h.logger.Warn("failed to revoke sessions on role downgrade", "error", err)
		}
	}

	fullRow, err := h.queries.GetUserByID(r.Context(), existing.UserID)
	if err != nil {
		serverError(w, h.logger, "error loading updated member", err)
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
