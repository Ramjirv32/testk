// Package aiobs provides PII-safe structured observability for TRU AI:
// redacted JSON log lines, in-process counters (cache hit ratio, LLM fallback
// rate, shadow parity) and per-request tool duration collection. It has no
// dependencies on other gobackend packages, so aiagent, aichat and controllers
// can all import it without cycles.
package aiobs

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

type ctxKey string

const requestIDKey ctxKey = "tru_ai_request_id"

// WithRequestID attaches the request ID to ctx for downstream logs/shadow.
func WithRequestID(ctx context.Context, id string) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, requestIDKey, strings.TrimSpace(id))
}

// RequestID returns the request ID carried by ctx ("" when absent).
func RequestID(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	if v, ok := ctx.Value(requestIDKey).(string); ok {
		return v
	}
	return ""
}

type metricsState struct {
	requests       atomic.Int64
	cacheHits      atomic.Int64
	cacheMisses    atomic.Int64
	cacheCoalesced atomic.Int64
	cacheBypass    atomic.Int64
	llmCalls       atomic.Int64
	llmFallbacks   atomic.Int64
	shadowTotal    atomic.Int64
	shadowMatched  atomic.Int64
	shadowMismatch atomic.Int64
	shadowV1Nanos  atomic.Int64
	shadowV2Nanos  atomic.Int64
}

var m metricsState

// RecordRequest increments the total AI request counter.
func RecordRequest() { m.requests.Add(1) }

// RecordCache records a cache outcome: HIT | MISS | COALESCED | BYPASS.
func RecordCache(status string) {
	switch strings.ToUpper(strings.TrimSpace(status)) {
	case "HIT":
		m.cacheHits.Add(1)
	case "MISS":
		m.cacheMisses.Add(1)
	case "COALESCED":
		m.cacheCoalesced.Add(1)
	case "BYPASS":
		m.cacheBypass.Add(1)
	}
}

// RecordLLMCall records one LLM invocation and whether a deterministic
// fallback (template or rule-based router) was used instead/after failure.
func RecordLLMCall(fallback bool) {
	m.llmCalls.Add(1)
	if fallback {
		m.llmFallbacks.Add(1)
	}
}

// RecordShadow records a shadow comparison result between v1 and v2.
func RecordShadow(match bool, v1, v2 time.Duration) {
	m.shadowTotal.Add(1)
	if match {
		m.shadowMatched.Add(1)
	} else {
		m.shadowMismatch.Add(1)
	}
	if v1 > 0 {
		m.shadowV1Nanos.Add(int64(v1))
	}
	if v2 > 0 {
		m.shadowV2Nanos.Add(int64(v2))
	}
}

func ratio(num, den int64) float64 {
	if den <= 0 {
		return 0
	}
	return float64(num) / float64(den)
}

// MetricsSnapshot returns aggregate counters without any PII. Safe for health,
// admin dashboards and alerting.
func MetricsSnapshot() map[string]interface{} {
	hits := m.cacheHits.Load()
	misses := m.cacheMisses.Load()
	coalesced := m.cacheCoalesced.Load()
	bypass := m.cacheBypass.Load()
	llmCalls := m.llmCalls.Load()
	llmFallbacks := m.llmFallbacks.Load()
	shadowTotal := m.shadowTotal.Load()
	shadowMatched := m.shadowMatched.Load()
	shadowMismatch := m.shadowMismatch.Load()
	shadowV1 := m.shadowV1Nanos.Load()
	shadowV2 := m.shadowV2Nanos.Load()

	var v1AvgMs, v2AvgMs float64
	if shadowTotal > 0 {
		v1AvgMs = float64(shadowV1) / float64(shadowTotal) / 1e6
		v2AvgMs = float64(shadowV2) / float64(shadowTotal) / 1e6
	}
	cacheable := hits + misses + coalesced
	return map[string]interface{}{
		"requests":             m.requests.Load(),
		"cache_hits":           hits,
		"cache_misses":         misses,
		"cache_coalesced":      coalesced,
		"cache_bypass":         bypass,
		"cache_hit_ratio":      ratio(hits, cacheable),
		"cache_coalesced_rate": ratio(coalesced, cacheable),
		"llm_calls":            llmCalls,
		"llm_fallbacks":        llmFallbacks,
		"llm_fallback_rate":    ratio(llmFallbacks, llmCalls),
		"shadow": map[string]interface{}{
			"total":      shadowTotal,
			"matched":    shadowMatched,
			"mismatched": shadowMismatch,
			"match_rate": ratio(shadowMatched, shadowTotal),
			"v1_avg_ms":  round2(v1AvgMs),
			"v2_avg_ms":  round2(v2AvgMs),
		},
	}
}

func round2(v float64) float64 {
	return float64(int64(v*100+0.5)) / 100
}

// ResetMetricsForTest clears counters (used by tests only).
func ResetMetricsForTest() {
	m.requests.Store(0)
	m.cacheHits.Store(0)
	m.cacheMisses.Store(0)
	m.cacheCoalesced.Store(0)
	m.cacheBypass.Store(0)
	m.llmCalls.Store(0)
	m.llmFallbacks.Store(0)
	m.shadowTotal.Store(0)
	m.shadowMatched.Store(0)
	m.shadowMismatch.Store(0)
	m.shadowV1Nanos.Store(0)
	m.shadowV2Nanos.Store(0)
}

// EstimateTokens gives a cheap token estimate (~4 chars per token) for logs.
func EstimateTokens(parts ...string) int {
	total := 0
	for _, p := range parts {
		total += utf8.RuneCountInString(p)
	}
	if total <= 0 {
		return 0
	}
	return (total + 3) / 4
}

var (
	reJWT        = regexp.MustCompile(`eyJ[A-Za-z0-9_-]{4,}\.[A-Za-z0-9_-]{4,}\.[A-Za-z0-9_-]{4,}`)
	reBearer     = regexp.MustCompile(`(?i)\bBearer\s+[A-Za-z0-9._~+/=-]+`)
	reEmail      = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`)
	reSensitive  = regexp.MustCompile(`(?i)\b(authorization|proxy-authorization|cookie|set-cookie|bos_jwt|tru_ai_guest_id|api[_-]?key|password|passwd|secret|token)\b\s*[=:]\s*("[^"]*"|'[^']*'|[^\s,;&}]+)`)
	reLongSecret = regexp.MustCompile(`[A-Za-z0-9_\-]{48,}`)
)

var sensitiveEnvKeys = []string{
	"JWT_SECRET", "RAG_LLM_API_KEY", "EMBED_API_KEY", "QDRANT_API_KEY",
	"SMTP_PASSWORD", "ADMIN_PASSWORD", "MONGO_URI", "REDIS_PASSWORD",
	"OPENAI_API_KEY", "MINIO_SECRET_KEY", "RABBITMQ_URL",
}

// Redact scrubs JWTs, cookies, bearer tokens, emails, API keys/passwords and
// literal secret env values from a string before it reaches logs.
func Redact(s string) string {
	if s == "" {
		return s
	}
	for _, k := range sensitiveEnvKeys {
		if v := strings.TrimSpace(os.Getenv(k)); len(v) >= 6 {
			s = strings.ReplaceAll(s, v, "[REDACTED]")
		}
	}
	s = reJWT.ReplaceAllString(s, "[REDACTED_JWT]")
	s = reBearer.ReplaceAllString(s, "Bearer [REDACTED]")
	s = reEmail.ReplaceAllString(s, "[REDACTED_EMAIL]")
	s = reSensitive.ReplaceAllString(s, "$1=[REDACTED]")
	s = reLongSecret.ReplaceAllString(s, "[REDACTED_TOKEN]")
	if len(s) > 500 {
		r := []rune(s)
		if len(r) > 500 {
			s = string(r[:500]) + "…"
		}
	}
	return s
}

func sanitizeValue(v interface{}) interface{} {
	switch x := v.(type) {
	case string:
		return Redact(x)
	case []string:
		out := make([]string, len(x))
		for i, s := range x {
			out[i] = Redact(s)
		}
		return out
	case map[string]int64:
		out := make(map[string]int64, len(x))
		for k, n := range x {
			out[k] = n
		}
		return out
	case map[string]interface{}:
		out := make(map[string]interface{}, len(x))
		for k, val := range x {
			out[k] = sanitizeValue(val)
		}
		return out
	default:
		return v
	}
}

// LogEvent emits a single redacted JSON structured log line prefixed with
// "TRU_AI_OBS ". Never pass user messages, emails or raw tokens in fields, but
// Redact scrubs them anyway as defense-in-depth.
func LogEvent(fields map[string]interface{}) {
	if fields == nil {
		fields = map[string]interface{}{}
	}
	clean := make(map[string]interface{}, len(fields)+1)
	for k, v := range fields {
		clean[k] = sanitizeValue(v)
	}
	if _, ok := clean["ts"]; !ok {
		clean["ts"] = time.Now().UTC().Format(time.RFC3339Nano)
	}
	if _, ok := clean["event"]; !ok {
		clean["event"] = "ai_event"
	}
	raw, err := json.Marshal(clean)
	if err != nil {
		return
	}
	log.Printf(" TRU_AI_OBS %s", string(raw))
}

// ToolRecorder collects per-tool durations from ToolCallEvent streams for
// tool_durations_ms logging without importing aiagent.
type ToolRecorder struct {
	mu        sync.Mutex
	durations map[string]int64
	errors    int
}

func NewToolRecorder() *ToolRecorder {
	return &ToolRecorder{durations: map[string]int64{}}
}

// Observe records a tool lifecycle event (safe to call concurrently).
func (t *ToolRecorder) Observe(callID, name, status string, durationMs int64) {
	if t == nil {
		return
	}
	if status != "end" && status != "error" {
		return
	}
	if name == "" {
		name = "unknown"
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if durationMs < 0 {
		durationMs = 0
	}
	t.durations[name] += durationMs
	if status == "error" {
		t.errors++
	}
}

// Snapshot returns a copy of tool name -> total duration in ms.
func (t *ToolRecorder) Snapshot() map[string]int64 {
	out := map[string]int64{}
	if t == nil {
		return out
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	for k, v := range t.durations {
		out[k] = v
	}
	return out
}

// Errors returns how many tool error events were observed.
func (t *ToolRecorder) Errors() int {
	if t == nil {
		return 0
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.errors
}
