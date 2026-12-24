package rag

import (
	"context"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"log"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"gobackend/config"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"golang.org/x/text/unicode/norm"
)

// Stats reports what a sync did.
type Stats struct {
	Colleges    int    `json:"colleges"`
	Points      int    `json:"points"`
	Deleted     int    `json:"deleted"`
	Model       string `json:"model"`
	Dim         int    `json:"dim"`
	Collection  string `json:"collection"`
	TookMS      int64  `json:"took_ms"`
	Recreated   bool   `json:"recreated"`
	Full        bool   `json:"full"`
	Changed     int    `json:"changed"`
	RankingYear int    `json:"ranking_year"`
}

// PointID derives a stable UUID-shaped point id from a Mongo id. Qdrant accepts
// UUID strings only, and the payload carries college_id so the mapping is
// always recoverable.
func PointID(id string) string {
	id = strings.TrimSpace(id)
	h := fnv.New64a()
	_, _ = h.Write([]byte(id))
	a := fmt.Sprintf("%016x", h.Sum64())
	h2 := fnv.New64a()
	_, _ = h2.Write([]byte("salt:" + id))
	b := fmt.Sprintf("%016x", h2.Sum64())
	// 8-4-4-4-12, the UUID shape Qdrant requires for string ids.
	return a[0:8] + "-" + a[8:12] + "-" + a[12:16] + "-" + b[0:4] + "-" + b[4:16]
}

// docID normalises a college _id (ObjectID or string) to its hex form.
func docID(v interface{}) string {
	switch id := v.(type) {
	case string:
		return strings.TrimSpace(id)
	case primitive.ObjectID:
		return id.Hex()
	default:
		return ""
	}
}

func get(doc map[string]interface{}, path string) interface{} {
	var cur interface{} = doc
	for _, part := range strings.Split(path, ".") {
		m, ok := cur.(map[string]interface{})
		if !ok {
			return nil
		}
		cur = m[part]
		if cur == nil {
			return nil
		}
	}
	return cur
}

func text(v interface{}) string {
	s, _ := v.(string)
	return strings.TrimSpace(s)
}

func list(v interface{}, limit int) []string {
	var out []string
	switch rows := v.(type) {
	case []string:
		out = rows
	case primitive.A: // driver's decoded array type
		for _, row := range rows {
			if s := text(row); s != "" {
				out = append(out, s)
			}
		}
	case []interface{}:
		for _, row := range rows {
			if s := text(row); s != "" {
				out = append(out, s)
			}
		}
	}
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

var reRankNumber = regexp.MustCompile(`\d+`)

func worldRank(doc map[string]interface{}) int {
	if n := intValue(get(doc, "qs_rank_order")); n > 0 {
		return n
	}
	for _, p := range []string{"rankings.qs_world_rank", "global_ranking", "rankings.the_world_rank"} {
		if s := text(get(doc, p)); s != "" {
			if n, err := strconv.Atoi(reRankNumber.FindString(s)); err == nil && n > 0 {
				return n
			}
		}
	}
	return 0
}

func intValue(v interface{}) int {
	switch n := v.(type) {
	case int:
		return n
	case int32:
		return int(n)
	case int64:
		return int(n)
	case float64:
		return int(n)
	case string:
		if parsed, err := strconv.Atoi(strings.TrimSpace(n)); err == nil {
			return parsed
		}
	}
	return 0
}

// BuildPoint turns a college_details document into the text we embed plus the
// payload used for display and filtering.
func BuildPoint(doc map[string]interface{}) (Point, string) {
	return BuildPointWithRanks(doc, nil, 0)
}

// BuildPointWithRanks embeds the current QS edition's rank instead of the rank
// text baked into college_details (which can be several editions old). The
// payload carries ranking_year so year-based filters stay possible.
func BuildPointWithRanks(doc map[string]interface{}, ranks map[string]int, rankingYear int) (Point, string) {
	collegeID := docID(doc["_id"])
	name := text(doc["college_name"])
	shortName := text(doc["short_name"])
	country := text(doc["country"])
	city := text(doc["location"])

	rank := worldRank(doc)
	if r, ok := ranks[foldRankName(name)]; ok && r > 0 {
		rank = r
	}
	programs := append(list(doc["ug_programs"], 12), list(doc["pg_programs"], 8)...)
	departments := list(doc["departments"], 10)
	disciplines := list(doc["disciplines"], 12)
	english := truncate(text(get(doc, "admissions.english_proficiency")), 320)
	scholarships := list(doc["scholarships_all"], 5)
	placement := truncate(text(get(doc, "placements.summary")), 200)

	var parts []string
	parts = append(parts, name)
	if shortName != "" && !strings.EqualFold(shortName, name) {
		parts = append(parts, shortName)
	}
	if country != "" {
		parts = append(parts, country)
	}
	if city != "" {
		parts = append(parts, city)
	}
	if rank > 0 {
		if rankingYear > 0 {
			parts = append(parts, fmt.Sprintf("world ranking #%d (QS %d)", rank, rankingYear))
		} else {
			parts = append(parts, fmt.Sprintf("world ranking #%d", rank))
		}
	}
	if len(disciplines) > 0 {
		parts = append(parts, "disciplines: "+strings.Join(disciplines, ", "))
	}
	if len(departments) > 0 {
		parts = append(parts, "departments: "+strings.Join(departments, ", "))
	}
	if len(programs) > 0 {
		parts = append(parts, "programmes: "+strings.Join(programs, ", "))
	}
	if english != "" {
		parts = append(parts, "english requirement: "+english)
	}
	if len(scholarships) > 0 {
		parts = append(parts, "scholarships: "+strings.Join(scholarships, ", "))
	}
	if placement != "" {
		parts = append(parts, "placements: "+placement)
	}
	if about := text(doc["about"]); about != "" {
		parts = append(parts, truncate(about, 400))
	}
	summary := truncate(strings.Join(parts, " | "), 6000)

	slug := text(doc["slug"])
	if slug == "" {
		slug = text(doc["college_slug"])
	}
	payload := map[string]interface{}{
		"college_id":   collegeID,
		"name":         name,
		"short_name":   shortName,
		"country":      country,
		"city":         city,
		"rank":         rank,
		"ranking_year": rankingYear,
		"slug":         slug,
		"qs_key":       text(doc["qs_key"]),
		"logo_url":        text(doc["logo_url"]),
		"approval_status": text(doc["approval_status"]),
	}
	if len(disciplines) > 0 {
		payload["disciplines"] = disciplines
	}
	if len(programs) > 0 {
		payload["programs"] = programs
	}
	if len(departments) > 0 {
		payload["departments"] = departments
	}
	if english != "" {
		payload["english"] = english
	}
	if len(scholarships) > 0 {
		payload["scholarships"] = scholarships
	}

	return Point{ID: PointID(collegeID), Payload: payload}, summary
}

// BuildTagText is the full haystack used to decide which disciplines a college
// serves. It is deliberately not truncated like the embedded summary: a college
// with 116 programmes must not lose the one that says "engineering".
func BuildTagText(doc map[string]interface{}) string {
	parts := []string{text(doc["college_name"]), text(doc["location"])}
	parts = append(parts, list(doc["disciplines"], 0)...)
	parts = append(parts, list(doc["departments"], 0)...)
	parts = append(parts, list(doc["ug_programs"], 0)...)
	parts = append(parts, list(doc["pg_programs"], 0)...)
	parts = append(parts, list(doc["phd_programs"], 0)...)
	return truncate(strings.Join(parts, " | "), 40000)
}

func collegeProjection() bson.M {
	return bson.M{
		"college_name":                   1,
		"short_name":                     1,
		"country":                        1,
		"location":                       1,
		"slug":                           1,
		"about":                          1,
		"rankings":                       1,
		"global_ranking":                 1,
		"qs_rank_order":                  1,
		"qs_year":                        1,
		"qs_key":                         1,
		"college_slug":                   1,
		"logo_url":                       1,
		"logo_path":                      1,
		"disciplines":                    1,
		"departments":                    1,
		"ug_programs":                    1,
		"pg_programs":                    1,
		"scholarships_all":               1,
		"admissions.english_proficiency": 1,
		"placements":                     1,
		"approval_status":                1,
		"updated_at":                     1,
		"created_at":                     1,
	}
}

// Sync brings the collection up to date. It embeds only the colleges that were
// created or edited since the last run, and falls back to a full rebuild when
// the collection was recreated, the embedding model changed, or the last full
// rebuild is older than fullSyncEvery (guards against documents that never set
// updated_at).
func catalogCollection() *mongo.Collection {
	if config.FindFitCollection != nil {
		return config.FindFitCollection
	}
	return config.CollegeCollection
}

func Sync(ctx context.Context) (Stats, error) {
	settings := LoadSettings()
	state, _ := LoadState(ctx)

	recreated, err := EnsureCollection(ctx, settings)
	if err != nil {
		return Stats{Model: settings.EmbedModel, Dim: settings.Dim, Collection: settings.Collection}, err
	}

	rankYear := latestQSRankingYear(ctx)
	full := recreated ||
		state == nil ||
		state.Model != settings.EmbedModel ||
		state.Dim != settings.Dim ||
		state.Collection != settings.Collection ||
		(rankYear > 0 && state.RankingYear != rankYear) ||
		state.FullAt.IsZero() ||
		time.Since(state.FullAt) > fullSyncEvery

	if full {
		return syncColleges(ctx, settings, true, nil, recreated)
	}
	since := state.SyncedAt.Add(-2 * time.Minute) // safety window for clock skew
	return syncColleges(ctx, settings, false, &since, false)
}

// SyncFull forces a complete rebuild (the admin "Reindex now" button).
func SyncFull(ctx context.Context) (Stats, error) {
	settings := LoadSettings()
	recreated, err := EnsureCollection(ctx, settings)
	if err != nil {
		return Stats{Model: settings.EmbedModel, Dim: settings.Dim, Collection: settings.Collection}, err
	}
	return syncColleges(ctx, settings, true, nil, recreated)
}

const fullSyncEvery = 6 * time.Hour

func syncColleges(ctx context.Context, s Settings, full bool, since *time.Time, recreated bool) (Stats, error) {
	started := time.Now()
	stats := Stats{Model: s.EmbedModel, Dim: s.Dim, Collection: s.Collection, Recreated: recreated, Full: full}

	filter := bson.M{}
	if since != nil {
		filter = bson.M{"$or": []bson.M{
			{"updated_at": bson.M{"$gt": *since}},
			{"created_at": bson.M{"$gt": *since}},
		}}
	}

	cur, err := catalogCollection().Find(ctx, filter, options.Find().
		SetProjection(collegeProjection()))
	if err != nil {
		return stats, err
	}
	defer cur.Close(ctx)

	var docs []map[string]interface{}
	if err := cur.All(ctx, &docs); err != nil {
		return stats, err
	}
	stats.Changed = len(docs)
	log.Printf(" RAG sync: loaded %d college docs (full=%v)", len(docs), full)

	if len(docs) > 0 {
		tags := LoadDisciplineTags(ctx)
		ranks, rankYear := loadLatestQSRanks(ctx)
		stats.RankingYear = rankYear
		points := make([]Point, 0, len(docs))
		summaries := make([]string, 0, len(docs))
		for _, doc := range docs {
			if docID(doc["_id"]) == "" || text(doc["college_name"]) == "" {
				continue
			}
			point, summary := BuildPointWithRanks(doc, ranks, stats.RankingYear)
			// Tag from the full programme list, not the truncated embedding text.
			tagDisciplineIDs(&point, BuildTagText(doc), tags)
			points = append(points, point)
			summaries = append(summaries, summary)
		}

		if len(points) > 0 {
			log.Printf(" RAG sync: embedding %d points", len(points))
			vectors, err := Embed(ctx, s, summaries)
			if err != nil {
				return stats, err
			}
			for i := range points {
				points[i].Vector = vectors[i]
			}
			if err := Upsert(ctx, s, points); err != nil {
				return stats, err
			}
			stats.Points = len(points)
		}
	}

	// Every college must own a point: compare the database ids with the live
	// point ids and delete the ones that no longer exist.
	allIDs, err := collegeIDs(ctx)
	if err == nil {
		stats.Colleges = len(allIDs)
		keep := make(map[string]bool, len(allIDs))
		for _, id := range allIDs {
			keep[PointID(id)] = true
		}
		if existing, err := ScrollIDs(ctx, s); err == nil {
			stale := make([]string, 0)
			live := 0
			for _, pointID := range existing {
				if !keep[pointID] {
					stale = append(stale, pointID)
				} else {
					live++
				}
			}
			if len(stale) > 0 {
				if err := DeletePoints(ctx, s, stale); err == nil {
					stats.Deleted = len(stale)
				}
			}
			// Total = points that were already live + ones this run created.
			created := stats.Points - overlapped(existing, keep)
			if created < 0 {
				created = 0
			}
			stats.Points = live + created
		}
	}

	stats.TookMS = time.Since(started).Milliseconds()
	_ = SaveState(ctx, stats, started, full)
	return stats, nil
}

// overlapped counts how many of the upserted points already existed, so the
// reported total is not inflated on incremental runs.
func overlapped(existing []string, keep map[string]bool) int {
	n := 0
	for _, id := range existing {
		if keep[id] {
			n++
		}
	}
	return n
}

// collegeIDs lists every college id in the database (projection only).
func collegeIDs(ctx context.Context) ([]string, error) {
	cur, err := catalogCollection().Find(ctx, bson.M{}, options.Find().
		SetProjection(bson.M{"_id": 1}))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)

	var docs []map[string]interface{}
	if err := cur.All(ctx, &docs); err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(docs))
	for _, doc := range docs {
		if id := docID(doc["_id"]); id != "" {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

// ScrollIDs lists every point id currently in the collection.
func ScrollIDs(ctx context.Context, s Settings) ([]string, error) {
	var ids []string
	var offset interface{}
	for {
		body := map[string]interface{}{
			"limit":        256,
			"with_payload": false,
			"with_vector":  false,
		}
		if offset != nil {
			body["offset"] = offset
		}
		raw, status, err := s.do(ctx, "POST", "/collections/"+s.Collection+"/points/scroll", body)
		if err != nil || status >= 300 {
			return ids, fmt.Errorf("scroll failed (%d): %v", status, err)
		}
		var parsed struct {
			Result struct {
				Points []struct {
					ID interface{} `json:"id"`
				} `json:"points"`
				NextPageOffset interface{} `json:"next_page_offset"`
			} `json:"result"`
		}
		if err := json.Unmarshal(raw, &parsed); err != nil {
			return ids, err
		}
		for _, p := range parsed.Result.Points {
			if str, ok := p.ID.(string); ok {
				ids = append(ids, str)
			}
		}
		if parsed.Result.NextPageOffset == nil {
			break
		}
		offset = parsed.Result.NextPageOffset
	}
	sort.Strings(ids)
	return ids, nil
}

// foldRankName matches QS ranking names to college_details names the same way
// the survey matcher does (case/accent/punctuation insensitive).
func foldRankName(s string) string {
	s = norm.NFD.String(strings.ToLower(strings.TrimSpace(s)))
	var b strings.Builder
	space := false
	for _, r := range s {
		switch {
		case unicode.Is(unicode.Mn, r):
			continue
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			space = false
		default:
			if !space && b.Len() > 0 {
				b.WriteByte(' ')
				space = true
			}
		}
	}
	folded := strings.TrimSpace(b.String())
	for strings.HasPrefix(folded, "the ") {
		folded = strings.TrimSpace(strings.TrimPrefix(folded, "the "))
	}
	if alias, ok := ragUniversityAliases[folded]; ok {
		return alias
	}
	return folded
}

var ragUniversityAliases = map[string]string{
	"austral university": "universidad austral",
}

func latestQSRankingYear(ctx context.Context) int {
	var meta struct {
		RankingYear int `bson:"ranking_year"`
	}
	if err := config.TruDB.Collection("qs_rankings_meta").
		FindOne(ctx, bson.M{"_id": "latest"}).Decode(&meta); err == nil && meta.RankingYear > 0 {
		return meta.RankingYear
	}
	var row struct {
		RankingYear int `bson:"ranking_year"`
	}
	err := config.QSRankingsCollection.FindOne(ctx, bson.M{},
		options.FindOne().SetSort(bson.D{{Key: "ranking_year", Value: -1}})).Decode(&row)
	if err == nil && row.RankingYear > 0 {
		return row.RankingYear
	}
	return 0
}

func loadLatestQSRanks(ctx context.Context) (map[string]int, int) {
	year := latestQSRankingYear(ctx)
	if year <= 0 {
		return nil, 0
	}
	cur, err := config.QSRankingsCollection.Find(ctx,
		bson.M{"ranking_year": year, "rank_order": bson.M{"$gt": 0}},
		options.Find().SetProjection(bson.M{"name": 1, "rank_order": 1}))
	if err != nil {
		return nil, year
	}
	defer cur.Close(ctx)
	ranks := make(map[string]int, 2048)
	for cur.Next(ctx) {
		var row struct {
			Name      string `bson:"name"`
			RankOrder int    `bson:"rank_order"`
		}
		if cur.Decode(&row) != nil {
			continue
		}
		key := foldRankName(row.Name)
		if key == "" || row.RankOrder <= 0 {
			continue
		}
		if prev, ok := ranks[key]; !ok || row.RankOrder < prev {
			ranks[key] = row.RankOrder
		}
	}
	return ranks, year
}
