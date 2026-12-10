package handlers

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/KayraBulbul/Overworld-Atlas/api/internal/auth"
	database "github.com/KayraBulbul/Overworld-Atlas/api/internal/database/generated"
	"github.com/KayraBulbul/Overworld-Atlas/api/internal/mojang"
	"github.com/KayraBulbul/Overworld-Atlas/api/internal/respond"
	"github.com/KayraBulbul/Overworld-Atlas/api/internal/storage"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type AccountHandler struct {
	queries   *database.Queries
	txStarter TxStarter
	mojang    MojangLookup
	store     storage.Store
	logger    *slog.Logger
	now       func() time.Time
}

type AccountStoryItem struct {
	StorySummary
	IsPublished bool               `json:"isPublished"`
	UpdatedAt   pgtype.Timestamptz `json:"updatedAt"`
}

type AccountEventItem struct {
	EventSummary
	IsPublished bool               `json:"isPublished"`
	UpdatedAt   pgtype.Timestamptz `json:"updatedAt"`
}

func NewAccountHandler(queries *database.Queries, txStarter TxStarter, mojangClient MojangLookup, logger *slog.Logger) *AccountHandler {
	return &AccountHandler{
		queries:   queries,
		txStarter: txStarter,
		mojang:    mojangClient,
		logger:    logger,
		now:       func() time.Time { return time.Now().UTC() },
	}
}

func (h *AccountHandler) SetStore(store storage.Store) {
	h.store = store
}

type updatePreferencesRequest struct {
	ThemePreference *string `json:"themePreference"`
}

type linkMinecraftRequest struct {
	MinecraftUsername string `json:"minecraftUsername"`
}

func (h *AccountHandler) LinkMinecraftHandler(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		respond.WithError(w, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
		return
	}
	if user.Role != auth.RoleMember && user.Role != auth.RoleAdmin {
		respond.WithError(w, http.StatusForbidden, "forbidden", "Only approved server members can link a Minecraft profile.")
		return
	}

	var req linkMinecraftRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	username := strings.TrimSpace(req.MinecraftUsername)
	if !mojang.ValidateUsername(username) {
		respond.WithError(w, http.StatusBadRequest, "validation_error", "Minecraft username must be 3-16 letters, numbers, or underscores.")
		return
	}

	// Resolve locally or via Mojang BEFORE opening a DB transaction so outbound calls never hold locks.
	spec := preparedPlayerSpec{hasLink: true, mcUsername: username}
	existingPlayer, err := h.queries.GetPlayerRecordByUsername(r.Context(), username)
	switch {
	case err == nil:
		spec.mcUUID = existingPlayer.MinecraftID
		spec.mcUsername = existingPlayer.Username
	case errors.Is(err, pgx.ErrNoRows):
		if h.mojang == nil {
			respond.WithError(w, http.StatusServiceUnavailable, "mojang_unavailable", "Minecraft profile lookup is currently unavailable. Please try again later.")
			return
		}
		profile, lookupErr := h.mojang.LookupProfile(r.Context(), username)
		if errors.Is(lookupErr, mojang.ErrNotFound) {
			respond.WithError(w, http.StatusNotFound, "minecraft_player_not_found", "No Minecraft Java account was found for that username. Check the spelling and try again.")
			return
		}
		if lookupErr != nil {
			h.logger.Warn("mojang lookup failed during self-link", "username", username, "error", lookupErr)
			respond.WithError(w, http.StatusBadGateway, "mojang_unavailable", "Unable to reach Mojang right now. Please try again in a moment.")
			return
		}
		spec.mcUUID = profile.ID
		spec.mcUsername = profile.Name
	default:
		serverError(w, h.logger, "error looking up player by username", err)
		return
	}

	q, commit, rollback, ok := beginHandlerTx(r.Context(), w, h.txStarter, h.queries, h.logger)
	if !ok {
		return
	}
	defer rollback()

	existing, err := q.GetUserByIDForUpdate(r.Context(), user.UserID)
	if errors.Is(err, pgx.ErrNoRows) {
		respond.WithError(w, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
		return
	}
	if err != nil {
		serverError(w, h.logger, "error loading account for minecraft link", err)
		return
	}

	now := pgtype.Timestamptz{Time: h.now().UTC(), Valid: true}
	resolvedPlayerID, ok := resolveOrCreatePlayerInTx(r.Context(), w, q, h.logger, spec, existing.UserID, now)
	if !ok {
		return
	}

	if _, err := q.UpdateUserPlayerID(r.Context(), database.UpdateUserPlayerIDParams{
		UserID:    existing.UserID,
		PlayerID:  resolvedPlayerID,
		UpdatedAt: now,
	}); err != nil {
		if isUniqueViolation(err) {
			respond.WithError(w, http.StatusConflict, "player_already_linked", "That Minecraft player is already linked to another account.")
			return
		}
		serverError(w, h.logger, "error linking minecraft profile", err)
		return
	}

	fullRow, err := q.GetUserByID(r.Context(), existing.UserID)
	if err != nil {
		serverError(w, h.logger, "error loading updated account", err)
		return
	}

	if err := commit(); err != nil {
		serverError(w, h.logger, "error committing minecraft profile link", err)
		return
	}

	respond.WithJSON(w, http.StatusOK, struct {
		User AccountProfile `json:"user"`
	}{
		User: profileFromUserRow(
			fullRow.UserID, fullRow.DiscordID, fullRow.DiscordUsername,
			fullRow.DiscordGlobalName, fullRow.DiscordAvatar,
			fullRow.Role, fullRow.ThemePreference,
			fullRow.PlayerID, fullRow.MinecraftID, fullRow.PlayerUsername,
		),
	})
}

func (h *AccountHandler) UnlinkMinecraftHandler(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		respond.WithError(w, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
		return
	}
	if user.Role != auth.RoleMember && user.Role != auth.RoleAdmin {
		respond.WithError(w, http.StatusForbidden, "forbidden", "Only approved server members can manage a linked Minecraft profile.")
		return
	}

	q, commit, rollback, ok := beginHandlerTx(r.Context(), w, h.txStarter, h.queries, h.logger)
	if !ok {
		return
	}
	defer rollback()

	existing, err := q.GetUserByIDForUpdate(r.Context(), user.UserID)
	if errors.Is(err, pgx.ErrNoRows) {
		respond.WithError(w, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
		return
	}
	if err != nil {
		serverError(w, h.logger, "error loading account for minecraft unlink", err)
		return
	}

	now := pgtype.Timestamptz{Time: h.now().UTC(), Valid: true}
	if _, err := q.UpdateUserPlayerID(r.Context(), database.UpdateUserPlayerIDParams{
		UserID:    existing.UserID,
		PlayerID:  pgtype.UUID{},
		UpdatedAt: now,
	}); err != nil {
		serverError(w, h.logger, "error unlinking minecraft profile", err)
		return
	}

	fullRow, err := q.GetUserByID(r.Context(), existing.UserID)
	if err != nil {
		serverError(w, h.logger, "error loading updated account", err)
		return
	}

	if err := commit(); err != nil {
		serverError(w, h.logger, "error committing minecraft profile unlink", err)
		return
	}

	respond.WithJSON(w, http.StatusOK, struct {
		User AccountProfile `json:"user"`
	}{
		User: profileFromUserRow(
			fullRow.UserID, fullRow.DiscordID, fullRow.DiscordUsername,
			fullRow.DiscordGlobalName, fullRow.DiscordAvatar,
			fullRow.Role, fullRow.ThemePreference,
			fullRow.PlayerID, fullRow.MinecraftID, fullRow.PlayerUsername,
		),
	})
}

func (h *AccountHandler) UpdatePreferencesHandler(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		respond.WithError(w, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
		return
	}

	var req updatePreferencesRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	var themeParam pgtype.Text
	if req.ThemePreference != nil {
		trimmed := strings.TrimSpace(*req.ThemePreference)
		if trimmed != "" {
			if trimmed != "light" && trimmed != "dark" {
				respond.WithError(w, http.StatusBadRequest, "validation_error", "themePreference must be 'light', 'dark', or null.")
				return
			}
			themeParam = pgtype.Text{String: trimmed, Valid: true}
		}
	}

	now := pgtype.Timestamptz{Time: h.now().UTC(), Valid: true}
	updated, err := h.queries.UpdateUserThemePreference(r.Context(), database.UpdateUserThemePreferenceParams{
		UserID:          user.UserID,
		ThemePreference: themeParam,
		UpdatedAt:       now,
	})
	if err != nil {
		serverError(w, h.logger, "error updating account preferences", err)
		return
	}

	profile := accountProfileFromSession(user)
	profile.ThemePreference = pgTextPtr(updated.ThemePreference)

	respond.WithJSON(w, http.StatusOK, struct {
		User AccountProfile `json:"user"`
	}{User: profile})
}

func (h *AccountHandler) ListMyStoriesHandler(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		respond.WithError(w, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
		return
	}

	if !user.PlayerID.Valid {
		respond.WithJSON(w, http.StatusOK, struct {
			Stories []AccountStoryItem `json:"stories"`
		}{Stories: []AccountStoryItem{}})
		return
	}

	rows, err := h.queries.ListStoriesByAuthor(r.Context(), user.PlayerID)
	if err != nil {
		serverError(w, h.logger, "error listing user stories", err)
		return
	}

	items := make([]AccountStoryItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, AccountStoryItem{
			StorySummary: StorySummary{
				Slug:        row.Slug,
				Title:       row.Title,
				Excerpt:     row.Excerpt,
				Author:      Player{MinecraftID: row.MinecraftID, Username: row.Username},
				PublishedAt: row.PublishedAt,
				CoverImage:  buildCoverImage(h.store, row.CoverObjectKey, row.CoverThumbKey, row.CoverWidth, row.CoverHeight),
			},
			IsPublished: row.IsPublished,
			UpdatedAt:   row.UpdatedAt,
		})
	}

	respond.WithJSON(w, http.StatusOK, struct {
		Stories []AccountStoryItem `json:"stories"`
	}{Stories: items})
}

func (h *AccountHandler) ListMyEventsHandler(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		respond.WithError(w, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
		return
	}

	if !user.PlayerID.Valid {
		respond.WithJSON(w, http.StatusOK, struct {
			Events []AccountEventItem `json:"events"`
		}{Events: []AccountEventItem{}})
		return
	}

	rows, err := h.queries.ListEventsByOrganiser(r.Context(), user.PlayerID)
	if err != nil {
		serverError(w, h.logger, "error listing user events", err)
		return
	}

	now := h.now().UTC()
	items := make([]AccountEventItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, AccountEventItem{
			EventSummary: EventSummary{
				Slug:        row.Slug,
				Title:       row.Title,
				Description: row.Description,
				Organiser:   Player{MinecraftID: row.MinecraftID, Username: row.Username},
				StartDate:   row.StartDate,
				EndDate:     row.EndDate,
				PublishedAt: row.PublishedAt,
				Status:      deriveEventStatus(row.StartDate, row.EndDate, now),
			},
			IsPublished: row.IsPublished,
			UpdatedAt:   row.UpdatedAt,
		})
	}

	respond.WithJSON(w, http.StatusOK, struct {
		Events []AccountEventItem `json:"events"`
	}{Events: items})
}

func (h *AccountHandler) ListMyScreenshotsHandler(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		respond.WithError(w, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
		return
	}

	if !user.PlayerID.Valid {
		respond.WithJSON(w, http.StatusOK, struct {
			Screenshots []ScreenshotItem `json:"screenshots"`
		}{Screenshots: []ScreenshotItem{}})
		return
	}

	rows, err := h.queries.ListScreenshotsByUploader(r.Context(), user.PlayerID)
	if err != nil {
		serverError(w, h.logger, "error listing user screenshots", err)
		return
	}

	items := make([]ScreenshotItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, buildScreenshotItem(
			h.store, row.ScreenshotID, row.UploaderID, row.Title, row.Caption,
			row.ObjectKey, row.ThumbKey, row.Width, row.Height, row.TakenAt, row.CreatedAt,
			row.Dimension, row.CoordX, row.CoordY, row.CoordZ, row.MinecraftID, row.Username,
			user, true,
		))
	}

	respond.WithJSON(w, http.StatusOK, struct {
		Screenshots []ScreenshotItem `json:"screenshots"`
	}{Screenshots: items})
}
