// Package handlers provides HTTP handler functions for public API endpoints.
package handlers

import (
	"context"
	"net/http"
	"time"

	"github.com/KayraBulbul/Overworld-Atlas/api/internal/respond"
)

const readyPingTimeout = 2 * time.Second

func HealthHandler(w http.ResponseWriter, _ *http.Request) {
	respond.WithJSON(w, http.StatusOK, struct {
		Status string `json:"status"`
	}{Status: "ok"})
}

func ReadyHandler(ping func(context.Context) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if ping == nil {
			respond.WithError(w, http.StatusServiceUnavailable, "database_unavailable", "database is not configured")
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), readyPingTimeout)
		defer cancel()

		if err := ping(ctx); err != nil {
			respond.WithError(w, http.StatusServiceUnavailable, "database_unavailable", "database is not ready")
			return
		}

		respond.WithJSON(w, http.StatusOK, struct {
			Status string `json:"status"`
		}{Status: "ready"})
	}
}
