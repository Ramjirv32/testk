package aichat

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"

	"gobackend/services/aiobs"
)

// launchShadow runs the legacy v1 pipeline in the background when
// RAG_SHADOW=true and records a redacted parity/latency comparison against the
// v2 workflow response. It never blocks or alters the user-facing response.
func launchShadow(req Request, v2 Response, v2Latency time.Duration) {
	reqCopy := req
	reqCopy.History = append([]ChatMessage(nil), req.History...)
	v2Topic := v2.Topic
	v2AnswerLen := len(v2.Answer)
	v2Blocks := len(v2.Blocks)
	qHash := queryHash(req.Message)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		start := time.Now()
		v1, err := answerLegacy(ctx, reqCopy)
		v1Latency := time.Since(start)
		if err != nil {
			aiobs.RecordShadow(false, v1Latency, v2Latency)
			aiobs.LogEvent(map[string]interface{}{
				"event":      "ai_shadow",
				"status":     "v1_error",
				"match":      false,
				"query_hash": qHash,
				"v1_ms":      v1Latency.Milliseconds(),
				"v2_ms":      v2Latency.Milliseconds(),
				"v2_topic":   v2Topic,
				"v2_blocks":  v2Blocks,
			})
			return
		}
		match := shadowTopicsMatch(v1.Topic, v2Topic) && strings.TrimSpace(v1.Answer) != "" && v2AnswerLen > 0
		aiobs.RecordShadow(match, v1Latency, v2Latency)
		aiobs.LogEvent(map[string]interface{}{
			"event":      "ai_shadow",
			"status":     "compared",
			"match":      match,
			"query_hash": qHash,
			"v1_topic":   v1.Topic,
			"v2_topic":   v2Topic,
			"v1_blocks":  len(v1.Blocks),
			"v2_blocks":  v2Blocks,
			"v1_chars":   len(v1.Answer),
			"v2_chars":   v2AnswerLen,
			"v1_ms":      v1Latency.Milliseconds(),
			"v2_ms":      v2Latency.Milliseconds(),
		})
	}()
}

// shadowTopicsMatch maps v1 and v2 topic names into coarse families for
// parity comparison (the v2 workflow uses newer topic labels).
func shadowTopicsMatch(v1Topic, v2Topic string) bool {
	family := func(t string) string {
		switch strings.ToLower(strings.TrimSpace(t)) {
		case "count":
			return "count"
		case "top", "rankings", "qs_top":
			return "rankings"
		case "college_list":
			return "list"
		case "greeting", "general", "help":
			return "general"
		case "recommendation":
			return "recommendation"
		default:
			return strings.ToLower(strings.TrimSpace(t))
		}
	}
	return family(v1Topic) == family(v2Topic)
}

func queryHash(msg string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(msg))))
	return hex.EncodeToString(sum[:8])
}
