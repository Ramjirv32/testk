// Command dedupecolleges finds institutions that differ only by letter case in
// (college_name, country) and keeps the most complete document.
//
// Usage:
//
//	go run ./cmd/dedupecolleges            # dry-run: report groups only
//	go run ./cmd/dedupecolleges -apply     # delete the non-canonical documents
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"sort"
	"time"

	"gobackend/config"

	"github.com/joho/godotenv"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type candidate struct {
	ID        interface{} `bson:"_id"`
	Name      string      `bson:"college_name"`
	Country   string      `bson:"country"`
	Files     int         `bson:"files_count"`
	Status    string      `bson:"approval_status"`
	CreatedAt time.Time   `bson:"created_at"`
}

func main() {
	apply := flag.Bool("apply", false, "delete non-canonical duplicates (default dry-run)")
	flag.Parse()

	_ = godotenv.Load()
	if err := config.ConnectDatabase(); err != nil {
		log.Fatal(err)
	}
	defer config.DisconnectDatabase()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	pipeline := bson.A{
		bson.M{"$addFields": bson.M{
			"files_count": bson.M{"$size": bson.M{"$objectToArray": bson.M{"$ifNull": bson.A{"$files", bson.M{}}}}},
			"name_key": bson.M{"$toLower": bson.M{"$trim": bson.M{"input": bson.M{"$replaceAll": bson.M{
				"input": "$college_name", "find": "\u200b", "replacement": "",
			}}}}},
			"country_key": bson.M{"$toLower": bson.M{"$trim": bson.M{"input": "$country"}}},
		}},
		bson.M{"$group": bson.M{
			"_id":   bson.M{"name": "$name_key", "country": "$country_key"},
			"docs":  bson.M{"$push": "$$ROOT"},
			"count": bson.M{"$sum": 1},
		}},
		bson.M{"$match": bson.M{"count": bson.M{"$gt": 1}}},
	}
	cur, err := config.CollegeCollection.Aggregate(ctx, pipeline)
	if err != nil {
		log.Fatal(err)
	}
	defer cur.Close(ctx)

	type group struct {
		Key   struct{ Name, Country string } `bson:"_id"`
		Docs  []candidate                    `bson:"docs"`
		Count int                            `bson:"count"`
	}

	groups, deleted := 0, 0
	for cur.Next(ctx) {
		var g group
		if err := cur.Decode(&g); err != nil {
			log.Printf("skip undecodable group: %v", err)
			continue
		}
		groups++
		sort.SliceStable(g.Docs, func(i, j int) bool {
			if g.Docs[i].Files != g.Docs[j].Files {
				return g.Docs[i].Files > g.Docs[j].Files
			}
			return g.Docs[i].CreatedAt.Before(g.Docs[j].CreatedAt)
		})
		keep := g.Docs[0]
		log.Printf("GROUP %q / %q (%d docs) — keep %q (%s, files=%d)",
			g.Key.Name, g.Key.Country, g.Count, keep.Name, idString(keep.ID), keep.Files)
		for _, loser := range g.Docs[1:] {
			log.Printf("  delete %q (%s, files=%d, status=%s)", loser.Name, idString(loser.ID), loser.Files, loser.Status)
			if *apply {
				res, err := config.CollegeCollection.DeleteOne(ctx, bson.M{"_id": loser.ID})
				if err != nil {
					log.Printf("  delete failed: %v", err)
					continue
				}
				deleted += int(res.DeletedCount)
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
	log.Printf("dedupecolleges (%s): groups=%d deleted=%d", mode, groups, deleted)

	if *apply {
		// Recreate the unique index with a case-insensitive collation so future
		// imports/CRUD cannot create a case variant again.
		_, _ = config.CollegeCollection.Indexes().DropOne(ctx, "uniq_college_name_country")
		_, err := config.CollegeCollection.Indexes().CreateOne(ctx, mongo.IndexModel{
			Keys: bson.D{{Key: "college_name", Value: 1}, {Key: "country", Value: 1}},
			Options: options.Index().
				SetUnique(true).
				SetName("uniq_college_name_country").
				SetCollation(&options.Collation{Locale: "en", Strength: 2}),
		})
		if err != nil {
			log.Printf("WARNING: could not create collated unique index: %v", err)
		} else {
			log.Printf("recreated uniq_college_name_country with en/strength-2 collation")
		}
	}
}

func idString(v interface{}) string {
	switch id := v.(type) {
	case primitive.ObjectID:
		return id.Hex()
	case string:
		return id
	default:
		return fmt.Sprintf("%v", id)
	}
}
