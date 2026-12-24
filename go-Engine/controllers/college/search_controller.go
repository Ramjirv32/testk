package college

import (
	"net/http"
	"strconv"
	"strings"

	"gobackend/models"
	collegesvc "gobackend/services/college"
	"gobackend/utils"
)

type collegeSummary struct {
	Name            string `json:"college_name"`
	ShortName       string `json:"short_name,omitempty"`
	Country         string `json:"country"`
	InstitutionType string `json:"institution_type,omitempty"`
	Established     int    `json:"established,omitempty"`
	TotalFiles      int    `json:"total_files"`
	FilesCompleted  int    `json:"files_completed"`
}

// GetAllColleges returns a compact list for pickers; the full documents are
// fetched one at a time from /api/college-statistics.
func GetAllColleges(w http.ResponseWriter, r *http.Request) {
	pageParam := strings.TrimSpace(r.URL.Query().Get("page"))
	limitParam := strings.TrimSpace(r.URL.Query().Get("limit"))
	paginated := pageParam != "" || limitParam != ""

	var (
		colleges []models.CollegeStats
		total    int64
		err      error
		page     = 1
		limit    = 50
	)
	if paginated {
		if n, convErr := strconv.Atoi(pageParam); convErr == nil && n > 0 {
			page = n
		}
		if n, convErr := strconv.Atoi(limitParam); convErr == nil && n > 0 {
			limit = n
		}
		colleges, total, err = collegesvc.GetAllCollegesPage(page, limit)
	} else {
		colleges, err = collegesvc.GetAllColleges()
		total = int64(len(colleges))
	}
	if err != nil {
		utils.RespondServiceUnavailable(w, "GetAllColleges", err)
		return
	}
	out := make([]collegeSummary, 0, len(colleges))
	for _, c := range colleges {
		out = append(out, collegeSummary{
			Name: c.CollegeName, ShortName: c.ShortName, Country: c.Country,
			InstitutionType: c.InstitutionType, Established: c.Established,
			TotalFiles: c.TotalFiles, FilesCompleted: c.FilesCompleted,
		})
	}
	if paginated {
		utils.RespondJSON(w, http.StatusOK, map[string]interface{}{
			"colleges": out,
			"total":    total,
			"page":     page,
			"limit":    limit,
		})
		return
	}
	utils.RespondJSON(w, http.StatusOK, out)
}
