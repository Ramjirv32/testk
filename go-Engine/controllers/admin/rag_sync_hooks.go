package admin

import (
	"context"
	"log"
	"strings"
	"time"

	"gobackend/config"
	"gobackend/services/ragv2"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"
)

const (
	ragV2ActionUpsert = "upsert"
	ragV2ActionDelete = "delete"
)

// enqueueRAGV2Outbox queues a durable ragv2 sync task for one college. It is
// best-effort: a failure is logged and never fails the admin mutation (the
// periodic Reconcile worker reports any drift).
func enqueueRAGV2Outbox(collegeID, action string) {
	collegeID = strings.TrimSpace(collegeID)
	action = strings.TrimSpace(action)
	if collegeID == "" || action == "" {
		return
	}
	if config.TruDB == nil {
		log.Printf(" RAG v2 outbox skipped (db not initialized): college=%s action=%s", collegeID, action)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := ragv2.NewMongoRepo(config.TruDB).EnqueueOutbox(ctx, collegeID, action); err != nil {
		log.Printf(" RAG v2 outbox enqueue failed (college=%s action=%s): %v", collegeID, action, err)
	}
}

// docCollegeID extracts the canonical hex/string college ID from a document.
func docCollegeID(doc map[string]interface{}) string {
	if doc == nil {
		return ""
	}
	return ragv2.DocIDHex(doc["_id"])
}

// resolveCollegeIDByName looks up a college_details document ID by its name
// (exact first, then case-insensitive exact) for the legacy name-based admin routes.
func resolveCollegeIDByName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" || config.TruDB == nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	col := config.TruDB.Collection("college_details")
	proj := options.FindOne().SetProjection(bson.M{"_id": 1})
	var doc struct {
		ID interface{} `bson:"_id"`
	}
	if err := col.FindOne(ctx, bson.M{"college_name": name}, proj).Decode(&doc); err != nil {
		// Fallback: case-insensitive exact match.
		filter := bson.M{"college_name": bson.M{"$regex": "^" + regexpQuoteMeta(name) + "$", "$options": "i"}}
		if err := col.FindOne(ctx, filter, proj).Decode(&doc); err != nil {
			return ""
		}
	}
	return ragv2.DocIDHex(doc.ID)
}

// enqueueRAGV2ForName resolves the college ID by name then enqueues the task.
func enqueueRAGV2ForName(name, action string) {
	if id := resolveCollegeIDByName(name); id != "" {
		enqueueRAGV2Outbox(id, action)
		return
	}
	// Fall back to the trimmed name if the document vanished (delete path);
	// ProcessOutbox treats a missing document as a prune signal as well.
	if strings.TrimSpace(name) != "" {
		enqueueRAGV2Outbox(strings.TrimSpace(name), action)
	}
}

// regexpQuoteMeta avoids pulling the regexp package import into every caller.
func regexpQuoteMeta(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '\\', '.', '+', '*', '?', '(', ')', '|', '[', ']', '{', '}', '^', '$':
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}
