package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/KayraBulbul/Overworld-Atlas/api/internal/auth"
	database "github.com/KayraBulbul/Overworld-Atlas/api/internal/database/generated"
	"github.com/KayraBulbul/Overworld-Atlas/api/internal/mojang"
	"github.com/KayraBulbul/Overworld-Atlas/api/internal/respond"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	ApplicationStatusPending   = "pending"
	ApplicationStatusApproved  = "approved"
	ApplicationStatusDenied    = "denied"
	ApplicationStatusWithdrawn = "withdrawn"

	minApplicationIntroRunes = 10
	maxApplicationIntroRunes = 1000
	maxApplicationIntroBytes = 2048
	maxDecisionReasonRunes   = 500
	maxAdminNoteRunes        = 1000
)

type ApplicationsHandler struct {
	queries   *database.Queries
	txStarter TxStarter
	sessions  *auth.SessionManager
	discord   DiscordOAuthClient
	mojang    MojangLookup
	notifier  *BotNotifier
	logger    *slog.Logger
	now       func() time.Time
}

func NewApplicationsHandler(
	queries *database.Queries,
	txStarter TxStarter,
	sessions *auth.SessionManager,
	discord DiscordOAuthClient,
	mojangClient MojangLookup,
	notifier *BotNotifier,
	logger *slog.Logger,
) *ApplicationsHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &ApplicationsHandler{
		queries:   queries,
		txStarter: txStarter,
		sessions:  sessions,
		discord:   discord,
		mojang:    mojangClient,
		notifier:  notifier,
		logger:    logger,
		now:       func() time.Time { return time.Now().UTC() },
	}
}

type AccountApplication struct {
	ApplicationID     string             `json:"applicationId"`
	MinecraftUsername string             `json:"minecraftUsername"`
	MinecraftUUID     *string            `json:"minecraftUuid"`
	Introduction      string             `json:"introduction"`
	RulesAcceptedAt   pgtype.Timestamptz `json:"rulesAcceptedAt"`
	Status            string             `json:"status"`
	DecisionReason    *string            `json:"decisionReason"`
	ReviewedAt        pgtype.Timestamptz `json:"reviewedAt"`
	CreatedAt         pgtype.Timestamptz `json:"createdAt"`
	UpdatedAt         pgtype.Timestamptz `json:"updatedAt"`
}

type AdminApplicationApplicant struct {
	UserID            string  `json:"userId"`
	DiscordID         string  `json:"discordId"`
	DiscordUsername   string  `json:"discordUsername"`
	DiscordGlobalName *string `json:"discordGlobalName"`
	DiscordAvatarURL  *string `json:"discordAvatarUrl"`
	Role              string  `json:"role"`
}

type AdminApplicationReviewer struct {
	UserID            string  `json:"userId"`
	DiscordUsername   string  `json:"discordUsername"`
	DiscordGlobalName *string `json:"discordGlobalName"`
}

type AdminApplication struct {
	ApplicationID     string                    `json:"applicationId"`
	Applicant         AdminApplicationApplicant `json:"applicant"`
	MinecraftUsername string                    `json:"minecraftUsername"`
	MinecraftUUID     *string                   `json:"minecraftUuid"`
	Introduction      string                    `json:"introduction"`
	RulesAcceptedAt   pgtype.Timestamptz        `json:"rulesAcceptedAt"`
	Status            string                    `json:"status"`
	DecisionReason    *string                   `json:"decisionReason"`
	AdminNote         *string                   `json:"adminNote"`
	Reviewer          *AdminApplicationReviewer `json:"reviewer"`
	ReviewedAt        pgtype.Timestamptz        `json:"reviewedAt"`
	CreatedAt         pgtype.Timestamptz        `json:"createdAt"`
	UpdatedAt         pgtype.Timestamptz        `json:"updatedAt"`
}

type submitApplicationRequest struct {
	MinecraftUsername string `json:"minecraftUsername"`
	Introduction      string `json:"introduction"`
	RulesAccepted     bool   `json:"rulesAccepted"`
}

type approveApplicationRequest struct {
	MinecraftUsername *string `json:"minecraftUsername"`
	MinecraftID       *string `json:"minecraftId"`
	DecisionReason    *string `json:"decisionReason"`
	AdminNote         *string `json:"adminNote"`
}

type denyApplicationRequest struct {
	DecisionReason *string `json:"decisionReason"`
	AdminNote      *string `json:"adminNote"`
}

func pgUUIDPtr(v pgtype.UUID) *string {
	if !v.Valid {
		return nil
	}
	s := auth.FormatUUID(v)
	return &s
}

func accountApplicationFromRow(
	id pgtype.UUID,
	mcUsername string,
	mcUUID pgtype.UUID,
	intro string,
	rulesAcceptedAt pgtype.Timestamptz,
	status string,
	decisionReason pgtype.Text,
	reviewedAt, createdAt, updatedAt pgtype.Timestamptz,
) AccountApplication {
	return AccountApplication{
		ApplicationID:     auth.FormatUUID(id),
		MinecraftUsername: mcUsername,
		MinecraftUUID:     pgUUIDPtr(mcUUID),
		Introduction:      intro,
		RulesAcceptedAt:   rulesAcceptedAt,
		Status:            status,
		DecisionReason:    pgTextPtr(decisionReason),
		ReviewedAt:        reviewedAt,
		CreatedAt:         createdAt,
		UpdatedAt:         updatedAt,
	}
}

func adminApplicationFromRow(
	id, userID pgtype.UUID,
	mcUsername string,
	mcUUID pgtype.UUID,
	intro string,
	rulesAcceptedAt pgtype.Timestamptz,
	status string,
	decisionReason, adminNote pgtype.Text,
	reviewedBy pgtype.UUID,
	reviewedAt, createdAt, updatedAt pgtype.Timestamptz,
	discordID, discordUsername string,
	discordGlobalName, discordAvatar pgtype.Text,
	userRole string,
	reviewerUsername, reviewerGlobalName pgtype.Text,
) AdminApplication {
	var reviewer *AdminApplicationReviewer
	if reviewedBy.Valid && reviewerUsername.Valid {
		reviewer = &AdminApplicationReviewer{
			UserID:            auth.FormatUUID(reviewedBy),
			DiscordUsername:   reviewerUsername.String,
			DiscordGlobalName: pgTextPtr(reviewerGlobalName),
		}
	}

	return AdminApplication{
		ApplicationID: auth.FormatUUID(id),
		Applicant: AdminApplicationApplicant{
			UserID:            auth.FormatUUID(userID),
			DiscordID:         discordID,
			DiscordUsername:   discordUsername,
			DiscordGlobalName: pgTextPtr(discordGlobalName),
			DiscordAvatarURL:  buildDiscordAvatarURL(discordID, pgTextPtr(discordAvatar)),
			Role:              userRole,
		},
		MinecraftUsername: mcUsername,
		MinecraftUUID:     pgUUIDPtr(mcUUID),
		Introduction:      intro,
		RulesAcceptedAt:   rulesAcceptedAt,
		Status:            status,
		DecisionReason:    pgTextPtr(decisionReason),
		AdminNote:         pgTextPtr(adminNote),
		Reviewer:          reviewer,
		ReviewedAt:        reviewedAt,
		CreatedAt:         createdAt,
		UpdatedAt:         updatedAt,
	}
}

func validateApplicationDraft(rawUsername, rawIntro string, rulesAccepted bool) (username string, intro string, errMsg string) {
	username = strings.TrimSpace(rawUsername)
	if !mojang.ValidateUsername(username) {
		return "", "", "Minecraft username must be 3-16 letters, numbers, or underscores."
	}

	intro = strings.TrimSpace(strings.ReplaceAll(rawIntro, "\r\n", "\n"))
	introRunes := utf8.RuneCountInString(intro)
	if introRunes < minApplicationIntroRunes {
		return "", "", "Please write a short introduction (at least 10 characters)."
	}
	if introRunes > maxApplicationIntroRunes || len(intro) > maxApplicationIntroBytes {
		return "", "", "Introduction must be 1000 characters or fewer."
	}

	if !rulesAccepted {
		return "", "", "You must agree to follow the server rules before applying."
	}

	return username, intro, ""
}

func validateReviewNotes(decisionReason, adminNote *string) (pgtype.Text, pgtype.Text, string) {
	reason := toPGText(decisionReason)
	if reason.Valid && utf8.RuneCountInString(reason.String) > maxDecisionReasonRunes {
		return pgtype.Text{}, pgtype.Text{}, "Decision reason must be 500 characters or fewer."
	}
	note := toPGText(adminNote)
	if note.Valid && utf8.RuneCountInString(note.String) > maxAdminNoteRunes {
		return pgtype.Text{}, pgtype.Text{}, "Admin note must be 1000 characters or fewer."
	}
	return reason, note, ""
}

func decodeOptionalJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	if r.Body == nil || r.ContentLength == 0 {
		return true
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return true
		}
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			respond.WithError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "Request body is too large.")
			return false
		}
		respond.WithError(w, http.StatusBadRequest, "validation_error", "Invalid JSON request body.")
		return false
	}

	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		respond.WithError(w, http.StatusBadRequest, "validation_error", "Request body must contain a single JSON object.")
		return false
	}
	return true
}

// resolveApplicationMinecraftProfile resolves a username locally or via Mojang with graceful fallback
// when Mojang is unreachable, while rejecting non-existent Java accounts (404) or usernames already
// linked to another Overworld Atlas member (409).
func (h *ApplicationsHandler) resolveApplicationMinecraftProfile(
	ctx context.Context,
	w http.ResponseWriter,
	username string,
	ignoreUserID pgtype.UUID,
) (canonicalUsername string, resolvedUUID pgtype.UUID, ok bool) {
	existingPlayer, err := h.queries.GetPlayerRecordByUsername(ctx, username)
	switch {
	case err == nil:
		owner, ownerErr := h.queries.GetUserByPlayerID(ctx, existingPlayer.PlayerID)
		if ownerErr == nil && (!ignoreUserID.Valid || owner.UserID.Bytes != ignoreUserID.Bytes) {
			respond.WithError(w, http.StatusConflict, "player_already_linked", "That Minecraft account is already linked to an existing member. Try logging in with Discord instead.")
			return "", pgtype.UUID{}, false
		}
		if ownerErr != nil && !errors.Is(ownerErr, pgx.ErrNoRows) {
			serverError(w, h.logger, "error checking player ownership during application", ownerErr)
			return "", pgtype.UUID{}, false
		}
		return existingPlayer.Username, existingPlayer.MinecraftID, true
	case !errors.Is(err, pgx.ErrNoRows):
		serverError(w, h.logger, "error looking up player during application", err)
		return "", pgtype.UUID{}, false
	}

	if h.mojang == nil {
		return username, pgtype.UUID{}, true
	}

	profile, lookupErr := h.mojang.LookupProfile(ctx, username)
	if errors.Is(lookupErr, mojang.ErrNotFound) {
		respond.WithError(w, http.StatusNotFound, "minecraft_player_not_found", "No Minecraft Java account was found for that username. Check the spelling and try again.")
		return "", pgtype.UUID{}, false
	}
	if lookupErr != nil {
		// Graceful fallback: allow submission when Mojang is transiently unavailable; UUID will be resolved on approval.
		h.logger.Warn("mojang lookup unavailable during application submission; deferring uuid resolution", "username", username, "error", lookupErr)
		return username, pgtype.UUID{}, true
	}

	// Also ensure the resolved Mojang UUID isn't already linked under a renamed player record.
	byMC, mcErr := h.queries.GetPlayerByMinecraftID(ctx, profile.ID)
	if mcErr == nil {
		owner, ownerErr := h.queries.GetUserByPlayerID(ctx, byMC.PlayerID)
		if ownerErr == nil && (!ignoreUserID.Valid || owner.UserID.Bytes != ignoreUserID.Bytes) {
			respond.WithError(w, http.StatusConflict, "player_already_linked", "That Minecraft account is already linked to an existing member. Try logging in with Discord instead.")
			return "", pgtype.UUID{}, false
		}
		if ownerErr != nil && !errors.Is(ownerErr, pgx.ErrNoRows) {
			serverError(w, h.logger, "error checking player ownership by uuid during application", ownerErr)
			return "", pgtype.UUID{}, false
		}
	} else if !errors.Is(mcErr, pgx.ErrNoRows) {
		serverError(w, h.logger, "error looking up player by uuid during application", mcErr)
		return "", pgtype.UUID{}, false
	}

	return profile.Name, profile.ID, true
}

// StartApplicationHandler validates the application form, resolves Mojang if reachable,
// stores the draft in the short-lived HttpOnly OAuth state cookie (zero DB writes), and returns
// the Discord OAuth authorize URL for one-step submit.
func (h *ApplicationsHandler) StartApplicationHandler(w http.ResponseWriter, r *http.Request) {
	if h.discord == nil || !h.discord.Enabled() {
		respond.WithError(w, http.StatusServiceUnavailable, "auth_not_configured", "Discord login is not configured on this server.")
		return
	}

	if existingUser, signedIn := auth.UserFromContext(r.Context()); signedIn {
		if existingUser.Role == auth.RoleMember || existingUser.Role == auth.RoleAdmin {
			respond.WithError(w, http.StatusConflict, "already_member", "Your account already has server access.")
			return
		}
	}

	var req submitApplicationRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	username, intro, validationErr := validateApplicationDraft(req.MinecraftUsername, req.Introduction, req.RulesAccepted)
	if validationErr != "" {
		respond.WithError(w, http.StatusBadRequest, "validation_error", validationErr)
		return
	}

	var ignoreUserID pgtype.UUID
	if existingUser, signedIn := auth.UserFromContext(r.Context()); signedIn {
		ignoreUserID = existingUser.UserID
	}

	canonicalUsername, resolvedUUID, ok := h.resolveApplicationMinecraftProfile(r.Context(), w, username, ignoreUserID)
	if !ok {
		return
	}

	rawState, _, err := auth.GenerateToken()
	if err != nil {
		serverError(w, h.logger, "error generating oauth state for application", err)
		return
	}
	state := oauthApplyStatePrefix + rawState
	verifier, challenge, err := auth.GeneratePKCE()
	if err != nil {
		serverError(w, h.logger, "error generating oauth pkce for application", err)
		return
	}

	var uuidStr string
	if resolvedUUID.Valid {
		uuidStr = auth.FormatUUID(resolvedUUID)
	}

	signed, err := encodeOAuthCookiePayload(h.sessions, oauthStateCookiePayload{
		State:             state,
		Verifier:          verifier,
		Next:              "/account",
		Intent:            oauthIntentApply,
		MinecraftUsername: canonicalUsername,
		MinecraftUUID:     uuidStr,
		Introduction:      intro,
		RulesAccepted:     true,
	})
	if errors.Is(err, errOAuthCookieTooLarge) {
		respond.WithError(w, http.StatusBadRequest, "validation_error", "Introduction is too long; please shorten it slightly.")
		return
	}
	if err != nil {
		serverError(w, h.logger, "error encoding application oauth state", err)
		return
	}

	h.sessions.SetOAuthCookie(w, signed, oauthStateTTL)

	respond.WithJSON(w, http.StatusOK, struct {
		AuthorizeURL string `json:"authorizeUrl"`
	}{
		AuthorizeURL: h.discord.AuthorizeURL(state, challenge),
	})
}

// SubmitApplicationHandler submits a new application directly for an already-signed-in applicant
// (e.g., re-applying after a denial or withdrawal without repeating Discord OAuth).
func (h *ApplicationsHandler) SubmitApplicationHandler(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		respond.WithError(w, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
		return
	}
	if user.Role != auth.RoleApplicant {
		respond.WithError(w, http.StatusConflict, "already_member", "Your account already has server access.")
		return
	}

	var req submitApplicationRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	username, intro, validationErr := validateApplicationDraft(req.MinecraftUsername, req.Introduction, req.RulesAccepted)
	if validationErr != "" {
		respond.WithError(w, http.StatusBadRequest, "validation_error", validationErr)
		return
	}

	canonicalUsername, resolvedUUID, ok := h.resolveApplicationMinecraftProfile(r.Context(), w, username, user.UserID)
	if !ok {
		return
	}

	q, commit, rollback, ok := beginHandlerTx(r.Context(), w, h.txStarter, h.queries, h.logger)
	if !ok {
		return
	}
	defer rollback()

	lockedUser, err := q.GetUserByIDForUpdate(r.Context(), user.UserID)
	if errors.Is(err, pgx.ErrNoRows) {
		respond.WithError(w, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
		return
	}
	if err != nil {
		serverError(w, h.logger, "error loading user for application submission", err)
		return
	}
	if lockedUser.Role != auth.RoleApplicant {
		respond.WithError(w, http.StatusConflict, "already_member", "Your account already has server access.")
		return
	}

	hasPending, err := q.HasPendingApplicationByUserID(r.Context(), lockedUser.UserID)
	if err != nil {
		serverError(w, h.logger, "error checking existing pending application", err)
		return
	}
	if hasPending {
		respond.WithError(w, http.StatusConflict, "application_already_pending", "You already have an active pending application.")
		return
	}

	appID, err := auth.NewUUID()
	if err != nil {
		serverError(w, h.logger, "error generating application id", err)
		return
	}
	nowTime := h.now().UTC()
	nowTS := pgtype.Timestamptz{Time: nowTime, Valid: true}

	created, err := q.CreateApplication(r.Context(), database.CreateApplicationParams{
		ApplicationID:     appID,
		UserID:            lockedUser.UserID,
		MinecraftUsername: canonicalUsername,
		MinecraftUuid:     resolvedUUID,
		Introduction:      intro,
		RulesAcceptedAt:   nowTS,
		Status:            ApplicationStatusPending,
		CreatedAt:         nowTS,
		UpdatedAt:         nowTS,
	})
	if err != nil {
		if isUniqueViolation(err) {
			respond.WithError(w, http.StatusConflict, "application_already_pending", "You already have an active pending application.")
			return
		}
		serverError(w, h.logger, "error creating application", err)
		return
	}

	if err := h.notifier.NotifyApplicationSubmittedTx(
		r.Context(),
		q,
		created.ApplicationID,
		lockedUser.DiscordID,
		created.MinecraftUsername,
		created.Introduction,
		nowTime,
	); err != nil {
		serverError(w, h.logger, "error enqueueing application submitted notification", err)
		return
	}

	if err := commit(); err != nil {
		serverError(w, h.logger, "error committing application submission", err)
		return
	}

	resp := accountApplicationFromRow(
		created.ApplicationID,
		created.MinecraftUsername,
		created.MinecraftUuid,
		created.Introduction,
		created.RulesAcceptedAt,
		created.Status,
		created.DecisionReason,
		created.ReviewedAt,
		created.CreatedAt,
		created.UpdatedAt,
	)

	respond.WithJSON(w, http.StatusCreated, struct {
		Application AccountApplication `json:"application"`
	}{Application: resp})
}

func (h *ApplicationsHandler) ListMyApplicationsHandler(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		respond.WithError(w, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
		return
	}

	rows, err := h.queries.ListApplicationsByUserID(r.Context(), user.UserID)
	if err != nil {
		serverError(w, h.logger, "error listing user applications", err)
		return
	}

	items := make([]AccountApplication, 0, len(rows))
	for _, row := range rows {
		items = append(items, accountApplicationFromRow(
			row.ApplicationID,
			row.MinecraftUsername,
			row.MinecraftUuid,
			row.Introduction,
			row.RulesAcceptedAt,
			row.Status,
			row.DecisionReason,
			row.ReviewedAt,
			row.CreatedAt,
			row.UpdatedAt,
		))
	}

	var latest *AccountApplication
	if len(items) > 0 {
		first := items[0]
		latest = &first
	}

	respond.WithJSON(w, http.StatusOK, struct {
		Latest       *AccountApplication  `json:"latest"`
		Applications []AccountApplication `json:"applications"`
	}{
		Latest:       latest,
		Applications: items,
	})
}

func (h *ApplicationsHandler) WithdrawApplicationHandler(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		respond.WithError(w, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
		return
	}

	appID, err := auth.ParseUUID(r.PathValue("applicationId"))
	if err != nil {
		respond.WithError(w, http.StatusBadRequest, "validation_error", "applicationId must be a valid UUID.")
		return
	}

	q, commit, rollback, ok := beginHandlerTx(r.Context(), w, h.txStarter, h.queries, h.logger)
	if !ok {
		return
	}
	defer rollback()

	existing, err := q.GetApplicationByIDForUpdate(r.Context(), appID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && existing.UserID.Bytes != user.UserID.Bytes) {
		respond.WithError(w, http.StatusNotFound, "application_not_found", "Application not found.")
		return
	}
	if err != nil {
		serverError(w, h.logger, "error loading application for withdrawal", err)
		return
	}
	if existing.Status != ApplicationStatusPending {
		respond.WithError(w, http.StatusConflict, "application_not_pending", "Only pending applications can be withdrawn.")
		return
	}

	nowTS := pgtype.Timestamptz{Time: h.now().UTC(), Valid: true}
	withdrawn, err := q.WithdrawApplication(r.Context(), database.WithdrawApplicationParams{
		ApplicationID: existing.ApplicationID,
		UserID:        user.UserID,
		UpdatedAt:     nowTS,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		respond.WithError(w, http.StatusConflict, "application_not_pending", "Only pending applications can be withdrawn.")
		return
	}
	if err != nil {
		serverError(w, h.logger, "error withdrawing application", err)
		return
	}

	if err := h.notifier.CancelPendingApplicationSubmittedTx(r.Context(), q, withdrawn.ApplicationID); err != nil {
		serverError(w, h.logger, "error cancelling pending application notification", err)
		return
	}

	if err := commit(); err != nil {
		serverError(w, h.logger, "error committing application withdrawal", err)
		return
	}

	resp := accountApplicationFromRow(
		withdrawn.ApplicationID,
		withdrawn.MinecraftUsername,
		withdrawn.MinecraftUuid,
		withdrawn.Introduction,
		withdrawn.RulesAcceptedAt,
		withdrawn.Status,
		withdrawn.DecisionReason,
		withdrawn.ReviewedAt,
		withdrawn.CreatedAt,
		withdrawn.UpdatedAt,
	)

	respond.WithJSON(w, http.StatusOK, struct {
		Application AccountApplication `json:"application"`
	}{Application: resp})
}

func (h *ApplicationsHandler) ListAdminApplicationsHandler(w http.ResponseWriter, r *http.Request) {
	statusFilter := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("status")))
	var statusParam pgtype.Text
	switch statusFilter {
	case "", "all":
		statusParam = pgtype.Text{}
	case ApplicationStatusPending, ApplicationStatusApproved, ApplicationStatusDenied, ApplicationStatusWithdrawn:
		statusParam = pgtype.Text{String: statusFilter, Valid: true}
	default:
		respond.WithError(w, http.StatusBadRequest, "validation_error", "status must be one of: pending, approved, denied, withdrawn, all.")
		return
	}

	rows, err := h.queries.ListAdminApplications(r.Context(), statusParam)
	if err != nil {
		serverError(w, h.logger, "error listing admin applications", err)
		return
	}

	pendingCount, err := h.queries.CountPendingApplications(r.Context())
	if err != nil {
		serverError(w, h.logger, "error counting pending applications", err)
		return
	}

	items := make([]AdminApplication, 0, len(rows))
	for _, row := range rows {
		items = append(items, adminApplicationFromRow(
			row.ApplicationID,
			row.UserID,
			row.MinecraftUsername,
			row.MinecraftUuid,
			row.Introduction,
			row.RulesAcceptedAt,
			row.Status,
			row.DecisionReason,
			row.AdminNote,
			row.ReviewedBy,
			row.ReviewedAt,
			row.CreatedAt,
			row.UpdatedAt,
			row.DiscordID,
			row.DiscordUsername,
			row.DiscordGlobalName,
			row.DiscordAvatar,
			row.UserRole,
			row.ReviewerDiscordUsername,
			row.ReviewerDiscordGlobalName,
		))
	}

	respond.WithJSON(w, http.StatusOK, struct {
		Applications []AdminApplication `json:"applications"`
		PendingCount int64              `json:"pendingCount"`
	}{
		Applications: items,
		PendingCount: pendingCount,
	})
}

func (h *ApplicationsHandler) prepareApprovalPlayerSpec(
	ctx context.Context,
	w http.ResponseWriter,
	app database.Application,
	req approveApplicationRequest,
) (preparedPlayerSpec, bool) {
	username := app.MinecraftUsername
	usernameOverridden := false
	if req.MinecraftUsername != nil && strings.TrimSpace(*req.MinecraftUsername) != "" {
		username = strings.TrimSpace(*req.MinecraftUsername)
		usernameOverridden = !strings.EqualFold(username, app.MinecraftUsername)
	}
	if !mojang.ValidateUsername(username) {
		respond.WithError(w, http.StatusBadRequest, "validation_error", "Minecraft username must be 3-16 letters, numbers, or underscores.")
		return preparedPlayerSpec{}, false
	}

	spec := preparedPlayerSpec{hasLink: true, mcUsername: username}

	if req.MinecraftID != nil && strings.TrimSpace(*req.MinecraftID) != "" {
		parsedMC, err := auth.ParseUUID(*req.MinecraftID)
		if err != nil {
			respond.WithError(w, http.StatusBadRequest, "validation_error", "minecraftId must be a valid Minecraft UUID.")
			return preparedPlayerSpec{}, false
		}
		spec.mcUUID = parsedMC
		spec.hasManualUUID = true
		return spec, true
	}

	if !usernameOverridden && app.MinecraftUuid.Valid {
		spec.mcUUID = app.MinecraftUuid
		spec.hasManualUUID = true
		return spec, true
	}

	existingPlayer, err := h.queries.GetPlayerRecordByUsername(ctx, username)
	if err == nil {
		spec.mcUUID = existingPlayer.MinecraftID
		spec.mcUsername = existingPlayer.Username
		return spec, true
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		serverError(w, h.logger, "error looking up player by username for approval", err)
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
		h.logger.Warn("mojang lookup failed during application approval", "username", username, "error", lookupErr)
		respond.WithError(w, http.StatusBadGateway, "mojang_unavailable", "Unable to reach Mojang right now. Try again or enter the Minecraft UUID manually.")
		return preparedPlayerSpec{}, false
	}
	spec.mcUUID = profile.ID
	spec.mcUsername = profile.Name
	return spec, true
}

func (h *ApplicationsHandler) ApproveApplicationHandler(w http.ResponseWriter, r *http.Request) {
	actor, ok := auth.UserFromContext(r.Context())
	if !ok {
		respond.WithError(w, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
		return
	}

	appID, err := auth.ParseUUID(r.PathValue("applicationId"))
	if err != nil {
		respond.WithError(w, http.StatusBadRequest, "validation_error", "applicationId must be a valid UUID.")
		return
	}

	var req approveApplicationRequest
	if !decodeOptionalJSON(w, r, &req) {
		return
	}

	decisionReason, adminNote, notesErr := validateReviewNotes(req.DecisionReason, req.AdminNote)
	if notesErr != "" {
		respond.WithError(w, http.StatusBadRequest, "validation_error", notesErr)
		return
	}

	// Pre-read application outside the transaction so any outbound Mojang lookup never holds DB locks.
	preApp, err := h.queries.GetApplicationByID(r.Context(), appID)
	if errors.Is(err, pgx.ErrNoRows) {
		respond.WithError(w, http.StatusNotFound, "application_not_found", "Application not found.")
		return
	}
	if err != nil {
		serverError(w, h.logger, "error loading application for approval", err)
		return
	}
	if preApp.Status != ApplicationStatusPending {
		respond.WithError(w, http.StatusConflict, "application_not_pending", "This application has already been processed.")
		return
	}

	playerSpec, ok := h.prepareApprovalPlayerSpec(r.Context(), w, preApp, req)
	if !ok {
		return
	}

	q, commit, rollback, ok := beginHandlerTx(r.Context(), w, h.txStarter, h.queries, h.logger)
	if !ok {
		return
	}
	defer rollback()

	lockedApp, err := q.GetApplicationByIDForUpdate(r.Context(), appID)
	if errors.Is(err, pgx.ErrNoRows) {
		respond.WithError(w, http.StatusNotFound, "application_not_found", "Application not found.")
		return
	}
	if err != nil {
		serverError(w, h.logger, "error locking application for approval", err)
		return
	}
	if lockedApp.Status != ApplicationStatusPending {
		respond.WithError(w, http.StatusConflict, "application_not_pending", "This application has already been processed.")
		return
	}

	applicantUser, err := q.GetUserByIDForUpdate(r.Context(), lockedApp.UserID)
	if errors.Is(err, pgx.ErrNoRows) {
		respond.WithError(w, http.StatusNotFound, "member_not_found", "Applicant account no longer exists.")
		return
	}
	if err != nil {
		serverError(w, h.logger, "error locking applicant account for approval", err)
		return
	}

	nowTime := h.now().UTC()
	nowTS := pgtype.Timestamptz{Time: nowTime, Valid: true}

	resolvedPlayerID, ok := resolveOrCreatePlayerInTx(r.Context(), w, q, h.logger, playerSpec, applicantUser.UserID, nowTS)
	if !ok {
		return
	}

	if applicantUser.PlayerID.Valid && applicantUser.PlayerID.Bytes != resolvedPlayerID.Bytes {
		respond.WithError(w, http.StatusConflict, "applicant_already_linked", "This account is already linked to a different Minecraft player. Unlink them in the Members tab before approving.")
		return
	}

	nextRole := applicantUser.Role
	if nextRole == auth.RoleApplicant {
		nextRole = auth.RoleMember
	}

	if _, err := q.UpdateUserAdminFields(r.Context(), database.UpdateUserAdminFieldsParams{
		UserID:    applicantUser.UserID,
		Role:      nextRole,
		PlayerID:  resolvedPlayerID,
		UpdatedAt: nowTS,
	}); err != nil {
		if isUniqueViolation(err) {
			respond.WithError(w, http.StatusConflict, "player_already_linked", "That Minecraft player is already linked to another account.")
			return
		}
		serverError(w, h.logger, "error promoting approved applicant", err)
		return
	}

	approvedRow, err := q.ApproveApplication(r.Context(), database.ApproveApplicationParams{
		ApplicationID:     lockedApp.ApplicationID,
		MinecraftUsername: playerSpec.mcUsername,
		MinecraftUuid:     playerSpec.mcUUID,
		DecisionReason:    decisionReason,
		AdminNote:         adminNote,
		ReviewedBy:        actor.UserID,
		ReviewedAt:        nowTS,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		respond.WithError(w, http.StatusConflict, "application_not_pending", "This application has already been processed.")
		return
	}
	if err != nil {
		serverError(w, h.logger, "error marking application approved", err)
		return
	}

	if err := h.notifier.NotifyApplicationApprovedTx(
		r.Context(),
		q,
		approvedRow.ApplicationID,
		applicantUser.DiscordID,
		approvedRow.MinecraftUsername,
		nowTime,
	); err != nil {
		serverError(w, h.logger, "error enqueueing application approved notification", err)
		return
	}

	adminAppRow, err := q.GetAdminApplicationByID(r.Context(), approvedRow.ApplicationID)
	if err != nil {
		serverError(w, h.logger, "error reloading approved application", err)
		return
	}
	fullUserRow, err := q.GetUserByID(r.Context(), applicantUser.UserID)
	if err != nil {
		serverError(w, h.logger, "error reloading approved member", err)
		return
	}

	if err := commit(); err != nil {
		serverError(w, h.logger, "error committing application approval", err)
		return
	}

	respond.WithJSON(w, http.StatusOK, struct {
		Application AdminApplication `json:"application"`
		Member      AccountProfile   `json:"member"`
	}{
		Application: adminApplicationFromRow(
			adminAppRow.ApplicationID,
			adminAppRow.UserID,
			adminAppRow.MinecraftUsername,
			adminAppRow.MinecraftUuid,
			adminAppRow.Introduction,
			adminAppRow.RulesAcceptedAt,
			adminAppRow.Status,
			adminAppRow.DecisionReason,
			adminAppRow.AdminNote,
			adminAppRow.ReviewedBy,
			adminAppRow.ReviewedAt,
			adminAppRow.CreatedAt,
			adminAppRow.UpdatedAt,
			adminAppRow.DiscordID,
			adminAppRow.DiscordUsername,
			adminAppRow.DiscordGlobalName,
			adminAppRow.DiscordAvatar,
			adminAppRow.UserRole,
			adminAppRow.ReviewerDiscordUsername,
			adminAppRow.ReviewerDiscordGlobalName,
		),
		Member: profileFromUserRow(
			fullUserRow.UserID, fullUserRow.DiscordID, fullUserRow.DiscordUsername,
			fullUserRow.DiscordGlobalName, fullUserRow.DiscordAvatar,
			fullUserRow.Role, fullUserRow.ThemePreference,
			fullUserRow.PlayerID, fullUserRow.MinecraftID, fullUserRow.PlayerUsername,
		),
	})
}

func (h *ApplicationsHandler) DenyApplicationHandler(w http.ResponseWriter, r *http.Request) {
	actor, ok := auth.UserFromContext(r.Context())
	if !ok {
		respond.WithError(w, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
		return
	}

	appID, err := auth.ParseUUID(r.PathValue("applicationId"))
	if err != nil {
		respond.WithError(w, http.StatusBadRequest, "validation_error", "applicationId must be a valid UUID.")
		return
	}

	var req denyApplicationRequest
	if !decodeOptionalJSON(w, r, &req) {
		return
	}

	decisionReason, adminNote, notesErr := validateReviewNotes(req.DecisionReason, req.AdminNote)
	if notesErr != "" {
		respond.WithError(w, http.StatusBadRequest, "validation_error", notesErr)
		return
	}

	q, commit, rollback, ok := beginHandlerTx(r.Context(), w, h.txStarter, h.queries, h.logger)
	if !ok {
		return
	}
	defer rollback()

	lockedApp, err := q.GetApplicationByIDForUpdate(r.Context(), appID)
	if errors.Is(err, pgx.ErrNoRows) {
		respond.WithError(w, http.StatusNotFound, "application_not_found", "Application not found.")
		return
	}
	if err != nil {
		serverError(w, h.logger, "error locking application for denial", err)
		return
	}
	if lockedApp.Status != ApplicationStatusPending {
		respond.WithError(w, http.StatusConflict, "application_not_pending", "This application has already been processed.")
		return
	}

	applicantUser, err := q.GetUserByID(r.Context(), lockedApp.UserID)
	if err != nil {
		serverError(w, h.logger, "error loading applicant for denial", err)
		return
	}

	nowTime := h.now().UTC()
	nowTS := pgtype.Timestamptz{Time: nowTime, Valid: true}

	deniedRow, err := q.DenyApplication(r.Context(), database.DenyApplicationParams{
		ApplicationID:  lockedApp.ApplicationID,
		DecisionReason: decisionReason,
		AdminNote:      adminNote,
		ReviewedBy:     actor.UserID,
		ReviewedAt:     nowTS,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		respond.WithError(w, http.StatusConflict, "application_not_pending", "This application has already been processed.")
		return
	}
	if err != nil {
		serverError(w, h.logger, "error marking application denied", err)
		return
	}

	if err := h.notifier.NotifyApplicationDeniedTx(
		r.Context(),
		q,
		deniedRow.ApplicationID,
		applicantUser.DiscordID,
		deniedRow.MinecraftUsername,
		nowTime,
	); err != nil {
		serverError(w, h.logger, "error enqueueing application denied notification", err)
		return
	}

	adminAppRow, err := q.GetAdminApplicationByID(r.Context(), deniedRow.ApplicationID)
	if err != nil {
		serverError(w, h.logger, "error reloading denied application", err)
		return
	}

	if err := commit(); err != nil {
		serverError(w, h.logger, "error committing application denial", err)
		return
	}

	respond.WithJSON(w, http.StatusOK, struct {
		Application AdminApplication `json:"application"`
	}{
		Application: adminApplicationFromRow(
			adminAppRow.ApplicationID,
			adminAppRow.UserID,
			adminAppRow.MinecraftUsername,
			adminAppRow.MinecraftUuid,
			adminAppRow.Introduction,
			adminAppRow.RulesAcceptedAt,
			adminAppRow.Status,
			adminAppRow.DecisionReason,
			adminAppRow.AdminNote,
			adminAppRow.ReviewedBy,
			adminAppRow.ReviewedAt,
			adminAppRow.CreatedAt,
			adminAppRow.UpdatedAt,
			adminAppRow.DiscordID,
			adminAppRow.DiscordUsername,
			adminAppRow.DiscordGlobalName,
			adminAppRow.DiscordAvatar,
			adminAppRow.UserRole,
			adminAppRow.ReviewerDiscordUsername,
			adminAppRow.ReviewerDiscordGlobalName,
		),
	})
}
