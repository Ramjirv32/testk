package ragv2

import (
	"context"
	"log"
	"os"
	"strconv"
	"strings"
	"time"
)

// SyncIntervalSeconds returns the configured reconciliation interval (default 300s).
func SyncInterval() time.Duration {
	raw := strings.TrimSpace(os.Getenv("RAG_SYNC_INTERVAL_SECONDS"))
	secs, err := strconv.Atoi(raw)
	if err != nil || secs < 5 {
		secs = 300
	}
	return time.Duration(secs) * time.Second
}

// StartWorker runs the context-aware durable outbox + reconciliation loop until
// ctx is cancelled. Every tick it drains pending rag_v2_outbox items (approve,
// update, unapprove, delete) and reconciles MongoDB approved colleges against
// Qdrant v2 counts, logging drift without stopping the server. It never blocks
// startup: the caller runs it in a goroutine and cancels ctx on SIGINT/SIGTERM.
func StartWorker(ctx context.Context) {
	if ctx == nil {
		ctx = context.Background()
	}
	m := NewMongoRepo(nil)
	q, err := NewQdrantRepo("")
	if err != nil {
		log.Printf(" RAG v2 worker disabled: qdrant client error: %v", err)
		return
	}
	defer q.Close()
	emb := NewEmbedderFromEnv()
	interval := SyncInterval()
	batch := int64(SyncBatchSize())
	log.Printf(" RAG v2 worker started (collection=%s alias=%s interval=%s batch=%d)",
		CollectionV2Name(), AliasName(), interval, batch)

	// Best-effort schema/alias bootstrap, bounded so a down Qdrant can't stall startup.
	initCtx, initCancel := context.WithTimeout(ctx, 20*time.Second)
	if err := q.EnsureCollectionAndIndexes(initCtx, CollectionV2Name()); err != nil {
		log.Printf(" RAG v2 worker: ensure collection skipped: %v", err)
	} else if err := q.EnsureAlias(initCtx, AliasName(), CollectionV2Name()); err != nil {
		log.Printf(" RAG v2 worker: ensure alias skipped: %v", err)
	}
	initCancel()

	tick := func() {
		if ctx.Err() != nil {
			return
		}
		tctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		defer cancel()

		processed, failed, err := ProcessOutbox(tctx, m, q, emb, batch)
		if err != nil {
			if ctx.Err() == nil {
				log.Printf(" RAG v2 outbox error: %v", err)
			}
		} else if processed > 0 || failed > 0 {
			log.Printf(" RAG v2 outbox processed=%d failed=%d", processed, failed)
		}

		rep, rerr := Reconcile(tctx, m, q)
		if rerr != nil {
			if ctx.Err() == nil {
				log.Printf(" RAG v2 reconcile error: %v", rerr)
			}
			return
		}
		if rep.UnapprovedPoints > 0 || (rep.ApprovedMongoCount > 0 && rep.ApprovedPoints == 0) {
			log.Printf(" RAG v2 reconcile drift: collection=%s approved_mongo=%d approved_points=%d unapproved_points=%d indexed_points=%d",
				rep.Collection, rep.ApprovedMongoCount, rep.ApprovedPoints, rep.UnapprovedPoints, rep.IndexedPoints)
		}
	}

	tick()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			log.Println(" RAG v2 worker stopped")
			return
		case <-ticker.C:
			tick()
		}
	}
}

// RunOutboxOnce drains one batch of due outbox items; used by admin/tests.
func RunOutboxOnce(ctx context.Context, m *MongoRepo, q *QdrantRepo, emb *Embedder, limit int64) (int, int, error) {
	if limit <= 0 {
		limit = int64(SyncBatchSize())
	}
	return ProcessOutbox(ctx, m, q, emb, limit)
}
