package rag

import (
	"context"
	"sort"
	"strings"

	"gobackend/config"

	"go.mongodb.org/mongo-driver/bson"
)

// Coverage reports how much of the catalogue the semantic index can actually
// filter by field. A college with no discipline tag is invisible to the
// Qdrant prefilter, so this is the number to watch after an import.
type Coverage struct {
	Colleges             int      `json:"colleges"`
	Untagged             int      `json:"untagged"`
	UntaggedNames        []string `json:"untagged_names"`
	NoKeywordDisciplines []string `json:"no_keyword_disciplines"`
}

const coverageNameCap = 25

// ComputeCoverage inspects the live index payloads plus the disciplines master.
func ComputeCoverage(ctx context.Context) (Coverage, error) {
	settings := LoadSettings()
	cov := Coverage{}

	if settings.Enabled() {
		var offset interface{}
		for {
			body := map[string]interface{}{
				"limit":        256,
				"with_payload": []string{"name", "discipline_ids"},
				"with_vector":  false,
			}
			if offset != nil {
				body["offset"] = offset
			}
			raw, status, err := settings.do(ctx, "POST", "/collections/"+settings.Collection+"/points/scroll", body)
			if err != nil || status >= 300 {
				break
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
				break
			}
			for _, p := range parsed.Result.Points {
				cov.Colleges++
				ids, _ := p.Payload["discipline_ids"].([]interface{})
				if len(ids) == 0 {
					cov.Untagged++
					if name, _ := p.Payload["name"].(string); name != "" && len(cov.UntaggedNames) < coverageNameCap {
						cov.UntaggedNames = append(cov.UntaggedNames, name)
					}
				}
			}
			if parsed.Result.NextPageOffset == nil {
				break
			}
			offset = parsed.Result.NextPageOffset
		}
		sort.Strings(cov.UntaggedNames)
	}

	if config.DisciplinesCollection != nil {
		cur, err := config.DisciplinesCollection.Find(ctx,
			bson.M{"$or": []bson.M{
				{"keywords": bson.M{"$exists": false}},
				{"keywords": bson.M{"$size": 0}},
			}},
			nil)
		if err == nil {
			var rows []struct {
				Name string `bson:"name"`
			}
			if err := cur.All(ctx, &rows); err == nil {
				for _, r := range rows {
					if name := strings.TrimSpace(r.Name); name != "" {
						cov.NoKeywordDisciplines = append(cov.NoKeywordDisciplines, name)
					}
				}
			}
			cur.Close(ctx)
		}
		sort.Strings(cov.NoKeywordDisciplines)
	}

	return cov, nil
}
