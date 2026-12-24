package rag

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"gobackend/config"

	"go.mongodb.org/mongo-driver/bson"
)

// Point is one vector in the collection.
type Point struct {
	ID      string                 `json:"id"`
	Vector  []float64              `json:"vector"`
	Payload map[string]interface{} `json:"payload"`
}

// Hit is one search result.
type Hit struct {
	CollegeID string
	Score     float64
	Payload   map[string]interface{}
	Reason    string
}

func (s Settings) do(ctx context.Context, method, path string, body interface{}) ([]byte, int, error) {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, 0, err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, s.QdrantURL+path, reader)
	if err != nil {
		return nil, 0, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if s.QdrantAPIKey != "" {
		req.Header.Set("api-key", s.QdrantAPIKey)
	}

	res, err := httpClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer res.Body.Close()
	out, _ := io.ReadAll(io.LimitReader(res.Body, 16<<20))
	return out, res.StatusCode, nil
}

// Ping reports whether Qdrant answers.
func Ping(ctx context.Context, s Settings) bool {
	if !s.Enabled() {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 3e9)
	defer cancel()
	_, status, err := s.do(ctx, http.MethodGet, "/collections", nil)
	return err == nil && status == http.StatusOK
}

// EnsureCollection creates the collection when missing and recreates it when
// the vector size no longer matches the embedding model (model swap).
func EnsureCollection(ctx context.Context, s Settings) (recreated bool, err error) {
	_, status, err := s.do(ctx, http.MethodGet, "/collections/"+s.Collection, nil)
	if err != nil {
		return false, err
	}
	if status == http.StatusOK {
		raw, _, err := s.do(ctx, http.MethodGet, "/collections/"+s.Collection, nil)
		if err != nil {
			return false, err
		}
		var info struct {
			Result struct {
				Config struct {
					Params struct {
						Vectors struct {
							Size int `json:"size"`
						} `json:"vectors"`
					} `json:"params"`
				} `json:"config"`
			} `json:"result"`
		}
		if json.Unmarshal(raw, &info) == nil && info.Result.Config.Params.Vectors.Size > 0 &&
			info.Result.Config.Params.Vectors.Size != s.Dim {
			// A different embedding model produced the existing vectors; mixing
			// dimensions is not allowed, so rebuild from scratch.
			if _, delStatus, derr := s.do(ctx, http.MethodDelete, "/collections/"+s.Collection, nil); derr != nil || delStatus >= 300 {
				return false, fmt.Errorf("could not drop mismatched collection (%d): %v", delStatus, derr)
			}
			status = http.StatusNotFound
			recreated = true
		}
	}
	if status == http.StatusOK {
		return recreated, nil
	}

	body := map[string]interface{}{
		"vectors": map[string]interface{}{
			"size":     s.Dim,
			"distance": "Cosine",
		},
	}
	if _, createStatus, err := s.do(ctx, http.MethodPut, "/collections/"+s.Collection, body); err != nil {
		return false, err
	} else if createStatus >= 300 {
		return false, fmt.Errorf("create collection failed with status %d", createStatus)
	}
	return true, nil
}

// Upsert writes (or overwrites) points.
func Upsert(ctx context.Context, s Settings, points []Point) error {
	if len(points) == 0 {
		return nil
	}
	const batch = 32
	for start := 0; start < len(points); start += batch {
		end := start + batch
		if end > len(points) {
			end = len(points)
		}
		body := map[string]interface{}{"points": points[start:end]}
		raw, status, err := s.do(ctx, http.MethodPut, "/collections/"+s.Collection+"/points?wait=true", body)
		if err != nil {
			return err
		}
		if status >= 300 {
			return fmt.Errorf("upsert failed (%d): %s", status, truncate(string(raw), 200))
		}
	}
	return nil
}

// DeletePoints removes points by point id.
func DeletePoints(ctx context.Context, s Settings, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	body := map[string]interface{}{"points": ids}
	raw, status, err := s.do(ctx, http.MethodPost, "/collections/"+s.Collection+"/points/delete?wait=true", body)
	if err != nil {
		return err
	}
	if status >= 300 {
		return fmt.Errorf("delete failed (%d): %s", status, truncate(string(raw), 200))
	}
	return nil
}

// Search runs a vector query, optionally restricted to a set of point ids.
func Search(ctx context.Context, s Settings, vector []float64, pointIDs []string, limit int) ([]Hit, error) {
	if limit <= 0 {
		limit = 20
	}
	body := map[string]interface{}{
		"vector":       vector,
		"limit":        limit,
		"with_payload": true,
	}
	if len(pointIDs) > 0 {
		body["filter"] = map[string]interface{}{
			"must": []interface{}{
				map[string]interface{}{"has_id": pointIDs},
			},
		}
	}

	raw, status, err := s.do(ctx, http.MethodPost, "/collections/"+s.Collection+"/points/search", body)
	if err != nil {
		return nil, err
	}
	if status >= 300 {
		return nil, fmt.Errorf("search failed (%d): %s", status, truncate(string(raw), 200))
	}

	var parsed struct {
		Result []struct {
			ID      interface{}            `json:"id"`
			Score   float64                `json:"score"`
			Payload map[string]interface{} `json:"payload"`
		} `json:"result"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("search response: %w", err)
	}

	hits := make([]Hit, 0, len(parsed.Result))
	for _, row := range parsed.Result {
		collegeID, _ := row.Payload["college_id"].(string)
		if strings.TrimSpace(collegeID) == "" {
			continue
		}
		hits = append(hits, Hit{CollegeID: collegeID, Score: row.Score, Payload: row.Payload})
	}
	return hits, nil
}

// CollectionPoints returns how many points Qdrant currently holds.
func CollectionPoints(ctx context.Context, s Settings) (int, error) {
	raw, status, err := s.do(ctx, http.MethodGet, "/collections/"+s.Collection, nil)
	if err != nil {
		return 0, err
	}
	if status != http.StatusOK {
		return 0, fmt.Errorf("collection info status %d", status)
	}
	var info struct {
		Result struct {
			PointsCount int `json:"points_count"`
		} `json:"result"`
	}
	if err := json.Unmarshal(raw, &info); err != nil {
		return 0, err
	}
	return info.Result.PointsCount, nil
}

// CoverageOK reports whether the vector index covers the whole college
// collection. The survey must not treat a partial index as the candidate
// universe: that silently hides every college that was never embedded.
func CoverageOK(ctx context.Context, s Settings) bool {
	if !s.Enabled() || config.FindFitCollection == nil {
		return false
	}
	points, err := CollectionPoints(ctx, s)
	if err != nil || points <= 0 {
		return false
	}
	colleges, err := config.FindFitCollection.CountDocuments(ctx, bson.M{})
	if err != nil || colleges <= 0 {
		return false
	}
	if points < int(colleges) {
		return false
	}
	// A same-size index can still be from the previous QS edition. The sync
	// state records the edition actually embedded; never serve a stale year.
	var state struct {
		RankingYear int `bson:"ranking_year"`
	}
	if err := config.TruDB.Collection("rag_state").FindOne(ctx, bson.M{"_id": "colleges"}).Decode(&state); err != nil {
		return false
	}
	year := latestQSRankingYear(ctx)
	return year == 0 || state.RankingYear == year
}
