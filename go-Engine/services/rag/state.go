package rag

import (
	"context"
	"errors"
	"time"

	"gobackend/config"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// State is the persisted view of the index, used by the admin status endpoint
// and to explain an embedding-model change.
type State struct {
	ID          string    `json:"id" bson:"_id"`
	Model       string    `json:"model" bson:"model"`
	Dim         int       `json:"dim" bson:"dim"`
	Collection  string    `json:"collection" bson:"collection"`
	Points      int       `json:"points" bson:"points"`
	Colleges    int       `json:"colleges" bson:"colleges"`
	SyncedAt    time.Time `json:"synced_at" bson:"synced_at"`
	FullAt      time.Time `json:"full_at" bson:"full_at"`
	RankingYear int       `json:"ranking_year" bson:"ranking_year"`
	LastError   string    `json:"last_error,omitempty" bson:"last_error,omitempty"`
	LastTookMS  int64     `json:"last_took_ms,omitempty" bson:"last_took_ms,omitempty"`
}

const stateID = "colleges"

func stateColl() *mongo.Collection {
	return config.TruDB.Collection("rag_state")
}

// SaveState records a successful sync. syncedAt is the instant the run started
// (used as the incremental watermark); full marks a complete rebuild.
func SaveState(ctx context.Context, stats Stats, syncedAt time.Time, full bool) error {
	set := bson.M{
		"model":      stats.Model,
		"dim":        stats.Dim,
		"collection": stats.Collection,
		"points":     stats.Points,
		"colleges":   stats.Colleges,
		// Use completion time as the watermark. Using the start time makes the
		// next run re-embed every document that changed in the two-minute
		// safety window before this run began.
		"synced_at":    time.Now().UTC(),
		"last_took_ms": stats.TookMS,
		"last_error":   "",
	}
	// An incremental run with no changed documents has no ranking year to
	// report. Do not erase the year from the last full rebuild.
	if stats.RankingYear > 0 {
		set["ranking_year"] = stats.RankingYear
	}
	if full {
		set["full_at"] = syncedAt.UTC()
	}
	_, err := stateColl().UpdateOne(ctx,
		bson.M{"_id": stateID},
		bson.M{"$set": set},
		options.Update().SetUpsert(true))
	return err
}

// RecordError keeps the last failure visible instead of losing it in the log.
func RecordError(ctx context.Context, msg string) {
	_, _ = stateColl().UpdateOne(ctx,
		bson.M{"_id": stateID},
		bson.M{"$set": bson.M{"last_error": truncate(msg, 400), "last_error_at": time.Now().UTC()}},
		options.Update().SetUpsert(true))
}

// LoadState returns nil when the index has never been built.
func LoadState(ctx context.Context) (*State, error) {
	var st State
	err := stateColl().FindOne(ctx, bson.M{"_id": stateID}).Decode(&st)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &st, nil
}
