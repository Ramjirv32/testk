package studentsvc

import (
	"context"
	"os"
	"testing"

	"gobackend/config"

	"go.mongodb.org/mongo-driver/bson"
)

// TestLiveSurveyTestScoresBridge verifies the full path the survey uses:
// TRU user id -> email -> Achievable GRE/IELTS/TOEFL snapshot.
func TestLiveSurveyTestScoresBridge(t *testing.T) {
	if os.Getenv("TRU_TEST_MONGO") != "1" {
		t.Skip("set TRU_TEST_MONGO=1 to run the MongoDB integration test")
	}
	if err := config.ConnectDatabase(); err != nil {
		t.Fatalf("connect mongo: %v", err)
	}
	t.Cleanup(config.DisconnectDatabase)
	ctx := context.Background()

	var user struct {
		ID string `bson:"_id"`
	}
	if err := config.UserCollection.FindOne(ctx, bson.M{"email": "ramjib2311@gmail.com"}).
		Decode(&user); err != nil {
		t.Fatalf("load user: %v", err)
	}
	scores, err := SurveyTestScores(user.ID)
	if err != nil {
		t.Fatalf("survey scores: %v", err)
	}
	if scores == nil || !scores.HasAny() {
		t.Fatalf("expected scores, got %+v", scores)
	}
	if scores.GRE == nil || scores.GRE.Overall <= 0 {
		t.Fatalf("expected a full-length GRE total, got %+v", scores.GRE)
	}
	if scores.IELTS != nil {
		// The seed account has sectional IELTS attempts. They must never be
		// merged into an invented overall band.
		if scores.IELTS.Overall != 0 {
			t.Fatalf("incomplete IELTS must not publish an overall band: %+v", scores.IELTS)
		}
	}
}
