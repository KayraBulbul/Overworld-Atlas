package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/KayraBulbul/Overworld-Atlas/api/internal/auth"
	"github.com/KayraBulbul/Overworld-Atlas/api/internal/storage"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/pashagolub/pgxmock/v4"
)

type fakeMemoryStore struct {
	mu            sync.Mutex
	enabled       bool
	publicBaseURL string
	objects       map[string][]byte
	contentTypes  map[string]string
	cacheControls map[string]string
	deletedKeys   []string
	deleteErrKey  string
}

func newFakeMemoryStore() *fakeMemoryStore {
	return &fakeMemoryStore{
		enabled:       true,
		publicBaseURL: "https://media.wemissher.com",
		objects:       make(map[string][]byte),
		contentTypes:  make(map[string]string),
		cacheControls: make(map[string]string),
	}
}

func (f *fakeMemoryStore) Enabled() bool {
	return f != nil && f.enabled
}

func (f *fakeMemoryStore) PublicURL(objectKey string) string {
	if f == nil || f.publicBaseURL == "" || objectKey == "" {
		return ""
	}
	return f.publicBaseURL + "/" + strings.TrimLeft(objectKey, "/")
}

func (f *fakeMemoryStore) PresignPut(_ context.Context, objectKey, contentType string, _ int64, cacheControl string, _ time.Duration) (storage.PresignedPut, error) {
	if !f.Enabled() {
		return storage.PresignedPut{}, errors.New("storage disabled")
	}
	return storage.PresignedPut{
		URL: "https://r2.example.invalid/bucket/" + objectKey,
		Headers: map[string]string{
			"Content-Type":  contentType,
			"Cache-Control": cacheControl,
		},
	}, nil
}

func (f *fakeMemoryStore) Put(objectKey, contentType string, data []byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.objects[objectKey] = append([]byte(nil), data...)
	f.contentTypes[objectKey] = contentType
}

func (f *fakeMemoryStore) HeadObject(_ context.Context, objectKey string) (storage.ObjectMeta, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	data, ok := f.objects[objectKey]
	if !ok {
		return storage.ObjectMeta{}, storage.ErrNotFound
	}
	return storage.ObjectMeta{
		SizeBytes:   int64(len(data)),
		ContentType: f.contentTypes[objectKey],
	}, nil
}

func (f *fakeMemoryStore) ReadPrefix(_ context.Context, objectKey string, maxBytes int64) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	data, ok := f.objects[objectKey]
	if !ok {
		return nil, storage.ErrNotFound
	}
	if int64(len(data)) > maxBytes {
		return append([]byte(nil), data[:maxBytes]...), nil
	}
	return append([]byte(nil), data...), nil
}

func (f *fakeMemoryStore) CopyObject(_ context.Context, srcKey, dstKey, contentType, cacheControl string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	data, ok := f.objects[srcKey]
	if !ok {
		return storage.ErrNotFound
	}
	f.objects[dstKey] = append([]byte(nil), data...)
	f.contentTypes[dstKey] = contentType
	f.cacheControls[dstKey] = cacheControl
	return nil
}

func (f *fakeMemoryStore) DeleteObject(_ context.Context, objectKey string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.deleteErrKey != "" && f.deleteErrKey == objectKey {
		return errors.New("simulated delete failure")
	}
	delete(f.objects, objectKey)
	delete(f.contentTypes, objectKey)
	delete(f.cacheControls, objectKey)
	f.deletedKeys = append(f.deletedKeys, objectKey)
	return nil
}

var (
	samplePNGBytes  = []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00, 0x00, 0x0D}
	sampleJPEGBytes = []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0x00, 0x01}
	sampleWebPBytes = []byte("RIFF\x24\x00\x00\x00WEBPVP8 \x00\x00\x00\x00")
)

func TestPresignUploadValidationAndGuards(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	userID := mustUUID(t, "11111111-1111-4111-8111-111111111111")
	playerID := mustUUID(t, "22222222-2222-4222-8222-222222222222")
	mcID := mustUUID(t, "33333333-3333-4333-8333-333333333333")

	linkedUser := &auth.SessionUser{
		UserID:            userID,
		Role:              auth.RoleMember,
		PlayerID:          playerID,
		MinecraftID:       mcID,
		MinecraftUsername: "Spizl",
	}

	t.Run("returns 403 when user has no linked player", func(t *testing.T) {
		_, queries, _ := newMockQueries(t)
		h := NewUploadsHandler(queries, nil, newFakeMemoryStore(), logger)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/uploads/presign", strings.NewReader(`{}`))
		req = req.WithContext(auth.WithUser(req.Context(), &auth.SessionUser{UserID: userID, Role: auth.RoleMember}))
		rec := httptest.NewRecorder()
		h.PresignUploadHandler(rec, req)
		if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "player_link_required") {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("returns 503 when R2 is not configured", func(t *testing.T) {
		_, queries, _ := newMockQueries(t)
		h := NewUploadsHandler(queries, nil, &fakeMemoryStore{enabled: false}, logger)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/uploads/presign", strings.NewReader(`{}`))
		req = req.WithContext(auth.WithUser(req.Context(), linkedUser))
		rec := httptest.NewRecorder()
		h.PresignUploadHandler(rec, req)
		if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "storage_unavailable") {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("rejects invalid mime, thumb mime, oversize, and bad purpose", func(t *testing.T) {
		_, queries, _ := newMockQueries(t)
		h := NewUploadsHandler(queries, nil, newFakeMemoryStore(), logger)

		cases := []string{
			`{"purpose":"avatar","contentType":"image/png","sizeBytes":100,"thumbSizeBytes":50,"width":100,"height":100}`,
			`{"purpose":"screenshot","contentType":"image/svg+xml","sizeBytes":100,"thumbSizeBytes":50,"width":100,"height":100}`,
			`{"purpose":"screenshot","contentType":"image/png","sizeBytes":100,"thumbContentType":"image/png","thumbSizeBytes":50,"width":100,"height":100}`,
			`{"purpose":"screenshot","contentType":"image/png","sizeBytes":20000000,"thumbSizeBytes":50,"width":100,"height":100}`,
			`{"purpose":"screenshot","contentType":"image/png","sizeBytes":100,"thumbSizeBytes":2000000,"width":100,"height":100}`,
			`{"purpose":"screenshot","contentType":"image/png","sizeBytes":100,"thumbSizeBytes":50,"width":0,"height":100}`,
		}
		for _, body := range cases {
			req := httptest.NewRequest(http.MethodPost, "/api/v1/uploads/presign", strings.NewReader(body))
			req = req.WithContext(auth.WithUser(req.Context(), linkedUser))
			rec := httptest.NewRecorder()
			h.PresignUploadHandler(rec, req)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("body=%s status=%d want 400 (resp=%s)", body, rec.Code, rec.Body.String())
			}
		}
	})

	t.Run("enforces per-user pending upload quota and issues staging presigned URLs for WebP or JPEG thumbs", func(t *testing.T) {
		pool, queries, _ := newMockQueries(t)
		h := NewUploadsHandler(queries, nil, newFakeMemoryStore(), logger)
		fixedNow := time.Date(2026, 12, 10, 4, 0, 0, 0, time.UTC)
		h.now = func() time.Time { return fixedNow }

		pool.ExpectQuery("CountActivePendingUploadsByUser").
			WithArgs(userID, pgtype.Timestamptz{Time: fixedNow, Valid: true}).
			WillReturnRows(pgxmock.NewRows([]string{"count"}).AddRow(int64(10)))

		validBody := `{"purpose":"screenshot","contentType":"image/png","sizeBytes":2048,"thumbContentType":"image/jpeg","thumbSizeBytes":512,"width":1920,"height":1080}`
		req := httptest.NewRequest(http.MethodPost, "/api/v1/uploads/presign", strings.NewReader(validBody))
		req = req.WithContext(auth.WithUser(req.Context(), linkedUser))
		rec := httptest.NewRecorder()
		h.PresignUploadHandler(rec, req)
		if rec.Code != http.StatusTooManyRequests {
			t.Fatalf("quota exceeded status=%d want 429 (body=%s)", rec.Code, rec.Body.String())
		}

		pool.ExpectQuery("CountActivePendingUploadsByUser").
			WithArgs(userID, pgtype.Timestamptz{Time: fixedNow, Valid: true}).
			WillReturnRows(pgxmock.NewRows([]string{"count"}).AddRow(int64(1)))
		pool.ExpectQuery("CreatePendingUpload").
			WithArgs(
				pgxmock.AnyArg(), userID, "screenshot", pgxmock.AnyArg(), pgxmock.AnyArg(),
				"image/png", "image/jpeg", int64(2048), int64(512), int32(1920), int32(1080),
				pgtype.Timestamptz{Time: fixedNow, Valid: true},
				pgtype.Timestamptz{Time: fixedNow.Add(pendingUploadTTL), Valid: true},
			).
			WillReturnRows(pgxmock.NewRows([]string{
				"upload_id", "user_id", "purpose", "object_key", "thumb_key",
				"content_type", "thumb_content_type", "size_bytes", "thumb_size_bytes",
				"width", "height", "created_at", "expires_at",
			}).AddRow(
				mustUUID(t, "44444444-4444-4444-8444-444444444444"), userID, "screenshot",
				"staging/orig/x.png", "staging/thumb/x.jpg",
				"image/png", "image/jpeg", int64(2048), int64(512), int32(1920), int32(1080),
				fixedNow, fixedNow.Add(pendingUploadTTL),
			))

		req = httptest.NewRequest(http.MethodPost, "/api/v1/uploads/presign", strings.NewReader(validBody))
		req = req.WithContext(auth.WithUser(req.Context(), linkedUser))
		rec = httptest.NewRecorder()
		h.PresignUploadHandler(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("presign status=%d want 201 (body=%s)", rec.Code, rec.Body.String())
		}
		var resp presignUploadResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode presign: %v", err)
		}
		if resp.UploadID == "" || !strings.Contains(resp.Original.URL, "staging/orig/") || !strings.Contains(resp.Thumbnail.URL, "staging/thumb/") || !strings.HasSuffix(resp.Thumbnail.URL, ".jpg") {
			t.Fatalf("unexpected presign response: %+v", resp)
		}
	})
}

func TestValidateScreenshotMetadataAndMelbourneDate(t *testing.T) {
	now := time.Date(2026, 12, 10, 4, 0, 0, 0, time.UTC)
	int32Ptr := func(v int32) *int32 { return &v }
	strPtr := func(s string) *string { return &s }

	t.Run("defaults dimension to overworld and parses YYYY-MM-DD in Australia/Melbourne", func(t *testing.T) {
		parsed, errMsg := validateScreenshotMetadata(screenshotMetadataInput{
			Title:   "Spawn sunset",
			TakenAt: strPtr("2026-12-10"),
			CoordX:  int32Ptr(-1129),
			CoordY:  int32Ptr(119),
			CoordZ:  int32Ptr(1030),
		}, now)
		if errMsg != "" {
			t.Fatalf("unexpected error: %s", errMsg)
		}
		if !parsed.dimension.Valid || parsed.dimension.String != "overworld" {
			t.Fatalf("dimension = %+v, want overworld", parsed.dimension)
		}
		// 2026-12-10 00:00 AEDT (+11:00) == 2026-12-09 13:00 UTC.
		gotMelb := parsed.takenAt.Time.In(melbourneLocation).Format("2006-01-02")
		if gotMelb != "2026-12-10" {
			t.Fatalf("takenAt in Melbourne = %q, want 2026-12-10", gotMelb)
		}
	})

	t.Run("rejects incomplete coordinate pairs and out-of-range values", func(t *testing.T) {
		cases := []screenshotMetadataInput{
			{Title: "To"},
			{Title: "Missing Z", CoordX: int32Ptr(10)},
			{Title: "Only Y", CoordY: int32Ptr(64)},
			{Title: "Bad dim", Dimension: strPtr("aether")},
			{Title: "Bad X", CoordX: int32Ptr(99999999), CoordZ: int32Ptr(0)},
			{Title: "Bad Y", CoordX: int32Ptr(0), CoordY: int32Ptr(9999), CoordZ: int32Ptr(0)},
			{Title: "Bad date", TakenAt: strPtr("not-a-date")},
		}
		for _, tc := range cases {
			if _, errMsg := validateScreenshotMetadata(tc, now); errMsg == "" {
				t.Fatalf("expected validation error for %+v", tc)
			}
		}
	})
}

func TestUpdateScreenshotMapsConcurrentDeleteTo404(t *testing.T) {
	pool, queries, logger := newMockQueries(t)
	store := newFakeMemoryStore()
	h := NewScreenshotsHandler(queries, nil, store, logger)
	now := time.Date(2026, 12, 10, 4, 0, 0, 0, time.UTC)
	h.now = func() time.Time { return now }

	scID := mustUUID(t, "55555555-5555-4555-8555-555555555551")
	playerID := mustUUID(t, "22222222-2222-4222-8222-222222222222")
	mcID := mustUUID(t, "33333333-3333-4333-8333-333333333333")

	pool.ExpectQuery("GetScreenshotByID").WithArgs(scID).WillReturnRows(
		pgxmock.NewRows([]string{
			"screenshot_id", "uploader_id", "title", "caption", "object_key", "thumb_key",
			"content_type", "size_bytes", "width", "height", "taken_at", "dimension",
			"coord_x", "coord_y", "coord_z", "created_at", "updated_at", "minecraft_id", "username",
		}).AddRow(
			scID, playerID, "Old", "", "screenshots/orig/a.png", "screenshots/thumb/a.webp",
			"image/png", int64(100), int32(100), int32(100), now, nil,
			nil, nil, nil, now, now, mcID, "Spizl",
		),
	)
	pool.ExpectQuery("UpdateScreenshot").
		WithArgs(
			scID, "Updated title", "", pgtype.Timestamptz{Time: now, Valid: true},
			pgtype.Text{}, pgtype.Int4{}, pgtype.Int4{}, pgtype.Int4{}, pgtype.Timestamptz{Time: now, Valid: true},
		).
		WillReturnError(pgx.ErrNoRows)

	req := httptest.NewRequest(http.MethodPatch, "/api/v1/screenshots/"+auth.FormatUUID(scID), strings.NewReader(`{"title":"Updated title"}`))
	req.SetPathValue("id", auth.FormatUUID(scID))
	req = req.WithContext(auth.WithUser(req.Context(), &auth.SessionUser{
		Role:     auth.RoleMember,
		PlayerID: playerID,
	}))
	rec := httptest.NewRecorder()
	h.UpdateScreenshotHandler(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 (body=%s)", rec.Code, rec.Body.String())
	}
}

func TestVerifyPendingUploadRejectsForgedContentAndDeletesObjects(t *testing.T) {
	pool, queries, logger := newMockQueries(t)
	store := newFakeMemoryStore()
	now := time.Date(2026, 12, 10, 4, 0, 0, 0, time.UTC)

	uploadID := mustUUID(t, "55555555-5555-4555-8555-555555555555")
	userID := mustUUID(t, "11111111-1111-4111-8111-111111111111")

	forgedSVG := []byte("<svg onload=alert(1)></svg>")
	store.Put("staging/orig/evil.png", "image/png", forgedSVG)
	store.Put("staging/thumb/evil.webp", "image/webp", sampleWebPBytes)

	pool.ExpectQuery("GetPendingUploadForUser").
		WithArgs(uploadID, userID, UploadPurposeScreenshot).
		WillReturnRows(pgxmock.NewRows([]string{
			"upload_id", "user_id", "purpose", "object_key", "thumb_key",
			"content_type", "thumb_content_type", "size_bytes", "thumb_size_bytes",
			"width", "height", "created_at", "expires_at",
		}).AddRow(
			uploadID, userID, UploadPurposeScreenshot,
			"staging/orig/evil.png", "staging/thumb/evil.webp",
			"image/png", "image/webp", int64(len(forgedSVG)), int64(len(sampleWebPBytes)),
			int32(1920), int32(1080), now.Add(-time.Minute), now.Add(2*time.Minute),
		))

	_, err := prepareAndPromotePendingUpload(
		context.Background(),
		queries,
		store,
		logger,
		userID,
		auth.FormatUUID(uploadID),
		UploadPurposeScreenshot,
		now,
	)
	if err == nil {
		t.Fatalf("expected magic-byte rejection for forged SVG")
	}
	var verifyErr *uploadVerifyError
	if !errors.As(err, &verifyErr) || verifyErr.code != "invalid_image_content" {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, exists := store.objects["staging/orig/evil.png"]; exists {
		t.Fatalf("expected forged original object to be deleted from R2")
	}
	if _, exists := store.objects["staging/thumb/evil.webp"]; exists {
		t.Fatalf("expected sibling thumbnail object to be deleted from R2")
	}
}

func TestCleanupExpiredPendingUploadsUsesGraceWindow(t *testing.T) {
	pool, queries, logger := newMockQueries(t)
	store := newFakeMemoryStore()
	now := time.Date(2026, 12, 10, 4, 30, 0, 0, time.UTC)
	expectedCutoff := now.Add(-sweeperGracePeriod)

	id1 := mustUUID(t, "66666666-6666-4666-8666-666666666661")
	id2 := mustUUID(t, "66666666-6666-4666-8666-666666666662")
	store.Put("staging/orig/old1.png", "image/png", samplePNGBytes)
	store.Put("staging/thumb/old1.webp", "image/webp", sampleWebPBytes)
	store.Put("staging/orig/old2.png", "image/png", samplePNGBytes)
	store.Put("staging/thumb/old2.webp", "image/webp", sampleWebPBytes)
	store.deleteErrKey = "staging/orig/old2.png"

	pool.ExpectQuery("ListExpiredPendingUploads").
		WithArgs(pgtype.Timestamptz{Time: expectedCutoff, Valid: true}, int32(50)).
		WillReturnRows(pgxmock.NewRows([]string{"upload_id", "object_key", "thumb_key", "expires_at"}).
			AddRow(id1, "staging/orig/old1.png", "staging/thumb/old1.webp", expectedCutoff.Add(-time.Minute)).
			AddRow(id2, "staging/orig/old2.png", "staging/thumb/old2.webp", expectedCutoff.Add(-time.Minute)))

	pool.ExpectExec("DeletePendingUploadByID").WithArgs(id1).WillReturnResult(pgxmock.NewResult("DELETE", 1))

	cleaned := CleanupExpiredPendingUploads(context.Background(), queries, store, logger, now, 50)
	if cleaned != 1 {
		t.Fatalf("cleaned = %d, want 1", cleaned)
	}
	if _, exists := store.objects["staging/orig/old1.png"]; exists {
		t.Fatalf("expected old1 original to be deleted")
	}
	if _, exists := store.objects["staging/orig/old2.png"]; !exists {
		t.Fatalf("expected old2 to remain after simulated R2 failure")
	}
}
