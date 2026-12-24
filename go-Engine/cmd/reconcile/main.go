// Command reconcile audits bookkeeping collections for orphans and suspicious
// duplicates. Read-only: it reports, it never deletes.
//
// Usage: go run ./cmd/reconcile
package main

import (
	"context"
	"log"
	"time"

	"gobackend/config"

	"github.com/joho/godotenv"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func main() {
	_ = godotenv.Load()
	if err := config.ConnectDatabase(); err != nil {
		log.Fatal(err)
	}
	defer config.DisconnectDatabase()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	// Orphan subscriptions (no user).
	subs, err := config.UserSubscriptionsCollection.Find(ctx, bson.M{},
		options.Find().SetProjection(bson.M{"user_id": 1, "subscription_id": 1, "status": 1}))
	if err != nil {
		log.Fatal(err)
	}
	orphans := 0
	for subs.Next(ctx) {
		var row struct {
			UserID string `bson:"user_id"`
		}
		if subs.Decode(&row) != nil {
			continue
		}
		n, _ := config.UserCollection.CountDocuments(ctx, bson.M{"_id": row.UserID})
		if n == 0 {
			orphans++
			log.Printf("ORPHAN subscription: user_id=%s", row.UserID)
		}
	}
	subs.Close(ctx)
	log.Printf("orphan subscriptions: %d", orphans)

	// Duplicate paid orders per (user, plan).
	orders, err := config.SubscriptionOrdersCollection.Aggregate(ctx, bson.A{
		bson.M{"$match": bson.M{"status": bson.M{"$in": bson.A{"paid", "refunded"}}}},
		bson.M{"$group": bson.M{
			"_id":   bson.M{"user_id": "$user_id", "plan_id": "$plan_id"},
			"count": bson.M{"$sum": 1},
		}},
		bson.M{"$match": bson.M{"count": bson.M{"$gt": 1}}},
	})
	if err != nil {
		log.Fatal(err)
	}
	defer orders.Close(ctx)
	dups := 0
	for orders.Next(ctx) {
		var row struct {
			Key struct {
				UserID string `bson:"user_id"`
				PlanID string `bson:"plan_id"`
			} `bson:"_id"`
			Count int `bson:"count"`
		}
		if orders.Decode(&row) != nil {
			continue
		}
		dups++
		log.Printf("DUPLICATE paid orders: user=%s plan=%s count=%d", row.Key.UserID, row.Key.PlanID, row.Count)
	}
	log.Printf("duplicate paid-order groups: %d", dups)

	// Invoices without an order.
	invs, err := config.InvoicesCollection.Find(ctx, bson.M{},
		options.Find().SetProjection(bson.M{"order_id": 1, "invoice_no": 1}))
	if err != nil {
		log.Fatal(err)
	}
	defer invs.Close(ctx)
	invOrphans := 0
	for invs.Next(ctx) {
		var row struct {
			OrderID string `bson:"order_id"`
		}
		if invs.Decode(&row) != nil {
			continue
		}
		n, _ := config.SubscriptionOrdersCollection.CountDocuments(ctx, bson.M{"_id": row.OrderID})
		if n == 0 {
			invOrphans++
			log.Printf("ORPHAN invoice: order_id=%s", row.OrderID)
		}
	}
	log.Printf("orphan invoices: %d", invOrphans)

	log.Printf("reconcile complete")
}
