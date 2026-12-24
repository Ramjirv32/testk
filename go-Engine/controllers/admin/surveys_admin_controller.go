package admin

import (
	"errors"
	"net/http"
	"time"

	studentsvc "gobackend/services/student"
	"gobackend/utils"

	"github.com/gorilla/mux"
)

// AdminListSurveys — GET /api/admin/surveys?q=&country=&discipline=&intake=&year=&from=&to=&facets=1
func AdminListSurveys(w http.ResponseWriter, r *http.Request) {
	p := utils.ParsePageParams(r, 20, 100)
	q := r.URL.Query()
	f := studentsvc.AdminSurveyFilters{
		Query:      p.Query,
		Country:    q.Get("country"),
		Discipline: q.Get("discipline"),
		Intake:     q.Get("intake"),
		Year:       q.Get("year"),
		From:       q.Get("from"),
		To:         q.Get("to"),
	}
	rows, total, err := studentsvc.AdminListSurveys(f, p.Page, p.Limit)
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to fetch surveys"})
		return
	}
	payload := map[string]interface{}{
		"count":   len(rows),
		"surveys": rows,
	}
	if q.Get("facets") == "1" {
		if facets, ferr := studentsvc.AdminSurveyFacets(); ferr == nil {
			payload["facets"] = facets
		}
	}
	utils.RespondJSON(w, http.StatusOK, utils.WithPageMetadata(payload, total, p))
}

// AdminGetSurvey — GET /api/admin/surveys/{id}
func AdminGetSurvey(w http.ResponseWriter, r *http.Request) {
	detail, err := studentsvc.AdminSurveyDetail(mux.Vars(r)["id"])
	if err != nil {
		if errors.Is(err, studentsvc.ErrSurveyAdminNotFound) {
			utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
			return
		}
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to fetch the survey"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, detail)
}

// AdminListCareerSurveys — GET /api/admin/career-surveys?q=&status=&page=&limit=
func AdminListCareerSurveys(w http.ResponseWriter, r *http.Request) {
	p := utils.ParsePageParams(r, 20, 100)
	rows, total, err := studentsvc.AdminListCareerSurveys(p.Query, r.URL.Query().Get("status"), p.Page, p.Limit)
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to fetch career surveys"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, utils.WithPageMetadata(map[string]interface{}{
		"count":          len(rows),
		"career_surveys": rows,
	}, total, p))
}

// AdminGetCareerSurvey — GET /api/admin/career-surveys/{id}
func AdminGetCareerSurvey(w http.ResponseWriter, r *http.Request) {
	detail, err := studentsvc.AdminCareerSurveyDetail(mux.Vars(r)["id"])
	if err != nil {
		if errors.Is(err, studentsvc.ErrSurveyAdminNotFound) {
			utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
			return
		}
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to fetch the career survey"})
		return
	}
	// Opening a response marks it read so the admin list can filter unread.
	if err := studentsvc.MarkCareerSurveyViewed(mux.Vars(r)["id"], r.Header.Get("X-User-Email")); err == nil {
		detail["viewed_at"] = time.Now().UTC()
	}
	utils.RespondJSON(w, http.StatusOK, detail)
}
