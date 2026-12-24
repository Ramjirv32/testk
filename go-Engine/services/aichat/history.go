package aichat

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"gobackend/config"
	"gobackend/models"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

const (
	maxSessionsReturned = 50
	maxMessagesPerSess  = 100
	maxTitleLen         = 120
	maxSessionIDLen     = 100
)

// ListSessions returns the authenticated user's most recent TRU AI sessions.
func ListSessions(ctx context.Context, userID string) ([]models.AIChatSession, error) {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return nil, fmt.Errorf("missing user id")
	}
	if config.AIChatSessionsCollection == nil {
		return []models.AIChatSession{}, nil
	}
	cur, err := config.AIChatSessionsCollection.Find(
		ctx,
		bson.M{"user_id": userID},
		options.Find().SetSort(bson.D{{Key: "updated_at", Value: -1}}).SetLimit(maxSessionsReturned),
	)
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)

	var sessions []models.AIChatSession
	if err := cur.All(ctx, &sessions); err != nil {
		return nil, err
	}
	if sessions == nil {
		sessions = []models.AIChatSession{}
	}
	return sessions, nil
}

// GetSession returns one TRU AI session strictly scoped to userID.
func GetSession(ctx context.Context, userID, sessionID string) (*models.AIChatSession, error) {
	userID = strings.TrimSpace(userID)
	sessionID = strings.TrimSpace(sessionID)
	if userID == "" || sessionID == "" {
		return nil, fmt.Errorf("missing identifiers")
	}
	if config.AIChatSessionsCollection == nil {
		return nil, mongo.ErrNoDocuments
	}
	var sess models.AIChatSession
	err := config.AIChatSessionsCollection.FindOne(
		ctx,
		bson.M{"user_id": userID, "session_id": sessionID},
	).Decode(&sess)
	if err != nil {
		return nil, err
	}
	return &sess, nil
}

// UpsertSession creates or updates one TRU AI session belonging to userID.
func UpsertSession(ctx context.Context, userID string, in models.AIChatSession) (*models.AIChatSession, error) {
	if config.AIChatSessionsCollection == nil {
		return nil, fmt.Errorf("chat session store unavailable")
	}
	userID = strings.TrimSpace(userID)
	in.ID = strings.TrimSpace(in.ID)
	if userID == "" {
		return nil, fmt.Errorf("missing user id")
	}
	if in.ID == "" || len(in.ID) > maxSessionIDLen || strings.ContainsAny(in.ID, " \t\r\n\x00") {
		return nil, fmt.Errorf("invalid session id")
	}

	title := truncateUTF8(strings.TrimSpace(stripControlChars(in.Title)), maxTitleLen)
	if title == "" {
		title = "New Chat"
	}

	msgs := make([]models.AIChatStoredMessage, 0, minInt(len(in.Messages), maxMessagesPerSess))
	start := 0
	if len(in.Messages) > maxMessagesPerSess {
		start = len(in.Messages) - maxMessagesPerSess
	}
	for _, m := range in.Messages[start:] {
		role := m.Role
		if role != "user" && role != "ai" {
			continue
		}
		m.Text = truncateUTF8(strings.TrimSpace(stripControlChars(m.Text)), 12000)
		msgs = append(msgs, m)
	}

	now := time.Now().UTC()
	ts := in.TS
	if ts <= 0 {
		ts = now.UnixMilli()
	}

	filter := bson.M{"user_id": userID, "session_id": in.ID}
	update := bson.M{
		"$set": bson.M{
			"title":      title,
			"ts":         ts,
			"last_slug":  strings.TrimSpace(in.LastSlug),
			"last_topic": strings.TrimSpace(in.LastTopic),
			"messages":   msgs,
			"updated_at": now,
		},
		"$setOnInsert": bson.M{
			"user_id":    userID,
			"session_id": in.ID,
			"created_at": now,
		},
	}
	_, err := config.AIChatSessionsCollection.UpdateOne(ctx, filter, update, options.Update().SetUpsert(true))
	if err != nil {
		return nil, err
	}

	out := in
	out.UserID = userID
	out.Title = title
	out.TS = ts
	out.Messages = msgs
	out.UpdatedAt = now
	return &out, nil
}

// DeleteSession removes one TRU AI session strictly scoped to userID.
func DeleteSession(ctx context.Context, userID, sessionID string) (bool, error) {
	userID = strings.TrimSpace(userID)
	sessionID = strings.TrimSpace(sessionID)
	if userID == "" || sessionID == "" {
		return false, fmt.Errorf("missing identifiers")
	}
	if config.AIChatSessionsCollection == nil {
		return false, nil
	}
	res, err := config.AIChatSessionsCollection.DeleteOne(ctx, bson.M{"user_id": userID, "session_id": sessionID})
	if err != nil {
		return false, err
	}
	return res.DeletedCount > 0, nil
}

// ---------- Lightweight server-side guest daily quota ----------

type guestQuotaEntry struct {
	day   string
	count int
}

var (
	guestQuotaMu sync.Mutex
	guestQuotas  = map[string]guestQuotaEntry{}
)

// AllowGuestChat enforces a daily chat limit per guest key (cookie or IP) in
// memory with automatic UTC day rollover. Returns (allowed, remaining).
func AllowGuestChat(key string, limit int) (bool, int) {
	if limit <= 0 {
		return true, 0
	}
	key = strings.TrimSpace(key)
	if key == "" {
		return true, limit
	}
	today := time.Now().UTC().Format("2006-01-02")

	guestQuotaMu.Lock()
	defer guestQuotaMu.Unlock()

	// Occasional cleanup so the map stays bounded in long-lived processes.
	if len(guestQuotas) > 10000 {
		for k, v := range guestQuotas {
			if v.day != today {
				delete(guestQuotas, k)
			}
		}
	}

	entry, ok := guestQuotas[key]
	if !ok || entry.day != today {
		guestQuotas[key] = guestQuotaEntry{day: today, count: 1}
		return true, limit - 1
	}
	if entry.count >= limit {
		return false, 0
	}
	entry.count++
	guestQuotas[key] = entry
	return true, limit - entry.count
}
