package ragv2

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/qdrant/go-client/qdrant"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// QdrantRepo wraps the official native Qdrant Go client.
type QdrantRepo struct {
	client *qdrant.Client
}

func NewQdrantRepo(rawURL string) (*QdrantRepo, error) {
	if strings.TrimSpace(rawURL) == "" {
		rawURL = os.Getenv("QDRANT_URL")
	}
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return nil, err
	}
	host := u.Hostname()
	if host == "" {
		host = "localhost"
	}
	port := 6334
	if p := u.Port(); p != "" {
		if parsed, err := strconv.Atoi(p); err == nil {
			if parsed == 6333 {
				port = 6334
			} else {
				port = parsed
			}
		}
	}
	client, err := qdrant.NewClient(&qdrant.Config{
		Host:   host,
		Port:   port,
		APIKey: strings.TrimSpace(os.Getenv("QDRANT_API_KEY")),
	})
	if err != nil {
		return nil, fmt.Errorf("qdrant client: %w", err)
	}
	return &QdrantRepo{client: client}, nil
}

func (r *QdrantRepo) Close() error {
	if r.client == nil {
		return nil
	}
	return r.client.Close()
}

func (r *QdrantRepo) HealthCheck(ctx context.Context) (bool, error) {
	if r.client == nil {
		return false, nil
	}
	_, err := r.client.HealthCheck(ctx)
	return err == nil, err
}

// EnsureCollectionAndIndexes creates the versioned v2 collection and keyword payload indexes.
func (r *QdrantRepo) EnsureCollectionAndIndexes(ctx context.Context, collection string) error {
	if r == nil || r.client == nil {
		return fmt.Errorf("qdrant client not initialized")
	}
	exists, err := r.client.CollectionExists(ctx, collection)
	if err != nil {
		return err
	}
	if !exists {
		if err := r.client.CreateCollection(ctx, &qdrant.CreateCollection{
			CollectionName: collection,
			VectorsConfig: qdrant.NewVectorsConfig(&qdrant.VectorParams{
				Size:     EmbeddingDim,
				Distance: qdrant.Distance_Cosine,
			}),
			HnswConfig: &qdrant.HnswConfigDiff{
				M:           qdrant.PtrOf(uint64(16)),
				EfConstruct: qdrant.PtrOf(uint64(100)),
			},
		}); err != nil {
			return fmt.Errorf("create collection %s: %w", collection, err)
		}
	}

	keywordFields := []string{
		"college_id", "slug", "country", "city", "section",
		"source_version", "embedding_version", "approval_status",
	}
	for _, field := range keywordFields {
		_, err := r.client.CreateFieldIndex(ctx, &qdrant.CreateFieldIndexCollection{
			CollectionName: collection,
			FieldName:      field,
			FieldType:      qdrant.FieldType_FieldTypeKeyword.Enum(),
		})
		if err != nil && status.Code(err) != codes.AlreadyExists {
			return fmt.Errorf("create index %s: %w", field, err)
		}
	}
	return nil
}

// EnsureAlias points aliasName atomically at targetCollection. It is idempotent:
// when the alias already points at the target nothing changes, otherwise the old
// alias is deleted and the new one created in a single atomic UpdateAliases call.
func (r *QdrantRepo) EnsureAlias(ctx context.Context, aliasName, targetCollection string) error {
	if r == nil || r.client == nil {
		return fmt.Errorf("qdrant client not initialized")
	}
	aliasName = strings.TrimSpace(aliasName)
	targetCollection = strings.TrimSpace(targetCollection)
	if aliasName == "" || targetCollection == "" {
		return fmt.Errorf("alias and collection name are required")
	}
	aliases, err := r.client.ListAliases(ctx)
	if err != nil {
		return err
	}
	var current string
	for _, a := range aliases {
		if a.GetAliasName() == aliasName {
			current = a.GetCollectionName()
			break
		}
	}
	if current == targetCollection {
		return nil
	}
	actions := make([]*qdrant.AliasOperations, 0, 2)
	if current != "" {
		actions = append(actions, &qdrant.AliasOperations{
			Action: &qdrant.AliasOperations_DeleteAlias{
				DeleteAlias: &qdrant.DeleteAlias{AliasName: aliasName},
			},
		})
	}
	actions = append(actions, &qdrant.AliasOperations{
		Action: &qdrant.AliasOperations_CreateAlias{
			CreateAlias: &qdrant.CreateAlias{
				CollectionName: targetCollection,
				AliasName:      aliasName,
			},
		},
	})
	return r.client.UpdateAliases(ctx, actions)
}

// AliasTarget returns the collection currently behind aliasName ("" when the
// alias does not exist).
func (r *QdrantRepo) AliasTarget(ctx context.Context, aliasName string) (string, error) {
	if r == nil || r.client == nil {
		return "", fmt.Errorf("qdrant client not initialized")
	}
	aliases, err := r.client.ListAliases(ctx)
	if err != nil {
		return "", err
	}
	for _, a := range aliases {
		if a.GetAliasName() == aliasName {
			return a.GetCollectionName(), nil
		}
	}
	return "", nil
}

// AliasHealth reports whether the configured alias (e.g. tru_sections_current)
// resolves to an existing Qdrant collection. It is bounded by ctx.
func AliasHealth(ctx context.Context) (alias, target string, ok bool) {
	alias = AliasName()
	q, err := NewQdrantRepo("")
	if err != nil {
		return alias, "", false
	}
	defer q.Close()
	t, err := q.AliasTarget(ctx, alias)
	if err != nil || t == "" {
		return alias, t, false
	}
	exists, err := q.client.CollectionExists(ctx, t)
	if err != nil || !exists {
		return alias, t, false
	}
	return alias, t, true
}

// UpsertSectionPoints upserts a batch of approved SectionPayloads with vectors.
func (r *QdrantRepo) UpsertSectionPoints(ctx context.Context, collection string, items []SectionPayload, vectors [][]float32) error {
	if r == nil || r.client == nil {
		return fmt.Errorf("qdrant client not initialized")
	}
	if len(items) == 0 {
		return nil
	}
	if len(items) != len(vectors) {
		return fmt.Errorf("mismatched items (%d) and vectors (%d)", len(items), len(vectors))
	}
	points := make([]*qdrant.PointStruct, 0, len(items))
	for i, p := range items {
		if !strings.EqualFold(p.ApprovalStatus, "approved") {
			continue // Hard guard: never write unapproved points
		}
		pid := StablePointUUID(p.CollegeID, p.Section, p.ChunkIndex)
		points = append(points, &qdrant.PointStruct{
			Id:      qdrant.NewIDUUID(pid),
			Vectors: qdrant.NewVectors(vectors[i]...),
			Payload: qdrant.NewValueMap(map[string]any{
				"college_id":        p.CollegeID,
				"slug":              p.Slug,
				"name":              p.Name,
				"short_name":        p.ShortName,
				"country":           p.Country,
				"city":              p.City,
				"section":           p.Section,
				"chunk_index":       p.ChunkIndex,
				"source_version":    p.SourceVersion,
				"embedding_version": p.EmbeddingVersion,
				"approval_status":   "approved",
				"text":              p.Text,
				"updated_at":        p.UpdatedAt.Format("2006-01-02T15:04:05Z"),
			}),
		})
	}
	if len(points) == 0 {
		return nil
	}
	_, err := r.client.Upsert(ctx, &qdrant.UpsertPoints{
		CollectionName: collection,
		Points:         points,
		Wait:           qdrant.PtrOf(true),
	})
	return err
}

// DeleteByCollegeID removes all points belonging to a college (used on delete or unapprove).
func (r *QdrantRepo) DeleteByCollegeID(ctx context.Context, collection, collegeID string) error {
	if r == nil || r.client == nil {
		return fmt.Errorf("qdrant client not initialized")
	}
	_, err := r.client.Delete(ctx, &qdrant.DeletePoints{
		CollectionName: collection,
		Wait:           qdrant.PtrOf(true),
		Points: qdrant.NewPointsSelectorFilter(&qdrant.Filter{
			Must: []*qdrant.Condition{
				qdrant.NewMatch("college_id", collegeID),
			},
		}),
	})
	return err
}

// SearchHit is a verified approved search hit from Qdrant v2.
type SearchHit struct {
	CollegeID string  `json:"college_id"`
	Slug      string  `json:"slug"`
	Name      string  `json:"name"`
	Country   string  `json:"country"`
	Section   string  `json:"section"`
	Text      string  `json:"text"`
	Score     float32 `json:"score"`
}

func buildApprovedSearchFilter(country, section string) *qdrant.Filter {
	must := []*qdrant.Condition{
		qdrant.NewMatch("approval_status", "approved"),
	}
	if strings.TrimSpace(country) != "" {
		must = append(must, qdrant.NewMatch("country", strings.TrimSpace(country)))
	}
	if strings.TrimSpace(section) != "" {
		must = append(must, qdrant.NewMatch("section", strings.TrimSpace(section)))
	}
	return &qdrant.Filter{Must: must}
}

// SearchApproved runs vector search enforcing approval_status == "approved" at read time.
func (r *QdrantRepo) SearchApproved(ctx context.Context, collection string, vector []float32, country, section string, limit uint64) ([]SearchHit, error) {
	if r == nil || r.client == nil {
		return nil, fmt.Errorf("qdrant client not initialized")
	}
	if strings.TrimSpace(collection) == "" {
		collection = CollectionV2Name()
	}
	if limit == 0 {
		limit = 10
	}
	res, err := r.client.Query(ctx, &qdrant.QueryPoints{
		CollectionName: collection,
		Query:          qdrant.NewQuery(vector...),
		Filter:         buildApprovedSearchFilter(country, section),
		Limit:          qdrant.PtrOf(limit),
		WithPayload:    qdrant.NewWithPayload(true),
	})
	if err != nil {
		return nil, err
	}
	hits := make([]SearchHit, 0, len(res))
	for _, pt := range res {
		pl := pt.GetPayload()
		hits = append(hits, SearchHit{
			CollegeID: pl["college_id"].GetStringValue(),
			Slug:      pl["slug"].GetStringValue(),
			Name:      pl["name"].GetStringValue(),
			Country:   pl["country"].GetStringValue(),
			Section:   pl["section"].GetStringValue(),
			Text:      pl["text"].GetStringValue(),
			Score:     pt.GetScore(),
		})
	}
	return hits, nil
}

// CountPoints counts total, approved, or unapproved points in the collection.
func (r *QdrantRepo) CountPoints(ctx context.Context, collection string, filter *qdrant.Filter) (uint64, error) {
	if r == nil || r.client == nil {
		return 0, fmt.Errorf("qdrant client not initialized")
	}
	return r.client.Count(ctx, &qdrant.CountPoints{
		CollectionName: collection,
		Filter:         filter,
		Exact:          qdrant.PtrOf(true),
	})
}
