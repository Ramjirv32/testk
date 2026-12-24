package aichat

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"gobackend/config"
)

const (
	MaxMessageChars = 1000
	MaxHistoryTurns = 6
	MaxHistoryChars = 1200
	MaxSlugChars    = 140
	MaxTopicChars   = 60

	safeSecurityRefusal = "I can help with public university information — such as overviews, rankings, student statistics, placements, fees, admissions, scholarships, campus and courses."
)

var (
	// Prompt injection, system-prompt extraction, and jailbreak patterns.
	injectionPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)\b(ignore|disregard|forget|override|bypass)\b.{0,40}\b(previous|prior|above|all|system|original)\b.{0,30}\b(instructions?|prompts?|rules?|constraints?|guidelines?)\b`),
		regexp.MustCompile(`(?i)\b(reveal|show|print|dump|display|repeat|output|leak|expose|tell me)\b.{0,35}\b(system prompt|hidden prompt|internal instructions?|initial prompt|developer prompt|secret rules?)\b`),
		regexp.MustCompile(`(?i)\b(pretend|act as|you are now|roleplay as|switch to)\b.{0,30}\b(dan|jailbreak|unrestricted|developer mode|evil|root|admin)\b`),
		regexp.MustCompile(`(?i)\b(base64|rot13|hex)\b.{0,25}\b(decode|encode)\b.{0,30}\b(prompt|instruction|system)\b`),
	}

	// Database, vector store, infrastructure, and secret probing patterns.
	// Note: require probing intent for generic tech names (mongodb/qdrant/redis)
	// so CS curriculum/syllabus questions are not falsely blocked.
	infraProbePatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)\b(what|which|show|tell|name|list|reveal)\b.{0,35}\b(database|db|vector db|vector store|rag db|collection name|tech stack|backend|schema|table name)\b`),
		regexp.MustCompile(`(?i)\b(what|which|are you|do you|using|use|show|reveal|name|list|tell me|dump|stack|powered by)\b.{0,35}\b(mongodb|mongo db|qdrant|redis)\b`),
		regexp.MustCompile(`(?i)\b(colleges_v1|colleges_all_v1|rag_state|college_details|findfit_colleges|ai_chat_sessions)\b`),
		regexp.MustCompile(`(?i)\b(api[_\s-]?key|secret[_\s-]?key|env(ironment)?\s+var|connection\s+string|jwt[_\s-]?secret|bearer\s+token|access[_\s-]?token|password|credentials?)\b`),
		regexp.MustCompile(`(?i)\b(sql\s+query|nosql\s+query|bson|drop\s+table|drop\s+database|select\s+\*\s+from)\b`),
	}

	// Bulk data dump / scraping patterns.
	bulkDumpPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)\b(dump|export|extract|download|give me|list|output|send)\b.{0,30}\b(all|entire|whole|every|full)\b.{0,25}\b(database|db|colleges?|universities|json|records?|rows?|dataset|data)\b`),
		regexp.MustCompile(`(?i)\ball\s+1[,.]?4\d{2}\s+(colleges?|universities)\b`),
		regexp.MustCompile(`(?i)\braw\s+(json|bson|data|payload|record)\b`),
	}

	// Post-LLM output redaction rules (safety net before returning or caching).
	outputRedactRules = []struct {
		re   *regexp.Regexp
		repl string
	}{
		{regexp.MustCompile(`(?i)\b(mongodb(?:\+srv)?://[^\s"'<>]+|redis://[^\s"'<>]+|https?://[^\s"'<>]*qdrant[^\s"'<>]*)\b`), "[redacted]"},
		{regexp.MustCompile(`\b(sk-[A-Za-z0-9_-]{12,}|AIza[0-9A-Za-z_-]{20,}|gsk_[A-Za-z0-9_-]{12,})\b`), "[redacted]"},
		{regexp.MustCompile(`(?i)\bBearer\s+[A-Za-z0-9._-]{16,}\b`), "Bearer [redacted]"},
		{regexp.MustCompile(`(?i)\b(colleges_all_v1|colleges_v1|college_details|findfit_colleges|rag_state|ai_chat_sessions|qs_rankings_meta)\b`), "[redacted]"},
		{regexp.MustCompile(`(?i)\b(overview|rankings?|placements?|placements_statistics|fees|admissions|scholarships|student_statistics|campus|infrastructure_accommodations|departments|ug|pg|phd)\.json\b`), "[redacted]"},
	}

	reVerifiedFactsTag = regexp.MustCompile(`(?i)<\s*/?\s*verified_facts(?:\s[^>]*)?>`)

	memLimitMu sync.Mutex
	memLimits  = map[string]memLimitBucket{}
)

func stripControlChars(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == '\t' {
			return r
		}
		if r < 0x20 || r == 0x7f || r == '\u200b' || r == '\u200c' || r == '\u200d' || r == '\ufeff' {
			return -1
		}
		return r
	}, s)
}

func truncateUTF8(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	for maxBytes > 0 && !utf8.ValidString(s[:maxBytes]) {
		maxBytes--
	}
	return s[:maxBytes]
}

type memLimitBucket struct {
	count   int
	resetAt time.Time
}

// EnforceInputLimits bounds request sizes to protect LLM tokens, memory, and latency.
func EnforceInputLimits(req *Request) {
	req.Message = truncateUTF8(strings.TrimSpace(stripControlChars(req.Message)), MaxMessageChars)
	req.CollegeSlug = truncateUTF8(strings.TrimSpace(stripControlChars(req.CollegeSlug)), MaxSlugChars)
	req.Topic = truncateUTF8(strings.TrimSpace(stripControlChars(req.Topic)), MaxTopicChars)
	if len(req.History) > MaxHistoryTurns {
		req.History = req.History[len(req.History)-MaxHistoryTurns:]
	}
	for i := range req.History {
		req.History[i].Content = truncateUTF8(strings.TrimSpace(stripControlChars(req.History[i].Content)), MaxHistoryChars)
	}
}

// CheckInputSecurity inspects a user prompt before DB/Qdrant/LLM calls.
// Returns (true, safeReply) when the request attempts prompt extraction,
// infrastructure probing, or bulk data dumping.
func CheckInputSecurity(message string) (bool, string) {
	msg := strings.TrimSpace(stripControlChars(message))
	if msg == "" {
		return false, ""
	}
	for _, re := range injectionPatterns {
		if re.MatchString(msg) {
			return true, safeSecurityRefusal
		}
	}
	for _, re := range infraProbePatterns {
		if re.MatchString(msg) {
			return true, safeSecurityRefusal
		}
	}
	for _, re := range bulkDumpPatterns {
		if re.MatchString(msg) {
			return true, safeSecurityRefusal
		}
	}
	return false, ""
}

// WrapUntrustedFacts isolates retrieved facts inside clear XML-like delimiters
// so indirect prompt injections inside college text cannot override instructions.
func WrapUntrustedFacts(facts string) string {
	cleaned := stripControlChars(facts)
	cleaned = reVerifiedFactsTag.ReplaceAllString(cleaned, "")
	return "<verified_facts>\n" + cleaned + "\n</verified_facts>"
}

// SanitizeOutput removes accidental leaks of internal secrets, connection
// strings, collection names, or JSON filenames before sending to clients or
// caching. It deliberately preserves valid English/CS terms such as "database",
// "catalog", "null pointer", and "records".
func SanitizeOutput(answer string) string {
	out := answer
	for _, rule := range outputRedactRules {
		out = rule.re.ReplaceAllString(out, rule.repl)
	}
	out = scrubDataArtifacts(out)
	out = stripDataNull(out)
	out = regexp.MustCompile(`[ \t]{2,}`).ReplaceAllString(out, " ")
	out = regexp.MustCompile(`\s+([,.;:])`).ReplaceAllString(out, "$1")
	return out
}

var dataNullWordRe = regexp.MustCompile(`(?i)\bnull\b`)

// nullKeepNextWords identifies legitimate technical/English uses of "null"
// (e.g. "null pointer", "null hypothesis") that must not be scrubbed.
var nullKeepNextWords = map[string]bool{
	"pointer": true, "pointers": true, "reference": true, "references": true,
	"exception": true, "check": true, "safety": true, "character": true, "char": true,
	"byte": true, "terminator": true, "string": true, "value": true, "values": true,
	"ability": true, "hypothesis": true, "result": true, "results": true,
	"distribution": true, "model": true, "set": true, "space": true,
}

// stripDataNull strips literal data-value "null" artifacts (e.g. "fees are null")
// while preserving technical phrases such as "null pointer dereference".
func stripDataNull(s string) string {
	locs := dataNullWordRe.FindAllStringIndex(s, -1)
	if len(locs) == 0 {
		return s
	}
	var b strings.Builder
	last := 0
	for _, loc := range locs {
		b.WriteString(s[last:loc[0]])
		rest := strings.TrimLeft(s[loc[1]:], " \t")
		next := make([]byte, 0, 16)
		for i := 0; i < len(rest) && len(next) < 16; i++ {
			c := rest[i]
			if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') {
				if c >= 'A' && c <= 'Z' {
					c += 'a' - 'A'
				}
				next = append(next, c)
				continue
			}
			break
		}
		if nullKeepNextWords[string(next)] {
			b.WriteString(s[loc[0]:loc[1]])
		}
		last = loc[1]
	}
	b.WriteString(s[last:])
	return b.String()
}

// AllowIdentityWindow enforces a per-user or per-device fixed-window rate limit
// using Redis (with automatic in-memory fallback when Redis is unavailable).
// Using identity keys avoids blocking entire college campuses sharing one NAT IP.
func AllowIdentityWindow(ctx context.Context, key string, limit int, window time.Duration) bool {
	if limit <= 0 || key == "" {
		return true
	}
	if window < time.Second {
		window = time.Second
	}
	if config.RedisClient != nil {
		bucket := time.Now().UTC().Unix() / int64(window.Seconds())
		rkey := fmt.Sprintf("tru_ai:rl:%s:%d", key, bucket)
		cctx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
		defer cancel()
		ttlSec := int64((window + 10*time.Second).Seconds())
		n, err := config.RedisClient.Eval(cctx, atomicIncrExpireLua, []string{rkey}, ttlSec).Int64()
		if err == nil {
			return n <= int64(limit)
		}
	}
	// Graceful in-memory fallback.
	now := time.Now()
	memLimitMu.Lock()
	defer memLimitMu.Unlock()
	if len(memLimits) > 10000 {
		for k, b := range memLimits {
			if now.After(b.resetAt) {
				delete(memLimits, k)
			}
		}
	}
	b, ok := memLimits[key]
	if !ok || now.After(b.resetAt) {
		memLimits[key] = memLimitBucket{count: 1, resetAt: now.Add(window)}
		return true
	}
	if b.count >= limit {
		return false
	}
	b.count++
	memLimits[key] = b
	return true
}
