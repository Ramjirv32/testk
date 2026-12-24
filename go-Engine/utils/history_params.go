package utils

import (
	"net/http"
	"strconv"
	"strings"
)

// HistoryParams are the optional query parameters for the assessment history
// endpoints (registration table filters + pagination).
type HistoryParams struct {
	Status    string
	Query     string
	Page      int
	Limit     int
	Paginated bool
}

// ParseHistoryParams reads status/q/page/limit. Pagination is only applied
// when the caller asks for it (page or limit present), so existing callers that
// request the full list keep working unchanged.
func ParseHistoryParams(r *http.Request) HistoryParams {
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	limit, _ := strconv.Atoi(q.Get("limit"))
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 10
	}
	if limit > 50 {
		limit = 50
	}
	return HistoryParams{
		Status:    strings.ToLower(strings.TrimSpace(q.Get("status"))),
		Query:     strings.TrimSpace(q.Get("q")),
		Page:      page,
		Limit:     limit,
		Paginated: q.Has("page") || q.Has("limit"),
	}
}
