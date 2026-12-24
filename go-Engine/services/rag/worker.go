package rag

import (
	"context"
	"log"
	"time"
)

// StartSyncWorker builds the index once, then refreshes it on an interval.
// Failures are logged and stored in rag_state; they never stop the server.
func StartSyncWorker(ctx context.Context) {
	settings := LoadSettings()
	if !settings.Enabled() {
		log.Println(" RAG: not configured, AI college ranking disabled")
		return
	}

	// Give the rest of startup a moment, then build in the background.
	time.Sleep(3 * time.Second)
	syncOnce(ctx)

	ticker := time.NewTicker(time.Duration(settings.SyncIntervalS) * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			syncOnce(ctx)
		}
	}
}

func syncOnce(ctx context.Context) {
	if catalogCollection() == nil {
		return
	}
	// A full rebuild of a large catalogue embeds every college; incremental
	// runs finish in seconds. Fifteen minutes covers both.
	runCtx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()

	stats, err := Sync(runCtx)
	if err != nil {
		log.Printf(" RAG sync failed: %v", err)
		RecordError(ctx, err.Error())
		return
	}
	mode := "incremental"
	if stats.Full {
		mode = "full"
	}
	log.Printf(" RAG index ready (%s): %d colleges, %d points, %d changed, model=%s dim=%d (%dms)",
		mode, stats.Colleges, stats.Points, stats.Changed, stats.Model, stats.Dim, stats.TookMS)
}

// RunSyncNow is the admin-triggered path; it also records failures.
func RunSyncNow(ctx context.Context) (Stats, error) {
	stats, err := SyncFull(ctx)
	if err != nil {
		RecordError(ctx, err.Error())
		return stats, err
	}
	return stats, nil
}
