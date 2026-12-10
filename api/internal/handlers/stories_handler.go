package handlers

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/KayraBulbul/Overworld-Atlas/api/internal/auth"
	database "github.com/KayraBulbul/Overworld-Atlas/api/internal/database/generated"
	"github.com/KayraBulbul/Overworld-Atlas/api/internal/respond"
	"github.com/KayraBulbul/Overworld-Atlas/api/internal/storage"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	minStoryTitleRunes   = 3
	maxStoryTitleRunes   = 160
	minStoryBodyRunes    = 10
	maxStoryBodyRunes    = 40000
	maxStoryExcerptRunes = 400
	autoExcerptMaxRunes  = 220
)

type StoryHandler struct {
	queries   *database.Queries
	txStarter TxStarter
	notifier  *BotNotifier
	store     storage.Store
	logger    *slog.Logger
	now       func() time.Time
}

type StoryCoverImage struct {
	URL      string `json:"url"`
	ThumbURL string `json:"thumbUrl"`
	Width    int32  `json:"width"`
	Height   int32  `json:"height"`
}

type StorySummary struct {
	Slug        string             `json:"slug"`
	Title       string             `json:"title"`
	Excerpt     string             `json:"excerpt"`
	Author      Player             `json:"author"`
	PublishedAt pgtype.Timestamptz `json:"publishedAt"`
	CoverImage  *StoryCoverImage   `json:"coverImage"`
}

type StoryDetail struct {
	StorySummary
	Body          string             `json:"body"`
	UpdatedAt     pgtype.Timestamptz `json:"updatedAt"`
	IsPublished   bool               `json:"isPublished"`
	ExcerptIsAuto bool               `json:"excerptIsAuto"`
	CanManage     bool               `json:"canManage"`
}

func NewStoryHandler(queries *database.Queries, logger *slog.Logger) *StoryHandler {
	return &StoryHandler{
		queries: queries,
		logger:  logger,
		now:     func() time.Time { return time.Now().UTC() },
	}
}

func (s *StoryHandler) SetNotifier(notifier *BotNotifier) {
	s.notifier = notifier
}

func (s *StoryHandler) SetTxStarter(txStarter TxStarter) {
	s.txStarter = txStarter
}

func (s *StoryHandler) SetStore(store storage.Store) {
	s.store = store
}

func (s *StoryHandler) GetStoriesPageHandler(w http.ResponseWriter, r *http.Request) {
	pagination, errMsg := parsePagination(r)
	if errMsg != "" {
		respond.WithError(w, http.StatusBadRequest, "validation_error", errMsg)
		return
	}

	dbStories, err := s.queries.GetPageOfStories(r.Context(), database.GetPageOfStoriesParams{
		Limit:  pagination.pageSize,
		Offset: pagination.offset,
	})
	if err != nil {
		serverError(w, s.logger, "error getting story page", err)
		return
	}

	storyCount, err := s.queries.GetPublishedStoryCount(r.Context())
	if err != nil {
		serverError(w, s.logger, "error getting story count", err)
		return
	}

	stories := make([]StorySummary, 0, len(dbStories))
	for _, story := range dbStories {
		stories = append(stories, StorySummary{
			Slug:        story.Slug,
			Title:       story.Title,
			Excerpt:     story.Excerpt,
			Author:      Player{MinecraftID: story.MinecraftID, Username: story.Username},
			PublishedAt: story.PublishedAt,
			CoverImage:  buildCoverImage(s.store, story.CoverObjectKey, story.CoverThumbKey, story.CoverWidth, story.CoverHeight),
		})
	}

	respond.WithJSON(w, http.StatusOK, struct {
		Stories []StorySummary `json:"stories"`
		paginationMeta
	}{
		Stories:        stories,
		paginationMeta: buildPaginationMeta(pagination, storyCount),
	})
}

func (s *StoryHandler) GetStoryBySlugHandler(w http.ResponseWriter, r *http.Request) {
	slug := strings.TrimSpace(r.PathValue("slug"))
	user, authenticated := auth.UserFromContext(r.Context())

	story, err := s.queries.GetStoryBySlugAnyStatus(r.Context(), slug)
	if errors.Is(err, pgx.ErrNoRows) {
		respond.WithError(w, http.StatusNotFound, "story_not_found", "story not found")
		return
	}
	if err != nil {
		serverError(w, s.logger, "error getting story from database", err)
		return
	}

	canManage := authenticated && user.CanManageOwner(story.AuthorID)
	if !story.IsPublished && !canManage {
		respond.WithError(w, http.StatusNotFound, "story_not_found", "story not found")
		return
	}

	w.Header().Add("Vary", "Cookie")
	if authenticated || !story.IsPublished {
		w.Header().Set("Cache-Control", "no-store")
	} else {
		w.Header().Set("Cache-Control", "private, no-cache")
	}

	respond.WithJSON(w, http.StatusOK, StoryDetail{
		StorySummary: StorySummary{
			Slug:        story.Slug,
			Title:       story.Title,
			Excerpt:     story.Excerpt,
			Author:      Player{MinecraftID: story.MinecraftID, Username: story.Username},
			PublishedAt: story.PublishedAt,
			CoverImage:  buildCoverImage(s.store, story.CoverObjectKey, story.CoverThumbKey, story.CoverWidth, story.CoverHeight),
		},
		Body:          story.Body,
		UpdatedAt:     story.UpdatedAt,
		IsPublished:   story.IsPublished,
		ExcerptIsAuto: story.ExcerptIsAuto,
		CanManage:     canManage,
	})
}

type storyWriteRequest struct {
	Title         string  `json:"title"`
	Excerpt       *string `json:"excerpt"`
	Body          string  `json:"body"`
	IsPublished   *bool   `json:"isPublished"`
	CoverUploadID *string `json:"coverUploadId"`
	RemoveCover   bool    `json:"removeCover"`
}

func validateStoryFields(titleRaw, bodyRaw string, excerptRaw *string) (title, body, excerpt string, excerptIsAuto bool, errMsg string) {
	title = strings.TrimSpace(titleRaw)
	body = strings.TrimSpace(bodyRaw)

	titleLen := utf8.RuneCountInString(title)
	if titleLen < minStoryTitleRunes || titleLen > maxStoryTitleRunes {
		return "", "", "", false, "Title must be between 3 and 160 characters."
	}

	bodyLen := utf8.RuneCountInString(body)
	if bodyLen < minStoryBodyRunes || bodyLen > maxStoryBodyRunes {
		return "", "", "", false, "Story body must be between 10 and 40,000 characters."
	}

	if excerptRaw != nil {
		excerpt = strings.TrimSpace(*excerptRaw)
	}
	if excerpt == "" {
		excerpt = deriveExcerpt(body, autoExcerptMaxRunes)
		excerptIsAuto = true
	} else if utf8.RuneCountInString(excerpt) > maxStoryExcerptRunes {
		return "", "", "", false, "Excerpt must be 400 characters or fewer."
	}

	return title, body, excerpt, excerptIsAuto, ""
}

func (s *StoryHandler) CreateStoryHandler(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		respond.WithError(w, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
		return
	}
	if !user.HasLinkedPlayer() {
		respond.WithError(w, http.StatusForbidden, "player_link_required", "Link your Minecraft player profile before creating stories.")
		return
	}

	var req storyWriteRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	title, body, excerpt, excerptIsAuto, errMsg := validateStoryFields(req.Title, req.Body, req.Excerpt)
	if errMsg != "" {
		respond.WithError(w, http.StatusBadRequest, "validation_error", errMsg)
		return
	}

	isPublished := false
	if req.IsPublished != nil {
		isPublished = *req.IsPublished
	}

	slug, err := uniqueSlug(r.Context(), slugifyTitle(title), s.queries.StorySlugExists)
	if err != nil {
		serverError(w, s.logger, "error generating story slug", err)
		return
	}

	storyID, err := auth.NewUUID()
	if err != nil {
		serverError(w, s.logger, "error generating story id", err)
		return
	}

	nowTime := s.now().UTC()
	now := pgtype.Timestamptz{Time: nowTime, Valid: true}
	var publishedAt pgtype.Timestamptz
	if isPublished {
		publishedAt = now
	}

	var promotedCover *promotedUpload
	if req.CoverUploadID != nil && strings.TrimSpace(*req.CoverUploadID) != "" {
		promoted, err := prepareAndPromotePendingUpload(
			r.Context(),
			s.queries,
			s.store,
			s.logger,
			user.UserID,
			*req.CoverUploadID,
			UploadPurposeStoryCover,
			nowTime,
		)
		if err != nil {
			writeUploadVerifyError(w, s.logger, "error verifying story cover upload", err)
			return
		}
		promotedCover = &promoted
	}

	var created database.CreateStoryRow
	var uploadAlreadyConsumed bool
	err = runInTx(r.Context(), s.txStarter, s.queries, func(q *database.Queries) error {
		var coverKey, coverThumb pgtype.Text
		var coverW, coverH pgtype.Int4
		if promotedCover != nil {
			consumed, txErr := q.ConsumePendingUpload(r.Context(), database.ConsumePendingUploadParams{
				UploadID:  promotedCover.pending.UploadID,
				UserID:    user.UserID,
				Purpose:   UploadPurposeStoryCover,
				ExpiresAt: now,
			})
			if errors.Is(txErr, pgx.ErrNoRows) {
				uploadAlreadyConsumed = true
				return txErr
			}
			if txErr != nil {
				return txErr
			}
			coverKey = pgtype.Text{String: promotedCover.finalOrigKey, Valid: true}
			coverThumb = pgtype.Text{String: promotedCover.finalThumbKey, Valid: true}
			coverW = pgtype.Int4{Int32: consumed.Width, Valid: true}
			coverH = pgtype.Int4{Int32: consumed.Height, Valid: true}
		}

		var txErr error
		created, txErr = q.CreateStory(r.Context(), database.CreateStoryParams{
			StoryID:        storyID,
			AuthorID:       user.PlayerID,
			Title:          title,
			Body:           body,
			Excerpt:        excerpt,
			ExcerptIsAuto:  excerptIsAuto,
			Slug:           slug,
			CreatedAt:      now,
			UpdatedAt:      now,
			IsPublished:    isPublished,
			PublishedAt:    publishedAt,
			CoverObjectKey: coverKey,
			CoverThumbKey:  coverThumb,
			CoverWidth:     coverW,
			CoverHeight:    coverH,
		})
		if txErr != nil {
			return txErr
		}
		if created.IsPublished {
			return s.notifier.NotifyStoryPublishedTx(
				r.Context(),
				q,
				created.StoryID,
				created.AuthorID,
				user.MinecraftUsername,
				user.MinecraftID,
				created.Slug,
				created.Title,
				created.Excerpt,
				created.PublishedAt,
				now.Time,
			)
		}
		return nil
	})
	if err != nil {
		if promotedCover != nil {
			deleteStoredKeys(r.Context(), s.store, s.logger, promotedCover.finalOrigKey, promotedCover.finalThumbKey)
		}
		if uploadAlreadyConsumed {
			respond.WithError(w, http.StatusConflict, "upload_already_used", "This cover upload session has already been used or expired. Please upload the cover again.")
			return
		}
		if isUniqueViolation(err) {
			respond.WithError(w, http.StatusConflict, "slug_conflict", "Could not reserve a unique slug; please try again.")
			return
		}
		serverError(w, s.logger, "error creating story", err)
		return
	}

	if promotedCover != nil {
		deleteStoredKeys(r.Context(), s.store, s.logger, promotedCover.pending.ObjectKey, promotedCover.pending.ThumbKey)
	}

	respond.WithJSON(w, http.StatusCreated, StoryDetail{
		StorySummary: StorySummary{
			Slug:        created.Slug,
			Title:       created.Title,
			Excerpt:     created.Excerpt,
			Author:      Player{MinecraftID: user.MinecraftID, Username: user.MinecraftUsername},
			PublishedAt: created.PublishedAt,
			CoverImage:  buildCoverImage(s.store, created.CoverObjectKey, created.CoverThumbKey, created.CoverWidth, created.CoverHeight),
		},
		Body:          created.Body,
		UpdatedAt:     created.UpdatedAt,
		IsPublished:   created.IsPublished,
		ExcerptIsAuto: created.ExcerptIsAuto,
		CanManage:     true,
	})
}

func (s *StoryHandler) UpdateStoryHandler(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		respond.WithError(w, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
		return
	}

	slug := strings.TrimSpace(r.PathValue("slug"))
	existing, err := s.queries.GetStoryBySlugAnyStatus(r.Context(), slug)
	if errors.Is(err, pgx.ErrNoRows) {
		respond.WithError(w, http.StatusNotFound, "story_not_found", "story not found")
		return
	}
	if err != nil {
		serverError(w, s.logger, "error loading story for update", err)
		return
	}

	if !user.CanManageOwner(existing.AuthorID) {
		respond.WithError(w, http.StatusForbidden, "forbidden", "You do not have permission to edit this story.")
		return
	}

	var req storyWriteRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	title, body, excerpt, excerptIsAuto, errMsg := validateStoryFields(req.Title, req.Body, req.Excerpt)
	if errMsg != "" {
		respond.WithError(w, http.StatusBadRequest, "validation_error", errMsg)
		return
	}

	hasNewCover := req.CoverUploadID != nil && strings.TrimSpace(*req.CoverUploadID) != ""
	if hasNewCover && req.RemoveCover {
		respond.WithError(w, http.StatusBadRequest, "validation_error", "Cannot specify both coverUploadId and removeCover.")
		return
	}

	nowTime := s.now().UTC()
	now := pgtype.Timestamptz{Time: nowTime, Valid: true}

	var promotedCover *promotedUpload
	if hasNewCover {
		promoted, err := prepareAndPromotePendingUpload(
			r.Context(),
			s.queries,
			s.store,
			s.logger,
			user.UserID,
			*req.CoverUploadID,
			UploadPurposeStoryCover,
			nowTime,
		)
		if err != nil {
			writeUploadVerifyError(w, s.logger, "error verifying story cover upload", err)
			return
		}
		promotedCover = &promoted
	}

	var updated database.UpdateStoryRow
	var uploadAlreadyConsumed bool
	var storyMissingInTx bool
	var oldKeysToDelete []string

	err = runInTx(r.Context(), s.txStarter, s.queries, func(q *database.Queries) error {
		// Re-read the row under FOR UPDATE inside the transaction so concurrent
		// PATCHes (e.g. quick-publish racing a cover replace) never clobber or
		// orphan cover keys.
		curCoverKey := existing.CoverObjectKey
		curCoverThumb := existing.CoverThumbKey
		curCoverW := existing.CoverWidth
		curCoverH := existing.CoverHeight
		curPublished := existing.IsPublished
		curPublishedAt := existing.PublishedAt

		if s.txStarter != nil {
			locked, lockErr := q.GetStoryByIDForUpdate(r.Context(), existing.StoryID)
			if errors.Is(lockErr, pgx.ErrNoRows) {
				storyMissingInTx = true
				return lockErr
			}
			if lockErr != nil {
				return lockErr
			}
			curCoverKey = locked.CoverObjectKey
			curCoverThumb = locked.CoverThumbKey
			curCoverW = locked.CoverWidth
			curCoverH = locked.CoverHeight
			curPublished = locked.IsPublished
			curPublishedAt = locked.PublishedAt
		}

		isPublished := curPublished
		if req.IsPublished != nil {
			isPublished = *req.IsPublished
		}
		publishedAt := curPublishedAt
		if isPublished && !publishedAt.Valid {
			publishedAt = now
		}

		coverKey := curCoverKey
		coverThumb := curCoverThumb
		coverW := curCoverW
		coverH := curCoverH

		if promotedCover != nil {
			consumed, txErr := q.ConsumePendingUpload(r.Context(), database.ConsumePendingUploadParams{
				UploadID:  promotedCover.pending.UploadID,
				UserID:    user.UserID,
				Purpose:   UploadPurposeStoryCover,
				ExpiresAt: now,
			})
			if errors.Is(txErr, pgx.ErrNoRows) {
				uploadAlreadyConsumed = true
				return txErr
			}
			if txErr != nil {
				return txErr
			}
			if curCoverKey.Valid {
				oldKeysToDelete = append(oldKeysToDelete, curCoverKey.String)
			}
			if curCoverThumb.Valid {
				oldKeysToDelete = append(oldKeysToDelete, curCoverThumb.String)
			}
			coverKey = pgtype.Text{String: promotedCover.finalOrigKey, Valid: true}
			coverThumb = pgtype.Text{String: promotedCover.finalThumbKey, Valid: true}
			coverW = pgtype.Int4{Int32: consumed.Width, Valid: true}
			coverH = pgtype.Int4{Int32: consumed.Height, Valid: true}
		} else if req.RemoveCover {
			if curCoverKey.Valid {
				oldKeysToDelete = append(oldKeysToDelete, curCoverKey.String)
			}
			if curCoverThumb.Valid {
				oldKeysToDelete = append(oldKeysToDelete, curCoverThumb.String)
			}
			coverKey = pgtype.Text{}
			coverThumb = pgtype.Text{}
			coverW = pgtype.Int4{}
			coverH = pgtype.Int4{}
		}

		var txErr error
		updated, txErr = q.UpdateStory(r.Context(), database.UpdateStoryParams{
			StoryID:        existing.StoryID,
			Title:          title,
			Body:           body,
			Excerpt:        excerpt,
			ExcerptIsAuto:  excerptIsAuto,
			IsPublished:    isPublished,
			PublishedAt:    publishedAt,
			UpdatedAt:      now,
			CoverObjectKey: coverKey,
			CoverThumbKey:  coverThumb,
			CoverWidth:     coverW,
			CoverHeight:    coverH,
		})
		if txErr != nil {
			return txErr
		}
		if updated.IsPublished {
			return s.notifier.NotifyStoryPublishedTx(
				r.Context(),
				q,
				updated.StoryID,
				updated.AuthorID,
				existing.Username,
				existing.MinecraftID,
				updated.Slug,
				updated.Title,
				updated.Excerpt,
				updated.PublishedAt,
				now.Time,
			)
		}
		return s.notifier.CancelPendingStoryNotificationsTx(r.Context(), q, updated.StoryID)
	})
	if err != nil {
		if promotedCover != nil {
			deleteStoredKeys(r.Context(), s.store, s.logger, promotedCover.finalOrigKey, promotedCover.finalThumbKey)
		}
		if storyMissingInTx {
			respond.WithError(w, http.StatusNotFound, "story_not_found", "story not found")
			return
		}
		if uploadAlreadyConsumed {
			respond.WithError(w, http.StatusConflict, "upload_already_used", "This cover upload session has already been used or expired. Please upload the cover again.")
			return
		}
		serverError(w, s.logger, "error updating story", err)
		return
	}

	if promotedCover != nil {
		deleteStoredKeys(r.Context(), s.store, s.logger, promotedCover.pending.ObjectKey, promotedCover.pending.ThumbKey)
	}
	if len(oldKeysToDelete) > 0 {
		deleteStoredKeys(r.Context(), s.store, s.logger, oldKeysToDelete...)
	}

	respond.WithJSON(w, http.StatusOK, StoryDetail{
		StorySummary: StorySummary{
			Slug:        updated.Slug,
			Title:       updated.Title,
			Excerpt:     updated.Excerpt,
			Author:      Player{MinecraftID: existing.MinecraftID, Username: existing.Username},
			PublishedAt: updated.PublishedAt,
			CoverImage:  buildCoverImage(s.store, updated.CoverObjectKey, updated.CoverThumbKey, updated.CoverWidth, updated.CoverHeight),
		},
		Body:          updated.Body,
		UpdatedAt:     updated.UpdatedAt,
		IsPublished:   updated.IsPublished,
		ExcerptIsAuto: updated.ExcerptIsAuto,
		CanManage:     true,
	})
}

func (s *StoryHandler) DeleteStoryHandler(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		respond.WithError(w, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
		return
	}

	slug := strings.TrimSpace(r.PathValue("slug"))
	existing, err := s.queries.GetStoryBySlugAnyStatus(r.Context(), slug)
	if errors.Is(err, pgx.ErrNoRows) {
		respond.WithError(w, http.StatusNotFound, "story_not_found", "story not found")
		return
	}
	if err != nil {
		serverError(w, s.logger, "error loading story for delete", err)
		return
	}

	if !user.CanManageOwner(existing.AuthorID) {
		respond.WithError(w, http.StatusForbidden, "forbidden", "You do not have permission to delete this story.")
		return
	}

	coverKeyToDelete := existing.CoverObjectKey
	coverThumbToDelete := existing.CoverThumbKey
	var storyMissingInTx bool

	if err := runInTx(r.Context(), s.txStarter, s.queries, func(q *database.Queries) error {
		if s.txStarter != nil {
			locked, lockErr := q.GetStoryByIDForUpdate(r.Context(), existing.StoryID)
			if errors.Is(lockErr, pgx.ErrNoRows) {
				storyMissingInTx = true
				return lockErr
			}
			if lockErr != nil {
				return lockErr
			}
			coverKeyToDelete = locked.CoverObjectKey
			coverThumbToDelete = locked.CoverThumbKey
		}
		if err := q.DeleteStory(r.Context(), existing.StoryID); err != nil {
			return err
		}
		return s.notifier.CancelPendingStoryNotificationsTx(r.Context(), q, existing.StoryID)
	}); err != nil {
		if storyMissingInTx {
			respond.WithError(w, http.StatusNotFound, "story_not_found", "story not found")
			return
		}
		serverError(w, s.logger, "error deleting story", err)
		return
	}

	if coverKeyToDelete.Valid || coverThumbToDelete.Valid {
		deleteStoredKeys(r.Context(), s.store, s.logger, coverKeyToDelete.String, coverThumbToDelete.String)
	}

	w.WriteHeader(http.StatusNoContent)
}
