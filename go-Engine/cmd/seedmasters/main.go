// Command seedmasters fills the empty admin Masters collections from the live
// directory data (countries, university names), the currencies collection and
// the subscription plans. Idempotent: re-running only inserts missing rows.
package main

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"gobackend/config"

	"github.com/joho/godotenv"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func main() {
	_ = godotenv.Load()
	if err := config.ConnectDatabase(); err != nil {
		log.Fatal(err)
	}
	defer config.DisconnectDatabase()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	now := time.Now().UTC()

	upsert := func(coll *mongo.Collection, nameField, name string, extra bson.M) {
		doc := bson.M{"name": name, "created_at": now, "updated_at": now}
		for k, v := range extra {
			doc[k] = v
		}
		if _, ok := doc["is_active"]; !ok {
			doc["is_active"] = true
		}
		if _, ok := doc["status"]; !ok {
			doc["status"] = "active"
		}
		_, err := coll.UpdateOne(ctx,
			bson.M{nameField: name},
			bson.M{"$setOnInsert": doc},
			options.Update().SetUpsert(true))
		if err != nil {
			log.Printf("upsert %s %q: %v", nameField, name, err)
		}
	}

	// Countries from the live directory.
	values, err := config.CollegeCollection.Distinct(ctx, "country", bson.M{})
	if err != nil {
		log.Fatal(err)
	}
	countries := 0
	for _, v := range values {
		name := strings.TrimSpace(asString(v))
		if name == "" {
			continue
		}
		upsert(config.TruDB.Collection("countries"), "name", name, bson.M{})
		countries++
	}
	log.Printf("countries: %d", countries)

	// University names from the directory.
	cur, err := config.CollegeCollection.Find(ctx, bson.M{},
		options.Find().SetProjection(bson.M{"college_name": 1}))
	if err != nil {
		log.Fatal(err)
	}
	universities := 0
	for cur.Next(ctx) {
		var row struct {
			Name string `bson:"college_name"`
		}
		if cur.Decode(&row) != nil || strings.TrimSpace(row.Name) == "" {
			continue
		}
		upsert(config.TruDB.Collection("university_names"), "name", row.Name, bson.M{})
		universities++
	}
	cur.Close(ctx)
	log.Printf("university_names: %d", universities)

	// Currency values + ranges for every currency. Remove the old pipe-style
	// seed names ("USD|Low") so re-running upgrades them in place.
	_, _ = config.TruDB.Collection("currency_values").DeleteMany(ctx, bson.M{"name": bson.M{"$regex": `\|`}})
	_, _ = config.TruDB.Collection("currency_ranges").DeleteMany(ctx, bson.M{"name": bson.M{"$regex": `\|`}})
	_, _ = config.TruDB.Collection("plan_feature_limits").DeleteMany(ctx, bson.M{"feature_name": bson.M{"$regex": `\|`}})
	type currency struct {
		ID   interface{} `bson:"_id"`
		Name string      `bson:"name"`
	}
	var currencies []currency
	cur, err = config.TruDB.Collection("currencies").Find(ctx, bson.M{})
	if err == nil {
		_ = cur.All(ctx, &currencies)
		cur.Close(ctx)
	}
	valueNames := []string{"Low", "Medium", "High"}
	valueCount, rangeCount := 0, 0
	for _, c := range currencies {
		for _, vn := range valueNames {
			key := fmt.Sprintf("%s — %s", c.Name, vn)
			upsert(config.TruDB.Collection("currency_values"), "name", key,
				bson.M{"currency_id": c.ID, "currency_name": c.Name})
			valueCount++
		}
		// ranges reference the seeded value ids by name
		for _, vn := range valueNames {
			upsert(config.TruDB.Collection("currency_ranges"), "name", fmt.Sprintf("%s — %s range", c.Name, vn),
				bson.M{"currency_id": c.ID, "value_name": vn})
			rangeCount++
		}
	}
	log.Printf("currency_values: %d, currency_ranges: %d", valueCount, rangeCount)

	// Plan feature limits from the subscription plans.
	planCur, err := config.SubscriptionDetailsCollection.Find(ctx, bson.M{})
	if err != nil {
		log.Fatal(err)
	}
	defer planCur.Close(ctx)
	limitCount := 0
	for planCur.Next(ctx) {
		var plan struct {
			ID                    string `bson:"_id"`
			PlanName              string `bson:"plan_name"`
			FindYourFitLimit      int    `bson:"find_your_fit_limit"`
			SearchUniversityLimit int    `bson:"search_university_limit"`
		}
		if planCur.Decode(&plan) != nil {
			continue
		}
		features := []struct {
			name  string
			limit int
		}{
			{"Find Your Fit", plan.FindYourFitLimit},
			{"University Search", plan.SearchUniversityLimit},
			{"Compare", 1},
			{"Certificates", 1},
		}
		for _, f := range features {
			key := fmt.Sprintf("%s — %s", plan.PlanName, f.name)
			upsert(config.TruDB.Collection("plan_feature_limits"), "feature_name", key,
				bson.M{"subscription_id": plan.ID, "plan_name": plan.PlanName, "limit": f.limit})
			limitCount++
		}
	}
	log.Printf("plan_feature_limits: %d", limitCount)
	log.Printf("seedmasters complete")
}

func asString(v interface{}) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}
