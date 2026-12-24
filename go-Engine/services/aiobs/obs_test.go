package aiobs

import (
	"bytes"
	"log"
	"strings"
	"testing"
	"time"
)

func TestRedact_ScrubsSecretsPII(t *testing.T) {
	t.Setenv("JWT_SECRET", "super-secret-signing-value")
	t.Setenv("RAG_LLM_API_KEY", "sk-live-secret-key-123456")

	in := strings.Join([]string{
		"authorization: Bearer abcdef.ghijkl.mnopqr",
		"cookie: bos_jwt=eyJhbGciOiJIUzI1NiJ9.eyJ1c2VyX2lkIjoiMTIzIn0.signaturevalue",
		"contact student@example.com",
		"jwt eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.abcdefghijklmnop",
		"api_key=plain-secret-123",
		"super-secret-signing-value",
		"sk-live-secret-key-123456",
	}, " | ")

	out := Redact(in)
	for _, forbidden := range []string{
		"student@example.com", "eyJhbGciOiJIUzI1NiJ9", "signaturevalue",
		"plain-secret-123", "super-secret-signing-value", "sk-live-secret-key-123456",
		"abcdef.ghijkl.mnopqr",
	} {
		if strings.Contains(out, forbidden) {
			t.Fatalf("Redact leaked %q in output: %s", forbidden, out)
		}
	}
	if !strings.Contains(out, "[REDACTED_EMAIL]") {
		t.Fatalf("expected email placeholder, got %s", out)
	}
}

func TestMetricsSnapshot_RatiosAndShadow(t *testing.T) {
	ResetMetricsForTest()
	RecordRequest()
	RecordCache("HIT")
	RecordCache("HIT")
	RecordCache("MISS")
	RecordCache("COALESCED")
	RecordCache("BYPASS")
	RecordLLMCall(false)
	RecordLLMCall(true)
	RecordShadow(true, 120*time.Millisecond, 20*time.Millisecond)
	RecordShadow(false, 80*time.Millisecond, 30*time.Millisecond)

	snap := MetricsSnapshot()
	if snap["requests"].(int64) != 1 {
		t.Fatalf("requests=%v", snap["requests"])
	}
	if snap["cache_hits"].(int64) != 2 || snap["cache_misses"].(int64) != 1 {
		t.Fatalf("unexpected cache counters: %+v", snap)
	}
	hitRatio := snap["cache_hit_ratio"].(float64)
	if hitRatio < 0.49 || hitRatio > 0.51 { // 2 hits / (2+1+1 cacheable) = 0.5
		t.Fatalf("cache_hit_ratio=%v, want 0.5", hitRatio)
	}
	fallbackRate := snap["llm_fallback_rate"].(float64)
	if fallbackRate < 0.49 || fallbackRate > 0.51 {
		t.Fatalf("llm_fallback_rate=%v, want 0.5", fallbackRate)
	}
	shadow := snap["shadow"].(map[string]interface{})
	if shadow["total"].(int64) != 2 || shadow["matched"].(int64) != 1 || shadow["mismatched"].(int64) != 1 {
		t.Fatalf("unexpected shadow metrics: %+v", shadow)
	}
	if shadow["match_rate"].(float64) != 0.5 {
		t.Fatalf("shadow match_rate=%v, want 0.5", shadow["match_rate"])
	}
	ResetMetricsForTest()
}

func TestToolRecorder(t *testing.T) {
	rec := NewToolRecorder()
	rec.Observe("c1", "get_student_profile", "start", 0)
	rec.Observe("c1", "get_student_profile", "end", 42)
	rec.Observe("c2", "query_qs_rankings", "end", 15)
	rec.Observe("c3", "evaluate_eligibility", "error", 7)
	snap := rec.Snapshot()
	if snap["get_student_profile"] != 42 || snap["query_qs_rankings"] != 15 || snap["evaluate_eligibility"] != 7 {
		t.Fatalf("unexpected tool durations: %+v", snap)
	}
	if rec.Errors() != 1 {
		t.Fatalf("errors=%d, want 1", rec.Errors())
	}
}

func TestLogEvent_RedactsAndEmitsJSON(t *testing.T) {
	var buf bytes.Buffer
	old := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(old)

	LogEvent(map[string]interface{}{
		"event":             "ai_request",
		"request_id":        "req_test",
		"route":             "/api/ai-chat",
		"cache_status":      "MISS",
		"error":             "user student@example.com failed with Bearer secret.token.value",
		"tool_durations_ms": map[string]int64{"query_qs_rankings": 12},
		"token_estimate":    17,
	})
	line := buf.String()
	if !strings.Contains(line, "TRU_AI_OBS {") {
		t.Fatalf("expected TRU_AI_OBS JSON line, got %q", line)
	}
	if strings.Contains(line, "student@example.com") || strings.Contains(line, "secret.token.value") {
		t.Fatalf("log line leaked PII/secret: %q", line)
	}
	for _, want := range []string{`"request_id":"req_test"`, `"cache_status":"MISS"`, `"token_estimate":17`} {
		if !strings.Contains(line, want) {
			t.Fatalf("log line missing %s: %q", want, line)
		}
	}
}

func TestEstimateTokens(t *testing.T) {
	if got := EstimateTokens(""); got != 0 {
		t.Fatalf("empty tokens=%d", got)
	}
	if got := EstimateTokens("12345678"); got != 2 {
		t.Fatalf("8 chars tokens=%d, want 2", got)
	}
}
