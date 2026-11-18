package auth

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestForgotPasswordAlwaysUsesGenericResponse(t *testing.T) {
	requestBody := `{"email":"not-present@example.com"}`
	recorder := httptest.NewRecorder()
	ForgotPassword(recorder, httptest.NewRequest("POST", "/api/auth/forgot-password", strings.NewReader(requestBody)))
	if recorder.Code != 200 {
		t.Fatalf("ForgotPassword() status = %d, want 200", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), "If an account exists") {
		t.Fatalf("ForgotPassword() response was not generic: %s", recorder.Body.String())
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
