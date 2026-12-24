package college

import (
	"net/http"
	"strconv"
	"strings"

	collegesvc "gobackend/services/college"
	"gobackend/utils"
)

// GetCollegeSectionHistory — GET /api/college/section-history
// Returns the last N immutable yearly snapshots for a college section.
func GetCollegeSectionHistory(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	collegeName := strings.TrimSpace(q.Get("college_name"))
	if collegeName == "" {
		collegeName = strings.TrimSpace(q.Get("college"))
	}
	if collegeName == "" {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "college_name is required"})
		return
	}
	depth := 3
	if v := q.Get("depth"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			depth = n
		}
	}
	result, err := collegesvc.GetSectionHistory(collegeName, q.Get("country"), q.Get("section"), depth)
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not load college section history"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, result)
}
