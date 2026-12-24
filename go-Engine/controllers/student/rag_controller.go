package student

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"gobackend/models"
	"gobackend/services/rag"
	studentsvc "gobackend/services/student"
	"gobackend/utils"
)

// PostRecommendRAG — POST /api/recommend/rag
//
// Direct access to the semantic recommender for an authenticated student. It
// does not create a survey or consume plan quota; the route is rate limited.
func PostRecommendRAG(w http.ResponseWriter, r *http.Request) {
	id := userID(r)
	if id == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}

	var req struct {
		Country       string   `json:"country"`
		DisciplineIDs []string `json:"discipline_ids"`
		DisciplineID  string   `json:"discipline_id"`
		Intake        string   `json:"intake"`
		Priorities    []string `json:"priorities"`
		Budget        string   `json:"budget"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10)).Decode(&req); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid request body"})
		return
	}

	disciplines := studentsvc.NormalizeDisciplineIDs(req.DisciplineID, req.DisciplineIDs)
	if strings.TrimSpace(req.Country) == "" && len(disciplines) == 0 {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{
			"error": "Tell us a country or at least one field of study.",
		})
		return
	}

	survey := &models.StudentSurvey{
		UserID:          id,
		CountryID:       strings.TrimSpace(req.Country),
		DisciplineIDs:   disciplines,
		IntakeTargeting: strings.TrimSpace(req.Intake),
		Priorities:      req.Priorities,
		RankFilter:      &models.RankFilter{Mode: "ai"},
		Answers:         map[string]map[string]string{},
	}
	if survey.DisciplineIDs != nil {
		survey.DisciplineID = survey.DisciplineIDs[0]
	}
	if budget := strings.TrimSpace(req.Budget); budget != "" {
		survey.Answers["Budget"] = map[string]string{"What is your budget? (Tuition Fees + Living Expense)": budget}
	}
	if scores, err := studentsvc.SurveyTestScores(id); err == nil {
		survey.Scores = scores
	}

	result, _, err := studentsvc.RecommendSurvey(survey)
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "Could not build recommendations right now. Please try again.",
		})
		return
	}
	if result == nil {
		utils.RespondJSON(w, http.StatusOK, map[string]interface{}{
			"tier":         "rules",
			"shortlist":    []models.ShortlistUniversity{},
			"top_colleges": []models.ShortlistUniversity{},
		})
		return
	}

	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{
		"tier":         result.Tier,
		"shortlist":    result.Universities,
		"top_colleges": result.TopColleges,
		"note":         result.Note,
		"chart":        result.Chart,
	})
}

// AdminRAGReindex — POST /api/admin/rag/reindex
func AdminRAGReindex(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Minute)
	defer cancel()

	stats, err := rag.RunSyncNow(ctx)
	if err != nil {
		utils.RespondJSON(w, http.StatusBadGateway, map[string]string{
			"error": "Reindex failed: " + err.Error(),
		})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"ok": true, "stats": stats})
}

// AdminRecommendationRuns — GET /api/admin/rag/runs
//
// Audit trail for the recommender: who asked, which tier answered, how long it
// took. Useful when a student says "the AI gave me a bad list".
func AdminRecommendationRuns(w http.ResponseWriter, r *http.Request) {
	limit := int64(50)
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if v, err := strconv.ParseInt(raw, 10, 64); err == nil {
			limit = v
		}
	}
	runs, err := studentsvc.RecentRecommendationRuns(limit)
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not read recommendation runs"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"runs": runs})
}

// AdminRAGStatus — GET /api/admin/rag/status
func AdminRAGStatus(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	settings := rag.LoadSettings()
	state, err := rag.LoadState(ctx)
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not read index state"})
		return
	}

	coverage, coverageErr := rag.ComputeCoverage(ctx)
	response := map[string]interface{}{
		"configured": settings.Enabled(),
		"reachable":  rag.Ping(ctx, settings),
		"collection": settings.Collection,
		"model":      settings.EmbedModel,
		"dim":        settings.Dim,
		"llm_model":  settings.LLMModel,
		"state":      state,
	}
	if coverageErr == nil {
		// How much of the catalogue can be filtered by field. Untagged colleges
		// are invisible to the semantic prefilter, so imports must not leave
		// this number above zero.
		response["coverage"] = coverage
	}
	utils.RespondJSON(w, http.StatusOK, response)
}
