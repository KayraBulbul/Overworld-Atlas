// Package respond contains JSON response utility functions.
package respond

import (
	"encoding/json"
	"log/slog"
	"net/http"
)

var marshalFallbackBody = []byte(`{"error":{"code":"internal_error","message":"Internal server error"}}`)

type errorResponse struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func WithJSON(w http.ResponseWriter, code int, payload any) {
	data, err := json.Marshal(payload)
	if err != nil {
		slog.Error("error marshalling JSON response", "error", err)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write(marshalFallbackBody)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)

	if _, err = w.Write(data); err != nil {
		slog.Error("error writing JSON response", "error", err)
	}
}

func WithError(w http.ResponseWriter, status int, code string, msg string) {
	payload := errorResponse{}
	payload.Error.Code = code
	payload.Error.Message = msg

	WithJSON(w, status, payload)
}
