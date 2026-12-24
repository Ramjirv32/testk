package student

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"gobackend/models"
	studentsvc "gobackend/services/student"
	"gobackend/utils"
)

// SubmitSurvey — POST /api/survey
func SubmitSurvey(w http.ResponseWriter, r *http.Request) {
	id := userID(r)
	if id == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}

	var req models.SurveySubmitRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid request body"})
		return
	}

	survey, err := studentsvc.SubmitSurvey(id, req)
	if err != nil {
		switch {
		case errors.Is(err, studentsvc.ErrCountryRequired),
			errors.Is(err, studentsvc.ErrDisciplineRequired),
			errors.Is(err, studentsvc.ErrIntakeRequired),
			errors.Is(err, studentsvc.ErrNoPriorities):
			utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		case errors.Is(err, studentsvc.ErrSurveyLimit):
			utils.RespondJSON(w, http.StatusForbidden, map[string]string{
				"error": err.Error(),
				"code":  "survey_limit_reached",
			})
		default:
			utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not save the survey"})
		}
		return
	}

	// AI ranking is the default for every survey; the rule engine remains the
	// internal fallback when the recommender is unavailable. `use_ai` is kept
	// for older clients that still send an explicit tier.
	var result *studentsvc.ShortlistResult
	if req.UseAI || (survey.RankFilter != nil && survey.RankFilter.Mode == "ai") {
		var stored *models.StoredRecommendation
		result, stored, err = studentsvc.RecommendSurvey(survey)
		if err != nil {
			log.Printf(" AI recommendation failed for survey %s: %v", survey.ID, err)
			result, err = studentsvc.ShortlistForSurvey(survey)
		} else if stored != nil {
			survey.Recommendation = stored
			if saveErr := studentsvc.SaveRecommendation(survey.ID, survey.UserID, stored); saveErr != nil {
				log.Printf(" could not store recommendation for survey %s: %v", survey.ID, saveErr)
			}
		}
	} else {
		result, err = studentsvc.ShortlistForSurvey(survey)
	}

	shortlist := []models.ShortlistUniversity{}
	var chart *models.DashboardChart
	rankNote := ""
	rankApplied := ""
	tier := "rules"
	note := ""
	topColleges := []models.ShortlistUniversity{}
	highlights := []models.CollegeHighlight{}
	highlightsFor := ""
	shortlistIncomplete := false
	if err != nil {
		// The survey itself is saved, but claiming success with an empty
		// shortlist would look like "no universities match you" — say matching failed.
		log.Printf(" shortlist generation failed for survey %s: %v", survey.ID, err)
		shortlistIncomplete = true
	} else if result != nil {
		shortlist = result.Universities
		chart = result.Chart
		rankNote = result.RankNote
		rankApplied = result.RankApplied
		if result.Tier != "" {
			tier = result.Tier
		}
		note = result.Note
		topColleges = result.TopColleges
		highlights = result.Highlights
		highlightsFor = result.HighlightsFor
	}

	response := map[string]interface{}{
		"survey":         survey,
		"shortlist":      shortlist,
		"top_colleges":   topColleges,
		"chart":          chart,
		"rank_note":      rankNote,
		"rank_applied":   rankApplied,
		"tier":           tier,
		"note":           note,
		"highlights":     highlights,
		"highlights_for": highlightsFor,
	}
	if shortlistIncomplete {
		response["message"] = "Survey submitted, but we could not generate your university matches right now. Please check back in a few minutes."
		response["shortlist_incomplete"] = true
	} else {
		response["message"] = "Survey submitted successfully"
	}

	utils.RespondJSON(w, http.StatusCreated, response)
}

// GetSurveyTestScores — GET /api/survey/test-scores
//
// Returns the GRE/IELTS results the survey's score step shows. Scores are read
// from the TRU Achievable database by the student's email; the client never
// supplies them.
func GetSurveyTestScores(w http.ResponseWriter, r *http.Request) {
	id := userID(r)
	if id == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}

	scores, err := studentsvc.SurveyTestScores(id)
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not load your test scores"})
		return
	}

	hasScores := scores != nil && scores.HasAny()
	response := map[string]interface{}{
		"scores":     scores,
		"has_scores": hasScores,
	}
	if scores != nil {
		response["gre_guidance"] = studentsvc.GREGuidance(scores.GRE)
	}
	utils.RespondJSON(w, http.StatusOK, response)
}

// GetSurveyMeta — GET /api/survey/meta
func GetSurveyMeta(w http.ResponseWriter, r *http.Request) {
	meta, err := studentsvc.GetSurveyMeta()
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not load countries and disciplines"})
		return
	}

	limit, used, triesLeft := studentsvc.SurveyAllowance(userID(r))
	// The saved academic block lets the wizard prefill level/GPA instead of
	// asking the same questions on every survey.
	academic := studentsvc.AcademicDefaults(userID(r))
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{
		"countries":           meta.Countries,
		"disciplines":         meta.Disciplines,
		"find_your_fit_limit": limit,
		"surveys_used":        used,
		"tries_left":          triesLeft,
		"academic":            academic,
	})
}

// GetLatestSurvey — GET /api/survey/latest
func GetLatestSurvey(w http.ResponseWriter, r *http.Request) {
	id := userID(r)
	if id == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}

	survey, err := studentsvc.LatestSurvey(id)
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not load the latest survey"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"survey": survey})
}

// GetShortlist — GET /api/survey/shortlist
func GetShortlist(w http.ResponseWriter, r *http.Request) {
	id := userID(r)
	if id == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}

	survey, err := studentsvc.LatestSurvey(id)
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not load the latest survey"})
		return
	}
	if survey == nil {
		utils.RespondJSON(w, http.StatusOK, map[string]interface{}{
			"shortlist": []models.ShortlistUniversity{},
			"chart":     nil,
		})
		return
	}

	shortlist, chart, err := studentsvc.ShortlistFor(&models.StudentSurvey{
		CountryID:      survey.CountryID,
		DisciplineID:   survey.DisciplineID,
		DisciplineIDs:  survey.DisciplineIDs,
		RankFilter:     survey.RankFilter,
		Answers:        survey.Answers,
		Scores:         survey.Scores,
		Recommendation: survey.Recommendation,
	})
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not build the shortlist"})
		return
	}

	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{
		"shortlist": shortlist,
		"chart":     chart,
	})
}
