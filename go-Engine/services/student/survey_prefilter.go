package studentsvc

import (
	"context"
	"errors"
	"os"
	"strings"

	"gobackend/services/rag"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

var errPrefilterUnavailable = errors.New("prefilter unavailable")

// prefilterEnabled decides whether candidates come from Qdrant or from the
// Mongo text scan. "auto" keeps the verified Mongo path for the small current
// catalogue and switches to Qdrant once the regex scan stops being cheap.
func prefilterEnabled() bool {
	// Qdrant is the default: it produces the same candidate set as the Mongo
	// text scan (verified) without a full-collection regex pass, and every
	// failure falls back to Mongo automatically. Set RAG_PREFILTER=mongo to
	// force the old path.
	switch strings.ToLower(strings.TrimSpace(os.Getenv("RAG_PREFILTER"))) {
	case "mongo", "off", "false":
		return false
	}
	return true
}

// qdrantCandidates asks the index for the colleges matching country + field,
// preserving the relevance order so the recommender keeps its strongest
// candidates. It returns an error (never an empty success) when the index
// cannot answer, so the caller can fall back to Mongo.
func qdrantCandidates(ctx context.Context, country string, disciplineIDs []string) ([]shortlistCandidate, string, error) {
	settings := rag.LoadSettings()
	if !settings.Enabled() || !rag.CoverageOK(ctx, settings) {
		return nil, "", errPrefilterUnavailable
	}

	// "All countries" arrives as an empty country: no country filter at all.
	var countries []string
	if strings.TrimSpace(country) != "" {
		countries = append([]string{country}, countryAliases(country)...)
	}
	filter := rag.CandidateFilter{
		Countries:     countries,
		DisciplineIDs: disciplineIDs,
		Limit:         int(fetchPoolSize(maxSurveyCandidates())),
	}
	hits, err := rag.PrefilterCandidates(ctx, settings, filter, filter.Limit)
	if err != nil {
		return nil, "", errPrefilterUnavailable
	}

	// A thin result means the field filter is doing more harm than good: the
	// index may not have tagged these programmes yet (a new field of study, or
	// a college imported before its keywords existed). Widen to the country and
	// let the ranker decide, instead of returning a short list or falling back
	// to a keyword scan that would miss the same colleges.
	note := ""
	if len(hits) < 3 {
		wide := rag.CandidateFilter{Countries: countries, Limit: filter.Limit}
		if extra, werr := rag.PrefilterCandidates(ctx, settings, wide, wide.Limit); werr == nil && len(extra) > len(hits) {
			hits = mergeHits(hits, extra)
			note = "We widened the search beyond your exact field because our catalogue has few tagged matches for it — review each programme page."
		}
	}
	if len(hits) == 0 {
		return nil, "", errPrefilterUnavailable
	}

	ids := make([]string, 0, len(hits))
	order := make(map[string]int, len(hits))
	for i, hit := range hits {
		ids = append(ids, hit.CollegeID)
		order[hit.CollegeID] = i
	}

	docs, err := fetchCandidates(ctx, bson.M{"_id": bson.M{"$in": toObjectIDs(ids)}}, int64(len(ids)))
	if err != nil {
		return nil, "", err
	}

	out := make([]shortlistCandidate, 0, len(docs))
	seen := make(map[string]bool, len(docs))
	for _, c := range docs {
		id := idString(c.doc["_id"])
		if _, ok := order[id]; ok {
			seen[id] = true
			out = append(out, c)
		}
	}
	// Preserve the index order rather than the database's natural order.
	sortCandidatesByOrder(out, order)
	if len(out) == 0 {
		return nil, "", errPrefilterUnavailable
	}
	return out, note, nil
}

// mergeHits appends extra hits that are not already present, preserving order.
func mergeHits(primary, extra []rag.Hit) []rag.Hit {
	seen := make(map[string]bool, len(primary)+len(extra))
	out := make([]rag.Hit, 0, len(primary)+len(extra))
	add := func(list []rag.Hit) {
		for _, hit := range list {
			if seen[hit.CollegeID] {
				continue
			}
			seen[hit.CollegeID] = true
			out = append(out, hit)
		}
	}
	add(primary)
	add(extra)
	return out
}

func toObjectIDs(ids []string) []interface{} {
	out := make([]interface{}, 0, len(ids))
	for _, id := range ids {
		if oid, err := primitive.ObjectIDFromHex(id); err == nil {
			out = append(out, oid)
		} else {
			out = append(out, id)
		}
	}
	return out
}

func sortCandidatesByOrder(candidates []shortlistCandidate, order map[string]int) {
	for i := 1; i < len(candidates); i++ {
		for j := i; j > 0; j-- {
			a := order[idString(candidates[j-1].doc["_id"])]
			b := order[idString(candidates[j].doc["_id"])]
			if a <= b {
				break
			}
			candidates[j-1], candidates[j] = candidates[j], candidates[j-1]
		}
	}
}
