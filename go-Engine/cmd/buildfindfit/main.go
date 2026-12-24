// Command buildfindfit rebuilds the canonical Find Your Fit catalog from
// my_colleges + college_details + the latest QS edition in qs_rankings.
//
// The engine also runs this automatically when the registry count or QS year
// changes, so this command is for an explicit rebuild/admin run.
package main

import (
	"context"
	"log"
	"time"

	"gobackend/config"
	"gobackend/services/findfit"
)

func main() {
	if err := config.ConnectDatabase(); err != nil {
		log.Fatalf("connect mongo: %v", err)
	}
	defer config.DisconnectDatabase()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()

	stats, err := findfit.Build(ctx)
	if err != nil {
		log.Fatalf("build catalog: %v", err)
	}
	log.Printf("findfit catalog: %d rows, %d ranked, %d curated, QS %d",
		stats.Total, stats.Ranked, stats.Curated, stats.QSYear)
}
