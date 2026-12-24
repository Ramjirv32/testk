package aichat

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestExistingGuestID_ValidatesCookieWithoutIssuing(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/ai-chat", nil)
	if got := existingGuestID(req); got != "" {
		t.Fatalf("expected empty guest id when no cookie, got %q", got)
	}
	req.AddCookie(&http.Cookie{Name: guestCookieName, Value: "0123456789ABCDEF0123456789abcdef"})
	if got := existingGuestID(req); got != "0123456789abcdef0123456789abcdef" {
		t.Fatalf("expected lowercased valid guest id, got %q", got)
	}
	reqBad := httptest.NewRequest(http.MethodPost, "/api/ai-chat", nil)
	reqBad.AddCookie(&http.Cookie{Name: guestCookieName, Value: "crafted:redis:key"})
	if got := existingGuestID(reqBad); got != "" {
		t.Fatalf("expected invalid cookie rejected, got %q", got)
	}
}
