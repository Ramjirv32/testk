package testctrl

import (
	"encoding/json"
	"errors"
	"gobackend/controllers/assessment/assesshttp"
	"gobackend/models"
	assessmentsvc "gobackend/services/assessment"
	authsvc "gobackend/services/auth"
	"gobackend/utils"
	"log"
	"net/http"

	"github.com/gorilla/mux"
)

func GetUserTestStatus(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if userID == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{
			"error": "Unauthorized",
		})
		return
	}

	user, err := authsvc.GetUserByID(userID)
	if err != nil {
		utils.RespondJSON(w, http.StatusNotFound, map[string]string{
			"error": "User not found",
		})
		return
	}

	var testType models.TestType
	if authsvc.EffectiveAge(user) >= 18 {

		testType = models.MVTITest
	} else {

		testType = models.CognitiveTest
	}

	completed, _ := assessmentsvc.CheckTestCompletion(userID, testType)

	var result *models.TestResult
	if completed {
		result, _ = assessmentsvc.GetUserTestResult(userID, testType)
	}

	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{
		"test_type": testType,
		"age":       authsvc.EffectiveAge(user),
		"completed": completed,
		"result":    result,
	})
}

func GetAllTestResults(w http.ResponseWriter, r *http.Request) {
	testTypeParam := r.URL.Query().Get("test_type")

	var testType models.TestType
	if testTypeParam == "mvti" || testTypeParam == "mbti" {
		testType = models.MVTITest
	} else if testTypeParam == "cognitive" {
		testType = models.CognitiveTest
	} else {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{
			"error": "Invalid test type. Use 'mvti' (MBTI) or 'cognitive'.",
		})
		return
	}

	p := utils.ParsePageParams(r, 20, 100)
	if p.Paginated {
		results, total, err := assessmentsvc.GetTestResultsPage(testType, p.Query, p.Page, p.Limit)
		if err != nil {
			log.Printf(" Error fetching test results: %v", err)
			utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to fetch test results"})
			return
		}
		utils.RespondJSON(w, http.StatusOK, utils.WithPageMetadata(map[string]interface{}{
			"test_type": testType,
			"count":     len(results),
			"results":   results,
		}, total, p))
		return
	}

	results, err := assessmentsvc.GetAllTestResults(testType)
	if err != nil {
		log.Printf(" Error fetching test results: %v", err)
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "Failed to fetch test results",
		})
		return
	}

	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{
		"test_type": testType,
		"count":     len(results),
		"results":   results,
	})
}
func GetUserTestResults(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if userID == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{
			"error": "Unauthorized",
		})
		return
	}

	user, err := authsvc.GetUserByID(userID)
	if err != nil {
		utils.RespondJSON(w, http.StatusNotFound, map[string]string{
			"error": "User not found",
		})
		return
	}

	var allResults []models.TestResult

	mvtiResult, err := assessmentsvc.GetUserTestResult(userID, models.MVTITest)
	if err == nil && mvtiResult != nil {
		mvtiResult.TestType = models.MVTITest
		allResults = append(allResults, *mvtiResult)
	}

	cognitiveResult, err := assessmentsvc.GetUserTestResult(userID, models.CognitiveTest)
	if err == nil && cognitiveResult != nil {
		cognitiveResult.TestType = models.CognitiveTest
		allResults = append(allResults, *cognitiveResult)
	}

	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{
		"user_id": userID,
		"email":   user.Email,
		"count":   len(allResults),
		"results": allResults,
	})
}

func GetTestResultByID(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	resultID := vars["id"]

	testTypeParam := r.URL.Query().Get("test_type")
	var testType models.TestType
	if testTypeParam == "mvti" || testTypeParam == "mbti" {
		testType = models.MVTITest
	} else if testTypeParam == "cognitive" {
		testType = models.CognitiveTest
	} else {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{
			"error": "Invalid test type. Use 'mvti' (MBTI) or 'cognitive'.",
		})
		return
	}

	result, err := assessmentsvc.GetTestResultByID(resultID, testType)
	if err != nil {
		utils.RespondJSON(w, http.StatusNotFound, map[string]string{
			"error": "Result not found",
		})
		return
	}

	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{
		"result": result,
	})
}

func SaveAttemptProgressHandler(slug string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID := r.Header.Get("X-User-ID")
		if userID == "" {
			utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
			return
		}
		var req struct {
			AttemptID string      `json:"attempt_id"`
			TabID     string      `json:"tab_id"`
			Answers   map[int]int `json:"answers"`
			Flag      string      `json:"flag"`
			TabSwitch bool        `json:"tab_switch"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid request body"})
			return
		}
		attemptID := req.AttemptID
		if attemptID == "" {
			attemptID = r.URL.Query().Get("attempt_id")
		}
		if req.TabID == "" {
			req.TabID = r.URL.Query().Get("tab_id")
		}
		if err := assessmentsvc.SaveAttemptProgress(slug, userID, attemptID, req.TabID, req.Answers, req.Flag, req.TabSwitch); err != nil {
			if errors.Is(err, assessmentsvc.ErrAttemptNotWritable) {
				utils.RespondJSON(w, http.StatusConflict, map[string]string{"error": err.Error(), "code": "attempt_not_writable"})
				return
			}
			assesshttp.WriteServiceError(w, slug+" save progress", err)
			return
		}
		st, _ := assessmentsvc.GetAttemptState(slug, userID, attemptID)
		utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"ok": true, "attempt": st})
	}
}
