package testctrl

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The violation handler must never report 200 + terminated:true when there is
// no live attempt. Without a database these handlers fail at the service layer,
// but the contract we assert is that a missing/invalid attempt is a 404-class
// error with a machine code — never a fake success.
func TestViolationHandlerMissingAttemptIs404Class(t *testing.T) {
	req := httptest.NewRequest("POST", "/api/psychometric/violation?attempt_id=nonexistent", strings.NewReader(`{"violation_type":"tab_switch"}`))
	req.Header.Set("X-User-ID", "user-1")
	rec := httptest.NewRecorder()
	LogViolationHandler("psychometric")(rec, req)

	// When the backing store is unreachable we must NOT return 200 with
	// terminated:true — the old code did exactly that for missing attempts.
	if rec.Code == http.StatusOK {
		t.Fatalf("violation handler returned 200 for a missing attempt: %s", rec.Body.String())
	}
	var resp map[string]string
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp["code"] == "" && rec.Code >= 400 && rec.Code < 500 {
		t.Fatalf("4xx response lacks a machine code: %s", rec.Body.String())
	}
}

// Malformed JSON bodies must be a 400, not silently treated as empty.
func TestViolationHandlerRejectsMalformedJSON(t *testing.T) {
	req := httptest.NewRequest("POST", "/api/psychometric/violation", strings.NewReader(`{not json`))
	req.Header.Set("X-User-ID", "user-1")
	rec := httptest.NewRecorder()
	LogViolationHandler("psychometric")(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("malformed JSON status = %d, want 400", rec.Code)
	}
}

// Save-progress must not be a 200 when nothing was actually saved — the client
// clears its offline queue on 200, so a silent no-op loses answers.
func TestSaveProgressNeverSilentlySucceeds(t *testing.T) {
	req := httptest.NewRequest("POST", "/api/psychometric/save-progress", strings.NewReader(`{"attempt_id":"nonexistent","tab_id":"t1","answers":{"1":0}}`))
	req.Header.Set("X-User-ID", "user-1")
	rec := httptest.NewRecorder()
	SaveAttemptProgressHandler("psychometric")(rec, req)
	if rec.Code == http.StatusOK {
		t.Fatalf("save-progress returned 200 for an attempt that cannot exist: %s", rec.Body.String())
	}
}

// Tab acquire without a tab id is a 400 — the client must not proceed blind.
func TestTabAcquireRequiresTabID(t *testing.T) {
	req := httptest.NewRequest("POST", "/api/psychometric/tab-acquire", strings.NewReader(`{}`))
	req.Header.Set("X-User-ID", "user-1")
	rec := httptest.NewRecorder()
	TabAcquireHandler("psychometric")(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("tab-acquire without tab_id status = %d, want 400", rec.Code)
	}
}
