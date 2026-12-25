package ragv2

import (
	"context"
	"fmt"
	"time"

	"gobackend/config"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"go.mongodb.org/mongo-driver/mongo/readpref"
)

// MongoRepo reads authoritative public college data using SecondaryPreferred when available.
type MongoRepo struct {
	db *mongo.Database
}

func NewMongoRepo(db *mongo.Database) *MongoRepo {
	if db == nil {
		db = config.TruDB
	}
	return &MongoRepo{db: db}
}

func (r *MongoRepo) ReadPref() *readpref.ReadPref {
	return readpref.SecondaryPreferred()
}

func (r *MongoRepo) Ping(ctx context.Context) error {
	if r.db == nil {
		return fmt.Errorf("mongo database not initialized")
	}
	return r.db.Client().Ping(ctx, r.ReadPref())
}

func (r *MongoRepo) collegesCollection() (*mongo.Collection, error) {
	if r.db == nil {
		return nil, fmt.Errorf("mongo database not initialized")
	}
	return r.db.Collection("college_details", options.Collection().SetReadPreference(r.ReadPref())), nil
}

func (r *MongoRepo) outboxCollection() (*mongo.Collection, error) {
	if r.db == nil {
		return nil, fmt.Errorf("mongo database not initialized")
	}
	return r.db.Collection("rag_v2_outbox"), nil
}

var publicCollegeProjection = bson.M{
	"_id":                                 1,
	"college_name":                        1,
	"name":                                1,
	"slug":                                1,
	"college_slug":                        1,
	"short_name":                          1,
	"country":                             1,
	"city":                                1,
	"location":                            1,
	"approval_status":                     1,
	"qs_rank_order":                       1,
	"global_ranking":                      1,
	"updated_at":                          1,
	"about":                               1,
	"overview":                            1,
	"highlights":                          1,
	"established":                         1,
	"accreditations":                      1,
	"affiliations":                        1,
	"website":                             1,
	"admissions":                          1,
	"admission_process":                   1,
	"eligibility":                         1,
	"ug_programs":                         1,
	"pg_programs":                         1,
	"phd_programs":                        1,
	"programs":                            1,
	"courses":                             1,
	"placements":                          1,
	"gender_based_placement_last_3_years": 1,
	"sector_wise_placement_last_3_years":  1,
	"rankings":                            1,
	"student_statistics":                  1,
	"studentstats":                        1,
	"total_students":                      1,
	"scholarships":                        1,
	"campus":                              1,
	"campus_area":                         1,
	"hostel_details":                      1,
	"infrastructure":                      1,
	"departments_detail":                  1,
	"departments":                         1,
	"faculty_staff_detail":                1,
	"fees":                                1,
	"fees_by_year":                        1,
	"tuition":                             1,
}

// FetchApprovedColleges returns all approved college_details documents.
func (r *MongoRepo) FetchApprovedColleges(ctx context.Context) ([]bson.M, error) {
	col, err := r.collegesCollection()
	if err != nil {
		return nil, err
	}
	cur, err := col.Find(ctx, bson.M{"approval_status": "approved"}, options.Find().SetProjection(publicCollegeProjection))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var out []bson.M
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// FetchCollegeByID returns a single college_details document by string or ObjectID
// using Primary read preference so outbox workers never false-delete on replica lag.
func (r *MongoRepo) FetchCollegeByID(ctx context.Context, id string) (bson.M, error) {
	if r.db == nil {
		return nil, fmt.Errorf("mongo database not initialized")
	}
	col := r.db.Collection("college_details", options.Collection().SetReadPreference(readpref.Primary()))
	filter := bson.M{"_id": id}
	if oid, err := primitive.ObjectIDFromHex(id); err == nil {
		filter = bson.M{"$or": []bson.M{{"_id": oid}, {"_id": id}}}
	}
	var doc bson.M
	err := col.FindOne(ctx, filter, options.FindOne().SetProjection(publicCollegeProjection)).Decode(&doc)
	return doc, err
}

// CountApprovedColleges counts approved colleges in MongoDB.
func (r *MongoRepo) CountApprovedColleges(ctx context.Context) (int64, error) {
	col, err := r.collegesCollection()
	if err != nil {
		return 0, err
	}
	return col.CountDocuments(ctx, bson.M{"approval_status": "approved"})
}

// CollegeSyncMeta holds minimal metadata needed to diff MongoDB against Qdrant.
type CollegeSyncMeta struct {
	ID             string
	ApprovalStatus string
	UpdatedAt      time.Time
}

// FetchCollegeSyncMeta reads _id, approval_status, updated_at, and approved_at from
// college_details using Primary read preference for accurate incremental sync.
func (r *MongoRepo) FetchCollegeSyncMeta(ctx context.Context) ([]CollegeSyncMeta, error) {
	if r.db == nil {
		return nil, fmt.Errorf("mongo database not initialized")
	}
	col := r.db.Collection("college_details", options.Collection().SetReadPreference(readpref.Primary()))
	proj := bson.M{"_id": 1, "approval_status": 1, "updated_at": 1, "approved_at": 1}
	cur, err := col.Find(ctx, bson.M{}, options.Find().SetProjection(proj))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)

	var out []CollegeSyncMeta
	for cur.Next(ctx) {
		var raw bson.M
		if err := cur.Decode(&raw); err != nil {
			return nil, err
		}
		id := extractDocID(raw["_id"])
		if id == "" {
			continue
		}
		status, _ := raw["approval_status"].(string)
		ts := maxTime(parseMongoTime(raw["updated_at"]), parseMongoTime(raw["approved_at"]))
		out = append(out, CollegeSyncMeta{
			ID:             id,
			ApprovalStatus: status,
			UpdatedAt:      ts,
		})
	}
	if err := cur.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// GetSyncWatermark returns the persisted last sync watermark for a Qdrant collection.
func (r *MongoRepo) GetSyncWatermark(ctx context.Context, collection string) (time.Time, error) {
	if r.db == nil {
		return time.Time{}, fmt.Errorf("mongo database not initialized")
	}
	col := r.db.Collection("rag_v2_sync_state", options.Collection().SetReadPreference(readpref.Primary()))
	var doc struct {
		LastWatermark time.Time `bson:"last_watermark"`
	}
	err := col.FindOne(ctx, bson.M{"_id": collection}).Decode(&doc)
	if err == mongo.ErrNoDocuments {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, err
	}
	return doc.LastWatermark.UTC(), nil
}

// SetSyncWatermark persists the sync watermark for a Qdrant collection.
func (r *MongoRepo) SetSyncWatermark(ctx context.Context, collection string, ts time.Time) error {
	if r.db == nil {
		return fmt.Errorf("mongo database not initialized")
	}
	col := r.db.Collection("rag_v2_sync_state")
	_, err := col.UpdateOne(
		ctx,
		bson.M{"_id": collection},
		bson.M{"$set": bson.M{
			"last_watermark": ts.UTC(),
			"updated_at":     time.Now().UTC(),
		}},
		options.Update().SetUpsert(true),
	)
	return err
}

func extractDocID(v any) string {
	switch id := v.(type) {
	case primitive.ObjectID:
		return id.Hex()
	case string:
		return id
	default:
		if v == nil {
			return ""
		}
		return fmt.Sprint(v)
	}
}

func parseMongoTime(v any) time.Time {
	switch t := v.(type) {
	case primitive.DateTime:
		return t.Time().UTC()
	case time.Time:
		return t.UTC()
	case string:
		if parsed, err := time.Parse(time.RFC3339Nano, t); err == nil {
			return parsed.UTC()
		}
		if parsed, err := time.Parse(time.RFC3339, t); err == nil {
			return parsed.UTC()
		}
	}
	return time.Time{}
}

func maxTime(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

// OutboxItem represents a pending incremental sync/delete task.
type OutboxItem struct {
	ID          primitive.ObjectID `bson:"_id,omitempty"`
	CollegeID   string             `bson:"college_id"`
	Section     string             `bson:"section"` // "*" for whole college
	Action      string             `bson:"action"`  // upsert | delete
	Status      string             `bson:"status"`  // pending | done | failed
	Attempts    int                `bson:"attempts"`
	LastError   string             `bson:"last_error,omitempty"`
	NextRetryAt time.Time          `bson:"next_retry_at"`
	UpdatedAt   time.Time          `bson:"updated_at"`
}

// EnqueueOutbox idempotently queues an upsert or delete for a college.
func (r *MongoRepo) EnqueueOutbox(ctx context.Context, collegeID, action string) error {
	col, err := r.outboxCollection()
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	_, err = col.UpdateOne(
		ctx,
		bson.M{"college_id": collegeID, "section": "*"},
		bson.M{"$set": bson.M{
			"action":        action,
			"status":        "pending",
			"attempts":      0,
			"last_error":    "",
			"next_retry_at": now,
			"updated_at":    now,
		}},
		options.Update().SetUpsert(true),
	)
	return err
}

// FetchDueOutbox atomically claims pending outbox items ready for processing
// using a short lease so concurrent workers do not double-process the same item.
func (r *MongoRepo) FetchDueOutbox(ctx context.Context, limit int64) ([]OutboxItem, error) {
	col, err := r.outboxCollection()
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 16
	}
	now := time.Now().UTC()
	leaseUntil := now.Add(2 * time.Minute)
	var items []OutboxItem
	for i := int64(0); i < limit; i++ {
		var item OutboxItem
		filter := bson.M{
			"$or": []bson.M{
				{
					"status":        bson.M{"$in": []string{"pending", "failed"}},
					"next_retry_at": bson.M{"$lte": now},
					"attempts":      bson.M{"$lt": 5},
				},
				{
					"status":        "processing",
					"next_retry_at": bson.M{"$lte": now},
					"attempts":      bson.M{"$lt": 5},
				},
			},
		}
		update := bson.M{"$set": bson.M{
			"status":        "processing",
			"next_retry_at": leaseUntil,
			"updated_at":    now,
		}}
		opts := options.FindOneAndUpdate().
			SetSort(bson.D{{Key: "updated_at", Value: 1}}).
			SetReturnDocument(options.After)
		err := col.FindOneAndUpdate(ctx, filter, update, opts).Decode(&item)
		if err == mongo.ErrNoDocuments {
			break
		}
		if err != nil {
			return items, err
		}
		items = append(items, item)
	}
	return items, nil
}

// MarkOutboxDone marks an outbox item completed.
func (r *MongoRepo) MarkOutboxDone(ctx context.Context, id primitive.ObjectID) error {
	col, err := r.outboxCollection()
	if err != nil {
		return err
	}
	_, err = col.UpdateByID(ctx, id, bson.M{"$set": bson.M{
		"status":     "done",
		"last_error": "",
		"updated_at": time.Now().UTC(),
	}})
	return err
}

// MarkOutboxFailed records an error and schedules exponential backoff.
func (r *MongoRepo) MarkOutboxFailed(ctx context.Context, id primitive.ObjectID, attempts int, errMsg string) error {
	col, err := r.outboxCollection()
	if err != nil {
		return err
	}
	if attempts < 0 {
		attempts = 0
	}
	if attempts > 10 {
		attempts = 10
	}
	backoff := time.Duration(1<<uint(attempts)) * 10 * time.Second
	_, err = col.UpdateByID(ctx, id, bson.M{
		"$set": bson.M{
			"status":        "failed",
			"last_error":    errMsg,
			"next_retry_at": time.Now().UTC().Add(backoff),
			"updated_at":    time.Now().UTC(),
		},
		"$inc": bson.M{"attempts": 1},
	})
	return err
}
