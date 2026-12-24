// Command backfillcognitive repairs legacy cognitive results whose max_score
// and percentage were written as zero by an older scoring path.
//
// Usage:
//
//	go run ./cmd/backfillcognitive            # dry-run: report only
//	go run ./cmd/backfillcognitive -apply     # write the corrected values
package main

import (
	"context"
	"flag"
	"log"
	"time"

	"gobackend/config"
	"gobackend/models"

	"github.com/joho/godotenv"
	"go.mongodb.org/mongo-driver/bson"
)

func main() {
	apply := flag.Bool("apply", false, "write corrections (default is dry-run)")
	flag.Parse()

	_ = godotenv.Load()
	if err := config.ConnectDatabase(); err != nil {
		log.Fatal(err)
	}
	defer config.DisconnectDatabase()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	cur, err := config.CognitiveResultsCollection.Find(ctx, bson.M{
		"$or": []bson.M{
			{"max_score": bson.M{"$lte": 0}},
			{"percentage": bson.M{"$lte": 0}},
		},
	})
	if err != nil {
		log.Fatal(err)
	}
	defer cur.Close(ctx)

	scanned, fixed := 0, 0
	for cur.Next(ctx) {
		var row models.CognitiveTestResult
		if err := cur.Decode(&row); err != nil {
			log.Printf("skip undecodable row: %v", err)
			continue
		}
		scanned++
		if row.TotalScore <= 0 {
			continue
		}
		beforeMax, beforePct := row.MaxScore, row.Percentage
		row.NormalizeScores()
		if row.MaxScore == beforeMax && row.Percentage == beforePct {
			continue
		}
		fixed++
		log.Printf("%s total=%d answers=%d/%d -> %d/%d (%.0f%%)",
			row.ID, row.TotalScore, row.CorrectAnswers, row.TotalQuestions,
			row.TotalScore, row.MaxScore, row.Percentage)
		if *apply {
			if _, err := config.CognitiveResultsCollection.UpdateOne(ctx,
				bson.M{"_id": row.ID},
				bson.M{"$set": bson.M{
					"max_score":  row.MaxScore,
					"percentage": row.Percentage,
					"updated_at": time.Now().UTC(),
				}}); err != nil {
				log.Printf("update %s failed: %v", row.ID, err)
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
	log.Printf("backfillcognitive (%s): scanned=%d correctable=%d", mode, scanned, fixed)
	if !*apply && fixed > 0 {
		log.Printf("re-run with -apply to write the %d corrections", fixed)
	}
}
