package aichat

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gobackend/services/aiagent"
	aichatsvc "gobackend/services/aichat"
	"gobackend/services/aiobs"
	"gobackend/utils"
)

func newRequestID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return "req_" + hex.EncodeToString(b)
}

func writeSSE(w http.ResponseWriter, flusher http.Flusher, event string, payload any) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return
	}
	_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, string(raw))
	if flusher != nil {
		flusher.Flush()
	}
}

// StreamV2 handles POST /api/ai-chat/stream when AI_STREAM_V2=true.
func StreamV2(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}
	if !strings.EqualFold(strings.TrimSpace(os.Getenv("AI_STREAM_V2")), "true") {
		utils.RespondJSON(w, http.StatusNotFound, map[string]string{
			"error": "Streaming v2 is disabled",
			"code":  "STREAM_V2_DISABLED",
		})
		return
	}

	req, ok := decodeChatRequest(w, r)
	if !ok {
		return
	}
	uid, guestID, ok := enforceChatRateLimit(w, r)
	if !ok {
		return
	}
	req.GuestID = guestID

	reqID := newRequestID()
	start := time.Now()
	rec := aiobs.NewToolRecorder()
	logStatus := "done"
	answerForLog := ""
	cacheStatus := "BYPASS"
	defer func() {
		aiobs.RecordRequest()
		aiobs.LogEvent(map[string]interface{}{
			"event":             "ai_request",
			"request_id":        reqID,
			"route":             "/api/ai-chat/stream",
			"cache_status":      cacheStatus,
			"tool_durations_ms": rec.Snapshot(),
			"token_estimate":    aiobs.EstimateTokens(req.Message, answerForLog),
			"duration_ms":       time.Since(start).Milliseconds(),
			"user_scope":        userScope(uid),
			"answer_chars":      len(answerForLog),
			"status":            logStatus,
			"tool_errors":       rec.Errors(),
		})
	}()

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Request-ID", reqID)
	w.WriteHeader(http.StatusOK)

	flusher, _ := w.(http.Flusher)
	var sseMu sync.Mutex
	emit := func(event string, payload any) {
		sseMu.Lock()
		defer sseMu.Unlock()
		writeSSE(w, flusher, event, payload)
	}

	emit("request_start", map[string]any{
		"version":    "v2",
		"request_id": reqID,
	})

	var deltaSent atomic.Bool
	req.OnDelta = func(chunk string) {
		if chunk == "" || r.Context().Err() != nil {
			return
		}
		deltaSent.Store(true)
		emit("answer_delta", map[string]any{
			"version":    "v2",
			"request_id": reqID,
			"delta":      chunk,
		})
	}

	ctx, cancel := context.WithTimeout(aiobs.WithRequestID(r.Context(), reqID), 75*time.Second)
	defer cancel()

	// Use the versioned Redis answer cache + singleflight coalescing so repeated
	// questions (especially large UG/PG/PhD/department/scholarship sections) are
	// served from cache instead of re-running the LLM/tool pipeline. On a cache
	// HIT no tool events fire — only blocks/answer_delta/done are emitted, so no
	// progress is faked.
	resp, cs, err := aichatsvc.AnswerCachedForUserWithEvents(ctx, req, uid, func(ev aiagent.ToolCallEvent) {
		rec.Observe(ev.CallID, ev.Name, ev.Status, ev.Duration)
		evName := "tool_start"
		if ev.Status == "end" {
			evName = "tool_end"
		} else if ev.Status == "error" {
			evName = "tool_error"
		}
		payload := map[string]any{
			"version":      "v2",
			"request_id":   reqID,
			"tool_call_id": ev.CallID,
			"tool_name":    ev.Name,
			"label":        ev.Label,
			"duration_ms":  ev.Duration,
		}
		if ev.Status == "error" || ev.Error != "" {
			payload["error"] = "Step could not be completed."
		}
		emit(evName, payload)
	})

	if cs != "" {
		cacheStatus = cs
	}
	if r.Context().Err() != nil {
		logStatus = "cancelled"
		emit("cancelled", map[string]any{
			"version":    "v2",
			"request_id": reqID,
		})
		return
	}
	if err != nil {
		logStatus = "error"
		emit("error", map[string]any{
			"version":    "v2",
			"request_id": reqID,
			"error":      "We couldn't complete that request right now. Please try again.",
		})
		return
	}

	if resp.Answer != "" && !resp.SecurityBlocked {
		resp.Answer = aichatsvc.SanitizeOutput(resp.Answer)
	}

	if len(resp.Blocks) > 0 {
		emit("blocks", map[string]any{
			"version":    "v2",
			"request_id": reqID,
			"blocks":     resp.Blocks,
			"college":    resp.College,
			"topic":      resp.Topic,
			"sources":    resp.Sources,
		})
	}
	if resp.Answer != "" && !deltaSent.Load() {
		for _, chunk := range chunkAnswerDeltas(resp.Answer, 64) {
			if r.Context().Err() != nil {
				logStatus = "cancelled"
				emit("cancelled", map[string]any{
					"version":    "v2",
					"request_id": reqID,
				})
				return
			}
			emit("answer_delta", map[string]any{
				"version":    "v2",
				"request_id": reqID,
				"delta":      chunk,
			})
		}
	}
	// Answer text has already been streamed via answer_delta frames (either
	// incrementally from the LLM or chunked above); send completion metadata
	// and blocks in done without duplicating the full answer on the wire.
	doneResp := resp
	if resp.Answer != "" {
		doneResp.Answer = ""
	}
	emit("done", map[string]any{
		"version":    "v2",
		"request_id": reqID,
		"response":   doneResp,
	})
	logStatus = "ok"
	answerForLog = resp.Answer
}

func chunkAnswerDeltas(s string, maxRunes int) []string {
	r := []rune(s)
	if len(r) <= maxRunes || maxRunes <= 0 {
		return []string{s}
	}
	var out []string
	for start := 0; start < len(r); {
		end := start + maxRunes
		if end >= len(r) {
			out = append(out, string(r[start:]))
			break
		}
		// Break at whitespace when nearby to keep words intact.
		cut := end
		for j := end; j > start+maxRunes/2; j-- {
			if r[j-1] == ' ' || r[j-1] == '\n' {
				cut = j
				break
			}
		}
		out = append(out, string(r[start:cut]))
		start = cut
	}
	return out
}
