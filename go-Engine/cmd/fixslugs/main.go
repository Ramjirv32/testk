// Command fixslugs makes college slugs unique.
//
// Usage:
//
//	go run ./cmd/fixslugs            # dry-run: report collisions only
//	go run ./cmd/fixslugs -apply     # suffix duplicates and create the index
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"time"

	"gobackend/config"

	"github.com/joho/godotenv"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func main() {
	apply := flag.Bool("apply", false, "write unique slugs and create the index (default dry-run)")
	flag.Parse()

	_ = godotenv.Load()
	if err := config.ConnectDatabase(); err != nil {
		log.Fatal(err)
	}
	defer config.DisconnectDatabase()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	cur, err := config.CollegeCollection.Find(ctx, bson.M{},
		options.Find().
			SetProjection(bson.M{"slug": 1, "college_name": 1, "created_at": 1}).
			SetSort(bson.D{{Key: "created_at", Value: 1}, {Key: "_id", Value: 1}}))
	if err != nil {
		log.Fatal(err)
	}
	defer cur.Close(ctx)

	used := map[string]bool{}
	changed := 0
	for cur.Next(ctx) {
		var row struct {
			ID    interface{} `bson:"_id"`
			Slug  string      `bson:"slug"`
			Name  string      `bson:"college_name"`
			CTime time.Time   `bson:"created_at"`
		}
		if err := cur.Decode(&row); err != nil {
			continue
		}
		base := row.Slug
		if base == "" {
			continue
		}
		slug := base
		for i := 2; used[slug]; i++ {
			slug = fmt.Sprintf("%s-%d", base, i)
		}
		used[slug] = true
		if slug == row.Slug {
			continue
		}
		changed++
		log.Printf("%s: %q -> %q", row.Name, row.Slug, slug)
		if *apply {
			if _, err := config.CollegeCollection.UpdateOne(ctx, bson.M{"_id": row.ID}, bson.M{
				"$set":  bson.M{"slug": slug, "updated_at": time.Now().UTC()},
				"$push": bson.M{"legacy_slugs": row.Slug},
			}); err != nil {
				log.Printf("  update failed: %v", err)
			}
		}
	}
	if err := cur.Err(); err != nil {
		log.Fatal(err)
	}

	mode := "dry-run"
	if *apply {
		mode = "applied"
	}
	log.Printf("fixslugs (%s): renamed=%d", mode, changed)

	if *apply {
		_, _ = config.CollegeCollection.Indexes().DropOne(ctx, "uniq_college_slug")
		_, err := config.CollegeCollection.Indexes().CreateOne(ctx, mongo.IndexModel{
			Keys:    bson.D{{Key: "slug", Value: 1}},
			Options: options.Index().SetUnique(true).SetName("uniq_college_slug"),
		})
		if err != nil {
			log.Fatalf("create uniq_college_slug: %v", err)
		}
		log.Printf("created uniq_college_slug")
	}
}
