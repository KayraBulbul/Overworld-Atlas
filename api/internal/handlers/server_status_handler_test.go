package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/KayraBulbul/Overworld-Atlas/api/internal/minecraft"
)

func TestServerStatusHandlerResponses(t *testing.T) {
	online := 2
	maxPlayers := 20
	sampleAvail := true
	version := "1.21"
	protocol := 767
	checkedAt := time.Date(2026, time.August, 1, 3, 0, 0, 0, time.UTC)

	tests := []struct {
		name      string
		status    minecraft.Status
		wantState minecraft.State
		wantCount *int
	}{
		{
			name:      "offline",
			status:    minecraft.Status{State: minecraft.StateOffline, CheckedAt: checkedAt},
			wantState: minecraft.StateOffline,
		},
		{
			name:      "unavailable",
			status:    minecraft.Status{State: minecraft.StateUnavailable, CheckedAt: checkedAt},
			wantState: minecraft.StateUnavailable,
		},
		{
			name: "online with player sample",
			status: minecraft.Status{
				State:                 minecraft.StateOnline,
				OnlinePlayers:         &online,
				MaxPlayers:            &maxPlayers,
				PlayerSampleAvailable: &sampleAvail,
				Players:               []minecraft.Player{{Username: "MagicGN", UUID: "uuid-one"}},
				Version:               &version,
				ProtocolVersion:       &protocol,
				CheckedAt:             checkedAt,
			},
			wantState: minecraft.StateOnline,
			wantCount: &online,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cache := minecraft.NewCache(time.Minute, func(context.Context, string) minecraft.Status {
				return tc.status
			})
			handler := ServerStatusHandler(cache, "localhost:25565")

			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/api/v1/server/status", nil)
			handler.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
			}

			var got minecraft.Status
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if got.State != tc.wantState {
				t.Fatalf("state = %q, want %q", got.State, tc.wantState)
			}
			if tc.wantCount == nil && got.OnlinePlayers != nil {
				t.Fatalf("online_players = %v, want nil", got.OnlinePlayers)
			}
			if tc.wantCount != nil {
				if got.OnlinePlayers == nil || *got.OnlinePlayers != *tc.wantCount {
					t.Fatalf("online_players = %v, want %d", got.OnlinePlayers, *tc.wantCount)
				}
				body := rec.Body.String()
				if !strings.Contains(body, `"username":"MagicGN"`) || !strings.Contains(body, `"uuid":"uuid-one"`) {
					t.Fatalf("expected lowercase player JSON keys, got: %s", body)
				}
			}
		})
	}
}
