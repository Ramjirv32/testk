package ragv2

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"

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
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		rawURL = "http://localhost:6334"
	}
	if !strings.Contains(rawURL, "://") {
		rawURL = "http://" + rawURL
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	host := u.Hostname()
	if host == "" {
		return nil, fmt.Errorf("qdrant url %q missing host", rawURL)
	}
	useTLS := strings.EqualFold(u.Scheme, "https")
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
		UseTLS: useTLS,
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
var (
	healthQdrantMu   sync.Mutex
	healthQdrantRepo *QdrantRepo
)

func getHealthQdrantRepo() (*QdrantRepo, error) {
	healthQdrantMu.Lock()
	defer healthQdrantMu.Unlock()
	if healthQdrantRepo != nil {
		return healthQdrantRepo, nil
	}
	q, err := NewQdrantRepo("")
	if err != nil {
		return nil, err
	}
	healthQdrantRepo = q
	return q, nil
}

func AliasHealth(ctx context.Context) (alias, target string, ok bool) {
	alias = AliasName()
	q, err := getHealthQdrantRepo()
	if err != nil {
		return alias, "", false
	}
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

// SearchFilterOpts scopes Qdrant v2 vector search with hard metadata filters.
type SearchFilterOpts struct {
	CollegeID        string
	Slug             string
	Country          string
	ExcludeCountries []string
	City             string
	Section          string
	QueryText        string
	Limit            uint64
}

func buildApprovedSearchFilter(opts SearchFilterOpts) *qdrant.Filter {
	must := []*qdrant.Condition{
		qdrant.NewMatch("approval_status", "approved"),
	}
	if strings.TrimSpace(opts.CollegeID) != "" {
		must = append(must, qdrant.NewMatch("college_id", strings.TrimSpace(opts.CollegeID)))
	}
	if strings.TrimSpace(opts.Slug) != "" {
		must = append(must, qdrant.NewMatch("slug", strings.TrimSpace(opts.Slug)))
	}
	if strings.TrimSpace(opts.Country) != "" {
		must = append(must, qdrant.NewMatch("country", strings.TrimSpace(opts.Country)))
	}
	if strings.TrimSpace(opts.City) != "" {
		must = append(must, qdrant.NewMatch("city", strings.TrimSpace(opts.City)))
	}
	if strings.TrimSpace(opts.Section) != "" {
		must = append(must, qdrant.NewMatch("section", strings.TrimSpace(opts.Section)))
	}
	var mustNot []*qdrant.Condition
	for _, ex := range opts.ExcludeCountries {
		if trimmed := strings.TrimSpace(ex); trimmed != "" {
			mustNot = append(mustNot, qdrant.NewMatch("country", trimmed))
		}
	}
	return &qdrant.Filter{Must: must, MustNot: mustNot}
}

// SearchApproved runs vector search enforcing approval_status == "approved" at read time.
func (r *QdrantRepo) SearchApproved(ctx context.Context, collection string, vector []float32, country, section string, limit uint64) ([]SearchHit, error) {
	return r.SearchApprovedWithFilter(ctx, collection, vector, SearchFilterOpts{
		Country: country,
		Section: section,
		Limit:   limit,
	})
}

// SearchApprovedWithFilter runs metadata-filtered search (college_id, slug, country, city, section)
// and applies hybrid lexical RRF-style score boosting when QueryText is provided.
func (r *QdrantRepo) SearchApprovedWithFilter(ctx context.Context, collection string, vector []float32, opts SearchFilterOpts) ([]SearchHit, error) {
	if r == nil || r.client == nil {
		return nil, fmt.Errorf("qdrant client not initialized")
	}
	if strings.TrimSpace(collection) == "" {
		collection = AliasName()
	}
	limit := opts.Limit
	if limit == 0 {
		limit = 10
	}
	fetchLimit := limit
	if strings.TrimSpace(opts.QueryText) != "" && fetchLimit < 20 {
		fetchLimit = limit * 3
		if fetchLimit > 30 {
			fetchLimit = 30
		}
	}
	res, err := r.client.Query(ctx, &qdrant.QueryPoints{
		CollectionName: collection,
		Query:          qdrant.NewQuery(vector...),
		Filter:         buildApprovedSearchFilter(opts),
		Limit:          qdrant.PtrOf(fetchLimit),
		WithPayload:    qdrant.NewWithPayload(true),
	})
	if err != nil {
		return nil, err
	}
	qTokens := lexicalTokens(opts.QueryText)
	hits := make([]SearchHit, 0, len(res))
	for _, pt := range res {
		pl := pt.GetPayload()
		txt := pl["text"].GetStringValue()
		score := pt.GetScore()
		if len(qTokens) > 0 {
			score += lexicalOverlapBoost(qTokens, pl["name"].GetStringValue()+" "+txt)
		}
		hits = append(hits, SearchHit{
			CollegeID: pl["college_id"].GetStringValue(),
			Slug:      pl["slug"].GetStringValue(),
			Name:      pl["name"].GetStringValue(),
			Country:   pl["country"].GetStringValue(),
			Section:   pl["section"].GetStringValue(),
			Text:      txt,
			Score:     score,
		})
	}
	if len(qTokens) > 1 && len(hits) > 1 {
		// Sort by hybrid-fused score descending.
		for i := 1; i < len(hits); i++ {
			for j := i; j > 0 && hits[j].Score > hits[j-1].Score; j-- {
				hits[j], hits[j-1] = hits[j-1], hits[j]
			}
		}
	}
	if uint64(len(hits)) > limit {
		hits = hits[:limit]
	}
	return hits, nil
}

func lexicalTokens(s string) []string {
	low := strings.ToLower(strings.TrimSpace(s))
	if low == "" {
		return nil
	}
	fields := strings.FieldsFunc(low, func(r rune) bool {
		return !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'))
	})
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		if len(f) >= 2 {
			out = append(out, f)
		}
	}
	return out
}

func lexicalOverlapBoost(qTokens []string, docText string) float32 {
	if len(qTokens) == 0 || docText == "" {
		return 0
	}
	lowDoc := strings.ToLower(docText)
	hits := 0
	for _, tok := range qTokens {
		if strings.Contains(lowDoc, tok) {
			hits++
		}
	}
	return 0.15 * float32(hits) / float32(len(qTokens))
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

// ListIndexedCollegeIDs scrolls all points in collection (payload: college_id only)
// and returns the distinct set of indexed college_ids.
func (r *QdrantRepo) ListIndexedCollegeIDs(ctx context.Context, collection string) (map[string]struct{}, error) {
	if r == nil || r.client == nil {
		return nil, fmt.Errorf("qdrant client not initialized")
	}
	ids := make(map[string]struct{})
	var offset *qdrant.PointId
	limit := uint32(1000)
	for {
		pts, nextOffset, err := r.client.ScrollAndOffset(ctx, &qdrant.ScrollPoints{
			CollectionName: collection,
			Offset:         offset,
			Limit:          qdrant.PtrOf(limit),
			WithPayload:    qdrant.NewWithPayloadInclude("college_id"),
			WithVectors:    qdrant.NewWithVectors(false),
		})
		if err != nil {
			return nil, err
		}
		for _, pt := range pts {
			if cid := strings.TrimSpace(pt.GetPayload()["college_id"].GetStringValue()); cid != "" {
				ids[cid] = struct{}{}
			}
		}
		if nextOffset == nil || len(pts) == 0 {
			break
		}
		offset = nextOffset
	}
	return ids, nil
}
