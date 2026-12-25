package ragv2

import (
	"context"
	"fmt"
	"log"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// DaemonSyncConfig controls a single incremental sync cycle.
type DaemonSyncConfig struct {
	Collection  string
	Workers     int
	OutboxBatch int64
}

// DaemonSyncStats summarizes what changed in a single sync cycle.
type DaemonSyncStats struct {
	OutboxProcessed int
	OutboxFailed    int
	Indexed         int
	PointsUpserted  int
	Deleted         int
	Errors          int
}

// HasChanges reports whether any sync work was performed in the cycle.
func (s DaemonSyncStats) HasChanges() bool {
	return s.OutboxProcessed > 0 || s.OutboxFailed > 0 || s.Indexed > 0 || s.Deleted > 0 || s.Errors > 0
}

// RunSyncCycle drains rag_v2_outbox, diffs MongoDB college_details against Qdrant
// indexed college_ids and the persisted sync watermark, and runs parallel
// goroutine workers only for changed/missing/stale colleges.
// When nothing changed, it performs zero Ollama or Qdrant write operations.
func RunSyncCycle(ctx context.Context, m *MongoRepo, q *QdrantRepo, emb *Embedder, cfg DaemonSyncConfig) (DaemonSyncStats, error) {
	var stats DaemonSyncStats
	if m == nil || q == nil || emb == nil {
		return stats, fmt.Errorf("ragv2 daemon dependencies not initialized")
	}
	if strings.TrimSpace(cfg.Collection) == "" {
		cfg.Collection = CollectionV2Name()
	}
	if cfg.Workers <= 0 {
		cfg.Workers = 4
	}
	if cfg.OutboxBatch <= 0 {
		cfg.OutboxBatch = 32
	}

	// 1. Drain any explicit outbox items first.
	for i := 0; i < 8; i++ {
		if ctx.Err() != nil {
			return stats, ctx.Err()
		}
		proc, failed, err := ProcessOutbox(ctx, m, q, emb, cfg.OutboxBatch)
		stats.OutboxProcessed += proc
		stats.OutboxFailed += failed
		if err != nil {
			stats.Errors++
			log.Printf("[ragv2-daemon] outbox error: %v", err)
			break
		}
		if proc == 0 && failed == 0 {
			break
		}
	}

	// 2. Fetch MongoDB metadata (Primary) + Qdrant indexed college_ids + watermark.
	cycleStart := time.Now().UTC()
	metas, err := m.FetchCollegeSyncMeta(ctx)
	if err != nil {
		return stats, fmt.Errorf("fetch mongo meta: %w", err)
	}
	indexedIDs, err := q.ListIndexedCollegeIDs(ctx, cfg.Collection)
	if err != nil {
		return stats, fmt.Errorf("list qdrant college_ids: %w", err)
	}
	watermark, err := m.GetSyncWatermark(ctx, cfg.Collection)
	if err != nil {
		return stats, fmt.Errorf("get sync watermark: %w", err)
	}

	approvedSet := make(map[string]struct{}, len(metas))
	var toIndex []string
	var maxApprovedTS time.Time

	for _, meta := range metas {
		if !strings.EqualFold(strings.TrimSpace(meta.ApprovalStatus), "approved") {
			continue
		}
		approvedSet[meta.ID] = struct{}{}
		if meta.UpdatedAt.After(maxApprovedTS) {
			maxApprovedTS = meta.UpdatedAt
		}
		_, alreadyInQdrant := indexedIDs[meta.ID]
		needsUpdate := !watermark.IsZero() && meta.UpdatedAt.After(watermark)
		if !alreadyInQdrant || needsUpdate {
			toIndex = append(toIndex, meta.ID)
		}
	}

	var toDelete []string
	for cid := range indexedIDs {
		if _, ok := approvedSet[cid]; !ok {
			toDelete = append(toDelete, cid)
		}
	}

	if len(toIndex) == 0 && len(toDelete) == 0 {
		if watermark.IsZero() && !maxApprovedTS.IsZero() {
			_ = m.SetSyncWatermark(ctx, cfg.Collection, maxApprovedTS)
		}
		return stats, nil
	}

	// 3. Prune deleted or unapproved colleges from Qdrant.
	for _, cid := range toDelete {
		if ctx.Err() != nil {
			return stats, ctx.Err()
		}
		if err := q.DeleteByCollegeID(ctx, cfg.Collection, cid); err != nil {
			stats.Errors++
			log.Printf("[ragv2-daemon] delete %s error: %v", cid, err)
			continue
		}
		stats.Deleted++
	}

	// 4. Parallel worker pool for missing or updated approved colleges.
	if len(toIndex) > 0 {
		workers := cfg.Workers
		if workers > len(toIndex) {
			workers = len(toIndex)
		}
		jobs := make(chan string, len(toIndex))
		for _, cid := range toIndex {
			jobs <- cid
		}
		close(jobs)

		var indexedCount int64
		var pointsCount int64
		var errCount int64
		var wg sync.WaitGroup

		for w := 0; w < workers; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for cid := range jobs {
					if ctx.Err() != nil {
						return
					}
					jobCtx, cancel := context.WithTimeout(ctx, 90*time.Second)
					doc, err := m.FetchCollegeByID(jobCtx, cid)
					if err != nil {
						cancel()
						atomic.AddInt64(&errCount, 1)
						log.Printf("[ragv2-daemon] fetch %s error: %v", cid, err)
						continue
					}
					pts, err := IndexCollege(jobCtx, q, emb, cfg.Collection, doc)
					cancel()
					if err != nil {
						atomic.AddInt64(&errCount, 1)
						log.Printf("[ragv2-daemon] index %s error: %v", cid, err)
						continue
					}
					n := atomic.AddInt64(&indexedCount, 1)
					atomic.AddInt64(&pointsCount, int64(pts))
					if n%50 == 0 || n == int64(len(toIndex)) {
						log.Printf("[ragv2-daemon] progress: %d/%d colleges indexed", n, len(toIndex))
					}
				}
			}()
		}
		wg.Wait()

		stats.Indexed = int(indexedCount)
		stats.PointsUpserted = int(pointsCount)
		stats.Errors += int(errCount)
	}

	// Advance watermark only when all updates succeeded so failed items retry next tick.
	if stats.Errors == 0 && ctx.Err() == nil {
		nextWM := maxApprovedTS
		if nextWM.IsZero() || cycleStart.After(nextWM) {
			nextWM = cycleStart
		}
		if err := m.SetSyncWatermark(ctx, cfg.Collection, nextWM); err != nil {
			log.Printf("[ragv2-daemon] set watermark error: %v", err)
		}
	}

	return stats, nil
}
