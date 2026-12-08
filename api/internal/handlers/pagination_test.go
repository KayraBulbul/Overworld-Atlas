package handlers

import (
	"math"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

func TestParsePagination(t *testing.T) {
	overflowPage := strconv.FormatInt(int64(math.MaxInt32)/int64(defaultPageSize)+2, 10)

	tests := []struct {
		name       string
		query      string
		wantPage   int32
		wantSize   int32
		wantOffset int32
		wantErr    bool
	}{
		{"defaults", "", 1, 12, 0, false},
		{"valid custom", "?page=3&page_size=20", 3, 20, 40, false},
		{"max page_size", "?page=1&page_size=50", 1, 50, 0, false},
		{"page_size zero", "?page_size=0", 0, 0, 0, true},
		{"page_size negative", "?page_size=-1", 0, 0, 0, true},
		{"page_size over max", "?page_size=51", 0, 0, 0, true},
		{"page_size non-integer", "?page_size=abc", 0, 0, 0, true},
		{"page zero", "?page=0", 0, 0, 0, true},
		{"page non-integer", "?page=abc", 0, 0, 0, true},
		{"page int32 offset overflow", "?page=" + overflowPage, 0, 0, 0, true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/items"+tc.query, nil)
			got, errMsg := parsePagination(req)
			if tc.wantErr {
				if errMsg == "" {
					t.Fatalf("expected error for %q, got none", tc.query)
				}
				return
			}
			if errMsg != "" {
				t.Fatalf("unexpected error %q for %q", errMsg, tc.query)
			}
			if got.page != tc.wantPage || got.pageSize != tc.wantSize || got.offset != tc.wantOffset {
				t.Fatalf("got %+v, want page=%d size=%d offset=%d", got, tc.wantPage, tc.wantSize, tc.wantOffset)
			}
		})
	}
}

func TestBuildPaginationMeta(t *testing.T) {
	tests := []struct {
		name      string
		params    paginationParams
		total     int64
		wantPages uint32
		wantPrev  bool
		wantNext  bool
	}{
		{"empty", paginationParams{page: 1, pageSize: 12}, 0, 0, false, false},
		{"first of two", paginationParams{page: 1, pageSize: 12}, 13, 2, false, true},
		{"last of two", paginationParams{page: 2, pageSize: 12}, 24, 2, true, false},
		{"out of range", paginationParams{page: 5, pageSize: 12}, 24, 2, true, false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			meta := buildPaginationMeta(tc.params, tc.total)
			if meta.TotalPages != tc.wantPages || meta.Previous != tc.wantPrev || meta.Next != tc.wantNext {
				t.Fatalf("meta = %+v, want pages=%d prev=%v next=%v", meta, tc.wantPages, tc.wantPrev, tc.wantNext)
			}
		})
	}
}
