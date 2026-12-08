// Package middleware configures HTTP middleware.
package middleware

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/httplog/v3"
)

func RequestLogger(logger *slog.Logger) func(http.Handler) http.Handler {
	return httplog.RequestLogger(logger, &httplog.Options{
		Level:         slog.LevelInfo,
		RecoverPanics: true,
		Skip: func(req *http.Request, respStatus int) bool {
			return (req.URL.Path == "/api/v1/health" || req.URL.Path == "/api/v1/ready") &&
				respStatus < http.StatusBadRequest
		},
	})
}
