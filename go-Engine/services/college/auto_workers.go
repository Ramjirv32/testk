package collegesvc

import (
	"context"
	"fmt"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"gobackend/config"

	"go.mongodb.org/mongo-driver/bson"
)

// Automatic background sync workers. The admin buttons (Sync QS, Publish)
// remain as manual triggers, but these workers make the three routine jobs
// automatic:
//
//   - SyncRunningJobs already runs every 30s (see StartMyCollegeWorkers),
//     which is what the "Sync status" button triggers manually.
//   - QS sync runs whenever the QS rankings meta signature (edition year,
//     imported count, import time) changes — checked every 2 minutes and
//     once at startup. This also catches admin JSON imports and direct DB
//     writes that bypass the scraper's post-import sync.
//   - Publish runs every minute and publishes only newly completed
//     (12/12 done, not yet published) years, instead of the button's full
//     backfill refresh.

var (
	qsSigMu   sync.RWMutex
	qsLastSig string
)

func qsSyncSignature(ctx context.Context) string {
	var meta struct {
		RankingYear   int       `bson:"ranking_year"`
		ImportedCount int       `bson:"imported_count"`
		UpdatedAt     time.Time `bson:"updated_at"`
	}
	if err := config.TruDB.Collection("qs_rankings_meta").FindOne(ctx, bson.M{"_id": "latest"}).Decode(&meta); err != nil {
		return ""
	}
	if meta.RankingYear == 0 {
		return ""
	}
	return fmt.Sprintf("%d|%d|%s", meta.RankingYear, meta.ImportedCount, meta.UpdatedAt.Format(time.RFC3339Nano))
}

func autoSyncQSOnce() {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	sig := qsSyncSignature(ctx)
	cancel()
	if sig == "" {
		return
	}
	qsSigMu.RLock()
	last := qsLastSig
	qsSigMu.RUnlock()
	if sig == last {
		return
	}
	res, err := SyncQSColleges()
	if err != nil {
		log.Printf(" [AutoSync] QS sync failed: %v", err)
		return
	}
	qsSigMu.Lock()
	qsLastSig = sig
	qsSigMu.Unlock()
	log.Printf(" [AutoSync] QS %d synced: %d matched, %d added, %d merged, %d retired",
		res.QSYear, res.Matched, res.Inserted, res.Merged, res.Stale)
}

var publishBusy atomic.Bool

func autoPublishOnce() {
	if !publishBusy.CompareAndSwap(false, true) {
		return
	}
	defer publishBusy.Store(false)
	rep, err := PublishPendingCompleted(50)
	if err != nil {
		log.Printf(" [AutoPublish] failed: %v", err)
		return
	}
	if rep.Inserted+rep.Refreshed+rep.Failed > 0 {
		log.Printf(" [AutoPublish] colleges=%d inserted=%d refreshed=%d skipped=%d failed=%d",
			rep.Colleges, rep.Inserted, rep.Refreshed, rep.Skipped, rep.Failed)
		for _, e := range rep.Errors {
			log.Printf(" [AutoPublish] %s", e)
		}
	}
}

// startAutoSyncWorkers launches the QS-sync and publish workers. Each runs
// once immediately (so a restart self-heals) and then on its ticker.
func startAutoSyncWorkers(ctx context.Context) {
	go func() {
		autoSyncQSOnce()
		t := time.NewTicker(2 * time.Minute)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				autoSyncQSOnce()
			}
		}
	}()
	go func() {
		autoPublishOnce()
		t := time.NewTicker(time.Minute)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				autoPublishOnce()
			}
		}
	}()
}
