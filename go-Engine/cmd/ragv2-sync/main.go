package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"time"

	"gobackend/config"
	"gobackend/services/ragv2"

	"github.com/joho/godotenv"
)

func main() {
	_ = godotenv.Load(".env")
	if err := config.ConnectDatabase(); err != nil {
		log.Fatalf("mongo connect: %v", err)
	}
	defer config.DisconnectDatabase()

	q, err := ragv2.NewQdrantRepo(os.Getenv("QDRANT_URL"))
	if err != nil {
		log.Fatalf("qdrant connect: %v", err)
	}
	defer q.Close()

	m := ragv2.NewMongoRepo(config.TruDB)
	emb := ragv2.NewEmbedderFromEnv()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	colleges, pts, err := ragv2.BackfillApproved(ctx, m, q, emb)
	if err != nil {
		log.Fatalf("backfill: %v", err)
	}
	rep, err := ragv2.Reconcile(ctx, m, q)
	if err != nil {
		log.Fatalf("reconcile: %v", err)
	}
	cov, err := ragv2.Coverage(ctx, q, ragv2.CollectionV2Name())
	if err != nil {
		log.Fatalf("coverage: %v", err)
	}

	out := map[string]any{
		"backfill_colleges": colleges,
		"backfill_points":   pts,
		"reconcile":         rep,
		"coverage":          cov,
	}
	b, _ := json.MarshalIndent(out, "", "  ")
	fmt.Println(string(b))
}
