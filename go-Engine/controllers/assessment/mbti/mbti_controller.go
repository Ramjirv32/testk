package mbti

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

func RegisterForMBTITest(w http.ResponseWriter, r *http.Request) {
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

	if authsvc.EffectiveAge(user) < 18 {
		utils.RespondJSON(w, http.StatusForbidden, map[string]string{
			"error": "You must be 18 years or older to take the MBTI test",
		})
		return
	}

	var req models.MBTITestRegistrationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{
			"error": "Invalid request body",
		})
		return
	}

	mbtiService := assessmentsvc.NewMBTIService()
	err = mbtiService.RegisterForTest(userID, user.Email, req)
	if err != nil {
		assesshttp.WriteServiceError(w, "mbti request", err)
		return
	}

	utils.RespondJSON(w, http.StatusOK, map[string]string{
		"message": "Registration submitted successfully. Please wait for admin approval.",
	})
}

func GetMBTIQuestions(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if userID == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{
			"error": "Unauthorized",
		})
		return
	}

	mbtiService := assessmentsvc.NewMBTIService()

	attemptID := r.URL.Query().Get("attempt_id")
	registration, err := mbtiService.GetUserRegistration(userID)
	if attemptID != "" {
		registration, err = mbtiService.GetRegistrationByID(userID, attemptID)
	}
	if err != nil || (registration.Status != "approved" && registration.Status != "in_progress") {
		utils.RespondJSON(w, http.StatusForbidden, map[string]string{
			"error": "You must have an approved registration to access the test",
		})
		return
	}

	questions, err := mbtiService.GetMBTIQuestionsForAttempt(userID, registration.ID)
	if err != nil {
		utils.RespondJSON(w, http.StatusForbidden, map[string]string{"error": "Approved attempt required"})
		return
	}
	var attemptState *assessmentsvc.AttemptState
	if r.URL.Query().Get("start") == "1" {
		attemptState, _ = assessmentsvc.StartOrResumeAttempt("mbti", userID, registration.ID)
	} else {
		attemptState, _ = assessmentsvc.GetAttemptState("mbti", userID, registration.ID)
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{
		"questions": questions,
		"attempt":   attemptState,
	})
}

func SubmitMBTITest(w http.ResponseWriter, r *http.Request) {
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

	var req models.MBTITestSubmitRequest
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
	if err := assessmentsvc.ValidateSubmitWindow("mbti", userID, req.AttemptID); err != nil {
		assesshttp.WriteValidationError(w, "mbti submit window", err)
		return
	}
	if err := assessmentsvc.ValidateTabOwnership("mbti", userID, req.AttemptID, r.URL.Query().Get("tab_id")); err != nil {
		assesshttp.WriteValidationError(w, "mbti tab ownership", err)
		return
	}

	mbtiService := assessmentsvc.NewMBTIService()
	result, err := mbtiService.SubmitTest(userID, user.Email, req)
	if err != nil {
		log.Printf(" MBTI test submission error: %v", err)
		assesshttp.WriteServiceError(w, "mbti request", err)
		return
	}

	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{
		"message": "Test submitted successfully",
		"result":  result,
	})
}

func GetMBTIResult(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if userID == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}
	results, err := assessmentsvc.NewMBTIService().GetUserResults(userID)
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

func GetMBTIRegistrations(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if userID == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}
	service := assessmentsvc.NewMBTIService()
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

func GetMBTIResults(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if userID == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}
	results, err := assessmentsvc.NewMBTIService().GetUserResults(userID)
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Unable to load results"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"count": len(results), "results": results})
}

func GetMBTIHistory(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if userID == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}
	params := utils.ParseHistoryParams(r)
	service := assessmentsvc.NewMBTIService()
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

func GetAllMBTIRegistrations(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	p := utils.ParsePageParams(r, 20, 100)

	mbtiService := assessmentsvc.NewMBTIService()
	if p.Paginated {
		registrations, total, err := mbtiService.ListAllRegistrationsPaged(status, p.Query, p.Page, p.Limit)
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

	registrations, err := mbtiService.GetAllRegistrations(status)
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

func ApproveMBTIRegistration(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	registrationID := vars["id"]

	email := r.Header.Get("X-User-Email")
	if email == "" {
		email = "admin"
	}

	mbtiService := assessmentsvc.NewMBTIService()
	err := mbtiService.ApproveRegistration(registrationID, email)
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

func RejectMBTIRegistration(w http.ResponseWriter, r *http.Request) {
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

	mbtiService := assessmentsvc.NewMBTIService()
	err := mbtiService.RejectRegistration(registrationID, req.Reason)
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

func GetAllMBTIResults(w http.ResponseWriter, r *http.Request) {
	p := utils.ParsePageParams(r, 20, 100)
	mbtiService := assessmentsvc.NewMBTIService()
	if p.Paginated {
		results, total, err := mbtiService.ListAllResultsPaged(p.Query, p.Page, p.Limit)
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
	results, err := mbtiService.GetAllResults()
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

func GetMBTIResultByID(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	resultID := vars["id"]

	mbtiService := assessmentsvc.NewMBTIService()
	result, err := mbtiService.GetResultByID(resultID)
	if err != nil {
		utils.RespondJSON(w, http.StatusNotFound, map[string]string{
			"error": "Unable to process this request. Please try again.",
		})
		return
	}

	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{
		"result": result,
	})
}
