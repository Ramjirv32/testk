package cognitive

import (
	"encoding/json"
	"gobackend/controllers/assessment/assesshttp"
	"gobackend/models"
	assessmentsvc "gobackend/services/assessment"
	authsvc "gobackend/services/auth"
	"gobackend/utils"
	"log"
	"net/http"

	"github.com/gorilla/mux"
)

func RegisterForCognitiveTest(w http.ResponseWriter, r *http.Request) {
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

	if authsvc.EffectiveAge(user) >= 18 {
		utils.RespondJSON(w, http.StatusForbidden, map[string]string{
			"error": "You must be under 18 years old to take the Cognitive test",
		})
		return
	}

	var req models.CognitiveTestRegistrationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{
			"error": "Invalid request body",
		})
		return
	}

	cognitiveService := assessmentsvc.NewCognitiveService()
	err = cognitiveService.RegisterForTest(userID, user.Email, req)
	if err != nil {
		assesshttp.WriteServiceError(w, "cognitive request", err)
		return
	}

	utils.RespondJSON(w, http.StatusOK, map[string]string{
		"message": "Registration submitted successfully. Please wait for admin approval.",
	})
}

func GetCognitiveQuestions(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if userID == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{
			"error": "Unauthorized",
		})
		return
	}

	cognitiveService := assessmentsvc.NewCognitiveService()

	attemptID := r.URL.Query().Get("attempt_id")
	registration, err := cognitiveService.GetUserRegistration(userID)
	if attemptID != "" {
		registration, err = cognitiveService.GetRegistrationByID(userID, attemptID)
	}
	if err != nil || (registration.Status != "approved" && registration.Status != "in_progress") {
		utils.RespondJSON(w, http.StatusForbidden, map[string]string{
			"error": "You must have an approved registration to access the test",
		})
		return
	}

	questions, err := cognitiveService.GetCognitiveQuestionsForAttempt(userID, registration.ID)
	if err != nil {
		utils.RespondJSON(w, http.StatusForbidden, map[string]string{"error": "Approved attempt required"})
		return
	}
	var attemptState *assessmentsvc.AttemptState
	if r.URL.Query().Get("start") == "1" {
		attemptState, _ = assessmentsvc.StartOrResumeAttempt("cognitive", userID, registration.ID)
	} else {
		attemptState, _ = assessmentsvc.GetAttemptState("cognitive", userID, registration.ID)
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{
		"questions": questions,
		"attempt":   attemptState,
	})
}

func SubmitCognitiveTest(w http.ResponseWriter, r *http.Request) {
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

	var req models.CognitiveTestSubmitRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{
			"error": "Invalid request body",
		})
		return
	}

	req.UserID = userID
	req.AttemptID = r.URL.Query().Get("attempt_id")

	// Timing rules: the attempt must have been started and still be inside the
	// server deadline, and only the tab holding the exam lock may submit.
	if err := assessmentsvc.ValidateSubmitWindow("cognitive", userID, req.AttemptID); err != nil {
		assesshttp.WriteValidationError(w, "cognitive submit window", err)
		return
	}
	if err := assessmentsvc.ValidateTabOwnership("cognitive", userID, req.AttemptID, r.URL.Query().Get("tab_id")); err != nil {
		assesshttp.WriteValidationError(w, "cognitive tab ownership", err)
		return
	}

	cognitiveService := assessmentsvc.NewCognitiveService()
	result, err := cognitiveService.SubmitTest(userID, user.Email, req)
	if err != nil {
		log.Printf(" Cognitive test submission error: %v", err)
		assesshttp.WriteServiceError(w, "cognitive request", err)
		return
	}

	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{
		"message": "Test submitted successfully",
		"result":  result,
	})
}

// redactCorrectness strips the answer KEY from student-facing results while
// keeping the per-question verdict. Students may re-register after completing
// the test, so exposing correct_option hands them the key for the retake. The
// right/wrong flag is kept so the report can still show which answers were
// missed — that leaks no answer, only a verdict. Admin detail endpoints are
// unaffected.
func redactCorrectness(results []*models.CognitiveTestResult) {
	for _, result := range results {
		if result == nil {
			continue
		}
		result.NormalizeScores()
		for i := range result.Answers {
			result.Answers[i].CorrectOption = -1
		}
	}
}

func GetCognitiveResult(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if userID == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}
	results, err := assessmentsvc.NewCognitiveService().GetUserResults(userID)
	attemptID := r.URL.Query().Get("attempt_id")
	if attemptID == "" {
		attemptID = r.URL.Query().Get("id")
	}
	if attemptID != "" {
		filtered := results[:0]
		for _, result := range results {
			if result.AttemptID == attemptID || result.ID == attemptID {
				filtered = append(filtered, result)
			}
		}
		results = filtered
	}
	if err != nil || len(results) == 0 {
		utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": "No result found"})
		return
	}
	redactCorrectness(results)
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"result": results[0], "results": results, "count": len(results)})
}

func GetCognitiveRegistrations(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if userID == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}
	service := assessmentsvc.NewCognitiveService()
	registrations, err := service.GetUserRegistrations(userID)
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Unable to load registrations"})
		return
	}
	var current interface{} = nil
	if len(registrations) > 0 {
		current = registrations[0]
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"registration": current, "registrations": registrations})
}

func GetCognitiveResults(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if userID == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}
	results, err := assessmentsvc.NewCognitiveService().GetUserResults(userID)
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Unable to load results"})
		return
	}
	redactCorrectness(results)
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"count": len(results), "results": results})
}

func GetCognitiveHistory(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if userID == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}
	params := utils.ParseHistoryParams(r)
	service := assessmentsvc.NewCognitiveService()
	if params.Paginated {
		registrations, total, err := service.GetUserRegistrationsPaged(userID, params.Status, params.Query, params.Page, params.Limit)
		if err != nil {
			utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Unable to load registrations"})
			return
		}
		totalPages := int((total + int64(params.Limit) - 1) / int64(params.Limit))
		utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"registrations": registrations, "total": total, "page": params.Page, "limit": params.Limit, "totalPages": totalPages})
		return
	}
	registrations, err := service.GetUserRegistrations(userID)
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Unable to load registrations"})
		return
	}
	results, err := service.GetUserResults(userID)
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Unable to load results"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"registrations": registrations, "results": results})
}

func GetAllCognitiveRegistrations(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	p := utils.ParsePageParams(r, 20, 100)

	cognitiveService := assessmentsvc.NewCognitiveService()
	if p.Paginated {
		registrations, total, err := cognitiveService.ListAllRegistrationsPaged(status, p.Query, p.Page, p.Limit)
		if err != nil {
			utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to fetch registrations"})
			return
		}
		utils.RespondJSON(w, http.StatusOK, utils.WithPageMetadata(map[string]interface{}{
			"registrations": registrations,
			"count":         len(registrations),
		}, total, p))
		return
	}

	registrations, err := cognitiveService.GetAllRegistrations(status)
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "Failed to fetch registrations",
		})
		return
	}

	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{
		"registrations": registrations,
		"count":         len(registrations),
	})
}

func ApproveCognitiveRegistration(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	registrationID := vars["id"]

	email := r.Header.Get("X-User-Email")
	if email == "" {
		email = "admin"
	}

	cognitiveService := assessmentsvc.NewCognitiveService()
	err := cognitiveService.ApproveRegistration(registrationID, email)
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "Unable to process this request. Please try again.",
		})
		return
	}

	utils.RespondJSON(w, http.StatusOK, map[string]string{
		"message": "Registration approved successfully",
	})
}

func RejectCognitiveRegistration(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	registrationID := vars["id"]

	var req struct {
		Reason string `json:"reason"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{
			"error": "Invalid request body",
		})
		return
	}

	if req.Reason == "" {
		req.Reason = "Not specified"
	}

	cognitiveService := assessmentsvc.NewCognitiveService()
	err := cognitiveService.RejectRegistration(registrationID, req.Reason)
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "Unable to process this request. Please try again.",
		})
		return
	}

	utils.RespondJSON(w, http.StatusOK, map[string]string{
		"message": "Registration rejected successfully",
	})
}

func GetAllCognitiveResults(w http.ResponseWriter, r *http.Request) {
	p := utils.ParsePageParams(r, 20, 100)
	cognitiveService := assessmentsvc.NewCognitiveService()
	if p.Paginated {
		results, total, err := cognitiveService.ListAllResultsPaged(p.Query, p.Page, p.Limit)
		if err != nil {
			utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Unable to process this request. Please try again."})
			return
		}
		utils.RespondJSON(w, http.StatusOK, utils.WithPageMetadata(map[string]interface{}{
			"results": results,
			"count":   len(results),
		}, total, p))
		return
	}
	results, err := cognitiveService.GetAllResults()
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "Unable to process this request. Please try again.",
		})
		return
	}

	for _, result := range results {
		result.NormalizeScores()
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{
		"results": results,
		"count":   len(results),
	})
}

func GetCognitiveResultDetail(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	resultID := vars["id"]

	cognitiveService := assessmentsvc.NewCognitiveService()
	result, err := cognitiveService.GetResultByID(resultID)
	if err != nil {
		utils.RespondJSON(w, http.StatusNotFound, map[string]string{
			"error": "Unable to process this request. Please try again.",
		})
		return
	}

	result.NormalizeScores()
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{
		"result": result,
	})
}
