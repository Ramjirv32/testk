package auth

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

// Contract: missing credentials must never reach the service layer and must
// carry the machine code the frontend branches on.
func TestLoginRejectsMissingCredentials(t *testing.T) {
	for _, body := range []string{
		`{"email":"  ","password":"x"}`,
		`{"email":"a@b.com","password":""}`,
		`{}`,
	} {
		recorder := httptest.NewRecorder()
		Login(recorder, httptest.NewRequest("POST", "/api/auth/login", strings.NewReader(body)))
		if recorder.Code != 400 {
			t.Fatalf("Login(%s) status = %d, want 400", body, recorder.Code)
		}
		var resp map[string]string
		if err := json.Unmarshal(recorder.Body.Bytes(), &resp); err != nil {
			t.Fatalf("Login(%s) body not JSON: %v", body, err)
		}
		if resp["code"] != "missing_credentials" {
			t.Fatalf("Login(%s) code = %q, want missing_credentials", body, resp["code"])
		}
	}
}

// Contract: when the user store is unavailable (as in tests), login must be a
// 500-class server failure — never a 401 that blames the user's password.
func TestLoginInternalErrorIs500Not401(t *testing.T) {
	recorder := httptest.NewRecorder()
	body := `{"email":"someone@example.com","password":"Password1"}`
	Login(recorder, httptest.NewRequest("POST", "/api/auth/login", strings.NewReader(body)))
	if recorder.Code == 401 || recorder.Code == 404 {
		t.Fatalf("Login() mislabeled a server failure as a user error: status %d body %s", recorder.Code, recorder.Body.String())
	}
	if recorder.Code != 500 {
		t.Fatalf("Login() status = %d, want 500", recorder.Code)
	}
	var resp map[string]string
	if err := json.Unmarshal(recorder.Body.Bytes(), &resp); err != nil {
		t.Fatalf("Login() body not JSON: %v", err)
	}
	if resp["code"] != "login_failed" {
		t.Fatalf("Login() code = %q, want login_failed", resp["code"])
	}
	if strings.Contains(resp["error"], "incorrect") {
		t.Fatalf("Login() falsely blames the user: %q", resp["error"])
	}
}

// Contract: signup failures from the store are 500, not 400 "review your details".
func TestSignupInternalErrorIs500Not400(t *testing.T) {
	recorder := httptest.NewRecorder()
	body := `{"name":"Test User","email":"someone@example.com","password":"Password1","date_of_birth":"2000-01-01","country":"India","phone":"+91 9876543210"}`
	Signup(recorder, httptest.NewRequest("POST", "/api/auth/signup", strings.NewReader(body)))
	if recorder.Code != 500 {
		t.Fatalf("Signup() status = %d, want 500 (body %s)", recorder.Code, recorder.Body.String())
	}
	var resp map[string]string
	if err := json.Unmarshal(recorder.Body.Bytes(), &resp); err != nil {
		t.Fatalf("Signup() body not JSON: %v", err)
	}
	if resp["code"] != "signup_failed" {
		t.Fatalf("Signup() code = %q, want signup_failed", resp["code"])
	}
	if strings.Contains(resp["error"], "review") {
		t.Fatalf("Signup() falsely blames the user: %q", resp["error"])
	}
}

// Contract: weak password rule is enforced before any database access.
func TestSignupRejectsWeakPassword(t *testing.T) {
	recorder := httptest.NewRecorder()
	body := `{"name":"Test User","email":"someone@example.com","password":"weak","date_of_birth":"2000-01-01","country":"India","phone":"+91 9876543210"}`
	Signup(recorder, httptest.NewRequest("POST", "/api/auth/signup", strings.NewReader(body)))
	if recorder.Code != 400 {
		t.Fatalf("Signup() status = %d, want 400", recorder.Code)
	}
}
