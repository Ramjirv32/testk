package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"gobackend/config"
	"gobackend/services/ragv2"

	"github.com/joho/godotenv"
)

func envInt(key string, def int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return def
	}
	return n
}

func envDurationSeconds(key string, defSeconds int) time.Duration {
	return time.Duration(envInt(key, defSeconds)) * time.Second
}

func main() {
	_ = godotenv.Load(".env")

	if err := config.ConnectDatabase(); err != nil {
		log.Fatalf("[ragv2-daemon] mongo connect failed: %v", err)
	}
	defer config.DisconnectDatabase()

	q, err := ragv2.NewQdrantRepo(os.Getenv("QDRANT_URL"))
	if err != nil {
		log.Fatalf("[ragv2-daemon] qdrant connect failed: %v", err)
	}
	defer q.Close()

	collection := ragv2.CollectionV2Name()
	alias := ragv2.AliasName()

	initCtx, initCancel := context.WithTimeout(context.Background(), 30*time.Second)
	if err := q.EnsureCollectionAndIndexes(initCtx, collection); err != nil {
		initCancel()
		log.Fatalf("[ragv2-daemon] ensure collection failed: %v", err)
	}
	if err := q.EnsureAlias(initCtx, alias, collection); err != nil {
		initCancel()
		log.Fatalf("[ragv2-daemon] ensure alias failed: %v", err)
	}
	initCancel()

	m := ragv2.NewMongoRepo(config.TruDB)
	emb := ragv2.NewEmbedderFromEnv()

	interval := envDurationSeconds("RAG_DAEMON_INTERVAL", 60)
	workers := envInt("RAG_SYNC_WORKERS", 4)
	cfg := ragv2.DaemonSyncConfig{
		Collection:  collection,
		Workers:     workers,
		OutboxBatch: 32,
	}

	log.Printf("[ragv2-daemon] started: collection=%s alias=%s interval=%s workers=%d",
		collection, alias, interval, workers)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	runOnce := func() {
		start := time.Now()
		stats, err := ragv2.RunSyncCycle(ctx, m, q, emb, cfg)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			log.Printf("[ragv2-daemon] sync cycle error (%s): %v", time.Since(start).Round(time.Millisecond), err)
			return
		}
		if stats.HasChanges() {
			log.Printf("[ragv2-daemon] sync cycle complete in %s: indexed=%d points=%d deleted=%d outbox=%d errors=%d",
				time.Since(start).Round(time.Millisecond),
				stats.Indexed, stats.PointsUpserted, stats.Deleted, stats.OutboxProcessed, stats.Errors)
		} else {
			log.Printf("[ragv2-daemon] no changes detected (idle)")
		}
	}

	// Run immediately on startup, then every interval.
	runOnce()

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			log.Printf("[ragv2-daemon] shutting down cleanly")
			return
		case <-ticker.C:
			runOnce()
		}
	}
}
