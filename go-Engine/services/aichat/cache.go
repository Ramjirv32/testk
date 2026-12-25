package aichat

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"sort"
	"strings"
	"sync"
	"time"

	"gobackend/config"
	"gobackend/services/aiagent"
	"gobackend/services/aiobs"
	"gobackend/services/cache"
)

const (
	aiAnswerCacheTTL     = 6 * time.Hour
	aiSectionCacheTTL    = 6 * time.Hour
	aiNotFoundCacheTTL   = 10 * time.Minute
	aiCountryCacheTTL    = 30 * time.Minute
	aiOnboardingCacheTTL = 30 * time.Minute
	aiTotalsCacheTTL     = 30 * time.Minute
	redisOpTimeout       = 1500 * time.Millisecond
)

// isHeavySectionTopic reports whether a topic returns large structured blocks
// (UG/PG/PhD programmes share the "programs" topic, plus departments and
// scholarships). These are cached per college+section so repeat questions skip
// rebuilding/LLM work and don't waste tokens.
func isHeavySectionTopic(topic string) bool {
	switch strings.ToLower(strings.TrimSpace(topic)) {
	case "programs", "departments", "scholarships":
		return true
	}
	return false
}

// sectionCacheKey builds a versioned per-college, per-section cache key.
func sectionCacheKey(ctx context.Context, collegeID, topic string) string {
	if strings.TrimSpace(collegeID) == "" {
		return ""
	}
	ver := redisVersion(ctx)
	return "tru_ai:sec:v" + ver + ":v1:" + strings.TrimSpace(collegeID) + ":" + strings.ToLower(strings.TrimSpace(topic))
}

func redisVersion(ctx context.Context) string {
	if config.RedisClient == nil {
		return "0"
	}
	cctx, cancel := context.WithTimeout(ctx, redisOpTimeout)
	defer cancel()
	val, err := config.RedisClient.Get(cctx, cache.TruAICacheVersionKey).Result()
	if err != nil || strings.TrimSpace(val) == "" {
		return "0"
	}
	return strings.TrimSpace(val)
}

func bumpRedisVersion() {
	cache.BumpTruAICacheVersion()
}

// normalizedAnswerKey builds a deterministic cache key from the global cache
// version, normalized question text, target college slug, and topic.
// Follow-up turns with conversation history bypass the shared cache so
// personalized context never leaks between users.
func normalizedAnswerKey(ctx context.Context, req Request) (string, bool) {
	return normalizedAnswerKeyForUser(ctx, req, "")
}

func normalizedAnswerKeyForUser(ctx context.Context, req Request, userID string) (string, bool) {
	if req.SkipLLM {
		return "", false
	}
	nonEmptyHist := 0
	for _, h := range req.History {
		if strings.TrimSpace(h.Content) != "" {
			nonEmptyHist++
		}
	}
	msgNorm := fold(req.Message)
	if msgNorm == "" {
		return "", false
	}
	uid := strings.TrimSpace(userID)
	in := aiagent.ParseIntent(ctx, req.Message, req.CollegeSlug, req.Topic)
	personal := in.NeedsAuth || aiagent.LooksPersonalQuery(req.Message)
	if personal && uid == "" {
		// Never share personal profile/recommendation responses in public cache.
		return "", false
	}
	// Multi-turn ReAct conversations depend on prior turns, so bypass shared
	// answer caching unless this is an explicit UI section chip click.
	if aiagent.IsAgentV2Enabled() && nonEmptyHist > 0 && (strings.TrimSpace(req.CollegeSlug) == "" || strings.TrimSpace(req.Topic) == "") {
		return "", false
	}
	// Global intents (count, top, college_list) are independent of prior college/topic context.
	detected := DetectTopic(req.Message)
	slugNorm := strings.ToLower(strings.TrimSpace(req.CollegeSlug))
	topicNorm := strings.ToLower(strings.TrimSpace(req.Topic))
	if detected == "count" || detected == "top" || in.Topic == "qs_top" || in.Topic == "count" || in.Topic == "college_list" {
		slugNorm = ""
		topicNorm = in.Topic
	} else if nonEmptyHist > 0 && slugNorm == "" && strings.TrimSpace(req.SessionID) == "" {
		// Unscoped follow-up with no slug or server session_id cannot be safely keyed.
		return "", false
	}
	// Always include server-side active college + topic + level + shaping filters
	// when SessionID is present (even when the frontend also sends collegeSlug),
	// so "just course name and link" after UG vs after PG never collide.
	canonParts := []string{msgNorm, slugNorm, topicNorm}
	if sid := strings.TrimSpace(req.SessionID); sid != "" {
		scope := aiagent.WorkspaceScope(uid, req.GuestID)
		st := aiagent.LoadConversationStateWithHandoff(ctx, scope, req.GuestID, sid)
		if st.ActiveCollegeSlug != "" {
			cols := append([]string(nil), st.Filters.Columns...)
			sort.Strings(cols)
			canonParts = append(canonParts,
				"scope="+scope,
				"st_slug="+st.ActiveCollegeSlug,
				"st_topic="+st.ActiveTopic,
				"st_lvl="+strings.ToUpper(strings.TrimSpace(st.Filters.Level)),
				"st_cols="+strings.Join(cols, ","),
				fmt.Sprintf("st_lim=%d", st.Filters.Limit),
				"st_fmt="+strings.ToLower(strings.TrimSpace(st.Filters.Format)),
			)
		} else {
			canonParts = append(canonParts, "scope="+scope, "st_empty=1")
		}
	}
	raw := strings.Join(canonParts, "|")
	if personal {
		raw = "user:" + uid + "|" + raw
	}
	sum := sha256.Sum256([]byte(raw))
	ver := redisVersion(ctx)
	schemaTag := "response-schema-v5"
	if aiagent.IsAgentV2Enabled() {
		schemaTag = "response-schema-v8-sources"
	}
	return "tru_ai:ans:v" + ver + ":" + schemaTag + ":" + hex.EncodeToString(sum[:16]), true
}

func redisGetJSON(ctx context.Context, key string, dst interface{}) bool {
	if config.RedisClient == nil || key == "" {
		return false
	}
	cctx, cancel := context.WithTimeout(ctx, redisOpTimeout)
	defer cancel()
	raw, err := config.RedisClient.Get(cctx, key).Result()
	if err != nil || raw == "" {
		return false
	}
	if err := json.Unmarshal([]byte(raw), dst); err != nil {
		return false
	}
	return true
}

func redisSetJSON(ctx context.Context, key string, val interface{}, ttl time.Duration) {
	if config.RedisClient == nil || key == "" {
		return
	}
	data, err := json.Marshal(val)
	if err != nil {
		return
	}
	cctx, cancel := context.WithTimeout(ctx, redisOpTimeout)
	defer cancel()
	if err := config.RedisClient.Set(cctx, key, data, ttl).Err(); err != nil {
		log.Printf(" Warning: failed to cache TRU AI key %s: %v", key, err)
	}
}

// ---------- In-process singleflight coalescing for concurrent identical questions ----------

type inflightCall struct {
	wg   sync.WaitGroup
	resp Response
	err  error
}

var (
	inflightMu sync.Mutex
	inflight   = map[string]*inflightCall{}
)

// AnswerCached checks the versioned Redis cache first, coalesces concurrent
// identical uncached requests (preventing thundering-herd LLM/DB spikes when
// 100+ users ask the same question), and caches the fresh answer in Redis.
// Returns (response, cacheStatus, error) where cacheStatus is HIT | MISS | COALESCED | BYPASS.
func AnswerCached(ctx context.Context, req Request) (Response, string, error) {
	return AnswerCachedForUser(ctx, req, "")
}

func AnswerCachedForUser(ctx context.Context, req Request, userID string) (Response, string, error) {
	return AnswerCachedForUserWithEvents(ctx, req, userID, nil)
}

// AnswerCachedForUserWithEvents is the event-aware variant used by handlers so
// tool progress can be streamed and tool_durations_ms logged.
func AnswerCachedForUserWithEvents(ctx context.Context, req Request, userID string, onEvent func(aiagent.ToolCallEvent)) (Response, string, error) {
	key, cacheable := normalizedAnswerKeyForUser(ctx, req, userID)
	if !cacheable {
		resp, err := AnswerWithEvents(ctx, req, userID, onEvent)
		if err == nil && resp.Answer != "" && !resp.SecurityBlocked {
			resp.Answer = SanitizeOutput(resp.Answer)
		}
		aiobs.RecordCache("BYPASS")
		return resp, "BYPASS", err
	}

	var cached Response
	if redisGetJSON(ctx, key, &cached) && cached.Answer != "" {
		syncConversationStateFromResponse(ctx, userID, req.GuestID, req.SessionID, cached)
		aiobs.RecordCache("HIT")
		return cached, "HIT", nil
	}

	inflightMu.Lock()
	if call, exists := inflight[key]; exists {
		inflightMu.Unlock()
		doneCh := make(chan struct{})
		go func() {
			call.wg.Wait()
			close(doneCh)
		}()
		select {
		case <-ctx.Done():
			return Response{}, "CANCELLED", ctx.Err()
		case <-doneCh:
			if call.err == nil {
				syncConversationStateFromResponse(ctx, userID, req.GuestID, req.SessionID, call.resp)
			}
			aiobs.RecordCache("COALESCED")
			return call.resp, "COALESCED", call.err
		}
	}
	call := &inflightCall{}
	call.wg.Add(1)
	inflight[key] = call
	inflightMu.Unlock()

	leaderCtx, leaderCancel := context.WithTimeout(context.WithoutCancel(ctx), 75*time.Second)
	var resp Response
	var err error
	func() {
		defer leaderCancel()
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("aichat panic recovered: %v", r)
			}
			call.resp = resp
			call.err = err
			inflightMu.Lock()
			delete(inflight, key)
			inflightMu.Unlock()
			call.wg.Done()
		}()
		resp, err = AnswerWithEvents(leaderCtx, req, userID, onEvent)
	}()

	if shouldCacheSuccessfulResponse(resp, err) {
		resp.Answer = SanitizeOutput(resp.Answer)
		ttl := aiAnswerCacheTTL
		if resp.NotFound {
			ttl = aiNotFoundCacheTTL
		}
		writeCtx, writeCancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		redisSetJSON(writeCtx, key, resp, ttl)
		writeCancel()
	}

	aiobs.RecordCache("MISS")
	return resp, "MISS", err
}

// shouldCacheResponse prevents security-blocked and personalized responses
// (e.g. LLM-routed eligibility recommendations for logged-in users) from ever
// being written to Redis or shared across users.
func shouldCacheResponse(resp Response) bool {
	return resp.Answer != "" && !resp.SecurityBlocked && !resp.Personalized && !resp.SkipCache
}

// shouldCacheSuccessfulResponse requires a successful (nil error) response so
// partial answers from errored calls are never persisted.
func shouldCacheSuccessfulResponse(resp Response, err error) bool {
	return err == nil && shouldCacheResponse(resp)
}

const atomicIncrExpireLua = `
local n = redis.call('INCR', KEYS[1])
if n == 1 then
  redis.call('EXPIRE', KEYS[1], tonumber(ARGV[1]))
end
return n
`

// AllowGuestChatDistributed enforces the daily guest limit in Redis when
// available (so multi-instance deployments share the same counter) and falls
// back to the in-memory limiter if Redis is unavailable.
func AllowGuestChatDistributed(ctx context.Context, key string, limit int) (bool, int) {
	if limit <= 0 {
		return true, 0
	}
	key = strings.TrimSpace(key)
	if key == "" {
		return true, limit
	}
	if config.RedisClient != nil {
		today := time.Now().UTC().Format("2006-01-02")
		rkey := fmt.Sprintf("tru_ai:guest:%s:%s", today, key)
		cctx, cancel := context.WithTimeout(ctx, redisOpTimeout)
		defer cancel()
		n, err := config.RedisClient.Eval(cctx, atomicIncrExpireLua, []string{rkey}, int64((25 * time.Hour).Seconds())).Int64()
		if err == nil {
			if int(n) > limit {
				return false, 0
			}
			return true, limit - int(n)
		}
	}
	return AllowGuestChat(key, limit)
}
