package utils

import (
	"net/http"
	"strconv"
	"strings"
)

// PageParams carries the optional page/limit/q query parameters used by the
// admin list endpoints. Pagination stays opt-in (like the assessment history
// endpoints) so any caller that does not send `page`/`limit` keeps receiving
// the full list unchanged.
type PageParams struct {
	Page      int
	Limit     int
	Paginated bool
	Query     string
}

// ParsePageParams reads ?page, ?limit and ?q from the request. Limits are
// clamped so a single request can never ask for the whole table at once.
func ParsePageParams(r *http.Request, defaultLimit, maxLimit int) PageParams {
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	limit, _ := strconv.Atoi(q.Get("limit"))
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = defaultLimit
	}
	if maxLimit > 0 && limit > maxLimit {
		limit = maxLimit
	}
	return PageParams{
		Page:      page,
		Limit:     limit,
		Paginated: q.Has("page") || q.Has("limit"),
		Query:     strings.TrimSpace(q.Get("q")),
	}
}

// TotalPages is the number of pages needed for total records at limit/page.
func TotalPages(total int64, limit int) int {
	if limit <= 0 || total <= 0 {
		return 0
	}
	return int((total + int64(limit) - 1) / int64(limit))
}

// WithPageMetadata merges the pagination fields into an existing response so
// each endpoint can keep its legacy key (students/payments/registrations/...).
func WithPageMetadata(payload map[string]interface{}, total int64, p PageParams) map[string]interface{} {
	payload["total"] = total
	payload["page"] = p.Page
	payload["limit"] = p.Limit
	payload["totalPages"] = TotalPages(total, p.Limit)
	return payload
}
