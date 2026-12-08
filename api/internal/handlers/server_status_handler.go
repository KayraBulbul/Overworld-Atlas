package handlers

import (
	"net/http"

	"github.com/KayraBulbul/Overworld-Atlas/api/internal/minecraft"
	"github.com/KayraBulbul/Overworld-Atlas/api/internal/respond"
)

func ServerStatusHandler(cache *minecraft.Cache, address string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		status := cache.Get(r.Context(), address)
		respond.WithJSON(w, http.StatusOK, status)
	}
}
