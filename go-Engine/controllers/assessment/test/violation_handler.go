package testctrl

import (
	"encoding/json"
	"errors"
	assessmentsvc "gobackend/services/assessment"
	"gobackend/utils"
	"net/http"
)

// LogViolationHandler records a proctoring violation for a test attempt.
// The 4th violation terminates the attempt and scores saved answers.
func LogViolationHandler(slug string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID := r.Header.Get("X-User-ID")
		if userID == "" {
			utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
			return
		}
		var req struct {
			AttemptID     string `json:"attempt_id"`
			ViolationType string `json:"violation_type"`
			Details       string `json:"details"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil && err.Error() != "EOF" {
			utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid request body", "code": "invalid_body"})
			return
		}
		attemptID := req.AttemptID
		if attemptID == "" {
			attemptID = r.URL.Query().Get("attempt_id")
		}
		if req.ViolationType == "" {
			utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "violation_type is required"})
			return
		}
		out, err := assessmentsvc.LogAttemptViolation(slug, userID, attemptID, req.ViolationType, req.Details)
		if err != nil {
			if errors.Is(err, assessmentsvc.ErrNoActiveAttempt) {
				utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": "No active attempt found", "code": "attempt_not_found"})
				return
			}
			utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Unable to record violation"})
			return
		}
		utils.RespondJSON(w, http.StatusOK, out)
	}
}
