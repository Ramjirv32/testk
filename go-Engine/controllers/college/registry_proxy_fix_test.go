package college

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestProxyToOrchestratorPreservesBodyAuthAndClientAddress(t *testing.T) {
	orchestrator := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RawQuery != "page=2" {
			t.Errorf("query was not forwarded: %q", r.URL.RawQuery)
		}
		if r.Header.Get("Authorization") != "Bearer test-token" {
			t.Errorf("authorization was not forwarded")
		}
		if r.Header.Get("X-Forwarded-For") != "198.51.100.7, 192.0.2.1" {
			t.Errorf("unexpected forwarded client chain: %q", r.Header.Get("X-Forwarded-For"))
		}
		body, _ := io.ReadAll(r.Body)
		if string(body) != `{"slugs":["test"]}` {
			t.Errorf("body was not forwarded: %s", body)
		}
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"accepted":true}`))
	}))
	defer orchestrator.Close()
	t.Setenv("BROWSEROS_ORCHESTRATOR_URL", orchestrator.URL)

	request := httptest.NewRequest(http.MethodPost, "/api/admin/scrapers/colleges/bulk-run?page=2", strings.NewReader(`{"slugs":["test"]}`))
	request.RemoteAddr = "192.0.2.1:4312"
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer test-token")
	request.Header.Set("X-Forwarded-For", "198.51.100.7")
	response := httptest.NewRecorder()
	status, body := proxyToOrchestrator(response, request, "/api/admin/scrapers/colleges/bulk-run")
	if status != http.StatusAccepted || string(body) != `{"accepted":true}` {
		t.Fatalf("unexpected proxy result: status=%d body=%s", status, body)
	}
	if response.Code != http.StatusAccepted {
		t.Fatalf("response status not propagated: %d", response.Code)
	}
}

func TestAuditSlugUsesCanonicalRegistrySlug(t *testing.T) {
	slug := auditSlug(map[string]interface{}{"college_name": "AKS University"})
	if slug != "aks_university" {
		t.Fatalf("expected canonical slug, got %q", slug)
	}
}
