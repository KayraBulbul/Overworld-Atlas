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
	"github.com/KayraBulbul/Overworld-Atlas/api/internal/respond"
	"github.com/KayraBulbul/Overworld-Atlas/api/internal/storage"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	UploadPurposeScreenshot = "screenshot"
	UploadPurposeStoryCover = "story_cover"

	maxOriginalUploadBytes         int64 = 10 * 1024 * 1024
	maxThumbUploadBytes            int64 = 1 * 1024 * 1024
	maxImageDimension              int32 = 16384
	pendingUploadTTL                     = 3 * time.Minute
	sweeperGracePeriod                   = 5 * time.Minute
	maxActivePendingUploadsPerUser int64 = 10
	stagingCacheControl                  = "private, no-store"
	mediaCacheControl                    = "public, max-age=3600, s-maxage=300"
	magicBytePrefixLength          int64 = 512
)

type UploadsHandler struct {
	queries   *database.Queries
	txStarter TxStarter
	store     storage.Store
	logger    *slog.Logger
	now       func() time.Time
}

func NewUploadsHandler(queries *database.Queries, txStarter TxStarter, store storage.Store, logger *slog.Logger) *UploadsHandler {
	return &UploadsHandler{
		queries:   queries,
		txStarter: txStarter,
		store:     store,
		logger:    logger,
		now:       func() time.Time { return time.Now().UTC() },
	}
}

type presignUploadRequest struct {
	Purpose          string `json:"purpose"`
	ContentType      string `json:"contentType"`
	SizeBytes        int64  `json:"sizeBytes"`
	ThumbContentType string `json:"thumbContentType"`
	ThumbSizeBytes   int64  `json:"thumbSizeBytes"`
	Width            int32  `json:"width"`
	Height           int32  `json:"height"`
}

type presignUploadResponse struct {
	UploadID  string               `json:"uploadId"`
	ExpiresAt time.Time            `json:"expiresAt"`
	Original  storage.PresignedPut `json:"original"`
	Thumbnail storage.PresignedPut `json:"thumbnail"`
}

func extensionForImageMIME(contentType string) (string, bool) {
	switch contentType {
	case "image/png":
		return "png", true
	case "image/jpeg":
		return "jpg", true
	case "image/webp":
		return "webp", true
	default:
		return "", false
	}
}

func extensionForThumbMIME(contentType string) (string, bool) {
	switch contentType {
	case "image/webp":
		return "webp", true
	case "image/jpeg":
		return "jpg", true
	default:
		return "", false
	}
}

func keyPrefixForPurpose(purpose string) (string, bool) {
	switch purpose {
	case UploadPurposeScreenshot:
		return "screenshots", true
	case UploadPurposeStoryCover:
		return "story-covers", true
	default:
		return "", false
	}
}

func (h *UploadsHandler) PresignUploadHandler(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		respond.WithError(w, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
		return
	}
	if !user.HasLinkedPlayer() {
		respond.WithError(w, http.StatusForbidden, "player_link_required", "Link your Minecraft player profile before uploading images.")
		return
	}
	if h.store == nil || !h.store.Enabled() {
		respond.WithError(w, http.StatusServiceUnavailable, "storage_unavailable", "Image uploads are not configured on this server.")
		return
	}

	var req presignUploadRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	purpose := strings.TrimSpace(req.Purpose)
	if _, ok := keyPrefixForPurpose(purpose); !ok {
		respond.WithError(w, http.StatusBadRequest, "validation_error", "Upload purpose must be 'screenshot' or 'story_cover'.")
		return
	}

	contentType := strings.ToLower(strings.TrimSpace(req.ContentType))
	ext, ok := extensionForImageMIME(contentType)
	if !ok {
		respond.WithError(w, http.StatusBadRequest, "validation_error", "Image format must be PNG, JPEG, or WebP.")
		return
	}
	if req.SizeBytes <= 0 || req.SizeBytes > maxOriginalUploadBytes {
		respond.WithError(w, http.StatusBadRequest, "validation_error", "Image file size must be between 1 byte and 10 MB.")
		return
	}

	thumbContentType := strings.ToLower(strings.TrimSpace(req.ThumbContentType))
	if thumbContentType == "" {
		thumbContentType = "image/webp"
	}
	thumbExt, ok := extensionForThumbMIME(thumbContentType)
	if !ok {
		respond.WithError(w, http.StatusBadRequest, "validation_error", "Thumbnail format must be image/webp or image/jpeg.")
		return
	}
	if req.ThumbSizeBytes <= 0 || req.ThumbSizeBytes > maxThumbUploadBytes {
		respond.WithError(w, http.StatusBadRequest, "validation_error", "Thumbnail size must be between 1 byte and 1 MB.")
		return
	}
	if req.Width <= 0 || req.Width > maxImageDimension || req.Height <= 0 || req.Height > maxImageDimension {
		respond.WithError(w, http.StatusBadRequest, "validation_error", "Image dimensions must be between 1x1 and 16384x16384 pixels.")
		return
	}

	uploadID, err := auth.NewUUID()
	if err != nil {
		serverError(w, h.logger, "error generating upload id", err)
		return
	}
	objectUUID, err := auth.NewUUID()
	if err != nil {
		serverError(w, h.logger, "error generating object id", err)
		return
	}

	// Browser presigned PUTs target an isolated staging prefix; finalize verifies
	// and copies objects to their final public keys so a presigned URL can never
	// overwrite or resurrect a finalized public asset.
	objectIDStr := auth.FormatUUID(objectUUID)
	stagingOrigKey := "staging/orig/" + objectIDStr + "." + ext
	stagingThumbKey := "staging/thumb/" + objectIDStr + "." + thumbExt

	now := h.now().UTC()
	expiresAt := now.Add(pendingUploadTTL)

	// Presign before opening a DB transaction so signing never holds DB locks.
	origPut, err := h.store.PresignPut(r.Context(), stagingOrigKey, contentType, req.SizeBytes, stagingCacheControl, pendingUploadTTL)
	if err != nil {
		h.logger.Error("error presigning original image upload", "error", err)
		respond.WithError(w, http.StatusBadGateway, "storage_error", "Unable to prepare image upload right now.")
		return
	}
	thumbPut, err := h.store.PresignPut(r.Context(), stagingThumbKey, thumbContentType, req.ThumbSizeBytes, stagingCacheControl, pendingUploadTTL)
	if err != nil {
		h.logger.Error("error presigning thumbnail image upload", "error", err)
		respond.WithError(w, http.StatusBadGateway, "storage_error", "Unable to prepare image upload right now.")
		return
	}

	var quotaExceeded bool
	err = runInTx(r.Context(), h.txStarter, h.queries, func(q *database.Queries) error {
		if h.txStarter != nil {
			if lockErr := q.LockUserUploadQuota(r.Context(), auth.FormatUUID(user.UserID)); lockErr != nil {
				return lockErr
			}
		}
		activeCount, countErr := q.CountActivePendingUploadsByUser(r.Context(), database.CountActivePendingUploadsByUserParams{
			UserID:    user.UserID,
			ExpiresAt: pgtype.Timestamptz{Time: now, Valid: true},
		})
		if countErr != nil {
			return countErr
		}
		if activeCount >= maxActivePendingUploadsPerUser {
			quotaExceeded = true
			return nil
		}
		_, createErr := q.CreatePendingUpload(r.Context(), database.CreatePendingUploadParams{
			UploadID:         uploadID,
			UserID:           user.UserID,
			Purpose:          purpose,
			ObjectKey:        stagingOrigKey,
			ThumbKey:         stagingThumbKey,
			ContentType:      contentType,
			ThumbContentType: thumbContentType,
			SizeBytes:        req.SizeBytes,
			ThumbSizeBytes:   req.ThumbSizeBytes,
			Width:            req.Width,
			Height:           req.Height,
			CreatedAt:        pgtype.Timestamptz{Time: now, Valid: true},
			ExpiresAt:        pgtype.Timestamptz{Time: expiresAt, Valid: true},
		})
		return createErr
	})
	if err != nil {
		serverError(w, h.logger, "error recording pending upload", err)
		return
	}
	if quotaExceeded {
		respond.WithError(w, http.StatusTooManyRequests, "too_many_pending_uploads", "Too many uploads in progress. Finish or wait for existing uploads to expire before starting another.")
		return
	}

	respond.WithJSON(w, http.StatusCreated, presignUploadResponse{
		UploadID:  auth.FormatUUID(uploadID),
		ExpiresAt: expiresAt,
		Original:  origPut,
		Thumbnail: thumbPut,
	})
}

type uploadVerifyError struct {
	status  int
	code    string
	message string
}

func (e *uploadVerifyError) Error() string { return e.message }

type promotedUpload struct {
	pending       database.PendingUpload
	finalOrigKey  string
	finalThumbKey string
}

// prepareAndPromotePendingUpload loads and validates a caller's pending upload,
// verifies both staging objects in R2 (existence, exact size, magic bytes), and
// copies them to immutable final keys under the purpose prefix before opening a
// PostgreSQL transaction.
func prepareAndPromotePendingUpload(
	ctx context.Context,
	queries *database.Queries,
	store storage.Store,
	logger *slog.Logger,
	userID pgtype.UUID,
	rawUploadID string,
	purpose string,
	now time.Time,
) (promotedUpload, error) {
	if store == nil || !store.Enabled() {
		return promotedUpload{}, &uploadVerifyError{
			status:  http.StatusServiceUnavailable,
			code:    "storage_unavailable",
			message: "Image uploads are not configured on this server.",
		}
	}

	uploadID, err := auth.ParseUUID(strings.TrimSpace(rawUploadID))
	if err != nil {
		return promotedUpload{}, &uploadVerifyError{
			status:  http.StatusBadRequest,
			code:    "validation_error",
			message: "uploadId must be a valid UUID.",
		}
	}

	pending, err := queries.GetPendingUploadForUser(ctx, database.GetPendingUploadForUserParams{
		UploadID: uploadID,
		UserID:   userID,
		Purpose:  purpose,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return promotedUpload{}, &uploadVerifyError{
			status:  http.StatusBadRequest,
			code:    "invalid_upload",
			message: "Upload session was not found or has already been used. Please upload the image again.",
		}
	}
	if err != nil {
		return promotedUpload{}, err
	}

	if !pending.ExpiresAt.Valid || !pending.ExpiresAt.Time.After(now) {
		return promotedUpload{}, &uploadVerifyError{
			status:  http.StatusBadRequest,
			code:    "upload_expired",
			message: "Upload session expired before it was finalized. Please upload the image again.",
		}
	}

	if err := verifyStoredImage(ctx, store, pending.ObjectKey, pending.ContentType, pending.SizeBytes, maxOriginalUploadBytes); err != nil {
		var verifyErr *uploadVerifyError
		if errors.As(err, &verifyErr) && verifyErr.code == "invalid_image_content" {
			deleteStoredKeys(ctx, store, logger, pending.ObjectKey, pending.ThumbKey)
		}
		return promotedUpload{}, err
	}
	if err := verifyStoredImage(ctx, store, pending.ThumbKey, pending.ThumbContentType, pending.ThumbSizeBytes, maxThumbUploadBytes); err != nil {
		var verifyErr *uploadVerifyError
		if errors.As(err, &verifyErr) && verifyErr.code == "invalid_image_content" {
			deleteStoredKeys(ctx, store, logger, pending.ObjectKey, pending.ThumbKey)
		}
		return promotedUpload{}, err
	}

	prefix, ok := keyPrefixForPurpose(purpose)
	if !ok {
		return promotedUpload{}, errors.New("unsupported upload purpose")
	}
	origExt, ok := extensionForImageMIME(pending.ContentType)
	if !ok {
		return promotedUpload{}, errors.New("unsupported original content type")
	}
	thumbExt, ok := extensionForThumbMIME(pending.ThumbContentType)
	if !ok {
		return promotedUpload{}, errors.New("unsupported thumbnail content type")
	}
	finalUUID, err := auth.NewUUID()
	if err != nil {
		return promotedUpload{}, err
	}
	finalID := auth.FormatUUID(finalUUID)
	finalOrigKey := prefix + "/orig/" + finalID + "." + origExt
	finalThumbKey := prefix + "/thumb/" + finalID + "." + thumbExt

	if err := store.CopyObject(ctx, pending.ObjectKey, finalOrigKey, pending.ContentType, mediaCacheControl); err != nil {
		return promotedUpload{}, err
	}
	if err := store.CopyObject(ctx, pending.ThumbKey, finalThumbKey, pending.ThumbContentType, mediaCacheControl); err != nil {
		deleteStoredKeys(ctx, store, logger, finalOrigKey)
		return promotedUpload{}, err
	}

	return promotedUpload{
		pending:       pending,
		finalOrigKey:  finalOrigKey,
		finalThumbKey: finalThumbKey,
	}, nil
}

func verifyStoredImage(
	ctx context.Context,
	store storage.Store,
	objectKey string,
	expectedMIME string,
	expectedSize int64,
	maxBytes int64,
) error {
	meta, err := store.HeadObject(ctx, objectKey)
	if errors.Is(err, storage.ErrNotFound) {
		return &uploadVerifyError{
			status:  http.StatusBadRequest,
			code:    "upload_not_found",
			message: "Uploaded image was not found in storage. Please wait for the upload to finish and try again.",
		}
	}
	if err != nil {
		return err
	}
	if meta.SizeBytes <= 0 || meta.SizeBytes > maxBytes || meta.SizeBytes != expectedSize {
		return &uploadVerifyError{
			status:  http.StatusBadRequest,
			code:    "invalid_image_content",
			message: "Uploaded image size did not match the authorized upload.",
		}
	}

	prefix, err := store.ReadPrefix(ctx, objectKey, magicBytePrefixLength)
	if errors.Is(err, storage.ErrNotFound) {
		return &uploadVerifyError{
			status:  http.StatusBadRequest,
			code:    "upload_not_found",
			message: "Uploaded image was not found in storage. Please retry the upload.",
		}
	}
	if err != nil {
		return err
	}
	detected := storage.DetectImageMIME(prefix)
	if detected == "" || detected != expectedMIME {
		return &uploadVerifyError{
			status:  http.StatusBadRequest,
			code:    "invalid_image_content",
			message: "Uploaded file content does not match the declared PNG, JPEG, or WebP format.",
		}
	}
	return nil
}

func deleteStoredKeys(ctx context.Context, store storage.Store, logger *slog.Logger, keys ...string) {
	if store == nil || !store.Enabled() {
		return
	}
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	for _, key := range keys {
		if strings.TrimSpace(key) == "" {
			continue
		}
		if err := store.DeleteObject(cleanupCtx, key); err != nil && logger != nil {
			logger.Warn("failed to delete R2 object", "key", key, "error", err)
		}
	}
}

func writeUploadVerifyError(w http.ResponseWriter, logger *slog.Logger, fallbackMsg string, err error) {
	var verifyErr *uploadVerifyError
	if errors.As(err, &verifyErr) {
		respond.WithError(w, verifyErr.status, verifyErr.code, verifyErr.message)
		return
	}
	if logger != nil {
		logger.Error(fallbackMsg, "error", err)
	}
	respond.WithError(w, http.StatusBadGateway, "storage_error", "Unable to verify uploaded image right now. Please try again.")
}

// CleanupExpiredPendingUploads deletes unconfirmed uploads whose expiry has passed
// the grace window (expires_at <= now - sweeperGracePeriod) from R2 and PostgreSQL.
func CleanupExpiredPendingUploads(
	ctx context.Context,
	queries *database.Queries,
	store storage.Store,
	logger *slog.Logger,
	now time.Time,
	batchSize int32,
) int {
	if queries == nil || store == nil || !store.Enabled() {
		return 0
	}
	if batchSize <= 0 {
		batchSize = 50
	}

	cutoff := now.UTC().Add(-sweeperGracePeriod)
	rows, err := queries.ListExpiredPendingUploads(ctx, database.ListExpiredPendingUploadsParams{
		ExpiresAt: pgtype.Timestamptz{Time: cutoff, Valid: true},
		Limit:     batchSize,
	})
	if err != nil {
		if logger != nil {
			logger.Warn("failed to list expired pending uploads", "error", err)
		}
		return 0
	}

	cleaned := 0
	for _, row := range rows {
		if err := store.DeleteObject(ctx, row.ObjectKey); err != nil {
			if logger != nil {
				logger.Warn("failed to delete expired pending original object", "key", row.ObjectKey, "error", err)
			}
			continue
		}
		if err := store.DeleteObject(ctx, row.ThumbKey); err != nil {
			if logger != nil {
				logger.Warn("failed to delete expired pending thumbnail object", "key", row.ThumbKey, "error", err)
			}
			continue
		}
		if err := queries.DeletePendingUploadByID(ctx, row.UploadID); err != nil {
			if logger != nil {
				logger.Warn("failed to delete expired pending upload record", "upload_id", auth.FormatUUID(row.UploadID), "error", err)
			}
			continue
		}
		cleaned++
	}
	return cleaned
}

// StartPendingUploadSweeper runs periodic expired-upload cleanup until ctx is cancelled.
func StartPendingUploadSweeper(
	ctx context.Context,
	queries *database.Queries,
	store storage.Store,
	logger *slog.Logger,
	interval time.Duration,
) {
	if queries == nil || store == nil || !store.Enabled() || interval <= 0 {
		return
	}
	runPass := func() {
		sweepCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		total := 0
		for range 10 {
			cleaned := CleanupExpiredPendingUploads(sweepCtx, queries, store, logger, time.Now().UTC(), 50)
			total += cleaned
			if cleaned < 50 {
				break
			}
		}
		if total > 0 && logger != nil {
			logger.Info("cleaned expired pending uploads", "count", total)
		}
	}

	go func() {
		initialTimer := time.NewTimer(30 * time.Second)
		defer initialTimer.Stop()
		select {
		case <-ctx.Done():
			return
		case <-initialTimer.C:
			runPass()
		}

		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				runPass()
			}
		}
	}()
}

func buildCoverImage(store storage.Store, objectKey, thumbKey pgtype.Text, width, height pgtype.Int4) *StoryCoverImage {
	if !objectKey.Valid || !thumbKey.Valid || !width.Valid || !height.Valid {
		return nil
	}
	if strings.TrimSpace(objectKey.String) == "" || strings.TrimSpace(thumbKey.String) == "" || width.Int32 <= 0 || height.Int32 <= 0 {
		return nil
	}
	if store == nil {
		return nil
	}
	origURL := store.PublicURL(objectKey.String)
	thumbURL := store.PublicURL(thumbKey.String)
	if origURL == "" || thumbURL == "" {
		return nil
	}
	return &StoryCoverImage{
		URL:      origURL,
		ThumbURL: thumbURL,
		Width:    width.Int32,
		Height:   height.Int32,
	}
}
