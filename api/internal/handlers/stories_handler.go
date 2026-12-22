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

	setViewerCacheHeaders(w, authenticated || !story.IsPublished)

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

// storyCover is the set of story columns that describe a cover image; the zero value is "no cover".
type storyCover struct {
	key, thumb    pgtype.Text
	width, height pgtype.Int4
}

// consumeCoverUpload marks a promoted cover upload as used inside the write transaction and
// returns the cover columns pointing at its final objects.
func consumeCoverUpload(r *http.Request, q *database.Queries, promoted *promotedUpload, userID pgtype.UUID, now pgtype.Timestamptz) (storyCover, error) {
	consumed, err := q.ConsumePendingUpload(r.Context(), database.ConsumePendingUploadParams{
		UploadID:  promoted.pending.UploadID,
		UserID:    userID,
		Purpose:   UploadPurposeStoryCover,
		ExpiresAt: now,
	})
	if err != nil {
		return storyCover{}, err
	}
	return storyCover{
		key:    pgtype.Text{String: promoted.finalOrigKey, Valid: true},
		thumb:  pgtype.Text{String: promoted.finalThumbKey, Valid: true},
		width:  pgtype.Int4{Int32: consumed.Width, Valid: true},
		height: pgtype.Int4{Int32: consumed.Height, Valid: true},
	}, nil
}

// writtenStoryDetail is the response for a story its author or an admin has just saved.
func writtenStoryDetail(store storage.Store, row database.CreateStoryRow, author Player) StoryDetail {
	return StoryDetail{
		StorySummary: StorySummary{
			Slug:        row.Slug,
			Title:       row.Title,
			Excerpt:     row.Excerpt,
			Author:      author,
			PublishedAt: row.PublishedAt,
			CoverImage:  buildCoverImage(store, row.CoverObjectKey, row.CoverThumbKey, row.CoverWidth, row.CoverHeight),
		},
		Body:          row.Body,
		UpdatedAt:     row.UpdatedAt,
		IsPublished:   row.IsPublished,
		ExcerptIsAuto: row.ExcerptIsAuto,
		CanManage:     true,
	}
}

// loadManagedStory resolves the signed-in user and the story named in the path, writing the
// error response itself when the caller may not go on to edit or delete it.
func (s *StoryHandler) loadManagedStory(w http.ResponseWriter, r *http.Request, action, verb string) (*auth.SessionUser, database.GetStoryBySlugAnyStatusRow, bool) {
	var none database.GetStoryBySlugAnyStatusRow
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		respond.WithError(w, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
		return nil, none, false
	}

	existing, err := s.queries.GetStoryBySlugAnyStatus(r.Context(), strings.TrimSpace(r.PathValue("slug")))
	if errors.Is(err, pgx.ErrNoRows) {
		respond.WithError(w, http.StatusNotFound, "story_not_found", "story not found")
		return nil, none, false
	}
	if err != nil {
		serverError(w, s.logger, "error loading story for "+action, err)
		return nil, none, false
	}

	if !user.CanManageOwner(existing.AuthorID) {
		respond.WithError(w, http.StatusForbidden, "forbidden", "You do not have permission to "+verb+" this story.")
		return nil, none, false
	}
	return user, existing, true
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

	isPublished := req.IsPublished != nil && *req.IsPublished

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
		promoted, err := prepareAndPromotePendingUpload(r.Context(), s.queries, s.store, s.logger, user.UserID, *req.CoverUploadID, UploadPurposeStoryCover, nowTime)
		if err != nil {
			writeUploadVerifyError(w, s.logger, "error verifying story cover upload", err)
			return
		}
		promotedCover = &promoted
	}

	var created database.CreateStoryRow
	var uploadAlreadyConsumed bool
	err = runInTx(r.Context(), s.txStarter, s.queries, func(q *database.Queries) error {
		var cover storyCover
		var txErr error
		if promotedCover != nil {
			if cover, txErr = consumeCoverUpload(r, q, promotedCover, user.UserID, now); txErr != nil {
				uploadAlreadyConsumed = errors.Is(txErr, pgx.ErrNoRows)
				return txErr
			}
		}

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
			CoverObjectKey: cover.key,
			CoverThumbKey:  cover.thumb,
			CoverWidth:     cover.width,
			CoverHeight:    cover.height,
		})
		if txErr != nil {
			return txErr
		}
		if created.IsPublished {
			return s.notifier.NotifyStoryPublishedTx(r.Context(), q, created.StoryID, created.AuthorID, user.MinecraftUsername, user.MinecraftID,
				created.Slug, created.Title, created.Excerpt, created.PublishedAt, now.Time)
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

	respond.WithJSON(w, http.StatusCreated, writtenStoryDetail(s.store, created, Player{MinecraftID: user.MinecraftID, Username: user.MinecraftUsername}))
}

func (s *StoryHandler) UpdateStoryHandler(w http.ResponseWriter, r *http.Request) {
	user, existing, ok := s.loadManagedStory(w, r, "update", "edit")
	if !ok {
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
		promoted, err := prepareAndPromotePendingUpload(r.Context(), s.queries, s.store, s.logger, user.UserID, *req.CoverUploadID, UploadPurposeStoryCover, nowTime)
		if err != nil {
			writeUploadVerifyError(w, s.logger, "error verifying story cover upload", err)
			return
		}
		promotedCover = &promoted
	}

	var updated database.UpdateStoryRow
	var uploadAlreadyConsumed bool
	var storyMissingInTx bool
	var replacedCoverKeys []string

	err := runInTx(r.Context(), s.txStarter, s.queries, func(q *database.Queries) error {
		// Re-read the row under FOR UPDATE inside the transaction so concurrent
		// PATCHes (e.g. quick-publish racing a cover replace) never clobber or
		// orphan cover keys.
		cover := storyCover{existing.CoverObjectKey, existing.CoverThumbKey, existing.CoverWidth, existing.CoverHeight}
		isPublished, publishedAt := existing.IsPublished, existing.PublishedAt
		if s.txStarter != nil {
			locked, lockErr := q.GetStoryByIDForUpdate(r.Context(), existing.StoryID)
			if lockErr != nil {
				storyMissingInTx = errors.Is(lockErr, pgx.ErrNoRows)
				return lockErr
			}
			cover = storyCover{locked.CoverObjectKey, locked.CoverThumbKey, locked.CoverWidth, locked.CoverHeight}
			isPublished, publishedAt = locked.IsPublished, locked.PublishedAt
		}

		if req.IsPublished != nil {
			isPublished = *req.IsPublished
		}
		if isPublished && !publishedAt.Valid {
			publishedAt = now
		}

		var txErr error
		if promotedCover != nil || req.RemoveCover {
			var next storyCover
			if promotedCover != nil {
				if next, txErr = consumeCoverUpload(r, q, promotedCover, user.UserID, now); txErr != nil {
					uploadAlreadyConsumed = errors.Is(txErr, pgx.ErrNoRows)
					return txErr
				}
			}
			replacedCoverKeys = []string{cover.key.String, cover.thumb.String}
			cover = next
		}

		updated, txErr = q.UpdateStory(r.Context(), database.UpdateStoryParams{
			StoryID:        existing.StoryID,
			Title:          title,
			Body:           body,
			Excerpt:        excerpt,
			ExcerptIsAuto:  excerptIsAuto,
			IsPublished:    isPublished,
			PublishedAt:    publishedAt,
			UpdatedAt:      now,
			CoverObjectKey: cover.key,
			CoverThumbKey:  cover.thumb,
			CoverWidth:     cover.width,
			CoverHeight:    cover.height,
		})
		if txErr != nil {
			return txErr
		}
		if updated.IsPublished {
			return s.notifier.NotifyStoryPublishedTx(r.Context(), q, updated.StoryID, updated.AuthorID, existing.Username, existing.MinecraftID,
				updated.Slug, updated.Title, updated.Excerpt, updated.PublishedAt, now.Time)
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
	deleteStoredKeys(r.Context(), s.store, s.logger, replacedCoverKeys...)

	respond.WithJSON(w, http.StatusOK, writtenStoryDetail(s.store, database.CreateStoryRow(updated), Player{MinecraftID: existing.MinecraftID, Username: existing.Username}))
}

func (s *StoryHandler) DeleteStoryHandler(w http.ResponseWriter, r *http.Request) {
	_, existing, ok := s.loadManagedStory(w, r, "delete", "delete")
	if !ok {
		return
	}

	coverKeys := []string{existing.CoverObjectKey.String, existing.CoverThumbKey.String}
	var storyMissingInTx bool

	if err := runInTx(r.Context(), s.txStarter, s.queries, func(q *database.Queries) error {
		if s.txStarter != nil {
			locked, lockErr := q.GetStoryByIDForUpdate(r.Context(), existing.StoryID)
			if lockErr != nil {
				storyMissingInTx = errors.Is(lockErr, pgx.ErrNoRows)
				return lockErr
			}
			coverKeys = []string{locked.CoverObjectKey.String, locked.CoverThumbKey.String}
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

	deleteStoredKeys(r.Context(), s.store, s.logger, coverKeys...)
	w.WriteHeader(http.StatusNoContent)
}
