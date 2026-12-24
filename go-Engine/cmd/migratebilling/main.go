// Command migratebilling upgrades billing identifiers:
//   - merges legacy counters (kind:prefix:FY) into kind:FY so a prefix change
//     never resets a sequence;
//   - backfills human order numbers (TRU/ORD/FY/seq) on existing orders;
//   - copies order_no onto existing invoices.
//
// Idempotent: safe to run more than once.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"strings"
	"time"

	"gobackend/config"
	"gobackend/models"
	billingsvc "gobackend/services/billing"

	"github.com/joho/godotenv"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func main() {
	apply := flag.Bool("apply", false, "write changes (default dry-run)")
	flag.Parse()

	_ = godotenv.Load()
	if err := config.ConnectDatabase(); err != nil {
		log.Fatal(err)
	}
	defer config.DisconnectDatabase()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	// 1) Merge legacy counters.
	cur, err := config.CountersCollection.Find(ctx, bson.M{})
	if err != nil {
		log.Fatal(err)
	}
	var counters []models.Counter
	_ = cur.All(ctx, &counters)
	cur.Close(ctx)

	merged := map[string]int64{}
	for _, c := range counters {
		parts := strings.Split(c.ID, ":")
		if len(parts) < 3 {
			continue
		}
		kind := parts[0]
		fy := parts[len(parts)-1]
		if kind != "invoice" && kind != "receipt" && kind != "credit" {
			continue
		}
		key := fmt.Sprintf("%s:%s", kind, fy)
		if c.Seq > merged[key] {
			merged[key] = c.Seq
		}
	}
	for key, seq := range merged {
		log.Printf("counter %s -> seq %d", key, seq)
		if *apply {
			if _, err := config.CountersCollection.UpdateOne(ctx, bson.M{"_id": key},
				bson.M{"$max": bson.M{"seq": seq}}, options.Update().SetUpsert(true)); err != nil {
				log.Printf("  merge %s: %v", key, err)
			}
		}
	}
	if *apply {
		for _, c := range counters {
			parts := strings.Split(c.ID, ":")
			if len(parts) < 3 {
				continue
			}
			kind := parts[0]
			if kind != "invoice" && kind != "receipt" && kind != "credit" {
				continue
			}
			fy := parts[len(parts)-1]
			newKey := fmt.Sprintf("%s:%s", kind, fy)
			if c.ID != newKey {
				_, _ = config.CountersCollection.DeleteOne(ctx, bson.M{"_id": c.ID})
			}
		}
	}

	// 2) Backfill order numbers.
	orderCur, err := config.SubscriptionOrdersCollection.Find(ctx, bson.M{
		"$or": []bson.M{{"order_no": bson.M{"$exists": false}}, {"order_no": ""}},
	}, options.Find().SetSort(bson.D{{Key: "created_at", Value: 1}}))
	if err != nil {
		log.Fatal(err)
	}
	var orders []models.SubscriptionOrder
	_ = orderCur.All(ctx, &orders)
	orderCur.Close(ctx)
	log.Printf("orders missing order_no: %d", len(orders))
	// Reserve a contiguous block per financial year without touching counters
	// during a dry-run. Apply writes the final counter once.
	nextSeq := map[string]int64{}
	for _, order := range orders {
		at := order.CreatedAt
		if at.IsZero() {
			at = time.Now().UTC()
		}
		fy := billingsvc.FinancialYear(at)
		if _, ok := nextSeq[fy]; !ok {
			var counter models.Counter
			_ = config.CountersCollection.FindOne(ctx, bson.M{"_id": "order:" + fy}).Decode(&counter)
			nextSeq[fy] = counter.Seq
		}
		nextSeq[fy]++
		no := fmt.Sprintf("TRU/ORD/%s/%06d", fy, nextSeq[fy])
		log.Printf("  order %s -> %s", order.ID, no)
		if *apply {
			_, _ = config.SubscriptionOrdersCollection.UpdateOne(ctx, bson.M{"_id": order.ID}, bson.M{"$set": bson.M{"order_no": no}})
		}
	}
	if *apply {
		for fy, seq := range nextSeq {
			_, _ = config.CountersCollection.UpdateOne(ctx, bson.M{"_id": "order:" + fy},
				bson.M{"$max": bson.M{"seq": seq}}, options.Update().SetUpsert(true))
		}
	}

	// 3) Copy order_no onto invoices that lack it.
	invCur, err := config.InvoicesCollection.Find(ctx, bson.M{
		"$or": []bson.M{{"order_no": bson.M{"$exists": false}}, {"order_no": ""}},
	})
	if err != nil {
		log.Fatal(err)
	}
	var invoices []models.Invoice
	_ = invCur.All(ctx, &invoices)
	invCur.Close(ctx)
	log.Printf("invoices missing order_no: %d", len(invoices))
	for _, inv := range invoices {
		var order models.SubscriptionOrder
		if err := config.SubscriptionOrdersCollection.FindOne(ctx, bson.M{"_id": inv.OrderID}).Decode(&order); err != nil {
			continue
		}
		if strings.TrimSpace(order.OrderNo) == "" {
			continue
		}
		log.Printf("  invoice %s -> %s", inv.InvoiceNo, order.OrderNo)
		if *apply {
			_, _ = config.InvoicesCollection.UpdateOne(ctx, bson.M{"_id": inv.ID}, bson.M{"$set": bson.M{"order_no": order.OrderNo}})
		}
	}

	mode := "dry-run"
	if *apply {
		mode = "applied"
	}
	log.Printf("migratebilling (%s) complete", mode)
}
