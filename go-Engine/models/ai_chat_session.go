package models

import "time"

// AIChatStoredMessage mirrors the frontend Msg shape stored inside a user's
// persistent TRU AI chat session.
type AIChatStoredMessage struct {
	Role        string                   `bson:"role" json:"role"`
	Text        string                   `bson:"text" json:"text"`
	Blocks      []map[string]interface{} `bson:"blocks,omitempty" json:"blocks,omitempty"`
	College     map[string]interface{}   `bson:"college,omitempty" json:"college,omitempty"`
	Suggestions []map[string]interface{} `bson:"suggestions,omitempty" json:"suggestions,omitempty"`
	Topic       string                   `bson:"topic,omitempty" json:"topic,omitempty"`
	Sources     []map[string]interface{} `bson:"sources,omitempty" json:"sources,omitempty"`
	IsError     bool                     `bson:"is_error,omitempty" json:"isError,omitempty"`
}

// AIChatSession stores one TRU AI conversation belonging to a logged-in user.
type AIChatSession struct {
	ID        string                `bson:"session_id" json:"id"`
	UserID    string                `bson:"user_id" json:"-"`
	Title     string                `bson:"title" json:"title"`
	TS        int64                 `bson:"ts" json:"ts"`
	LastSlug  string                `bson:"last_slug,omitempty" json:"lastSlug,omitempty"`
	LastTopic string                `bson:"last_topic,omitempty" json:"lastTopic,omitempty"`
	Messages  []AIChatStoredMessage `bson:"messages" json:"messages"`
	CreatedAt time.Time             `bson:"created_at" json:"-"`
	UpdatedAt time.Time             `bson:"updated_at" json:"-"`
}
