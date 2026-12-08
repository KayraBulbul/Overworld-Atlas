package handlers

import (
	"log/slog"
	"math"
	"net/http"
	"strconv"

	"github.com/KayraBulbul/Overworld-Atlas/api/internal/respond"
)

const (
	defaultPage     int32 = 1
	defaultPageSize int32 = 12
	maxPageSize     int32 = 50
)

type paginationParams struct {
	page     int32
	pageSize int32
	offset   int32
}

type paginationMeta struct {
	PageNum    uint32 `json:"page"`
	PageSize   uint32 `json:"page_size"`
	TotalItems uint32 `json:"total_items"`
	TotalPages uint32 `json:"total_pages"`
	Previous   bool   `json:"has_previous"`
	Next       bool   `json:"has_next"`
}

func serverError(w http.ResponseWriter, logger *slog.Logger, clientMsg string, err error) {
	logger.Error(clientMsg, "error", err)
	respond.WithError(w, http.StatusInternalServerError, "database_error", clientMsg)
}

func parsePagination(r *http.Request) (paginationParams, string) {
	params := paginationParams{
		page:     defaultPage,
		pageSize: defaultPageSize,
	}

	query := r.URL.Query()

	if query.Has("page_size") {
		val, err := strconv.Atoi(query.Get("page_size"))
		if err != nil {
			return params, "page_size must be an integer"
		}
		if val > int(maxPageSize) {
			return params, "page size is too large (must be 50 or less)"
		}
		if val < 1 {
			return params, "page size must be at least 1"
		}
		params.pageSize = int32(val)
	}

	if query.Has("page") {
		page, err := strconv.ParseInt(query.Get("page"), 10, 64)
		if err != nil {
			return params, "page must be an integer"
		}
		if page < 1 {
			return params, "page must be at least 1"
		}
		if (page - 1) > int64(math.MaxInt32)/int64(params.pageSize) {
			return params, "page is too large"
		}
		params.page = int32(page)
		params.offset = int32(page-1) * params.pageSize
	}

	return params, ""
}

func buildPaginationMeta(params paginationParams, totalItems int64) paginationMeta {
	var totalPages uint32
	if totalItems > 0 {
		totalPages = uint32((totalItems + int64(params.pageSize) - 1) / int64(params.pageSize))
	}
	page := uint32(params.page)

	return paginationMeta{
		PageNum:    page,
		PageSize:   uint32(params.pageSize),
		TotalItems: uint32(totalItems),
		TotalPages: totalPages,
		Previous:   page > 1,
		Next:       page < totalPages,
	}
}
