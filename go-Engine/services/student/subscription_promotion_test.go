package studentsvc

import (
	"context"
	"os"
	"testing"
	"time"

	"gobackend/config"
	"gobackend/models"

	"go.mongodb.org/mongo-driver/bson"
)

// TestExpirePromotesPaidDowngrade reproduces the P0: an active subscription
// whose plan_end_date has passed while a paid downgrade is scheduled must be
// promoted, not expired into the Free Plan.
//
// Opt-in because it talks to a real MongoDB:
//
//	TRU_TEST_MONGO=1 MONGO_URI=mongodb://localhost:27017 MONGO_DB_NAME=tru-main \
//	  go test ./services/student -run TestExpirePromotesPaidDowngrade -count=1
func TestExpirePromotesPaidDowngrade(t *testing.T) {
	if os.Getenv("TRU_TEST_MONGO") != "1" {
		t.Skip("set TRU_TEST_MONGO=1 to run the MongoDB integration test")
	}
	if err := config.ConnectDatabase(); err != nil {
		t.Fatalf("connect mongo: %v", err)
	}
	// Registered first so LIFO cleanup runs it last, after the fixture delete.
	t.Cleanup(config.DisconnectDatabase)

	ctx := context.Background()
	userID := "audit-promote-" + time.Now().UTC().Format("20060102150405.000000000")
	t.Cleanup(func() {
		_, _ = config.UserSubscriptionsCollection.DeleteMany(ctx, bson.M{"user_id": userID})
	})

	now := time.Now().UTC()
	old := models.UserSubscription{
		ID:                 "audit-old-" + now.Format("150405.000000000"),
		UserID:             userID,
		SubscriptionID:     "silverplan000000000001",
		PlanStartDate:      now.AddDate(-1, 0, 0),
		PlanEndDate:        now.Add(-time.Hour),
		Status:             "active",
		PaymentMethod:      "manual",
		PendingPlanID:      "1",
		PendingPlanName:    "Free Plan",
		PendingEffectiveAt: now.Add(-time.Minute),
		CreatedAt:          now.AddDate(-1, 0, 0),
	}
	if _, err := config.UserSubscriptionsCollection.InsertOne(ctx, old); err != nil {
		t.Fatalf("insert fixture: %v", err)
	}

	if _, err := ExpireLapsedSubscriptions(); err != nil {
		t.Fatalf("expire sweep: %v", err)
	}

	var active []models.UserSubscription
	cur, err := config.UserSubscriptionsCollection.Find(ctx, bson.M{"user_id": userID, "status": "active"})
	if err != nil {
		t.Fatalf("find active: %v", err)
	}
	if err := cur.All(ctx, &active); err != nil {
		t.Fatalf("decode active: %v", err)
	}
	if len(active) != 1 {
		t.Fatalf("active rows = %d, want exactly 1 (old row must be promoted, not expired)", len(active))
	}
	if active[0].SubscriptionID != "1" {
		t.Fatalf("active plan = %q, want the paid pending plan %q", active[0].SubscriptionID, "1")
	}
	if active[0].PendingPlanID != "" {
		t.Fatalf("pending schedule was not cleared: %+v", active[0])
	}
}
