package handlers

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"
	_ "time/tzdata"
	"unicode/utf8"

	"github.com/KayraBulbul/Overworld-Atlas/api/internal/auth"
	database "github.com/KayraBulbul/Overworld-Atlas/api/internal/database/generated"
	"github.com/KayraBulbul/Overworld-Atlas/api/internal/respond"
	"github.com/KayraBulbul/Overworld-Atlas/api/internal/storage"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	minScreenshotTitleRunes   = 3
	maxScreenshotTitleRunes   = 160
	maxScreenshotCaptionRunes = 1000
	minCoordXZ                = -30000000
	maxCoordXZ                = 30000000
	minCoordY                 = -2048
	maxCoordY                 = 2048
)

type ScreenshotsHandler struct {
	queries   *database.Queries
	txStarter TxStarter
	store     storage.Store
	logger    *slog.Logger
	now       func() time.Time
}

type ScreenshotCoordinates struct {
	X int32  `json:"x"`
	Y *int32 `json:"y,omitempty"`
	Z int32  `json:"z"`
}

type ScreenshotItem struct {
	ID          string                 `json:"id"`
	Title       string                 `json:"title"`
	Caption     string                 `json:"caption"`
	ImageURL    string                 `json:"imageUrl"`
	ThumbURL    string                 `json:"thumbUrl"`
	Width       int32                  `json:"width"`
	Height      int32                  `json:"height"`
	TakenAt     pgtype.Timestamptz     `json:"takenAt"`
	CreatedAt   pgtype.Timestamptz     `json:"createdAt"`
	Dimension   *string                `json:"dimension"`
	Coordinates *ScreenshotCoordinates `json:"coordinates"`
	Uploader    Player                 `json:"uploader"`
	CanManage   bool                   `json:"canManage"`
}

func NewScreenshotsHandler(
	queries *database.Queries,
	txStarter TxStarter,
	store storage.Store,
	logger *slog.Logger,
) *ScreenshotsHandler {
	return &ScreenshotsHandler{
		queries:   queries,
		txStarter: txStarter,
		store:     store,
		logger:    logger,
		now:       func() time.Time { return time.Now().UTC() },
	}
}

func isValidDimension(dim string) bool {
	return dim == "overworld" || dim == "nether" || dim == "end"
}

type screenshotMetadataInput struct {
	Title     string  `json:"title"`
	Caption   *string `json:"caption"`
	TakenAt   *string `json:"takenAt"`
	Dimension *string `json:"dimension"`
	CoordX    *int32  `json:"coordX"`
	CoordY    *int32  `json:"coordY"`
	CoordZ    *int32  `json:"coordZ"`
}

type createScreenshotRequest struct {
	UploadID string `json:"uploadId"`
	screenshotMetadataInput
}

type parsedScreenshotMetadata struct {
	title     string
	caption   string
	takenAt   pgtype.Timestamptz
	dimension pgtype.Text
	coordX    pgtype.Int4
	coordY    pgtype.Int4
	coordZ    pgtype.Int4
}

var melbourneLocation = func() *time.Location {
	loc, err := time.LoadLocation("Australia/Melbourne")
	if err != nil {
		return time.UTC
	}
	return loc
}()

func parseTakenAt(raw *string, fallback time.Time) (pgtype.Timestamptz, string) {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return pgtype.Timestamptz{Time: fallback.UTC(), Valid: true}, ""
	}
	trimmed := strings.TrimSpace(*raw)
	if t, err := time.Parse(time.RFC3339, trimmed); err == nil {
		return pgtype.Timestamptz{Time: t.UTC(), Valid: true}, ""
	}
	if t, err := time.ParseInLocation("2006-01-02", trimmed, melbourneLocation); err == nil {
		return pgtype.Timestamptz{Time: t.UTC(), Valid: true}, ""
	}
	return pgtype.Timestamptz{}, "takenAt must be a valid ISO-8601 timestamp or YYYY-MM-DD date."
}

func validateScreenshotMetadata(in screenshotMetadataInput, fallbackTakenAt time.Time) (parsedScreenshotMetadata, string) {
	title := strings.TrimSpace(in.Title)
	titleLen := utf8.RuneCountInString(title)
	if titleLen < minScreenshotTitleRunes || titleLen > maxScreenshotTitleRunes {
		return parsedScreenshotMetadata{}, "Title must be between 3 and 160 characters."
	}

	var caption string
	if in.Caption != nil {
		caption = strings.TrimSpace(*in.Caption)
		if utf8.RuneCountInString(caption) > maxScreenshotCaptionRunes {
			return parsedScreenshotMetadata{}, "Caption must be 1,000 characters or fewer."
		}
	}

	takenAt, errMsg := parseTakenAt(in.TakenAt, fallbackTakenAt)
	if errMsg != "" {
		return parsedScreenshotMetadata{}, errMsg
	}

	var dim pgtype.Text
	if in.Dimension != nil {
		trimmedDim := strings.ToLower(strings.TrimSpace(*in.Dimension))
		if trimmedDim != "" {
			if !isValidDimension(trimmedDim) {
				return parsedScreenshotMetadata{}, "Dimension must be 'overworld', 'nether', or 'end'."
			}
			dim = pgtype.Text{String: trimmedDim, Valid: true}
		}
	}

	hasAnyCoord := in.CoordX != nil || in.CoordY != nil || in.CoordZ != nil
	var coordX, coordY, coordZ pgtype.Int4
	if hasAnyCoord {
		if in.CoordX == nil || in.CoordZ == nil {
			return parsedScreenshotMetadata{}, "Both X and Z coordinates are required when setting a location."
		}
		if *in.CoordX < minCoordXZ || *in.CoordX > maxCoordXZ || *in.CoordZ < minCoordXZ || *in.CoordZ > maxCoordXZ {
			return parsedScreenshotMetadata{}, "X and Z coordinates must be between -30,000,000 and 30,000,000."
		}
		coordX = pgtype.Int4{Int32: *in.CoordX, Valid: true}
		coordZ = pgtype.Int4{Int32: *in.CoordZ, Valid: true}
		if in.CoordY != nil {
			if *in.CoordY < minCoordY || *in.CoordY > maxCoordY {
				return parsedScreenshotMetadata{}, "Y coordinate must be between -2,048 and 2,048."
			}
			coordY = pgtype.Int4{Int32: *in.CoordY, Valid: true}
		}
		if !dim.Valid {
			dim = pgtype.Text{String: "overworld", Valid: true}
		}
	}

	return parsedScreenshotMetadata{
		title:     title,
		caption:   caption,
		takenAt:   takenAt,
		dimension: dim,
		coordX:    coordX,
		coordY:    coordY,
		coordZ:    coordZ,
	}, ""
}

func buildScreenshotItem(store storage.Store, sc database.Screenshot, uploader Player, user *auth.SessionUser) ScreenshotItem {
	var imageURL, thumbURL string
	if store != nil {
		imageURL = store.PublicURL(sc.ObjectKey)
		thumbURL = store.PublicURL(sc.ThumbKey)
	}
	var coords *ScreenshotCoordinates
	if sc.CoordX.Valid && sc.CoordZ.Valid {
		coords = &ScreenshotCoordinates{X: sc.CoordX.Int32, Z: sc.CoordZ.Int32}
		if sc.CoordY.Valid {
			y := sc.CoordY.Int32
			coords.Y = &y
		}
	}
	return ScreenshotItem{
		ID:          auth.FormatUUID(sc.ScreenshotID),
		Title:       sc.Title,
		Caption:     sc.Caption,
		ImageURL:    imageURL,
		ThumbURL:    thumbURL,
		Width:       sc.Width,
		Height:      sc.Height,
		TakenAt:     sc.TakenAt,
		CreatedAt:   sc.CreatedAt,
		Dimension:   pgTextPtr(sc.Dimension),
		Coordinates: coords,
		Uploader:    uploader,
		CanManage:   user.CanManageOwner(sc.UploaderID),
	}
}

// setViewerCacheHeaders marks a response that varies by session cookie as uncacheable
// (noStore) or revalidate-only.
func setViewerCacheHeaders(w http.ResponseWriter, noStore bool) {
	w.Header().Add("Vary", "Cookie")
	if noStore {
		w.Header().Set("Cache-Control", "no-store")
	} else {
		w.Header().Set("Cache-Control", "private, no-cache")
	}
}

// loadManagedScreenshot resolves the signed-in user and the screenshot named in the path,
// writing the error response itself when the caller may not go on to edit or delete it.
func (h *ScreenshotsHandler) loadManagedScreenshot(w http.ResponseWriter, r *http.Request, action, verb string) (*auth.SessionUser, database.GetScreenshotByIDRow, bool) {
	var none database.GetScreenshotByIDRow
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		respond.WithError(w, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
		return nil, none, false
	}

	id, err := auth.ParseUUID(strings.TrimSpace(r.PathValue("id")))
	if err != nil {
		respond.WithError(w, http.StatusBadRequest, "validation_error", "Invalid screenshot ID.")
		return nil, none, false
	}

	existing, err := h.queries.GetScreenshotByID(r.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) {
		respond.WithError(w, http.StatusNotFound, "screenshot_not_found", "Screenshot not found.")
		return nil, none, false
	}
	if err != nil {
		serverError(w, h.logger, "error loading screenshot for "+action, err)
		return nil, none, false
	}

	if !user.CanManageOwner(existing.Screenshot.UploaderID) {
		respond.WithError(w, http.StatusForbidden, "forbidden", "You do not have permission to "+verb+" this screenshot.")
		return nil, none, false
	}
	return user, existing, true
}

func (h *ScreenshotsHandler) GetScreenshotsPageHandler(w http.ResponseWriter, r *http.Request) {
	pagination, errMsg := parsePagination(r)
	if errMsg != "" {
		respond.WithError(w, http.StatusBadRequest, "validation_error", errMsg)
		return
	}

	dimension := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("dimension")))
	if dimension != "" && !isValidDimension(dimension) {
		respond.WithError(w, http.StatusBadRequest, "validation_error", "dimension must be 'overworld', 'nether', or 'end'")
		return
	}

	user, authenticated := auth.UserFromContext(r.Context())

	var items []ScreenshotItem
	var totalCount int64

	if dimension != "" {
		dimParam := pgtype.Text{String: dimension, Valid: true}
		rows, err := h.queries.GetPageOfScreenshotsByDimension(r.Context(), database.GetPageOfScreenshotsByDimensionParams{
			Dimension: dimParam,
			Limit:     pagination.pageSize,
			Offset:    pagination.offset,
		})
		if err != nil {
			serverError(w, h.logger, "error getting screenshots page", err)
			return
		}
		totalCount, err = h.queries.GetScreenshotCountByDimension(r.Context(), dimParam)
		if err != nil {
			serverError(w, h.logger, "error getting screenshot count", err)
			return
		}
		items = make([]ScreenshotItem, 0, len(rows))
		for _, row := range rows {
			items = append(items, buildScreenshotItem(h.store, row.Screenshot, Player{MinecraftID: row.MinecraftID, Username: row.Username}, user))
		}
	} else {
		rows, err := h.queries.GetPageOfScreenshots(r.Context(), database.GetPageOfScreenshotsParams{
			Limit:  pagination.pageSize,
			Offset: pagination.offset,
		})
		if err != nil {
			serverError(w, h.logger, "error getting screenshots page", err)
			return
		}
		totalCount, err = h.queries.GetScreenshotCount(r.Context())
		if err != nil {
			serverError(w, h.logger, "error getting screenshot count", err)
			return
		}
		items = make([]ScreenshotItem, 0, len(rows))
		for _, row := range rows {
			items = append(items, buildScreenshotItem(h.store, row.Screenshot, Player{MinecraftID: row.MinecraftID, Username: row.Username}, user))
		}
	}

	setViewerCacheHeaders(w, authenticated)

	respond.WithJSON(w, http.StatusOK, struct {
		Screenshots []ScreenshotItem `json:"screenshots"`
		paginationMeta
	}{
		Screenshots:    items,
		paginationMeta: buildPaginationMeta(pagination, totalCount),
	})
}

func (h *ScreenshotsHandler) GetScreenshotByIDHandler(w http.ResponseWriter, r *http.Request) {
	id, err := auth.ParseUUID(strings.TrimSpace(r.PathValue("id")))
	if err != nil {
		respond.WithError(w, http.StatusBadRequest, "validation_error", "Invalid screenshot ID.")
		return
	}

	row, err := h.queries.GetScreenshotByID(r.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) {
		respond.WithError(w, http.StatusNotFound, "screenshot_not_found", "Screenshot not found.")
		return
	}
	if err != nil {
		serverError(w, h.logger, "error getting screenshot", err)
		return
	}

	user, authenticated := auth.UserFromContext(r.Context())
	setViewerCacheHeaders(w, authenticated)

	respond.WithJSON(w, http.StatusOK, buildScreenshotItem(h.store, row.Screenshot, Player{MinecraftID: row.MinecraftID, Username: row.Username}, user))
}

func (h *ScreenshotsHandler) CreateScreenshotHandler(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		respond.WithError(w, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
		return
	}
	if !user.HasLinkedPlayer() {
		respond.WithError(w, http.StatusForbidden, "player_link_required", "Link your Minecraft player profile before uploading screenshots.")
		return
	}

	var req createScreenshotRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	now := h.now().UTC()
	meta, errMsg := validateScreenshotMetadata(req.screenshotMetadataInput, now)
	if errMsg != "" {
		respond.WithError(w, http.StatusBadRequest, "validation_error", errMsg)
		return
	}

	promoted, err := prepareAndPromotePendingUpload(
		r.Context(),
		h.queries,
		h.store,
		h.logger,
		user.UserID,
		req.UploadID,
		UploadPurposeScreenshot,
		now,
	)
	if err != nil {
		writeUploadVerifyError(w, h.logger, "error verifying pending screenshot upload", err)
		return
	}

	screenshotID, err := auth.NewUUID()
	if err != nil {
		deleteStoredKeys(r.Context(), h.store, h.logger, promoted.finalOrigKey, promoted.finalThumbKey)
		serverError(w, h.logger, "error generating screenshot id", err)
		return
	}

	nowTS := pgtype.Timestamptz{Time: now, Valid: true}
	var created database.Screenshot
	var uploadAlreadyConsumed bool

	err = runInTx(r.Context(), h.txStarter, h.queries, func(q *database.Queries) error {
		consumed, txErr := q.ConsumePendingUpload(r.Context(), database.ConsumePendingUploadParams{
			UploadID:  promoted.pending.UploadID,
			UserID:    user.UserID,
			Purpose:   UploadPurposeScreenshot,
			ExpiresAt: nowTS,
		})
		if errors.Is(txErr, pgx.ErrNoRows) {
			uploadAlreadyConsumed = true
			return txErr
		}
		if txErr != nil {
			return txErr
		}

		created, txErr = q.CreateScreenshot(r.Context(), database.CreateScreenshotParams{
			ScreenshotID: screenshotID,
			UploaderID:   user.PlayerID,
			Title:        meta.title,
			Caption:      meta.caption,
			ObjectKey:    promoted.finalOrigKey,
			ThumbKey:     promoted.finalThumbKey,
			ContentType:  consumed.ContentType,
			SizeBytes:    consumed.SizeBytes,
			Width:        consumed.Width,
			Height:       consumed.Height,
			TakenAt:      meta.takenAt,
			Dimension:    meta.dimension,
			CoordX:       meta.coordX,
			CoordY:       meta.coordY,
			CoordZ:       meta.coordZ,
			CreatedAt:    nowTS,
			UpdatedAt:    nowTS,
		})
		return txErr
	})
	if err != nil {
		deleteStoredKeys(r.Context(), h.store, h.logger, promoted.finalOrigKey, promoted.finalThumbKey)
		if uploadAlreadyConsumed {
			respond.WithError(w, http.StatusConflict, "upload_already_used", "This upload session has already been used or expired. Please upload the image again.")
			return
		}
		serverError(w, h.logger, "error creating screenshot", err)
		return
	}

	// Best-effort cleanup of staging objects now that final immutable copies are committed.
	deleteStoredKeys(r.Context(), h.store, h.logger, promoted.pending.ObjectKey, promoted.pending.ThumbKey)

	respond.WithJSON(w, http.StatusCreated, buildScreenshotItem(h.store, created, Player{MinecraftID: user.MinecraftID, Username: user.MinecraftUsername}, user))
}

func (h *ScreenshotsHandler) UpdateScreenshotHandler(w http.ResponseWriter, r *http.Request) {
	user, existing, ok := h.loadManagedScreenshot(w, r, "update", "edit")
	if !ok {
		return
	}

	var req screenshotMetadataInput
	if !decodeJSON(w, r, &req) {
		return
	}

	fallbackTakenAt := h.now().UTC()
	if existing.Screenshot.TakenAt.Valid {
		fallbackTakenAt = existing.Screenshot.TakenAt.Time.UTC()
	}
	meta, errMsg := validateScreenshotMetadata(req, fallbackTakenAt)
	if errMsg != "" {
		respond.WithError(w, http.StatusBadRequest, "validation_error", errMsg)
		return
	}

	nowTS := pgtype.Timestamptz{Time: h.now().UTC(), Valid: true}
	updated, err := h.queries.UpdateScreenshot(r.Context(), database.UpdateScreenshotParams{
		ScreenshotID: existing.Screenshot.ScreenshotID,
		Title:        meta.title,
		Caption:      meta.caption,
		TakenAt:      meta.takenAt,
		Dimension:    meta.dimension,
		CoordX:       meta.coordX,
		CoordY:       meta.coordY,
		CoordZ:       meta.coordZ,
		UpdatedAt:    nowTS,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		respond.WithError(w, http.StatusNotFound, "screenshot_not_found", "Screenshot not found.")
		return
	}
	if err != nil {
		serverError(w, h.logger, "error updating screenshot", err)
		return
	}

	respond.WithJSON(w, http.StatusOK, buildScreenshotItem(h.store, updated, Player{MinecraftID: existing.MinecraftID, Username: existing.Username}, user))
}

func (h *ScreenshotsHandler) DeleteScreenshotHandler(w http.ResponseWriter, r *http.Request) {
	_, existing, ok := h.loadManagedScreenshot(w, r, "delete", "delete")
	if !ok {
		return
	}

	if err := h.queries.DeleteScreenshot(r.Context(), existing.Screenshot.ScreenshotID); err != nil {
		serverError(w, h.logger, "error deleting screenshot", err)
		return
	}

	deleteStoredKeys(r.Context(), h.store, h.logger, existing.Screenshot.ObjectKey, existing.Screenshot.ThumbKey)
	w.WriteHeader(http.StatusNoContent)
}
