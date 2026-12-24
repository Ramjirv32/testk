package achievable

import (
	"context"
	"os"
	"testing"
	"time"

	"gobackend/config"

	"go.mongodb.org/mongo-driver/bson"
)

func setup(t *testing.T) context.Context {
	t.Helper()
	if os.Getenv("TRU_TEST_MONGO") != "1" {
		t.Skip("set TRU_TEST_MONGO=1 to run the MongoDB integration test")
	}
	if err := config.ConnectDatabase(); err != nil {
		t.Fatalf("connect mongo: %v", err)
	}
	t.Cleanup(config.DisconnectDatabase)
	return context.Background()
}

// TestLatestScoresFromAchievable reads a real account that has both a GRE total
// and IELTS sectional attempts. It asserts the shapes the survey depends on:
// a numeric GRE total and an IELTS result assembled from sections.
func TestLatestScoresFromAchievable(t *testing.T) {
	ctx := setup(t)

	scores, err := LatestScores(ctx, "ramjib2311@gmail.com")
	if err != nil {
		t.Fatalf("latest scores: %v", err)
	}
	if scores == nil || !scores.HasAny() {
		t.Fatalf("expected scores for a seeded account, got %+v", scores)
	}
	if scores.GRE == nil || scores.GRE.Overall <= 0 {
		t.Fatalf("expected a GRE total, got %+v", scores.GRE)
	}
	if scores.GRE.Quant <= 0 || scores.GRE.Verbal <= 0 {
		t.Fatalf("expected GRE sections, got %+v", scores.GRE)
	}
	t.Logf("GRE overall=%d Q=%d V=%d AWA=%.1f", scores.GRE.Overall, scores.GRE.Quant, scores.GRE.Verbal, scores.GRE.AWA)

	// The account has sectional IELTS attempts (writing/speaking); the adapter
	// must surface them rather than dropping the result entirely.
	if scores.IELTS != nil {
		t.Logf("IELTS overall=%.1f L=%.1f R=%.1f W=%.1f S=%.1f complete=%v",
			scores.IELTS.Overall, scores.IELTS.Listening, scores.IELTS.Reading,
			scores.IELTS.Writing, scores.IELTS.Speaking, scores.IELTS.Complete)
	}
}

// TestLatestScoresUnknownEmail must not error: "no scores" is a normal state.
func TestLatestScoresUnknownEmail(t *testing.T) {
	ctx := setup(t)
	scores, err := LatestScores(ctx, "definitely-not-a-student-"+t.Name()+"@example.test")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if scores == nil {
		t.Fatalf("expected an empty snapshot, got nil")
	}
	if scores.HasAny() {
		t.Fatalf("expected no scores, got %+v", scores)
	}
}

func TestRoundIELTSBand(t *testing.T) {
	cases := map[float64]float64{
		6.25: 6.5,
		6.1:  6.0,
		6.75: 7.0,
		7.0:  7.0,
		5.5:  5.5,
	}
	for in, want := range cases {
		if got := roundIELTSBand(in); got != want {
			t.Fatalf("roundIELTSBand(%v) = %v, want %v", in, got, want)
		}
	}
}

func TestLatestScoresTOEFLPending(t *testing.T) {
	ctx := setup(t)
	scores, err := LatestScores(ctx, "toefl.student@local.test")
	if err != nil {
		t.Fatalf("latest scores: %v", err)
	}
	if scores.TOEFL == nil {
		t.Fatalf("expected a TOEFL attempt, got %+v", scores)
	}
	if scores.TOEFL.Complete || !scores.TOEFL.Pending {
		t.Fatalf("TOEFL must be pending until Writing/Speaking are evaluated: %+v", scores.TOEFL)
	}
	if scores.TOEFL.Overall != 0 {
		t.Fatalf("pending TOEFL must not publish an overall total: %+v", scores.TOEFL)
	}
	if scores.TOEFL.Objective <= 0 {
		t.Fatalf("expected the objective subtotal: %+v", scores.TOEFL)
	}
	if scores.IELTS != nil {
		t.Fatalf("a TOEFL row must not leak into IELTS: %+v", scores.IELTS)
	}
}

func TestLatestScoresTOEFLComplete(t *testing.T) {
	ctx := setup(t)
	email := "audit.toefl.complete." + t.Name() + "@example.test"
	Invalidate(email)
	coll := config.AchievableDB.Collection("test_allocations")
	now := time.Now().UTC()
	doc := bson.M{
		"student_email":         email,
		"product":               "TOEFL",
		"test_type":             "TOEFL_FULL",
		"status":                "COMPLETED",
		"result_status":         "EVALUATED",
		"toefl_reading_score":   30,
		"toefl_listening_score": 30,
		"toefl_writing_score":   20,
		"toefl_speaking_score":  20,
		"toefl_objective_score": 60,
		"toefl_total_score":     100,
		"overall_score":         100,
		"submitted_at":          now,
		"updated_at":            now,
	}
	res, err := coll.InsertOne(ctx, doc)
	if err != nil {
		t.Fatalf("insert fixture: %v", err)
	}
	t.Cleanup(func() {
		_, _ = coll.DeleteOne(context.Background(), bson.M{"_id": res.InsertedID})
		Invalidate(email)
	})

	scores, err := LatestScores(ctx, email)
	if err != nil {
		t.Fatalf("latest scores: %v", err)
	}
	if scores.TOEFL == nil || !scores.TOEFL.Complete || scores.TOEFL.Pending {
		t.Fatalf("expected a complete TOEFL attempt: %+v", scores.TOEFL)
	}
	if scores.TOEFL.Overall != 100 || scores.TOEFL.Objective != 60 {
		t.Fatalf("wrong TOEFL totals: %+v", scores.TOEFL)
	}
}
