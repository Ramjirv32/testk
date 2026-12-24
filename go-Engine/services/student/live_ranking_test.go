package studentsvc

import (
	"context"
	"os"
	"testing"

	"gobackend/config"

	"go.mongodb.org/mongo-driver/bson"
)

// TestLiveQSNameMatch is a seed-data regression: QS writes "The University of
// Melbourne", the catalogue writes "University of Melbourne". If the fold
// regresses, a Top-N filter silently stops seeing the university's QS rank.
func TestLiveQSNameMatch(t *testing.T) {
	if os.Getenv("TRU_TEST_MONGO") != "1" {
		t.Skip("set TRU_TEST_MONGO=1 to run the MongoDB integration test")
	}
	if err := config.ConnectDatabase(); err != nil {
		t.Fatalf("connect mongo: %v", err)
	}
	t.Cleanup(config.DisconnectDatabase)

	ctx := context.Background()
	var doc map[string]interface{}
	if err := config.CollegeCollection.FindOne(ctx,
		bson.M{"college_name": "University of Melbourne"}).Decode(&doc); err != nil {
		t.Fatalf("load Melbourne: %v", err)
	}
	got := worldRankOf(doc, qsRankIndex(ctx))
	if got != 22 {
		t.Fatalf("Melbourne QS 2027 rank = %d, want 22 (leading-article fold)", got)
	}
}
