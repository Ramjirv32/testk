package rag

import (
	"context"
	"fmt"
	"strings"

	"gobackend/config"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// DisciplineTag is one row of the disciplines master: the id the survey uses
// plus the keywords that decide whether a college serves it.
type DisciplineTag struct {
	ID       string   `bson:"_id"`
	Name     string   `bson:"name"`
	Keywords []string `bson:"keywords"`
}

// LoadDisciplineTags reads the master once per sync.
func LoadDisciplineTags(ctx context.Context) []DisciplineTag {
	cur, err := config.DisciplinesCollection.Find(ctx, bson.M{"status": 1},
		options.Find().SetProjection(bson.M{"name": 1, "keywords": 1}))
	if err != nil {
		return nil
	}
	defer cur.Close(ctx)

	var tags []DisciplineTag
	if err := cur.All(ctx, &tags); err != nil {
		return nil
	}
	return tags
}

// tagDisciplineIDs stores every discipline a college serves as a keyword array
// in the payload, so Qdrant can filter on it without a text scan.
func tagDisciplineIDs(point *Point, haystack string, tags []DisciplineTag) {
	if point == nil {
		return
	}
	lower := strings.ToLower(haystack)
	ids := make([]string, 0, 6)
	for _, tag := range tags {
		if tag.ID == "" {
			continue
		}
		keywords := append([]string{tag.Name}, tag.Keywords...)
		for _, kw := range keywords {
			kw = strings.ToLower(strings.TrimSpace(kw))
			if kw == "" {
				continue
			}
			if strings.Contains(lower, kw) {
				ids = append(ids, tag.ID)
				break
			}
		}
	}
	if len(ids) > 0 {
		point.Payload["discipline_ids"] = ids
	}
}

// CandidateFilter is the structured query the prefilter understands.
type CandidateFilter struct {
	Countries     []string
	DisciplineIDs []string
	Limit         int
}

// buildQdrantFilter converts the structured filter into Qdrant's DSL.
func buildQdrantFilter(f CandidateFilter) map[string]interface{} {
	must := make([]interface{}, 0, 3)

	if countries := cleanList(f.Countries); len(countries) > 0 {
		must = append(must, map[string]interface{}{
			"key":   "country",
			"match": map[string]interface{}{"any": countries},
		})
	}
	if disciplines := cleanList(f.DisciplineIDs); len(disciplines) > 0 {
		must = append(must, map[string]interface{}{
			"key":   "discipline_ids",
			"match": map[string]interface{}{"any": disciplines},
		})
	}
	if len(must) == 0 {
		return nil
	}
	return map[string]interface{}{"must": must}
}

func cleanList(values []string) []string {
	out := make([]string, 0, len(values))
	seen := map[string]bool{}
	for _, v := range values {
		v = strings.TrimSpace(v)
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}

// PrefilterCandidates returns the colleges matching the structured filter.
// It uses a filtered scroll rather than a vector search: the prefilter only
// needs the eligible set, and the recommender re-orders afterwards, so paying
// for an embedding here would be waste.
func PrefilterCandidates(ctx context.Context, s Settings, filter CandidateFilter, limit int) ([]Hit, error) {
	if !s.Enabled() {
		return nil, fmt.Errorf("rag is not configured")
	}
	if limit <= 0 {
		limit = 200
	}

	hits := make([]Hit, 0, limit)
	var offset interface{}
	for len(hits) < limit {
		body := map[string]interface{}{
			"limit":        100,
			"with_payload": true,
			"with_vector":  false,
		}
		if qf := buildQdrantFilter(filter); qf != nil {
			body["filter"] = qf
		}
		if offset != nil {
			body["offset"] = offset
		}

		raw, status, err := s.do(ctx, "POST", "/collections/"+s.Collection+"/points/scroll", body)
		if err != nil {
			return nil, err
		}
		if status >= 300 {
			return nil, fmt.Errorf("prefilter failed (%d): %s", status, truncate(string(raw), 200))
		}

		var parsed struct {
			Result struct {
				Points []struct {
					Payload map[string]interface{} `json:"payload"`
				} `json:"points"`
				NextPageOffset interface{} `json:"next_page_offset"`
			} `json:"result"`
		}
		if err := unmarshal(raw, &parsed); err != nil {
			return nil, err
		}
		for _, row := range parsed.Result.Points {
			id, _ := row.Payload["college_id"].(string)
			if strings.TrimSpace(id) == "" {
				continue
			}
			hits = append(hits, Hit{CollegeID: id, Payload: row.Payload})
			if len(hits) >= limit {
				break
			}
		}
		if parsed.Result.NextPageOffset == nil {
			break
		}
		offset = parsed.Result.NextPageOffset
	}
	return hits, nil
}
