package auth

import (
	"net/http/httptest"
	"strings"
	"testing"
)

// An empty email must be rejected before any lookup so the UI never claims a
// link was sent for an address that cannot exist.
func TestForgotPasswordRequiresEmail(t *testing.T) {
	recorder := httptest.NewRecorder()
	ForgotPassword(recorder, httptest.NewRequest("POST", "/api/auth/forgot-password", strings.NewReader(`{"email":"  "}`)))
	if recorder.Code != 400 {
		t.Fatalf("ForgotPassword() status = %d, want 400", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), "missing_email") {
		t.Fatalf("ForgotPassword() response missing missing_email code: %s", recorder.Body.String())
	}
}

// A malformed address is rejected before it can consume the rate limit.
func TestForgotPasswordRejectsMalformedEmail(t *testing.T) {
	recorder := httptest.NewRecorder()
	ForgotPassword(recorder, httptest.NewRequest("POST", "/api/auth/forgot-password", strings.NewReader(`{"email":"not-an-email"}`)))
	if recorder.Code != 400 {
		t.Fatalf("ForgotPassword() status = %d, want 400", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), "invalid_email") {
		t.Fatalf("ForgotPassword() response missing invalid_email code: %s", recorder.Body.String())
	}
}

// When the user store is unavailable, the handler must surface a failure
// instead of pretending a reset email was sent.
func TestForgotPasswordDoesNotClaimSuccessWhenEmailCannotBeSent(t *testing.T) {
	recorder := httptest.NewRecorder()
	ForgotPassword(recorder, httptest.NewRequest("POST", "/api/auth/forgot-password", strings.NewReader(`{"email":"someone@example.com"}`)))
	if recorder.Code == 200 {
		t.Fatalf("ForgotPassword() falsely reported success: %s", recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), "could not be sent") {
		t.Fatalf("ForgotPassword() response missing send-failure message: %s", recorder.Body.String())
	}
}

func TestResetPasswordRejectsWeakPasswordBeforeDatabaseAccess(t *testing.T) {
	recorder := httptest.NewRecorder()
	body := `{"token":"unused","newPassword":"short"}`
	ResetPassword(recorder, httptest.NewRequest("POST", "/api/auth/reset-password", strings.NewReader(body)))
	if recorder.Code != 400 {
		t.Fatalf("ResetPassword() status = %d, want 400", recorder.Code)
	}
}

// A password that is long enough but misses the strength policy must also be
// rejected before any token lookup happens.
func TestResetPasswordRejectsPasswordWithoutUpperLowerDigit(t *testing.T) {
	recorder := httptest.NewRecorder()
	body := `{"token":"unused","newPassword":"lowercaseonly"}`
	ResetPassword(recorder, httptest.NewRequest("POST", "/api/auth/reset-password", strings.NewReader(body)))
	if recorder.Code != 400 {
		t.Fatalf("ResetPassword() status = %d, want 400", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), "weak_password") {
		t.Fatalf("ResetPassword() response missing weak_password code: %s", recorder.Body.String())
	}
}
