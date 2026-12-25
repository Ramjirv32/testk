package aiagent

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"time"

	"gobackend/config"
)

const (
	sessionStateTTL        = 24 * time.Hour
	maxInMemorySessionKeys = 5000
	// MaxSessionContextChars caps rolling Redis chat memory at 100,000 chars (1 lakh).
	// When new turns exceed this budget, the oldest turns are automatically evicted.
	MaxSessionContextChars = 100000
)

// ConversationFilters holds active structured slot filters across turns.
type ConversationFilters struct {
	Level    string   `json:"level,omitempty"` // UG, PG, PhD
	Country  string   `json:"country,omitempty"`
	City     string   `json:"city,omitempty"`
	Region   string   `json:"region,omitempty"`
	Year     int      `json:"year,omitempty"`
	RankFrom int      `json:"rank_from,omitempty"`
	RankTo   int      `json:"rank_to,omitempty"`
	Limit    int      `json:"limit,omitempty"`
	Columns  []string `json:"columns,omitempty"` // e.g. ["name", "link"]
	Format   string   `json:"format,omitempty"`  // table, chart, summary
}

// ShownCollegeRef records a college shown to the user in a recent turn so
// follow-ups like "best ranking out of this 10" resolve in 1 batch call.
type ShownCollegeRef struct {
	Slug         string `json:"slug"`
	Name         string `json:"name"`
	Country      string `json:"country,omitempty"`
	QSRank       int    `json:"qs_rank,omitempty"`
	NationalRank string `json:"national_rank,omitempty"`
}

// ConversationState stores server-side multi-turn context per chat session.
type ConversationState struct {
	SessionID         string              `json:"session_id"`
	UserScope         string              `json:"user_scope"`
	ActiveCollegeID   string              `json:"active_college_id,omitempty"`
	ActiveCollegeSlug string              `json:"active_college_slug,omitempty"`
	ActiveCollegeName string              `json:"active_college_name,omitempty"`
	ActiveTopic       string              `json:"active_topic,omitempty"`
	ActiveSubtopic    string              `json:"active_subtopic,omitempty"`
	LastTurnSummary   string              `json:"last_turn_summary,omitempty"`
	Turns             []HistoryTurn       `json:"turns,omitempty"`
	LastShownColleges []ShownCollegeRef   `json:"last_shown_colleges,omitempty"`
	Filters           ConversationFilters `json:"filters,omitempty"`
	UpdatedAt         int64               `json:"updated_at"`
}

// CanonicalRoutePlan is the strict JSON routing contract emitted by the
// universal structured router (RouteWithLLM).
type CanonicalRoutePlan struct {
	Action             string              `json:"action"`        // get_college_section | list_colleges | query_qs_rankings | semantic_search | evaluate_eligibility | count_colleges | compare | ask_which_college | clarify | off_topic
	CollegeScope       string              `json:"college_scope"` // keep_active | switch_to_named | clear_active
	CollegeQuery       string              `json:"college_query,omitempty"`
	Topic              string              `json:"topic,omitempty"`
	Filters            ConversationFilters `json:"filters,omitempty"`
	StandaloneRAGQuery string              `json:"standalone_rag_query,omitempty"`
}

var (
	memSessionsMu sync.RWMutex
	memSessions   = map[string]ConversationState{}
)

func sessionStateKey(userScope, sessionID string) string {
	scope := strings.TrimSpace(userScope)
	if scope == "" {
		scope = "guest:anon"
	}
	sid := strings.TrimSpace(sessionID)
	if sid == "" {
		return ""
	}
	return "tru_ai:sess:" + scope + ":" + sid
}

// WorkspaceScope computes the server-side isolation scope for ConversationState
// and cache keys. Authenticated users scope by user:<uid>; unlogged guests scope
// by their HttpOnly device cookie guest:<guestID> so guests never share state.
func WorkspaceScope(userID, guestID string) string {
	if u := strings.TrimSpace(userID); u != "" {
		return "user:" + u
	}
	if g := strings.ToLower(strings.TrimSpace(guestID)); g != "" {
		return "guest:" + g
	}
	return "guest:anon"
}

func hasConversationState(st ConversationState) bool {
	return st.ActiveCollegeSlug != "" ||
		st.ActiveCollegeID != "" ||
		st.ActiveTopic != "" ||
		st.ActiveSubtopic != "" ||
		len(st.Turns) > 0 ||
		len(st.LastShownColleges) > 0 ||
		st.Filters.Level != "" ||
		len(st.Filters.Columns) > 0 ||
		st.Filters.Limit > 0 ||
		st.Filters.Country != "" ||
		st.Filters.City != "" ||
		st.Filters.Region != ""
}

// AppendSessionTurns appends a user+assistant turn pair and automatically
// compacts/evicts the oldest turns whenever total stored characters exceed maxChars
// (default MaxSessionContextChars = 100,000).
func AppendSessionTurns(st *ConversationState, userMsg, assistantMsg string, maxChars int) {
	if st == nil {
		return
	}
	if maxChars <= 0 {
		maxChars = MaxSessionContextChars
	}
	if u := strings.TrimSpace(userMsg); u != "" {
		st.Turns = append(st.Turns, HistoryTurn{Role: "user", Content: u})
	}
	if a := strings.TrimSpace(assistantMsg); a != "" {
		st.Turns = append(st.Turns, HistoryTurn{Role: "assistant", Content: a})
	}
	total := 0
	for _, t := range st.Turns {
		total += len(t.Content)
	}
	for total > maxChars && len(st.Turns) > 2 {
		total -= len(st.Turns[0].Content)
		st.Turns = st.Turns[1:]
	}
	// If a single massive turn still exceeds maxChars, trim the oldest remaining entry.
	if total > maxChars && len(st.Turns) > 0 {
		excess := total - maxChars
		if excess < len(st.Turns[0].Content) {
			st.Turns[0].Content = st.Turns[0].Content[excess:]
		}
	}
}

// LoadConversationStateWithHandoff loads ConversationState for (userScope, sessionID)
// and, when an authenticated user has no state yet for this session, migrates any
// existing guest state from the same browser's guestID cookie so mid-chat login
// preserves the active college, topic, and filters.
func LoadConversationStateWithHandoff(ctx context.Context, userScope, guestID, sessionID string) ConversationState {
	st := LoadConversationState(ctx, userScope, sessionID)
	if hasConversationState(st) || strings.TrimSpace(sessionID) == "" {
		return st
	}
	if !strings.HasPrefix(strings.TrimSpace(userScope), "user:") {
		return st
	}
	gid := strings.ToLower(strings.TrimSpace(guestID))
	if gid == "" {
		return st
	}
	guestScope := "guest:" + gid
	guestSt := LoadConversationState(ctx, guestScope, sessionID)
	if !hasConversationState(guestSt) {
		return st
	}
	guestSt.UserScope = st.UserScope
	guestSt.SessionID = st.SessionID
	SaveConversationState(ctx, guestSt)
	return guestSt
}

// LoadConversationState loads the server-side ConversationState for (userScope, sessionID)
// from Redis (or in-memory fallback when Redis is unavailable).
func LoadConversationState(ctx context.Context, userScope, sessionID string) ConversationState {
	st := ConversationState{
		SessionID: strings.TrimSpace(sessionID),
		UserScope: strings.TrimSpace(userScope),
	}
	key := sessionStateKey(userScope, sessionID)
	if key == "" {
		return st
	}
	if config.RedisClient != nil {
		if raw, err := config.RedisClient.Get(ctx, key).Result(); err == nil && strings.TrimSpace(raw) != "" {
			var parsed ConversationState
			if json.Unmarshal([]byte(raw), &parsed) == nil && parsed.UserScope == st.UserScope {
				return parsed
			}
		}
	}
	memSessionsMu.RLock()
	cached, ok := memSessions[key]
	memSessionsMu.RUnlock()
	if ok && cached.UserScope == st.UserScope {
		return cached
	}
	return st
}

// SaveConversationState persists the ConversationState to Redis and in-memory fallback.
func SaveConversationState(ctx context.Context, st ConversationState) {
	key := sessionStateKey(st.UserScope, st.SessionID)
	if key == "" {
		return
	}
	st.UpdatedAt = time.Now().Unix()

	memSessionsMu.Lock()
	if len(memSessions) >= maxInMemorySessionKeys {
		// Evict oldest half to keep memory bounded.
		cutoff := time.Now().Add(-1 * time.Hour).Unix()
		for k, v := range memSessions {
			if v.UpdatedAt < cutoff {
				delete(memSessions, k)
			}
		}
		if len(memSessions) >= maxInMemorySessionKeys {
			for k := range memSessions {
				delete(memSessions, k)
				if len(memSessions) < maxInMemorySessionKeys/2 {
					break
				}
			}
		}
	}
	memSessions[key] = st
	memSessionsMu.Unlock()

	if config.RedisClient != nil {
		if raw, err := json.Marshal(st); err == nil {
			bgCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
			defer cancel()
			_ = config.RedisClient.Set(bgCtx, key, string(raw), sessionStateTTL).Err()
		}
	}
}

// ClearActiveCollege resets the active college and topic-level filters on a state.
func ClearActiveCollege(st *ConversationState) {
	if st == nil {
		return
	}
	st.ActiveCollegeID = ""
	st.ActiveCollegeSlug = ""
	st.ActiveCollegeName = ""
	st.ActiveTopic = ""
	st.ActiveSubtopic = ""
	st.Filters = ConversationFilters{}
}

// MergeCanonicalPlan merges a CanonicalRoutePlan into ConversationState without
// leaking filters across college switches or global clears.
func MergeCanonicalPlan(st *ConversationState, plan CanonicalRoutePlan) {
	if st == nil {
		return
	}
	switch plan.CollegeScope {
	case "clear_active":
		ClearActiveCollege(st)
	case "switch_to_named":
		// Clear old college identity until Go resolves the new college_query.
		st.ActiveCollegeID = ""
		st.ActiveCollegeSlug = ""
		st.ActiveCollegeName = ""
		st.Filters = plan.Filters
	default: // "keep_active"
		if plan.Filters.Level != "" {
			st.Filters.Level = strings.ToUpper(strings.TrimSpace(plan.Filters.Level))
		}
		if plan.Filters.Country != "" {
			st.Filters.Country = strings.TrimSpace(plan.Filters.Country)
		}
		if plan.Filters.City != "" {
			st.Filters.City = strings.TrimSpace(plan.Filters.City)
		}
		if plan.Filters.Region != "" {
			st.Filters.Region = strings.TrimSpace(plan.Filters.Region)
		}
		if plan.Filters.Year > 0 {
			st.Filters.Year = plan.Filters.Year
		}
		if plan.Filters.Limit > 0 {
			st.Filters.Limit = plan.Filters.Limit
		}
		if len(plan.Filters.Columns) > 0 {
			st.Filters.Columns = append([]string(nil), plan.Filters.Columns...)
		}
		if plan.Filters.Format != "" {
			st.Filters.Format = strings.TrimSpace(plan.Filters.Format)
		}
	}
	if plan.Topic != "" {
		st.ActiveTopic = strings.TrimSpace(plan.Topic)
	}
	if st.Filters.Level != "" && (st.ActiveTopic == "" || st.ActiveTopic == "overview") {
		st.ActiveTopic = "programs"
	}
}
