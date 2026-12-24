package ragv2

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"strconv"
	"strings"

	"go.mongodb.org/mongo-driver/bson"
)

// StablePointUUID generates a deterministic UUID-formatted ID from (collegeID, section, chunk).
func StablePointUUID(collegeID, section string, chunk int) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%s|%d", collegeID, section, chunk)))
	return fmt.Sprintf("%x-%x-%x-%x-%x", sum[0:4], sum[4:6], sum[6:8], sum[8:10], sum[10:16])
}

func CollectionV2Name() string {
	if v := strings.TrimSpace(os.Getenv("QDRANT_COLLECTION_V2")); v != "" {
		return v
	}
	return DefaultCollectionV2
}

func AliasName() string {
	if v := strings.TrimSpace(os.Getenv("QDRANT_ALIAS")); v != "" {
		return v
	}
	return DefaultAlias
}

func SyncBatchSize() int {
	if raw := strings.TrimSpace(os.Getenv("RAG_SYNC_BATCH")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			return n
		}
	}
	return 16
}

type sectionWriter interface {
	UpsertSectionPoints(ctx context.Context, collection string, items []SectionPayload, vectors [][]float32) error
	DeleteByCollegeID(ctx context.Context, collection, collegeID string) error
}

type textEmbedder interface {
	Embed(ctx context.Context, text string) ([]float32, error)
	modelName() string
}

// IndexCollege extracts approved sections for a single college, embeds them, and upserts to Qdrant v2.
// If the college is not approved, any existing points for it are deleted.
func IndexCollege(ctx context.Context, q *QdrantRepo, emb *Embedder, collection string, doc bson.M) (int, error) {
	if q == nil {
		return 0, fmt.Errorf("qdrant repo is nil")
	}
	var te textEmbedder
	if emb != nil {
		te = emb
	}
	return indexCollegeWith(ctx, q, te, collection, doc)
}

func indexCollegeWith(ctx context.Context, q sectionWriter, emb textEmbedder, collection string, doc bson.M) (int, error) {
	if q == nil {
		return 0, fmt.Errorf("qdrant repo is nil")
	}
	if doc == nil {
		return 0, fmt.Errorf("college document is nil")
	}
	cid := DocIDHex(doc["_id"])
	if cid == "" {
		return 0, fmt.Errorf("missing college _id")
	}
	embedModel := ""
	if emb != nil {
		embedModel = emb.modelName()
	}
	sections := ExtractSections(doc, embedModel)
	if len(sections) == 0 {
		if err := q.DeleteByCollegeID(ctx, collection, cid); err != nil {
			return 0, err
		}
		return 0, nil
	}
	if emb == nil {
		return 0, fmt.Errorf("embedder is nil")
	}
	vectors := make([][]float32, len(sections))
	for i, s := range sections {
		vec, err := emb.Embed(ctx, s.Text)
		if err != nil {
			return 0, fmt.Errorf("embed %s/%s: %w", cid, s.Section, err)
		}
		vectors[i] = vec
	}
	if err := q.UpsertSectionPoints(ctx, collection, sections, vectors); err != nil {
		return 0, err
	}
	return len(sections), nil
}

// BackfillApproved idempotently indexes all approved colleges into Qdrant v2 and updates the alias.
func BackfillApproved(ctx context.Context, m *MongoRepo, q *QdrantRepo, emb *Embedder) (colleges int, points int, err error) {
	collection := CollectionV2Name()
	if err := q.EnsureCollectionAndIndexes(ctx, collection); err != nil {
		return 0, 0, err
	}
	docs, err := m.FetchApprovedColleges(ctx)
	if err != nil {
		return 0, 0, err
	}
	for _, doc := range docs {
		n, err := IndexCollege(ctx, q, emb, collection, doc)
		if err != nil {
			return colleges, points, err
		}
		colleges++
		points += n
	}
	_ = q.EnsureAlias(ctx, AliasName(), collection)
	return colleges, points, nil
}
