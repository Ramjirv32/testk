package behavioral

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
	"go.mongodb.org/mongo-driver/bson/primitive"
)

func RegisterForBehavioralTest(w http.ResponseWriter, r *http.Request) {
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

	if authsvc.EffectiveAge(user) > 15 {
		utils.RespondJSON(w, http.StatusForbidden, map[string]string{
			"error": "This test is only available for students aged 15 and below",
		})
		return
	}

	behavioralService := assessmentsvc.NewBehavioralTestService()
	err = behavioralService.RegisterForTest(userID, user.Email)
	if err != nil {
		assesshttp.WriteServiceError(w, "behavioral request", err)
		return
	}

	utils.RespondJSON(w, http.StatusOK, map[string]string{
		"message": "Registration submitted successfully. Please wait for admin approval.",
	})
}

func GetBehavioralQuestions(w http.ResponseWriter, r *http.Request) {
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

	if authsvc.EffectiveAge(user) > 15 {
		utils.RespondJSON(w, http.StatusForbidden, map[string]string{
			"error": "This test is only available for students aged 15 and below",
		})
		return
	}

	behavioralService := assessmentsvc.NewBehavioralTestService()

	attemptID := r.URL.Query().Get("attempt_id")
	registration, err := behavioralService.GetUserRegistration(userID)
	if attemptID != "" {
		registration, err = behavioralService.GetRegistrationByID(userID, attemptID)
	}
	if err != nil || (registration.Status != "approved" && registration.Status != "in_progress") {
		utils.RespondJSON(w, http.StatusForbidden, map[string]string{
			"error": "You must have an approved registration to access the test",
		})
		return
	}

	questions, err := behavioralService.GetBehavioralQuestionsForAttempt(userID, registration.ID)
	if err != nil {
		utils.RespondJSON(w, http.StatusForbidden, map[string]string{"error": "Approved attempt required"})
		return
	}
	var attemptState *assessmentsvc.AttemptState
	if r.URL.Query().Get("start") == "1" {
		attemptState, _ = assessmentsvc.StartOrResumeAttempt("behavioral", userID, registration.ID)
	} else {
		attemptState, _ = assessmentsvc.GetAttemptState("behavioral", userID, registration.ID)
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{
		"questions": questions,
		"attempt":   attemptState,
	})
}

func SubmitBehavioralTest(w http.ResponseWriter, r *http.Request) {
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

	if authsvc.EffectiveAge(user) > 15 {
		utils.RespondJSON(w, http.StatusForbidden, map[string]string{
			"error": "This test is only available for students aged 15 and below",
		})
		return
	}

	var req models.BehavioralSubmitRequest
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
	if err := assessmentsvc.ValidateSubmitWindow("behavioral", userID, req.AttemptID); err != nil {
		assesshttp.WriteValidationError(w, "behavioral submit window", err)
		return
	}
	if err := assessmentsvc.ValidateTabOwnership("behavioral", userID, req.AttemptID, r.URL.Query().Get("tab_id")); err != nil {
		assesshttp.WriteValidationError(w, "behavioral tab ownership", err)
		return
	}

	behavioralService := assessmentsvc.NewBehavioralTestService()
	result, err := behavioralService.SubmitTest(userID, user.Email, req)
	if err != nil {
		log.Printf(" Behavioral test submission error: %v", err)
		assesshttp.WriteServiceError(w, "behavioral request", err)
		return
	}

	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{
		"message": "Test submitted successfully",
		"result":  result,
	})
}

func GetBehavioralResult(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if userID == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}
	results, err := assessmentsvc.NewBehavioralTestService().GetUserResults(userID)
	attemptID := r.URL.Query().Get("attempt_id")
	if attemptID == "" {
		attemptID = r.URL.Query().Get("id")
	}
	if attemptID != "" {
		filtered := results[:0]
		for _, result := range results {
			var idStr string
			if result.ID != nil {
				if oid, ok := result.ID.(primitive.ObjectID); ok {
					idStr = oid.Hex()
				} else if str, ok := result.ID.(string); ok {
					idStr = str
				}
			}
			if result.AttemptID == attemptID || idStr == attemptID {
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

func GetBehavioralRegistrations(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if userID == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}
	service := assessmentsvc.NewBehavioralTestService()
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

func GetBehavioralResults(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if userID == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}
	results, err := assessmentsvc.NewBehavioralTestService().GetUserResults(userID)
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Unable to load results"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"count": len(results), "results": results})
}

func GetBehavioralHistory(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if userID == "" {
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}
	params := utils.ParseHistoryParams(r)
	service := assessmentsvc.NewBehavioralTestService()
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

func GetAllBehavioralRegistrations(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	p := utils.ParsePageParams(r, 20, 100)

	behavioralService := assessmentsvc.NewBehavioralTestService()
	if p.Paginated {
		registrations, total, err := behavioralService.ListAllRegistrationsPaged(status, p.Query, p.Page, p.Limit)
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

	registrations, err := behavioralService.GetAllRegistrations(status)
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

func ApproveBehavioralRegistration(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	registrationID := vars["id"]

	email := r.Header.Get("X-User-Email")
	if email == "" {
		email = "admin"
	}

	behavioralService := assessmentsvc.NewBehavioralTestService()
	err := behavioralService.ApproveRegistration(registrationID, email)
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

func RejectBehavioralRegistration(w http.ResponseWriter, r *http.Request) {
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

	behavioralService := assessmentsvc.NewBehavioralTestService()
	err := behavioralService.RejectRegistration(registrationID, req.Reason)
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

func GetAllBehavioralResults(w http.ResponseWriter, r *http.Request) {
	p := utils.ParsePageParams(r, 20, 100)
	behavioralService := assessmentsvc.NewBehavioralTestService()
	if p.Paginated {
		results, total, err := behavioralService.ListAllResultsPaged(p.Query, p.Page, p.Limit)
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
	results, err := behavioralService.GetAllResults()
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

func GetBehavioralResultDetail(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	resultID := vars["id"]

	behavioralService := assessmentsvc.NewBehavioralTestService()
	result, err := behavioralService.GetResultByID(resultID)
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
