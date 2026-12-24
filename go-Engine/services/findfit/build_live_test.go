package findfit

import (
	"context"
	"os"
	"testing"

	"gobackend/config"

	"go.mongodb.org/mongo-driver/bson"
)

func TestLiveCatalogIsFresh(t *testing.T) {
	if os.Getenv("TRU_TEST_MONGO") != "1" {
		t.Skip("set TRU_TEST_MONGO=1 to run the MongoDB integration test")
	}
	if err := config.ConnectDatabase(); err != nil {
		t.Fatalf("connect mongo: %v", err)
	}
	t.Cleanup(config.DisconnectDatabase)

	ctx := context.Background()
	stale, reason, err := NeedsRebuild(ctx)
	if err != nil {
		t.Fatalf("needs rebuild: %v", err)
	}
	if stale {
		t.Fatalf("catalog should be fresh after the QS 2027 build: %s", reason)
	}
	stats, rebuilt, err := BuildIfStale(ctx)
	if err != nil {
		t.Fatalf("build if stale: %v", err)
	}
	if rebuilt || stats.Total != 0 {
		t.Fatalf("fresh catalog must not rebuild")
	}
}

func TestLiveCatalogDetectsRegistryAndQSChanges(t *testing.T) {
	if os.Getenv("TRU_TEST_MONGO") != "1" {
		t.Skip("set TRU_TEST_MONGO=1 to run the MongoDB integration test")
	}
	if err := config.ConnectDatabase(); err != nil {
		t.Fatalf("connect mongo: %v", err)
	}
	t.Cleanup(config.DisconnectDatabase)

	ctx := context.Background()
	coll := config.TruDB.Collection("findfit_meta")
	var before bson.M
	if err := coll.FindOne(ctx, bson.M{"_id": metaID}).Decode(&before); err != nil {
		t.Fatalf("load meta: %v", err)
	}
	t.Cleanup(func() {
		_, _ = coll.ReplaceOne(context.Background(), bson.M{"_id": metaID}, before)
	})

	// Registry count change must trigger a rebuild.
	if _, err := coll.UpdateOne(ctx, bson.M{"_id": metaID}, bson.M{"$set": bson.M{"source_rows": 1}}); err != nil {
		t.Fatalf("mutate source count: %v", err)
	}
	if stale, reason, err := NeedsRebuild(ctx); err != nil || !stale {
		t.Fatalf("registry count change not detected: %v / %s", err, reason)
	}

	// New QS edition must trigger a rebuild.
	_, _ = coll.ReplaceOne(ctx, bson.M{"_id": metaID}, before)
	if _, err := coll.UpdateOne(ctx, bson.M{"_id": metaID}, bson.M{"$set": bson.M{"qs_year": 2026}}); err != nil {
		t.Fatalf("mutate qs year: %v", err)
	}
	if stale, reason, err := NeedsRebuild(ctx); err != nil || !stale {
		t.Fatalf("QS year change not detected: %v / %s", err, reason)
	}
}
