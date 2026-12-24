package student

import (
	"encoding/json"
	"errors"
	"net/http"

	"gobackend/models"
	studentsvc "gobackend/services/student"
	"gobackend/utils"

	"github.com/gorilla/mux"
)

// GetSurveyHistory — GET /api/survey/history
func GetSurveyHistory(w http.ResponseWriter, r *http.Request) {
	id := userID(r)
	if id == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}
	// Pagination + search + filters are handled by the database so the table
	// stays fast once a student has hundreds of surveys.
	query := studentsvc.ParseListQuery(r.URL.Query())
	rows, total, err := studentsvc.SurveyHistoryPaged(id, query)
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not load survey history"})
		return
	}
	response := map[string]interface{}{
		"surveys":   rows,
		"total":     total,
		"page":      query.Page,
		"page_size": query.PageSize,
		"pages":     pagesOf(total, query.PageSize),
	}
	// Filter choices come from this student's own rows, so old surveys that
	// reference a country no longer in the catalogue stay selectable.
	if filters, err := studentsvc.SurveyFilterOptions(id); err == nil {
		response["filters"] = filters
	}
	utils.RespondJSON(w, http.StatusOK, response)
}

// GetSurveyDetail — GET /api/survey/{id}
func GetSurveyDetail(w http.ResponseWriter, r *http.Request) {
	id := userID(r)
	if id == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}
	// SurveyDetail now returns the rendered view (country + discipline names),
	// which the detail page and the dashboard switcher both display.
	survey, result, rating, err := studentsvc.SurveyDetail(id, mux.Vars(r)["id"])
	if err != nil {
		if errors.Is(err, studentsvc.ErrSurveyNotFound) {
			utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
			return
		}
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not load the survey"})
		return
	}
	response := map[string]interface{}{
		"survey":         survey,
		"shortlist":      []models.ShortlistUniversity{},
		"top_colleges":   []models.ShortlistUniversity{},
		"glances":        []models.CollegeGlance{},
		"chart":          nil,
		"rank_note":      "",
		"tier":           "rules",
		"note":           "",
		"highlights":     []models.CollegeHighlight{},
		"highlights_for": "",
		"rating":         rating,
	}
	if result != nil {
		response["shortlist"] = result.Universities
		response["top_colleges"] = result.TopColleges
		response["glances"] = result.Glances
		response["chart"] = result.Chart
		response["rank_note"] = result.RankNote
		response["note"] = result.Note
		response["highlights"] = result.Highlights
		response["highlights_for"] = result.HighlightsFor
		if result.Tier != "" {
			response["tier"] = result.Tier
		}
	}
	utils.RespondJSON(w, http.StatusOK, response)
}

// RateSurvey — POST /api/survey/{id}/rating
func RateSurvey(w http.ResponseWriter, r *http.Request) {
	id := userID(r)
	if id == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}
	var req struct {
		Rating  int    `json:"rating"`
		Comment string `json:"comment"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid request body"})
		return
	}
	row, err := studentsvc.RateSurvey(id, mux.Vars(r)["id"], req.Rating, req.Comment)
	if err != nil {
		switch {
		case errors.Is(err, studentsvc.ErrSurveyRating):
			utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		case errors.Is(err, studentsvc.ErrSurveyNotFound):
			utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		default:
			utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not save your rating"})
		}
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"message": "Thanks for rating this survey.", "rating": row})
}

// pagesOf is ceil(total/size), never below 1.
func pagesOf(total int64, size int) int {
	if size <= 0 {
		size = studentsvc.DefaultPageSize
	}
	pages := int((total + int64(size) - 1) / int64(size))
	if pages < 1 {
		pages = 1
	}
	return pages
}
