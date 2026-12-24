package ragv2

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/joho/godotenv"
	"github.com/qdrant/go-client/qdrant"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func randomTestSuffix() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// TestOutboxLifecycle_ApproveUpdateUnapproveDelete verifies the durable
// incremental sync lifecycle against real local MongoDB + Qdrant:
//
//	approve -> upsert -> update -> upsert -> unapprove -> prune -> delete -> prune
//
// After every transition Reconcile() must report unapproved_points == 0, and
// the point count must always match the authoritative MongoDB state.
// It skips cleanly when local Mongo/Qdrant are unreachable.
func TestOutboxLifecycle_ApproveUpdateUnapproveDelete(t *testing.T) {
	_ = godotenv.Load("../../.env")
	mongoURI := strings.TrimSpace(os.Getenv("MONGO_URI"))
	if mongoURI == "" {
		mongoURI = "mongodb://localhost:27017/"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	client, err := mongo.Connect(ctx, options.Client().ApplyURI(mongoURI).SetServerSelectionTimeout(2*time.Second))
	if err != nil {
		t.Skipf("mongo unavailable: %v", err)
	}
	defer client.Disconnect(context.Background())
	pingCtx, pingCancel := context.WithTimeout(ctx, 2*time.Second)
	err = client.Ping(pingCtx, nil)
	pingCancel()
	if err != nil {
		t.Skipf("mongo unreachable: %v", err)
	}

	q, err := NewQdrantRepo("")
	if err != nil {
		t.Skipf("qdrant client unavailable: %v", err)
	}
	// Note: q.Close() must run inside t.Cleanup *after* alias/collection
	// deletion — a defer here would execute before t.Cleanup and close the
	// client, silently making the cleanup fail.
	healthCtx, healthCancel := context.WithTimeout(ctx, 2*time.Second)
	ok, herr := q.HealthCheck(healthCtx)
	healthCancel()
	if !ok || herr != nil {
		t.Skipf("qdrant unreachable: %v", herr)
	}

	suffix := randomTestSuffix()
	dbName := "tru_ai_ragv2_test_" + suffix
	colName := "tru_ai_collection_test_" + suffix
	aliasName := "tru_ai_alias_test_" + suffix
	t.Setenv("QDRANT_COLLECTION_V2", colName)
	t.Setenv("QDRANT_ALIAS", aliasName)

	db := client.Database(dbName)
	t.Cleanup(func() {
		cctx, ccancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer ccancel()
		_ = db.Drop(cctx)
		// Delete the alias first: Qdrant refuses to delete a collection that is
		// still referenced by an alias.
		_ = q.client.DeleteAlias(cctx, aliasName)
		_ = q.client.DeleteCollection(cctx, colName)
		_ = q.Close()
	})

	// Deterministic local embedder (no Ollama dependency).
	embedSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		vec := make([]float32, EmbeddingDim)
		for i := range vec {
			vec[i] = 0.01
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"embedding": vec})
	}))
	defer embedSrv.Close()
	emb := &Embedder{BaseURL: embedSrv.URL, Model: "test-embed", Client: embedSrv.Client()}

	if err := q.EnsureCollectionAndIndexes(ctx, colName); err != nil {
		t.Fatalf("ensure collection: %v", err)
	}
	if err := q.EnsureAlias(ctx, aliasName, colName); err != nil {
		t.Fatalf("ensure alias: %v", err)
	}
	// Idempotent second call must not fail.
	if err := q.EnsureAlias(ctx, aliasName, colName); err != nil {
		t.Fatalf("ensure alias idempotent: %v", err)
	}
	target, err := q.AliasTarget(ctx, aliasName)
	if err != nil || target != colName {
		t.Fatalf("alias target = %q (err=%v), want %q", target, err, colName)
	}

	m := NewMongoRepo(db)
	oid := primitive.NewObjectID()
	idHex := oid.Hex()
	now := time.Now().UTC()
	_, err = db.Collection("college_details").InsertOne(ctx, bson.M{
		"_id":             oid,
		"college_name":    "Outbox Lifecycle Test University",
		"slug":            "outbox-lifecycle-test-university",
		"country":         "Testland",
		"city":            "Testville",
		"approval_status": "approved",
		"about":           "Version one overview text.",
		"fees":            bson.M{"tuition": "Testland 1000"},
		"updated_at":      now,
	})
	if err != nil {
		t.Fatalf("insert college: %v", err)
	}

	process := func(action string) {
		t.Helper()
		if err := m.EnqueueOutbox(ctx, idHex, action); err != nil {
			t.Fatalf("enqueue %s: %v", action, err)
		}
		processed, failed, err := ProcessOutbox(ctx, m, q, emb, 16)
		if err != nil {
			t.Fatalf("process outbox (%s): %v", action, err)
		}
		if processed != 1 || failed != 0 {
			t.Fatalf("process outbox (%s): processed=%d failed=%d, want 1/0", action, processed, failed)
		}
	}

	assertParity := func(stage string, wantApprovedPts uint64) ReconcileReport {
		t.Helper()
		rep, err := Reconcile(ctx, m, q)
		if err != nil {
			t.Fatalf("reconcile (%s): %v", stage, err)
		}
		if rep.UnapprovedPoints != 0 {
			t.Fatalf("%s: unapproved_points = %d, want 0", stage, rep.UnapprovedPoints)
		}
		if rep.ApprovedPoints != wantApprovedPts || rep.IndexedPoints != wantApprovedPts {
			t.Fatalf("%s: approved_points=%d indexed=%d, want %d", stage, rep.ApprovedPoints, rep.IndexedPoints, wantApprovedPts)
		}
		if rep.ExpectedPoints != int64(wantApprovedPts) {
			t.Fatalf("%s: expected_points=%d, want %d", stage, rep.ExpectedPoints, wantApprovedPts)
		}
		return rep
	}

	// 1. Approve -> first upsert indexes all public sections.
	process("upsert")
	rep := assertParity("approve", uint64(len(PublicSections)))
	if rep.ApprovedMongoCount != 1 {
		t.Fatalf("approve: approved_mongo_count=%d, want 1", rep.ApprovedMongoCount)
	}

	// 2. Approved edit -> content refreshes in place, count stable, no stale leftover.
	_, err = db.Collection("college_details").UpdateOne(ctx, bson.M{"_id": oid}, bson.M{
		"$set": bson.M{"about": "Version two updated overview text.", "updated_at": time.Now().UTC()},
	})
	if err != nil {
		t.Fatalf("update college: %v", err)
	}
	process("upsert")
	assertParity("update", uint64(len(PublicSections)))

	// Verify the indexed payload actually contains the updated content.
	pts, err := q.client.Get(ctx, &qdrant.GetPoints{
		CollectionName: colName,
		Ids:            []*qdrant.PointId{qdrant.NewIDUUID(StablePointUUID(idHex, "overview", 0))},
		WithPayload:    qdrant.NewWithPayload(true),
	})
	if err != nil || len(pts) != 1 {
		t.Fatalf("get updated point: len=%d err=%v", len(pts), err)
	}
	text := pts[0].GetPayload()["text"].GetStringValue()
	if !strings.Contains(text, "Version two updated") {
		t.Fatalf("expected updated overview text in Qdrant payload, got %q", text)
	}

	// 3. Unapprove -> delete action immediately prunes stale Qdrant points.
	_, err = db.Collection("college_details").UpdateOne(ctx, bson.M{"_id": oid}, bson.M{
		"$set": bson.M{"approval_status": "pending", "updated_at": time.Now().UTC()},
	})
	if err != nil {
		t.Fatalf("unapprove college: %v", err)
	}
	process("delete")
	rep = assertParity("unapprove", 0)
	if rep.ApprovedMongoCount != 0 {
		t.Fatalf("unapprove: approved_mongo_count=%d, want 0", rep.ApprovedMongoCount)
	}

	// 4. Re-approve, then hard delete -> prune again.
	_, err = db.Collection("college_details").UpdateOne(ctx, bson.M{"_id": oid}, bson.M{
		"$set": bson.M{"approval_status": "approved", "updated_at": time.Now().UTC()},
	})
	if err != nil {
		t.Fatalf("re-approve college: %v", err)
	}
	process("upsert")
	assertParity("re-approve", uint64(len(PublicSections)))

	if _, err := db.Collection("college_details").DeleteOne(ctx, bson.M{"_id": oid}); err != nil {
		t.Fatalf("delete college: %v", err)
	}
	process("delete")
	rep = assertParity("delete", 0)
	if rep.ApprovedMongoCount != 0 {
		t.Fatalf("delete: approved_mongo_count=%d, want 0", rep.ApprovedMongoCount)
	}

	// No pending outbox task may remain after processing.
	pending, err := db.Collection("rag_v2_outbox").CountDocuments(ctx, bson.M{"status": bson.M{"$ne": "done"}})
	if err != nil {
		t.Fatalf("count outbox: %v", err)
	}
	if pending != 0 {
		t.Fatalf("expected 0 non-done outbox items, got %d", pending)
	}
}
