package aichat

import (
	"context"
	"fmt"
	"log"
	"strings"

	"gobackend/config"
	"gobackend/services/rag"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// SyncAllColleges (re)builds the chat semantic index (colleges_all_v1) from
// college_details — every college in the database, not only the approved
// findfit catalogue the survey recommender uses. Safe to re-run: points are
// upserted by stable id.
func SyncAllColleges(ctx context.Context) (int, error) {
	settings := chatSettings()
	if _, err := rag.EnsureCollection(ctx, settings); err != nil {
		return 0, err
	}

	projection := bson.M{
		"college_name": 1, "country": 1, "location": 1, "slug": 1,
		"about": 1, "rankings": 1, "global_ranking": 1, "qs_rank_order": 1,
		"qs_year": 1, "qs_key": 1, "college_slug": 1, "logo_url": 1,
		"disciplines": 1, "departments": 1, "ug_programs": 1, "pg_programs": 1,
		"phd_programs": 1, "scholarships_all": 1,
		"admissions.english_proficiency": 1, "placements": 1,
		"approval_status": 1, "short_name": 1,
	}
	cur, err := config.CollegeCollection.Find(ctx, bson.M{}, options.Find().SetProjection(projection))
	if err != nil {
		return 0, err
	}
	defer cur.Close(ctx)
	var docs []map[string]interface{}
	if err := cur.All(ctx, &docs); err != nil {
		return 0, err
	}
	log.Printf(" ai-chat sync: loaded %d colleges", len(docs))

	points := make([]rag.Point, 0, len(docs))
	summaries := make([]string, 0, len(docs))
	for _, doc := range docs {
		if docIDVal(doc["_id"]) == "" || textVal(doc["college_name"]) == "" {
			continue
		}
		point, summary := rag.BuildPoint(doc)
		points = append(points, point)
		summaries = append(summaries, summary)
	}
	if len(points) == 0 {
		return 0, nil
	}
	vectors, err := rag.Embed(ctx, settings, summaries)
	if err != nil {
		return 0, err
	}
	if len(vectors) != len(points) {
		return 0, fmt.Errorf("embed vector count mismatch: got %d, want %d", len(vectors), len(points))
	}
	for i := range points {
		points[i].Vector = vectors[i]
	}
	if err := rag.Upsert(ctx, settings, points); err != nil {
		return 0, err
	}
	log.Printf(" ai-chat sync: indexed %d points into %s", len(points), settings.Collection)
	return len(points), nil
}

// UpsertCollegeInChatIndex incrementally embeds and upserts a single college
// into colleges_all_v1 when that college is created, updated, or approved.
func UpsertCollegeInChatIndex(ctx context.Context, collegeID string) error {
	collegeID = strings.TrimSpace(collegeID)
	if collegeID == "" {
		return nil
	}
	settings := chatSettings()
	if !settings.Enabled() {
		return nil
	}
	oid, err := primitive.ObjectIDFromHex(collegeID)
	if err != nil {
		return err
	}
	projection := bson.M{
		"college_name": 1, "country": 1, "location": 1, "slug": 1,
		"about": 1, "rankings": 1, "global_ranking": 1, "qs_rank_order": 1,
		"qs_year": 1, "qs_key": 1, "college_slug": 1, "logo_url": 1,
		"disciplines": 1, "departments": 1, "ug_programs": 1, "pg_programs": 1,
		"phd_programs": 1, "scholarships_all": 1,
		"admissions.english_proficiency": 1, "placements": 1,
		"approval_status": 1, "short_name": 1,
	}
	var doc map[string]interface{}
	if err := config.CollegeCollection.FindOne(ctx, bson.M{"_id": oid}, options.FindOne().SetProjection(projection)).Decode(&doc); err != nil {
		return err
	}
	if textVal(doc["college_name"]) == "" {
		return nil
	}
	point, summary := rag.BuildPoint(doc)
	vectors, err := rag.Embed(ctx, settings, []string{summary})
	if err != nil {
		return err
	}
	if len(vectors) == 0 {
		return fmt.Errorf("embed returned 0 vectors for college %s", collegeID)
	}
	point.Vector = vectors[0]
	return rag.Upsert(ctx, settings, []rag.Point{point})
}

// DeleteCollegeFromChatIndex removes a deleted college's vector from colleges_all_v1.
func DeleteCollegeFromChatIndex(ctx context.Context, collegeID string) error {
	collegeID = strings.TrimSpace(collegeID)
	if collegeID == "" {
		return nil
	}
	settings := chatSettings()
	if !settings.Enabled() {
		return nil
	}
	return rag.DeletePoints(ctx, settings, []string{rag.PointID(collegeID)})
}

// CheckChatIndexCoverage returns the MongoDB college count vs. Qdrant point
// count for drift monitoring.
func CheckChatIndexCoverage(ctx context.Context) (int64, int, error) {
	settings := chatSettings()
	mongoCount, err := config.CollegeCollection.CountDocuments(ctx, bson.M{})
	if err != nil {
		return 0, 0, err
	}
	qdrantPoints, err := rag.CollectionPoints(ctx, settings)
	if err != nil {
		return mongoCount, 0, err
	}
	return mongoCount, qdrantPoints, nil
}
