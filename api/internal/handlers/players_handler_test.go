package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	database "github.com/KayraBulbul/Overworld-Atlas/api/internal/database/generated"
	"github.com/jackc/pgx/v5"
	"github.com/pashagolub/pgxmock/v4"
)

func newMockQueries(t *testing.T) (pgxmock.PgxPoolIface, *database.Queries, *slog.Logger) {
	t.Helper()
	pool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("create pgx mock: %v", err)
	}
	t.Cleanup(func() {
		if err := pool.ExpectationsWereMet(); err != nil {
			t.Errorf("unmet db expectations: %v", err)
		}
	})
	return pool, database.New(pool), slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestPlayersPageHandler(t *testing.T) {
	t.Run("returns paginated players with search and no internal IDs", func(t *testing.T) {
		pool, queries, logger := newMockQueries(t)
		h := NewPlayerHandler(queries, logger)

		rows := pgxmock.NewRows([]string{"minecraft_id", "username"}).
			AddRow("11111111-1111-1111-1111-111111111111", "MagicGN")
		pool.ExpectQuery("ListPlayersPage").WithArgs(int32(12), int32(0), "magic").WillReturnRows(rows)
		pool.ExpectQuery("CountPlayers").WithArgs("magic").WillReturnRows(pgxmock.NewRows([]string{"count"}).AddRow(int64(1)))

		rec := httptest.NewRecorder()
		h.GetPlayersPageHandler(rec, httptest.NewRequest(http.MethodGet, "/api/v1/players?search=%20magic%20", nil))

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		raw := rec.Body.String()
		if strings.Contains(raw, "player_id") || strings.Contains(raw, "created_at") {
			t.Fatalf("leaked internal fields: %s", raw)
		}
		var body struct {
			Players []Player `json:"players"`
			paginationMeta
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if len(body.Players) != 1 || body.Players[0].Username != "MagicGN" || body.TotalItems != 1 {
			t.Fatalf("unexpected body: %+v", body)
		}
	})

	t.Run("rejects invalid pagination", func(t *testing.T) {
		_, queries, logger := newMockQueries(t)
		h := NewPlayerHandler(queries, logger)

		rec := httptest.NewRecorder()
		h.GetPlayersPageHandler(rec, httptest.NewRequest(http.MethodGet, "/api/v1/players?page=0", nil))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", rec.Code)
		}
	})

	t.Run("maps database errors to 500 without leaking details", func(t *testing.T) {
		pool, queries, logger := newMockQueries(t)
		h := NewPlayerHandler(queries, logger)

		pool.ExpectQuery("ListPlayersPage").WithArgs(int32(12), int32(0), "").WillReturnError(errors.New("secret connection string"))

		rec := httptest.NewRecorder()
		h.GetPlayersPageHandler(rec, httptest.NewRequest(http.MethodGet, "/api/v1/players", nil))
		if rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "secret") {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
	})
}

func TestPlayerByUsernameHandler(t *testing.T) {
	t.Run("returns 200 for existing player", func(t *testing.T) {
		pool, queries, logger := newMockQueries(t)
		h := NewPlayerHandler(queries, logger)

		rows := pgxmock.NewRows([]string{"minecraft_id", "username"}).
			AddRow("11111111-1111-1111-1111-111111111111", "MagicGN")
		pool.ExpectQuery("GetPlayerByUsername").WithArgs("MagicGN").WillReturnRows(rows)

		req := httptest.NewRequest(http.MethodGet, "/api/v1/players/MagicGN", nil)
		req.SetPathValue("username", "MagicGN")
		rec := httptest.NewRecorder()
		h.GetPlayerByUsernameHandler(rec, req)

		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"MagicGN"`) {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("returns 404 when not found and 500 on db error", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			err  error
			want int
		}{
			{"not found", pgx.ErrNoRows, http.StatusNotFound},
			{"db error", errors.New("boom"), http.StatusInternalServerError},
		} {
			t.Run(tc.name, func(t *testing.T) {
				pool, queries, logger := newMockQueries(t)
				h := NewPlayerHandler(queries, logger)
				pool.ExpectQuery("GetPlayerByUsername").WithArgs("ghost").WillReturnError(tc.err)

				req := httptest.NewRequest(http.MethodGet, "/api/v1/players/ghost", nil)
				req.SetPathValue("username", "ghost")
				rec := httptest.NewRecorder()
				h.GetPlayerByUsernameHandler(rec, req)

				if rec.Code != tc.want {
					t.Fatalf("status = %d, want %d", rec.Code, tc.want)
				}
			})
		}
	})
}
