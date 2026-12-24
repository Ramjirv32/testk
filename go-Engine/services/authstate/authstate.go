// Package authstate keeps a tiny, short-lived view of an account's session
// state (authVersion / disabled / deleted) so every authenticated request can
// be checked against the database without paying a full document read each
// time. Writers bump authVersion; Invalidate removes the cached copy so the
// next request sees the change immediately.
package authstate

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"gobackend/config"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// CacheTTL is deliberately short: it bounds how long a session can outlive a
// state change if a writer forgets to call Invalidate.
const CacheTTL = 30 * time.Second

// ErrInvalidSession is returned when the account is gone, disabled or archived.
var ErrInvalidSession = errors.New("session invalidated")

// State is the projected account state used by the auth middleware.
type State struct {
	AuthVersion int64      `json:"authVersion" bson:"authVersion"`
	Disabled    bool       `json:"disabled" bson:"is_disabled"`
	DeletedAt   *time.Time `json:"deletedAt,omitempty" bson:"deleted_at"`
}

func cacheKey(userID string) string { return "authstate:" + userID }

// Load returns the cached state when present, otherwise reads a three-field
// projection from MongoDB and caches it for CacheTTL.
func Load(ctx context.Context, userID string) (*State, error) {
	if userID == "" {
		return nil, ErrInvalidSession
	}
	if config.RedisClient != nil {
		if raw, err := config.RedisClient.Get(ctx, cacheKey(userID)).Result(); err == nil && raw != "" {
			var cached State
			if json.Unmarshal([]byte(raw), &cached) == nil {
				return &cached, nil
			}
		}
	}
	if config.UserCollection == nil {
		return nil, errors.New("user collection unavailable")
	}
	var state State
	err := config.UserCollection.FindOne(ctx, bson.M{"_id": userID},
		options.FindOne().SetProjection(bson.M{
			"authVersion": 1,
			"is_disabled": 1,
			"deleted_at":  1,
		}),
	).Decode(&state)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, ErrInvalidSession
		}
		return nil, err
	}
	if config.RedisClient != nil {
		if encoded, err := json.Marshal(state); err == nil {
			_ = config.RedisClient.Set(ctx, cacheKey(userID), encoded, CacheTTL).Err()
		}
	}
	return &state, nil
}

// Invalidate drops the cached state for a user. Call it after any write that
// changes authVersion, is_disabled or deleted_at.
func Invalidate(ctx context.Context, userID string) {
	if userID == "" || config.RedisClient == nil {
		return
	}
	_ = config.RedisClient.Del(ctx, cacheKey(userID)).Err()
}

// Check compares the token's authVersion with the live account state and
// returns ErrInvalidSession when the session must be rejected.
func (s *State) Check(tokenVersion int64) error {
	if s == nil || s.Disabled || s.DeletedAt != nil {
		return ErrInvalidSession
	}
	if s.AuthVersion != tokenVersion {
		return ErrInvalidSession
	}
	return nil
}
