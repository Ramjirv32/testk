package ragv2

import (
	"context"

	"github.com/qdrant/go-client/qdrant"
)

// CoverageSummary reports per-section coverage across approved colleges.
type CoverageSummary struct {
	Collection string            `json:"collection"`
	BySection  map[string]uint64 `json:"by_section"`
}

func Coverage(ctx context.Context, q *QdrantRepo, collection string) (CoverageSummary, error) {
	if collection == "" {
		collection = CollectionV2Name()
	}
	out := CoverageSummary{
		Collection: collection,
		BySection:  make(map[string]uint64, len(PublicSections)),
	}
	for _, sec := range PublicSections {
		n, err := q.CountPoints(ctx, collection, &qdrant.Filter{
			Must: []*qdrant.Condition{
				qdrant.NewMatch("approval_status", "approved"),
				qdrant.NewMatch("section", sec),
			},
		})
		if err != nil {
			return out, err
		}
		out.BySection[sec] = n
	}
	return out, nil
}
