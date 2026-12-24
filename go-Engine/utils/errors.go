package utils

import (
	"log"
	"net/http"
)

// API error codes — stable machine-readable strings the frontend branches on.
// The visible "error" message is always a safe, user-facing sentence; internal
// error details are never sent to clients.
const (
	CodeInternalError      = "internal_error"
	CodeInvalidRequest     = "invalid_request"
	CodeNotFound           = "not_found"
	CodeForbidden          = "forbidden"
	CodeTokenExpired       = "token_expired"
	CodeInvalidToken       = "invalid_token"
	CodeSessionExpired     = "session_expired"
	CodeSessionInvalidated = "session_invalidated"
	CodeRateLimited        = "rate_limited"
	CodeDuplicateEntry     = "duplicate_entry"
	CodeAlreadyRegistered  = "already_registered"
	CodeAlreadySubmitted   = "already_submitted"
	CodeAlreadyOnPlan      = "already_on_plan"
	CodeOrderNotPending    = "order_not_pending"
	CodeServiceUnavailable = "service_unavailable"
	CodeLoginFailed        = "login_failed"
	CodeSignupFailed       = "signup_failed"
	CodeValidationFailed   = "validation_failed"
)

// RespondError writes the standard error contract: {"error": safe message, "code": machine code}.
// msg must be a safe, user-facing sentence — never pass err.Error() of internal errors.
func RespondError(w http.ResponseWriter, status int, code, msg string) {
	RespondJSON(w, status, map[string]string{
		"error": msg,
		"code":  code,
	})
}

// RespondInternalError logs the internal error server-side and returns a generic
// safe message to the client. Use for any failure whose details must not leak.
func RespondInternalError(w http.ResponseWriter, context string, err error) {
	log.Printf(" %s: %v", context, err)
	RespondError(w, http.StatusInternalServerError, CodeInternalError,
		"Something went wrong on our side. Please try again in a few minutes.")
}

// RespondServiceUnavailable logs the upstream failure and returns a generic
// "data service down" message for proxy-style endpoints.
func RespondServiceUnavailable(w http.ResponseWriter, context string, err error) {
	log.Printf(" %s: %v", context, err)
	RespondError(w, http.StatusBadGateway, CodeServiceUnavailable,
		"The data service is temporarily unavailable. Please try again in a few minutes.")
}
