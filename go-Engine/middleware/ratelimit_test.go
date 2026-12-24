package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRateLimitByEmailThreePerWindow(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	handler := RateLimitByEmail(3, 5*time.Minute)(next)

	post := func(email string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/auth/forgot-password",
			strings.NewReader(`{"email":"`+email+`"}`))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	email := "ratelimit-test@example.invalid"
	for i := 1; i <= 3; i++ {
		if rec := post(email); rec.Code != http.StatusOK {
			t.Fatalf("request %d: got %d, want 200", i, rec.Code)
		}
	}

	rec := post(email)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("4th request: got %d, want 429", rec.Code)
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Fatal("429 response must carry a Retry-After header")
	}

	// A different mailbox is unaffected, and email matching is case-insensitive.
	if rec := post("another-ratelimit-test@example.invalid"); rec.Code != http.StatusOK {
		t.Fatalf("other email: got %d, want 200", rec.Code)
	}
	if rec := post(strings.ToUpper(email)); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("same email in different case: got %d, want 429", rec.Code)
	}
}
