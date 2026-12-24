package pescio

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

func RegisterForPESCIOTest(w http.ResponseWriter, r *http.Request) {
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

	pescioService := assessmentsvc.NewPESCIOService()
	err = pescioService.RegisterForTest(userID, user.Email)
	if err != nil {
		assesshttp.WriteServiceError(w, "pescio request", err)
		return
	}

	utils.RespondJSON(w, http.StatusOK, map[string]string{
		"message": "Registration submitted successfully. Please wait for admin approval.",
	})
}

func GetPESCIOQuestions(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if userID == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{
			"error": "Unauthorized",
		})
		return
	}

	pescioService := assessmentsvc.NewPESCIOService()

	attemptID := r.URL.Query().Get("attempt_id")
	registration, err := pescioService.GetUserRegistration(userID)
	if attemptID != "" {
		registration, err = pescioService.GetRegistrationByID(userID, attemptID)
	}
	if err != nil || (registration.Status != "approved" && registration.Status != "in_progress") {
		utils.RespondJSON(w, http.StatusForbidden, map[string]string{
			"error": "You must have an approved registration to access the test",
		})
		return
	}

	questions, err := pescioService.GetPESCIOQuestionsForAttempt(userID, registration.ID)
	if err != nil {
		utils.RespondJSON(w, http.StatusForbidden, map[string]string{"error": "Approved attempt required"})
		return
	}
	var attemptState *assessmentsvc.AttemptState
	if r.URL.Query().Get("start") == "1" {
		attemptState, _ = assessmentsvc.StartOrResumeAttempt("pescio", userID, registration.ID)
	} else {
		attemptState, _ = assessmentsvc.GetAttemptState("pescio", userID, registration.ID)
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{
		"questions": questions,
		"attempt":   attemptState,
	})
}

func SubmitPESCIOTest(w http.ResponseWriter, r *http.Request) {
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

	var req models.PescioTestSubmitRequest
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
	if err := assessmentsvc.ValidateSubmitWindow("pescio", userID, req.AttemptID); err != nil {
		assesshttp.WriteValidationError(w, "pescio submit window", err)
		return
	}
	if err := assessmentsvc.ValidateTabOwnership("pescio", userID, req.AttemptID, r.URL.Query().Get("tab_id")); err != nil {
		assesshttp.WriteValidationError(w, "pescio tab ownership", err)
		return
	}

	pescioService := assessmentsvc.NewPESCIOService()
	result, err := pescioService.SubmitTest(userID, user.Email, req)
	if err != nil {
		log.Printf(" PESCIO test submission error: %v", err)
		assesshttp.WriteServiceError(w, "pescio request", err)
		return
	}

	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{
		"message": "Test submitted successfully",
		"result":  result,
	})
}

func GetPESCIOResult(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if userID == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}
	results, err := assessmentsvc.NewPESCIOService().GetUserResults(userID)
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

func GetPESCIORegistrations(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if userID == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}
	service := assessmentsvc.NewPESCIOService()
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

func GetPESCIOResults(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if userID == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}
	results, err := assessmentsvc.NewPESCIOService().GetUserResults(userID)
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Unable to load results"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"count": len(results), "results": results})
}

func GetPESCIOHistory(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if userID == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}
	params := utils.ParseHistoryParams(r)
	service := assessmentsvc.NewPESCIOService()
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

func GetAllPESCIORegistrations(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	p := utils.ParsePageParams(r, 20, 100)

	pescioService := assessmentsvc.NewPESCIOService()
	if p.Paginated {
		registrations, total, err := pescioService.ListAllRegistrationsPaged(status, p.Query, p.Page, p.Limit)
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

	registrations, err := pescioService.GetAllRegistrations(status)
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

func ApprovePESCIORegistration(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	registrationID := vars["id"]

	email := r.Header.Get("X-User-Email")
	if email == "" {
		email = "admin"
	}

	pescioService := assessmentsvc.NewPESCIOService()
	err := pescioService.ApproveRegistration(registrationID, email)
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

func RejectPESCIORegistration(w http.ResponseWriter, r *http.Request) {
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

	pescioService := assessmentsvc.NewPESCIOService()
	err := pescioService.RejectRegistration(registrationID, req.Reason)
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

func GetAllPESCIOResults(w http.ResponseWriter, r *http.Request) {
	p := utils.ParsePageParams(r, 20, 100)
	pescioService := assessmentsvc.NewPESCIOService()
	if p.Paginated {
		results, total, err := pescioService.ListAllResultsPaged(p.Query, p.Page, p.Limit)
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
	results, err := pescioService.GetAllResults()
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

func GetPESCIOResultByID(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	resultID := vars["id"]

	if resultID == "" {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{
			"error": "Result ID is required",
		})
		return
	}

	pescioService := assessmentsvc.NewPESCIOService()
	result, err := pescioService.GetResultByID(resultID)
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
