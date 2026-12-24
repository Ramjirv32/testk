package aichat

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestStreamV2_DisabledByDefault(t *testing.T) {
	t.Setenv("AI_STREAM_V2", "false")
	req := httptest.NewRequest(http.MethodPost, "/api/ai-chat/stream", bytes.NewBufferString(`{"message":"hello"}`))
	w := httptest.NewRecorder()
	StreamV2(w, req)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404 when AI_STREAM_V2=false, got %d", w.Code)
	}
}

func TestStreamV2_EmitsVersionedSSE(t *testing.T) {
	t.Setenv("AI_STREAM_V2", "true")
	t.Setenv("AI_AGENT_V2", "true")
	req := httptest.NewRequest(http.MethodPost, "/api/ai-chat/stream", bytes.NewBufferString(`{"message":"hello"}`))
	req.AddCookie(&http.Cookie{Name: guestCookieName, Value: "0123456789abcdef0123456789abcdef"})
	w := httptest.NewRecorder()
	StreamV2(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	body := w.Body.String()
	for _, want := range []string{"event: request_start", "event: answer_delta", "event: done", `"version":"v2"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected SSE output to contain %q, got:\n%s", want, body)
		}
	}

	req2 := httptest.NewRequest(http.MethodPost, "/api/ai-chat/stream", bytes.NewBufferString(`{"message":"how many colleges do you have?"}`))
	req2.AddCookie(&http.Cookie{Name: guestCookieName, Value: "0123456789abcdef0123456789abcdef"})
	w2 := httptest.NewRecorder()
	StreamV2(w2, req2)
	if w2.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w2.Code, w2.Body.String())
	}
	body2 := w2.Body.String()
	for _, want := range []string{"event: request_start", "event: tool_start", "event: tool_end", "event: answer_delta", "event: done"} {
		if !strings.Contains(body2, want) {
			t.Fatalf("expected tool-backed SSE output to contain %q, got:\n%s", want, body2)
		}
	}
}

func TestAuthenticatedUserID_NoFallbackAndNoHeaderSpoof(t *testing.T) {
	t.Setenv("JWT_SECRET", "test-secret")

	// 1. X-User-ID header alone must NEVER authenticate
	reqSpoof := httptest.NewRequest(http.MethodPost, "/api/ai-chat", nil)
	reqSpoof.Header.Set("X-User-ID", "victim-user-123")
	if uid := authenticatedUserID(reqSpoof); uid != "" {
		t.Fatalf("expected empty uid for X-User-ID spoof, got %q", uid)
	}

	// 2. Signed JWT without user_id/userId/sub/id must return "" (NOT "authenticated")
	tokNoUID := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"email": "anon@example.com",
		"exp":   time.Now().Add(time.Hour).Unix(),
	})
	signedNoUID, err := tokNoUID.SignedString([]byte("test-secret"))
	if err != nil {
		t.Fatalf("sign token: %v", err)
	}
	reqNoUID := httptest.NewRequest(http.MethodPost, "/api/ai-chat", nil)
	reqNoUID.Header.Set("Authorization", "Bearer "+signedNoUID)
	reqNoUID.Header.Set("X-User-ID", "victim-user-123")
	if uid := authenticatedUserID(reqNoUID); uid != "" {
		t.Fatalf("expected empty uid when JWT has no user id claim, got %q", uid)
	}

	// 3. Signed JWT with user_id returns that exact user_id
	tokValid := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"user_id": "real-user-42",
		"exp":     time.Now().Add(time.Hour).Unix(),
	})
	signedValid, err := tokValid.SignedString([]byte("test-secret"))
	if err != nil {
		t.Fatalf("sign token: %v", err)
	}
	reqValid := httptest.NewRequest(http.MethodPost, "/api/ai-chat", nil)
	reqValid.Header.Set("Authorization", "Bearer "+signedValid)
	reqValid.Header.Set("X-User-ID", "victim-user-123")
	if uid := authenticatedUserID(reqValid); uid != "real-user-42" {
		t.Fatalf("expected real-user-42, got %q", uid)
	}
}

func TestGetOrIssueGuestID_RejectsNonHexCookie(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/ai-chat", nil)
	req.AddCookie(&http.Cookie{Name: guestCookieName, Value: "crafted:redis:key:injection"})
	w := httptest.NewRecorder()
	id := getOrIssueGuestID(w, req)
	if id == "crafted:redis:key:injection" || !isValidGuestID(id) {
		t.Fatalf("expected crafted guest cookie to be rejected and replaced with valid hex, got %q", id)
	}
}

func TestSessionEndpoints_RequireAuth(t *testing.T) {
	for _, tc := range []struct {
		name    string
		handler http.HandlerFunc
		method  string
	}{
		{"GetSession", GetSession, http.MethodGet},
		{"SaveSession", SaveSession, http.MethodPost},
		{"DeleteSession", DeleteSession, http.MethodDelete},
	} {
		req := httptest.NewRequest(tc.method, "/api/ai-chat/sessions/s1", bytes.NewBufferString(`{}`))
		req.Header.Set("X-User-ID", "spoofed-user")
		w := httptest.NewRecorder()
		tc.handler(w, req)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("%s: expected 401 when unauthenticated, got %d", tc.name, w.Code)
		}
	}
}
