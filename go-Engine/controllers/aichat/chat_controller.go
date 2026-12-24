package aichat

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"gobackend/middleware"
	"gobackend/models"
	"gobackend/services/aiagent"
	aichatsvc "gobackend/services/aichat"
	"gobackend/services/aiobs"
	authsvc "gobackend/services/auth"
	"gobackend/utils"

	"github.com/gorilla/mux"
	"go.mongodb.org/mongo-driver/mongo"
)

const guestCookieName = "tru_ai_guest_id"

func envInt(name string, def int) int {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return def
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v <= 0 {
		return def
	}
	return v
}

func authenticatedUserID(r *http.Request) string {
	token := ""
	if authHeader := strings.TrimSpace(r.Header.Get("Authorization")); authHeader != "" {
		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
			token = strings.TrimSpace(parts[1])
		}
	} else if c, err := r.Cookie("bos_jwt"); err == nil && c.Value != "" {
		token = strings.TrimSpace(c.Value)
	}
	if token == "" {
		return ""
	}
	claims, err := authsvc.ValidateJWT(token)
	if err != nil || claims == nil {
		return ""
	}
	for _, k := range []string{"user_id", "userId", "sub", "id"} {
		if v, ok := (*claims)[k].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func isTrustedProxyHost(host string) bool {
	ip := net.ParseIP(strings.TrimSpace(host))
	if ip == nil {
		return false
	}
	return ip.IsLoopback() || ip.IsPrivate()
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil || host == "" {
		host = r.RemoteAddr
	}
	if isTrustedProxyHost(host) {
		if cf := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); cf != "" {
			return cf
		}
		if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
			parts := strings.Split(xff, ",")
			if len(parts) > 0 && strings.TrimSpace(parts[0]) != "" {
				return strings.TrimSpace(parts[0])
			}
		}
		if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
			return xri
		}
	}
	return host
}

func isValidGuestID(v string) bool {
	if len(v) < 16 || len(v) > 64 {
		return false
	}
	for i := 0; i < len(v); i++ {
		c := v[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

func getOrIssueGuestID(w http.ResponseWriter, r *http.Request) string {
	if c, err := r.Cookie(guestCookieName); err == nil && isValidGuestID(c.Value) {
		return strings.ToLower(c.Value)
	}
	buf := make([]byte, 16)
	_, _ = rand.Read(buf)
	id := hex.EncodeToString(buf)
	http.SetCookie(w, &http.Cookie{
		Name:     guestCookieName,
		Value:    id,
		Path:     "/",
		MaxAge:   60 * 60 * 24 * 30,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https"),
	})
	return id
}

// existingGuestID returns the validated guest cookie value if present, without
// issuing a new cookie. Used for authenticated requests to migrate pre-login
// guest ConversationState on mid-chat login.
func existingGuestID(r *http.Request) string {
	if c, err := r.Cookie(guestCookieName); err == nil && isValidGuestID(c.Value) {
		return strings.ToLower(c.Value)
	}
	return ""
}

func enforceChatRateLimit(w http.ResponseWriter, r *http.Request) (string, string, bool) {
	// Campus-NAT-safe limits:
	// - Authenticated users are rate-limited by user_id (NOT shared campus IP).
	// - Guests are limited primarily by HttpOnly device cookie with a high IP safety ceiling.
	uid := authenticatedUserID(r)
	if uid != "" {
		userRPM := envInt("TRU_AI_USER_RPM", 30)
		if !aichatsvc.AllowIdentityWindow(r.Context(), "user:"+uid, userRPM, time.Minute) {
			utils.RespondJSON(w, http.StatusTooManyRequests, map[string]interface{}{
				"error": "Too many messages sent too quickly. Please wait a moment and try again.",
				"code":  "USER_RATE_LIMITED",
			})
			return "", "", false
		}
		return uid, existingGuestID(r), true
	}

	guestLimit := envInt("TRU_AI_GUEST_LIMIT", 3)
	ipCeiling := envInt("TRU_AI_GUEST_IP_LIMIT", 300)
	guestID := getOrIssueGuestID(w, r)
	if ok, _ := aichatsvc.AllowGuestChatDistributed(r.Context(), "cookie:"+guestID, guestLimit); !ok {
		utils.RespondJSON(w, http.StatusTooManyRequests, map[string]interface{}{
			"error": fmt.Sprintf("Your %d free guest chats for today are over. Please sign in to keep chatting without limits.", guestLimit),
			"code":  "GUEST_LIMIT_REACHED",
		})
		return "", "", false
	}
	if ip := clientIP(r); ip != "" {
		if ok, _ := aichatsvc.AllowGuestChatDistributed(r.Context(), "ip:"+ip, ipCeiling); !ok {
			utils.RespondJSON(w, http.StatusTooManyRequests, map[string]interface{}{
				"error": "Daily guest chat limit reached for this network. Please sign in to continue.",
				"code":  "GUEST_LIMIT_REACHED",
			})
			return "", "", false
		}
	}
	return "", guestID, true
}

func decodeChatRequest(w http.ResponseWriter, r *http.Request) (aichatsvc.Request, bool) {
	var req aichatsvc.Request
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	if err := dec.Decode(&req); err != nil {
		utils.RespondError(w, http.StatusBadRequest, utils.CodeInvalidRequest, "Please send a message.")
		return req, false
	}
	req.Message = strings.TrimSpace(req.Message)
	if req.Message == "" {
		utils.RespondError(w, http.StatusBadRequest, utils.CodeInvalidRequest, "Please type a question first.")
		return req, false
	}
	if utf8.RuneCountInString(req.Message) > 1000 {
		utils.RespondError(w, http.StatusBadRequest, utils.CodeInvalidRequest, "Your question is too long. Please shorten it.")
		return req, false
	}
	return req, true
}

func authUserID(r *http.Request) string {
	v, _ := r.Context().Value(middleware.UserIDKey).(string)
	return strings.TrimSpace(v)
}

// Chat — POST /api/ai-chat  {message, collegeSlug?, topic?, history?}
func Chat(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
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
	w.Header().Set("X-Request-ID", reqID)
	ctx, cancel := context.WithTimeout(aiobs.WithRequestID(r.Context(), reqID), 75*time.Second)
	defer cancel()
	start := time.Now()
	rec := aiobs.NewToolRecorder()
	resp, cacheStatus, err := aichatsvc.AnswerCachedForUserWithEvents(ctx, req, uid, func(ev aiagent.ToolCallEvent) {
		rec.Observe(ev.CallID, ev.Name, ev.Status, ev.Duration)
	})
	aiobs.RecordRequest()
	logFields := map[string]interface{}{
		"event":             "ai_request",
		"request_id":        reqID,
		"route":             "/api/ai-chat",
		"cache_status":      cacheStatus,
		"tool_durations_ms": rec.Snapshot(),
		"token_estimate":    aiobs.EstimateTokens(req.Message, resp.Answer),
		"duration_ms":       time.Since(start).Milliseconds(),
		"user_scope":        userScope(uid),
		"answer_chars":      len(resp.Answer),
	}
	if err != nil {
		logFields["status"] = "error"
		aiobs.LogEvent(logFields)
		utils.RespondInternalError(w, "ai-chat", err)
		return
	}
	logFields["status"] = "ok"
	aiobs.LogEvent(logFields)
	w.Header().Set("X-TRU-AI-Cache", cacheStatus)
	utils.RespondJSON(w, http.StatusOK, resp)
}

// userScope returns a non-identifying scope label for logs (never the user ID
// or email).
func userScope(uid string) string {
	if strings.TrimSpace(uid) != "" {
		return "user"
	}
	return "guest"
}

// Countries — GET /api/ai-chat/countries  (all DB countries with counts, for
// the guest onboarding country picker + validation)
func Countries(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	list := aichatsvc.CountryCounts(ctx)
	out := make([]map[string]interface{}, 0, len(list))
	total := 0
	for _, c := range list {
		total += c.Count
		out = append(out, map[string]interface{}{"country": c.Name, "count": c.Count})
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"countries": out, "total": total})
}

// OnboardingTop — GET /api/ai-chat/onboarding?country=India
// Validates the guest's country against the DB and returns the structured
// recommendations payload used by the country -> fetching -> recommendations popup flow.
func OnboardingTop(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}
	raw := strings.TrimSpace(r.URL.Query().Get("country"))
	if raw == "" || len(raw) > 80 {
		utils.RespondError(w, http.StatusBadRequest, utils.CodeInvalidRequest, "Please choose a country.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	res, sample := aichatsvc.TopColleges(ctx, raw)
	if res == nil && sample == nil {
		utils.RespondServiceUnavailable(w, "ai-chat onboarding", nil)
		return
	}
	if res == nil {
		utils.RespondJSON(w, http.StatusNotFound, map[string]interface{}{
			"error":     "“" + raw + "” isn't available yet.",
			"available": sample,
		})
		return
	}
	utils.RespondJSON(w, http.StatusOK, res)
}

// ListSessions — GET /api/ai-chat/sessions (authenticated user)
func ListSessions(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}
	userID := authUserID(r)
	if userID == "" {
		utils.RespondError(w, http.StatusUnauthorized, utils.CodeInvalidToken, "Please sign in to continue.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	sessions, err := aichatsvc.ListSessions(ctx, userID)
	if err != nil {
		utils.RespondInternalError(w, "ai-chat sessions list", err)
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"sessions": sessions})
}

// GetSession — GET /api/ai-chat/sessions/{id} (authenticated user)
func GetSession(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}
	userID := authUserID(r)
	if userID == "" {
		utils.RespondError(w, http.StatusUnauthorized, utils.CodeInvalidToken, "Please sign in to continue.")
		return
	}
	id := mux.Vars(r)["id"]
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	sess, err := aichatsvc.GetSession(ctx, userID, id)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			utils.RespondError(w, http.StatusNotFound, utils.CodeInvalidRequest, "Chat session not found.")
			return
		}
		utils.RespondInternalError(w, "ai-chat session get", err)
		return
	}
	utils.RespondJSON(w, http.StatusOK, sess)
}

// SaveSession — POST /api/ai-chat/sessions (authenticated user)
func SaveSession(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}
	userID := authUserID(r)
	if userID == "" {
		utils.RespondError(w, http.StatusUnauthorized, utils.CodeInvalidToken, "Please sign in to continue.")
		return
	}
	var in models.AIChatSession
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 512<<10))
	if err := dec.Decode(&in); err != nil {
		utils.RespondError(w, http.StatusBadRequest, utils.CodeInvalidRequest, "Invalid chat session payload.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	saved, err := aichatsvc.UpsertSession(ctx, userID, in)
	if err != nil {
		utils.RespondError(w, http.StatusBadRequest, utils.CodeInvalidRequest, "Invalid chat session payload.")
		return
	}
	utils.RespondJSON(w, http.StatusOK, saved)
}

// DeleteSession — DELETE /api/ai-chat/sessions/{id} (authenticated user)
func DeleteSession(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}
	userID := authUserID(r)
	if userID == "" {
		utils.RespondError(w, http.StatusUnauthorized, utils.CodeInvalidToken, "Please sign in to continue.")
		return
	}
	id := mux.Vars(r)["id"]
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	deleted, err := aichatsvc.DeleteSession(ctx, userID, id)
	if err != nil {
		utils.RespondInternalError(w, "ai-chat session delete", err)
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"deleted": deleted})
}

// AdminReindex — POST /api/admin/ai-chat/reindex (admin only)
func AdminReindex(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Minute)
	defer cancel()
	n, err := aichatsvc.SyncAllColleges(ctx)
	if err != nil {
		utils.RespondInternalError(w, "ai-chat reindex", err)
		return
	}
	aichatsvc.InvalidateCaches()
	mongoCount, qdrantPoints, covErr := aichatsvc.CheckChatIndexCoverage(ctx)
	respBody := map[string]interface{}{
		"indexed":     n,
		"collection":  "colleges_all_v1",
		"mongoCount":  mongoCount,
		"qdrantCount": qdrantPoints,
	}
	if covErr != nil {
		respBody["coverageWarning"] = covErr.Error()
	}
	utils.RespondJSON(w, http.StatusOK, respBody)
}
