package aichat

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"gobackend/config"

	"go.mongodb.org/mongo-driver/bson"
)

// ---------- Country validation + top colleges per country ----------

type countryCount struct {
	Name  string
	Count int
}

// CountryCounts is the exported view of distinctCountryCounts for controllers.
func CountryCounts(ctx context.Context) []countryCount {
	return distinctCountryCounts(ctx)
}

const aichatCacheTTL = 10 * time.Minute

var (
	countryCacheMu      sync.RWMutex
	countryCacheList    []countryCount
	countryCacheExpiry  time.Time
	totalsCacheMu       sync.RWMutex
	totalsCacheTotal    int64
	totalsCacheApproved int64
	totalsCacheExpiry   time.Time
)

// InvalidateCaches clears cached country counts and college totals (called
// after admin reindex).
func InvalidateCaches() {
	bumpRedisVersion()

	countryCacheMu.Lock()
	countryCacheExpiry = time.Time{}
	countryCacheList = nil
	countryCacheMu.Unlock()

	totalsCacheMu.Lock()
	totalsCacheExpiry = time.Time{}
	totalsCacheTotal = 0
	totalsCacheApproved = 0
	totalsCacheMu.Unlock()

	invalidateCollegeCatalog()
}

type cachedTotalsPayload struct {
	Total    int64 `json:"total"`
	Approved int64 `json:"approved"`
}

func cachedCollegeTotals(ctx context.Context) (int64, int64) {
	ver := redisVersion(ctx)
	rkey := "tru_ai:totals:v" + ver
	var rp cachedTotalsPayload
	if redisGetJSON(ctx, rkey, &rp) && rp.Total > 0 {
		return rp.Total, rp.Approved
	}

	totalsCacheMu.RLock()
	if ver == "0" && time.Now().Before(totalsCacheExpiry) && totalsCacheTotal > 0 {
		t, a := totalsCacheTotal, totalsCacheApproved
		totalsCacheMu.RUnlock()
		return t, a
	}
	totalsCacheMu.RUnlock()

	total, err1 := config.CollegeCollection.CountDocuments(ctx, bson.M{})
	approved, err2 := config.CollegeCollection.CountDocuments(ctx, bson.M{"approval_status": "approved"})
	if err1 == nil && err2 == nil && total > 0 {
		redisSetJSON(ctx, rkey, cachedTotalsPayload{Total: total, Approved: approved}, aiTotalsCacheTTL)
		totalsCacheMu.Lock()
		totalsCacheTotal = total
		totalsCacheApproved = approved
		totalsCacheExpiry = time.Now().Add(aichatCacheTTL)
		totalsCacheMu.Unlock()
	}
	return total, approved
}

// distinctCountryCounts returns every country in college_details with its
// college count, most-populated first (cached for 10 minutes).
func distinctCountryCounts(ctx context.Context) []countryCount {
	ver := redisVersion(ctx)
	rkey := "tru_ai:countries:v" + ver
	var rc []countryCount
	if redisGetJSON(ctx, rkey, &rc) && len(rc) > 0 {
		return rc
	}

	countryCacheMu.RLock()
	if ver == "0" && time.Now().Before(countryCacheExpiry) && len(countryCacheList) > 0 {
		copied := make([]countryCount, len(countryCacheList))
		copy(copied, countryCacheList)
		countryCacheMu.RUnlock()
		return copied
	}
	countryCacheMu.RUnlock()

	match := bson.M{"country": bson.M{"$exists": true, "$nin": []interface{}{nil, ""}}}
	cur, err := config.CollegeCollection.Aggregate(ctx, bson.A{
		bson.M{"$match": match},
		bson.M{"$group": bson.M{"_id": "$country", "n": bson.M{"$sum": 1}}},
		bson.M{"$sort": bson.M{"n": -1}},
	})
	if err != nil {
		return nil
	}
	defer cur.Close(ctx)
	out := []countryCount{}
	for cur.Next(ctx) {
		var row struct {
			ID string `bson:"_id"`
			N  int    `bson:"n"`
		}
		if err := cur.Decode(&row); err != nil {
			continue
		}
		name := strings.TrimSpace(row.ID)
		if name == "" {
			continue
		}
		out = append(out, countryCount{Name: name, Count: row.N})
	}
	if len(out) > 0 {
		redisSetJSON(ctx, rkey, out, aiCountryCacheTTL)
		countryCacheMu.Lock()
		countryCacheList = make([]countryCount, len(out))
		copy(countryCacheList, out)
		countryCacheExpiry = time.Now().Add(aichatCacheTTL)
		countryCacheMu.Unlock()
	}
	return out
}

// findCountryInMessage returns the DB country (canonical casing) mentioned in
// the message, preferring the longest match ("United States" over "States").
func findCountryInMessage(message string, countries []string) (string, bool) {
	padded := " " + fold(message) + " "
	best := ""
	bestLen := -1
	for _, c := range countries {
		f := fold(c)
		if f == "" || len(f) < 3 {
			continue
		}
		if strings.Contains(padded, " "+f+" ") && len(f) > bestLen {
			best = c
			bestLen = len(f)
		}
	}
	return best, best != ""
}

var countryPhraseRe = regexp.MustCompile(`(?i)\b(?:in|from)\s+([a-z][a-z .'-]*)$`)

// countryPhrase extracts a trailing "... in <X>" / "... from <X>" phrase, used
// to detect an invalid-country attempt like "top colleges in Atlantis".
func countryPhrase(message string) string {
	m := strings.TrimSpace(strings.TrimRight(strings.TrimSpace(message), "?!.,"))
	parts := countryPhraseRe.FindStringSubmatch(m)
	if len(parts) < 2 {
		return ""
	}
	phrase := strings.TrimSpace(parts[1])
	switch strings.ToLower(phrase) {
	case "", "your database", "the database", "our database", "world", "the world", "database":
		return ""
	}
	if len(strings.Fields(phrase)) > 4 {
		return ""
	}
	return phrase
}

type rankedCollege struct {
	ref      CollegeRef
	qsRank   int
	approved bool
}

// sortRankedColleges: approved first, then QS-ranked (best rank first), then name.
func sortRankedColleges(list []rankedCollege) {
	sort.SliceStable(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if a.approved != b.approved {
			return a.approved
		}
		if (a.qsRank > 0) != (b.qsRank > 0) {
			return a.qsRank > 0
		}
		if a.qsRank != b.qsRank {
			return a.qsRank < b.qsRank
		}
		return strings.ToLower(a.ref.Name) < strings.ToLower(b.ref.Name)
	})
}

// RecommendedCollege is one row of the onboarding recommendation list.
// Admin moderation fields (status/approved) are intentionally not exposed.
type RecommendedCollege struct {
	Name     string `json:"name"`
	Slug     string `json:"slug,omitempty"`
	Country  string `json:"country,omitempty"`
	Location string `json:"location,omitempty"`
	QSRank   int    `json:"qsRank,omitempty"`
}

// CountryTop is the structured onboarding payload for GET
// /api/ai-chat/onboarding?country=... (searching -> recommendations -> chat).
type CountryTop struct {
	Country         string               `json:"country"`
	Total           int                  `json:"total"`
	Recommendations []RecommendedCollege `json:"recommendations"`
	Answer          string               `json:"answer"`
	Topic           string               `json:"topic"`
	Blocks          []Block              `json:"blocks"`
	Suggestions     []CollegeRef         `json:"suggestions"`
}

type rankedSummary struct {
	total    int
	approved int
	top      []rankedCollege
}

func countryTopResponse(ctx context.Context, country string) Response {
	resp, _, _ := countryTopResponseData(ctx, country)
	return resp
}

// countryTopResponseData builds the chat response plus the structured summary
// used by the onboarding endpoint. ok is false when the DB query failed.
func countryTopResponseData(ctx context.Context, country string) (Response, rankedSummary, bool) {
	total, _ := config.CollegeCollection.CountDocuments(ctx, bson.M{"country": country})

	// Sort inside MongoDB so approved + top QS-ranked colleges are always found
	// even when a country has more than 200 records.
	pipeline := bson.A{
		bson.M{"$match": bson.M{"country": country}},
		bson.M{"$addFields": bson.M{
			"_is_approved": bson.M{"$cond": bson.A{
				bson.M{"$eq": bson.A{bson.M{"$toLower": bson.M{"$ifNull": bson.A{"$approval_status", ""}}}, "approved"}},
				0, 1,
			}},
			"_has_rank": bson.M{"$cond": bson.A{
				bson.M{"$gt": bson.A{bson.M{"$ifNull": bson.A{"$qs_rank_order", 0}}, 0}},
				0, 1,
			}},
			"_rank_sort": bson.M{"$cond": bson.A{
				bson.M{"$gt": bson.A{bson.M{"$ifNull": bson.A{"$qs_rank_order", 0}}, 0}},
				"$qs_rank_order", 999999,
			}},
		}},
		bson.M{"$sort": bson.D{
			{Key: "_is_approved", Value: 1},
			{Key: "_has_rank", Value: 1},
			{Key: "_rank_sort", Value: 1},
			{Key: "college_name", Value: 1},
		}},
		bson.M{"$limit": 3},
		bson.M{"$project": bson.M{
			"college_name": 1, "short_name": 1, "slug": 1, "college_slug": 1,
			"country": 1, "location": 1, "approval_status": 1, "qs_rank_order": 1,
		}},
	}
	cur, err := config.CollegeCollection.Aggregate(ctx, pipeline)
	if err != nil {
		return Response{Topic: "top", Answer: "I couldn't load colleges for that country right now. Please try again in a moment."}, rankedSummary{}, false
	}
	defer cur.Close(ctx)
	var docs []map[string]interface{}
	_ = cur.All(ctx, &docs)

	top := make([]rankedCollege, 0, len(docs))
	for _, d := range docs {
		ref := refFromDoc(d)
		top = append(top, rankedCollege{
			ref:      ref,
			qsRank:   intVal(d["qs_rank_order"]),
			approved: strings.EqualFold(ref.Status, "approved"),
		})
	}
	sortRankedColleges(top)

	listItems := []string{}
	refs := []CollegeRef{}
	for _, r := range top {
		listItems = append(listItems, r.ref.Name)
		refs = append(refs, r.ref)
	}

	answer := fmt.Sprintf("Here are some colleges in %s you might like to explore:\n\n• %s\n\nTap a college to see its fees, placements, courses and more.",
		country, strings.Join(listItems, "\n• "))

	resp := Response{
		Answer: answer,
		Topic:  "top",
		Blocks: []Block{
			{
				Type:  "stat_cards",
				Title: fmt.Sprintf("Colleges in %s", country),
				Items: []StatItem{
					{Label: "Colleges", Value: groupNum(int64(total))},
				},
			},
			{
				Type:  "list",
				Title: fmt.Sprintf("Colleges in %s", country),
				List:  listItems,
			},
		},
		Suggestions: refs,
	}
	return resp, rankedSummary{total: int(total), top: top}, true
}

// matchCountryName resolves raw (typed by a guest) to a canonical DB country
// name, case/accent/space-insensitively.
func matchCountryName(raw string, counts []countryCount) (string, bool) {
	want := fold(strings.TrimSpace(raw))
	if want == "" {
		return "", false
	}
	for _, c := range counts {
		if fold(c.Name) == want {
			return c.Name, true
		}
	}
	return "", false
}

// TopColleges validates the country against the database and returns the
// structured onboarding payload. On an unknown country it returns (nil, sample)
// where sample lists a few available countries. On a DB failure it returns
// (nil, nil). Case-only differences resolve to the canonical DB spelling.
func TopColleges(ctx context.Context, raw string) (*CountryTop, []string) {
	counts := distinctCountryCounts(ctx)
	if len(counts) == 0 {
		return nil, nil
	}
	country, ok := matchCountryName(raw, counts)
	if !ok {
		sample := []string{}
		for _, c := range counts[:minInt(8, len(counts))] {
			sample = append(sample, c.Name)
		}
		return nil, sample
	}
	ver := redisVersion(ctx)
	rkey := "tru_ai:onboarding:v" + ver + ":" + fold(country)
	var cachedTop CountryTop
	if redisGetJSON(ctx, rkey, &cachedTop) && cachedTop.Country != "" {
		return &cachedTop, nil
	}
	resp, sum, dbOK := countryTopResponseData(ctx, country)
	if !dbOK {
		return nil, nil
	}
	recs := make([]RecommendedCollege, 0, len(sum.top))
	for _, r := range sum.top {
		recs = append(recs, RecommendedCollege{
			Name:     r.ref.Name,
			Slug:     r.ref.Slug,
			Country:  r.ref.Country,
			Location: r.ref.Location,
			QSRank:   r.qsRank,
		})
	}
	result := &CountryTop{
		Country:         country,
		Total:           sum.total,
		Recommendations: recs,
		Answer:          resp.Answer,
		Topic:           resp.Topic,
		Blocks:          resp.Blocks,
		Suggestions:     resp.Suggestions,
	}
	redisSetJSON(ctx, rkey, result, aiOnboardingCacheTTL)
	return result, nil
}

func invalidCountryResponse(phrase string, available []countryCount) Response {
	sample := []string{}
	for _, c := range available[:minInt(8, len(available))] {
		sample = append(sample, c.Name)
	}
	answer := fmt.Sprintf("Sorry, I don't have college listings for “%s” yet.", phrase)
	if len(sample) > 0 {
		answer += fmt.Sprintf(" I can help with countries such as %s. Try “top colleges in %s”, or ask about a specific college.", strings.Join(sample, ", "), sample[0])
	}
	return Response{Answer: answer, Topic: "top", NotFound: true}
}
