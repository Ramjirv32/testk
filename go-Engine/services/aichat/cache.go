package aichat

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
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
	if len(req.History) > 0 {
		return "", false
	}
	msgNorm := fold(req.Message)
	if msgNorm == "" {
		return "", false
	}
	uid := strings.TrimSpace(userID)
	in := aiagent.ParseIntent(ctx, req.Message, req.CollegeSlug, req.Topic)
	if in.NeedsAuth {
		// Never share personal profile/recommendation responses in public cache.
		if uid == "" {
			return "", false
		}
	}
	// Global intents (count, top) are independent of prior college/topic context.
	detected := DetectTopic(req.Message)
	slugNorm := strings.ToLower(strings.TrimSpace(req.CollegeSlug))
	topicNorm := strings.ToLower(strings.TrimSpace(req.Topic))
	if detected == "count" || detected == "top" || in.Topic == "qs_top" || in.Topic == "count" {
		slugNorm = ""
		topicNorm = in.Topic
	}
	raw := msgNorm + "|" + slugNorm + "|" + topicNorm
	if in.NeedsAuth {
		raw = "user:" + uid + "|" + raw
	}
	sum := sha256.Sum256([]byte(raw))
	ver := redisVersion(ctx)
	schemaTag := "response-schema-v3"
	if aiagent.IsAgentV2Enabled() {
		schemaTag = "response-schema-v4-agent"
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
		aiobs.RecordCache("HIT")
		return cached, "HIT", nil
	}

	inflightMu.Lock()
	if call, exists := inflight[key]; exists {
		inflightMu.Unlock()
		call.wg.Wait()
		aiobs.RecordCache("COALESCED")
		return call.resp, "COALESCED", call.err
	}
	call := &inflightCall{}
	call.wg.Add(1)
	inflight[key] = call
	inflightMu.Unlock()

	resp, err := AnswerWithEvents(ctx, req, userID, onEvent)
	call.resp = resp
	call.err = err

	if err == nil && resp.Answer != "" && !resp.SecurityBlocked {
		resp.Answer = SanitizeOutput(resp.Answer)
		call.resp = resp
		ttl := aiAnswerCacheTTL
		if resp.NotFound {
			ttl = aiNotFoundCacheTTL
		}
		redisSetJSON(ctx, key, resp, ttl)
	}

	inflightMu.Lock()
	delete(inflight, key)
	inflightMu.Unlock()
	call.wg.Done()

	aiobs.RecordCache("MISS")
	return resp, "MISS", err
}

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
		n, err := config.RedisClient.Incr(cctx, rkey).Result()
		if err == nil {
			if n == 1 {
				_ = config.RedisClient.Expire(cctx, rkey, 25*time.Hour).Err()
			}
			if int(n) > limit {
				return false, 0
			}
			return true, limit - int(n)
		}
	}
	return AllowGuestChat(key, limit)
}
