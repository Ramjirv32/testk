package ragv2

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/qdrant/go-client/qdrant"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

// ReconcileReport summarizes Mongo vs Qdrant v2 parity.
type ReconcileReport struct {
	Collection         string `json:"collection"`
	ApprovedMongoCount int64  `json:"approved_mongo_count"`
	IndexedPoints      uint64 `json:"indexed_points"`
	ApprovedPoints     uint64 `json:"approved_points"`
	UnapprovedPoints   uint64 `json:"unapproved_points"`
	ExpectedPoints     int64  `json:"expected_points"`
}

// Reconcile compares MongoDB approved colleges against Qdrant v2 points.
func Reconcile(ctx context.Context, m *MongoRepo, q *QdrantRepo) (ReconcileReport, error) {
	col := CollectionV2Name()
	mongoCount, err := m.CountApprovedColleges(ctx)
	if err != nil {
		return ReconcileReport{}, err
	}
	totalPts, err := q.CountPoints(ctx, col, nil)
	if err != nil {
		return ReconcileReport{}, err
	}
	approvedPts, err := q.CountPoints(ctx, col, &qdrant.Filter{
		Must: []*qdrant.Condition{qdrant.NewMatch("approval_status", "approved")},
	})
	if err != nil {
		return ReconcileReport{}, err
	}
	var unapproved uint64
	if totalPts > approvedPts {
		unapproved = totalPts - approvedPts
	}
	return ReconcileReport{
		Collection:         col,
		ApprovedMongoCount: mongoCount,
		IndexedPoints:      totalPts,
		ApprovedPoints:     approvedPts,
		UnapprovedPoints:   unapproved,
		ExpectedPoints:     mongoCount * int64(len(PublicSections)),
	}, nil
}

type outboxRepo interface {
	FetchDueOutbox(ctx context.Context, limit int64) ([]OutboxItem, error)
	FetchCollegeByID(ctx context.Context, id string) (bson.M, error)
	MarkOutboxDone(ctx context.Context, id primitive.ObjectID) error
	MarkOutboxFailed(ctx context.Context, id primitive.ObjectID, attempts int, errMsg string) error
}

// ProcessOutbox processes due incremental upsert/delete tasks in rag_v2_outbox.
// Deleting or unapproving a college removes its Qdrant v2 points immediately.
func ProcessOutbox(ctx context.Context, m *MongoRepo, q *QdrantRepo, emb *Embedder, limit int64) (processed int, failed int, err error) {
	if m == nil {
		return 0, 0, fmt.Errorf("mongo repo is nil")
	}
	if q == nil {
		return 0, 0, fmt.Errorf("qdrant repo is nil")
	}
	var te textEmbedder
	if emb != nil {
		te = emb
	}
	return processOutboxWith(ctx, m, q, te, CollectionV2Name(), limit)
}

func processOutboxWith(ctx context.Context, m outboxRepo, q sectionWriter, emb textEmbedder, colName string, limit int64) (processed int, failed int, err error) {
	if m == nil {
		return 0, 0, fmt.Errorf("mongo repo is nil")
	}
	if q == nil {
		return 0, 0, fmt.Errorf("qdrant repo is nil")
	}
	items, err := m.FetchDueOutbox(ctx, limit)
	if err != nil {
		return 0, 0, err
	}
	for _, it := range items {
		if ctx.Err() != nil {
			return processed, failed, ctx.Err()
		}
		var taskErr error
		cid := strings.TrimSpace(it.CollegeID)
		if cid == "" {
			taskErr = fmt.Errorf("empty college_id")
		} else if strings.EqualFold(strings.TrimSpace(it.Action), "delete") {
			taskErr = q.DeleteByCollegeID(ctx, colName, cid)
		} else {
			doc, derr := m.FetchCollegeByID(ctx, cid)
			if derr != nil {
				if errors.Is(derr, mongo.ErrNoDocuments) {
					// Document no longer exists -> prune stale points
					taskErr = q.DeleteByCollegeID(ctx, colName, cid)
				} else {
					// Transient error (network/timeout/etc.) -> do NOT prune; retry with backoff
					taskErr = derr
				}
			} else {
				_, taskErr = indexCollegeWith(ctx, q, emb, colName, doc)
			}
		}
		if taskErr != nil {
			_ = m.MarkOutboxFailed(ctx, it.ID, it.Attempts, taskErr.Error())
			failed++
		} else {
			_ = m.MarkOutboxDone(ctx, it.ID)
			processed++
		}
	}
	return processed, failed, nil
}
