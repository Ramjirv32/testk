package psychometric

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

func RegisterForPsychometricTest(w http.ResponseWriter, r *http.Request) {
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

	var req models.PsychometricRegistrationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{
			"error": "Invalid request body",
		})
		return
	}

	psychoService := assessmentsvc.NewPsychometricService()
	err = psychoService.RegisterForTest(userID, user.Email, req)
	if err != nil {
		assesshttp.WriteServiceError(w, "psychometric request", err)
		return
	}

	utils.RespondJSON(w, http.StatusOK, map[string]string{
		"message": "Registration submitted successfully. Please wait for admin approval.",
	})
}

func GetPsychometricQuestions(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if userID == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{
			"error": "Unauthorized",
		})
		return
	}

	psychoService := assessmentsvc.NewPsychometricService()

	attemptID := r.URL.Query().Get("attempt_id")
	registration, err := psychoService.GetUserRegistration(userID)
	if attemptID != "" {
		registration, err = psychoService.GetRegistrationByID(userID, attemptID)
	}
	if err != nil || (registration.Status != "approved" && registration.Status != "in_progress") {
		utils.RespondJSON(w, http.StatusForbidden, map[string]string{
			"error": "You must have an approved registration to access the test",
		})
		return
	}

	questions, err := psychoService.GetPsychometricQuestionsForAttempt(userID, registration.ID)
	if err != nil {
		utils.RespondJSON(w, http.StatusForbidden, map[string]string{"error": "Approved attempt required"})
		return
	}
	var attemptState *assessmentsvc.AttemptState
	if r.URL.Query().Get("start") == "1" {
		attemptState, _ = assessmentsvc.StartOrResumeAttempt("psychometric", userID, registration.ID)
	} else {
		attemptState, _ = assessmentsvc.GetAttemptState("psychometric", userID, registration.ID)
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{
		"questions": questions,
		"attempt":   attemptState,
	})
}

func SubmitPsychometricTest(w http.ResponseWriter, r *http.Request) {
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

	var req models.PsychometricSubmitRequest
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
	if err := assessmentsvc.ValidateSubmitWindow("psychometric", userID, req.AttemptID); err != nil {
		assesshttp.WriteValidationError(w, "psychometric submit window", err)
		return
	}
	if err := assessmentsvc.ValidateTabOwnership("psychometric", userID, req.AttemptID, r.URL.Query().Get("tab_id")); err != nil {
		assesshttp.WriteValidationError(w, "psychometric tab ownership", err)
		return
	}

	psychoService := assessmentsvc.NewPsychometricService()
	result, err := psychoService.SubmitTest(userID, user.Email, req)
	if err != nil {
		log.Printf(" Psychometric test submission error: %v", err)
		assesshttp.WriteServiceError(w, "psychometric request", err)
		return
	}

	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{
		"message": "Test submitted successfully",
		"result":  result,
	})
}

func GetPsychometricResult(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if userID == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}
	results, err := assessmentsvc.NewPsychometricService().GetUserResults(userID)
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
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"result": results[0], "results": results, "count": len(results)})
}

func GetPsychometricRegistrations(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if userID == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}
	service := assessmentsvc.NewPsychometricService()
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

func GetPsychometricResults(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if userID == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}
	results, err := assessmentsvc.NewPsychometricService().GetUserResults(userID)
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Unable to load results"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"count": len(results), "results": results})
}

func GetPsychometricHistory(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if userID == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}
	params := utils.ParseHistoryParams(r)
	service := assessmentsvc.NewPsychometricService()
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

func GetAllPsychometricRegistrations(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	p := utils.ParsePageParams(r, 20, 100)

	psychoService := assessmentsvc.NewPsychometricService()
	if p.Paginated {
		registrations, total, err := psychoService.ListAllRegistrationsPaged(status, p.Query, p.Page, p.Limit)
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

	registrations, err := psychoService.GetAllRegistrations(status)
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

func ApprovePsychometricRegistration(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	registrationID := vars["id"]

	email := r.Header.Get("X-User-Email")
	if email == "" {
		email = "admin"
	}

	psychoService := assessmentsvc.NewPsychometricService()
	err := psychoService.ApproveRegistration(registrationID, email)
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

func RejectPsychometricRegistration(w http.ResponseWriter, r *http.Request) {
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

	psychoService := assessmentsvc.NewPsychometricService()
	err := psychoService.RejectRegistration(registrationID, req.Reason)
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

func GetAllPsychometricResults(w http.ResponseWriter, r *http.Request) {
	p := utils.ParsePageParams(r, 20, 100)
	psychoService := assessmentsvc.NewPsychometricService()
	if p.Paginated {
		results, total, err := psychoService.ListAllResultsPaged(p.Query, p.Page, p.Limit)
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
	results, err := psychoService.GetAllResults()
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "Unable to process this request. Please try again.",
		})
		return
	}

	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{
		"results": results,
		"count":   len(results),
	})
}

func GetPsychometricResultDetail(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	resultID := vars["id"]

	psychoService := assessmentsvc.NewPsychometricService()
	result, err := psychoService.GetResultByID(resultID)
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
