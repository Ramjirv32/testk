package audit

import (
	"context"
	"regexp"
	"strings"
	"time"

	"gobackend/config"
	"gobackend/models"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// Log records one admin action. It is best-effort: an audit write failure must
// never fail the action the admin actually requested.
func Log(actorID, actorEmail, action, entity, entityID, ip string, meta map[string]interface{}) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	entry := models.AuditEntry{
		ID:         primitive.NewObjectID().Hex(),
		ActorID:    actorID,
		ActorEmail: strings.TrimSpace(actorEmail),
		Action:     action,
		Entity:     entity,
		EntityID:   entityID,
		Meta:       meta,
		IP:         ip,
		CreatedAt:  time.Now().UTC(),
	}
	_, _ = config.AuditLogCollection.InsertOne(ctx, entry)
}

// List returns audit entries newest first with opt-in pagination.
func List(query, action, fromStr, toStr string, page, limit int) ([]models.AuditEntry, int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	filter := bson.M{}
	if action != "" {
		filter["action"] = action
	}
	if fromStr != "" || toStr != "" {
		rng := bson.M{}
		if t, err := time.Parse("2006-01-02", fromStr); err == nil {
			rng["$gte"] = t
		}
		if t, err := time.Parse("2006-01-02", toStr); err == nil {
			rng["$lte"] = t.Add(24*time.Hour - time.Second)
		}
		if len(rng) > 0 {
			filter["created_at"] = rng
		}
	}
	if term := strings.TrimSpace(query); term != "" {
		rx := bson.M{"$regex": regexp.QuoteMeta(term), "$options": "i"}
		filter["$or"] = []bson.M{
			{"actor_email": rx}, {"action": rx}, {"entity": rx}, {"entity_id": rx},
		}
	}

	total, err := config.AuditLogCollection.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 20
	}
	cur, err := config.AuditLogCollection.Find(ctx, filter,
		options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}}).
			SetSkip(int64((page-1)*limit)).SetLimit(int64(limit)))
	if err != nil {
		return nil, 0, err
	}
	defer cur.Close(ctx)
	out := make([]models.AuditEntry, 0)
	if err := cur.All(ctx, &out); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}
