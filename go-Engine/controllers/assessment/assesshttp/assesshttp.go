// Package assesshttp provides the shared error-response helper for all
// assessment (test) controllers so they cannot drift apart.
package assesshttp

import (
	"log"
	"net/http"
	"strings"

	assessmentsvc "gobackend/services/assessment"
	"gobackend/utils"
)

// WriteServiceError maps an assessment-service error to the API contract:
//   - UserError messages are safe to show and carry a machine code; conflicts
//     (already registered/submitted) are 409, other validation failures 400.
//   - Everything else is an internal failure: 500 with a generic message and
//     the details logged server-side only.
func WriteServiceError(w http.ResponseWriter, context string, err error) {
	if assessmentsvc.IsUserError(err) {
		msg := err.Error()
		code := utils.CodeValidationFailed
		status := http.StatusBadRequest
		switch {
		case strings.Contains(msg, "already have a pending or approved registration"):
			code, status = utils.CodeAlreadyRegistered, http.StatusConflict
		case strings.Contains(msg, "already submitted"):
			code, status = utils.CodeAlreadySubmitted, http.StatusConflict
		case strings.Contains(msg, "another tab"):
			code, status = "tab_conflict", http.StatusConflict
		case strings.Contains(msg, "time limit"):
			code = "attempt_expired"
		case strings.Contains(msg, "approved registration"):
			code, status = "not_registered", http.StatusForbidden
		}
		utils.RespondError(w, status, code, msg)
		return
	}
	log.Printf(" %s: %v", context, err)
	utils.RespondError(w, http.StatusInternalServerError, utils.CodeInternalError,
		"We couldn't process your test right now. Please try again in a few minutes.")
}

// WriteValidationError handles ValidateSubmitWindow / ValidateTabOwnership
// errors with the same contract.
func WriteValidationError(w http.ResponseWriter, context string, err error) {
	WriteServiceError(w, context, err)
}
