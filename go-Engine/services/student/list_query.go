package studentsvc

import (
	"strconv"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson"
)

// ListQuery is the shared shape of the student list filters. Both the survey
// history and the enquiry list parse the same query parameters, so the two
// screens behave identically.
type ListQuery struct {
	Page     int
	PageSize int
	Q        string
	From     time.Time
	To       time.Time
	// Survey-specific
	Country    string
	Discipline string
	Ranking    string
	Intake     string
	// Enquiry-specific
	Status string
}

// PageSize default and ceiling. Twenty keeps the tables readable and the
// payload small.
const (
	DefaultPageSize = 20
	MaxPageSize     = 100
)

// ParseListQuery reads the common parameters and clamps them.
func ParseListQuery(values map[string][]string) ListQuery {
	get := func(key string) string {
		if v, ok := values[key]; ok && len(v) > 0 {
			return strings.TrimSpace(v[0])
		}
		return ""
	}
	intVal := func(key string, fallback int) int {
		if raw := get(key); raw != "" {
			if n, err := strconv.Atoi(raw); err == nil {
				return n
			}
		}
		return fallback
	}

	q := ListQuery{
		Page:       intVal("page", 1),
		PageSize:   intVal("page_size", DefaultPageSize),
		Q:          get("q"),
		Country:    get("country"),
		Discipline: get("discipline"),
		Ranking:    get("ranking"),
		Intake:     get("intake"),
		Status:     get("status"),
	}
	if q.Page < 1 {
		q.Page = 1
	}
	if q.PageSize < 1 {
		q.PageSize = DefaultPageSize
	}
	if q.PageSize > MaxPageSize {
		q.PageSize = MaxPageSize
	}
	// Dates arrive as YYYY-MM-DD. `to` is inclusive, so it covers the whole day.
	if raw := get("from"); raw != "" {
		if t, err := time.Parse("2006-01-02", raw); err == nil {
			q.From = t
		}
	}
	if raw := get("to"); raw != "" {
		if t, err := time.Parse("2006-01-02", raw); err == nil {
			q.To = t.Add(24 * time.Hour)
		}
	}
	return q
}

// Skip is the offset for this page.
func (q ListQuery) Skip() int64 { return int64((q.Page - 1) * q.PageSize) }

// createdAtClause applies the date range to a created_at field.
func (q ListQuery) createdAtClause() bson.M {
	clause := bson.M{}
	if !q.From.IsZero() {
		clause["$gte"] = q.From
	}
	if !q.To.IsZero() {
		clause["$lt"] = q.To
	}
	if len(clause) == 0 {
		return nil
	}
	return clause
}

// contains is the case-insensitive keyword matcher.
func contains(q string) bson.M {
	return bson.M{"$regex": regexpQuote(q), "$options": "i"}
}
