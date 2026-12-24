// Package findfit builds and maintains the canonical Find Your Fit catalog.
//
// The source of truth is my_colleges (a registry whose count changes every
// year) plus the current QS edition (qs_rankings stores every year; only the
// latest ranking_year is used). college_details is merged in for curated rows
// that have admissions/programme data. The output is a full snapshot, so both
// additions and deletions are reflected.
package findfit

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"gobackend/config"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"golang.org/x/text/unicode/norm"
)

// Stats reports what one catalog build produced.
type Stats struct {
	Total      int       `json:"total"`
	Ranked     int       `json:"ranked"`
	Curated    int       `json:"curated"`
	Unranked   int       `json:"unranked"`
	QSYear     int       `json:"qs_year"`
	QSRows     int       `json:"qs_rows"`
	SourceRows int       `json:"source_rows"`
	BuiltAt    time.Time `json:"built_at"`
}

// Build rebuilds findfit_colleges from the current my_colleges registry and
// the latest QS edition. It is a full snapshot: colleges removed from
// my_colleges disappear, and next year's QS rows replace this year's ranks.
// requiredSections is the complete Find Your Fit college record. A college
// with a QS rank but a missing/deleted section is not eligible for the survey.
var requiredSections = []string{
	"overview", "rankings", "ug", "pg", "phd", "admissions",
	"departments", "fees", "placements", "scholarships", "campus", "student_statistics",
}

func Build(ctx context.Context) (Stats, error) {
	year := latestQSYear(ctx)
	if year == 0 {
		return Stats{}, fmt.Errorf("no QS ranking year found")
	}
	qsByKey, qsByFoldCountry := loadQS(ctx, year)
	log.Printf("loaded %d QS %d rows", len(qsByKey), year)

	deleted, err := loadDeletedSections(ctx)
	if err != nil {
		return Stats{}, fmt.Errorf("load deleted sections: %w", err)
	}

	tmp, err := beginCatalog(ctx)
	if err != nil {
		return Stats{}, fmt.Errorf("begin catalog build: %w", err)
	}

	// Stream approved colleges one document at a time and insert in batches.
	// The previous implementation decoded every approved college_details
	// document into memory (cur.All plus a copied targets slice). With 1432
	// approved colleges that peaked above the backend pod's 1Gi memory limit
	// and OOM-killed the pod on every restart (CrashLoopBackOff), taking the
	// whole API down. Streaming keeps memory bounded by one batch regardless
	// of catalog size, so the build scales with the number of colleges.
	now := time.Now().UTC()
	const batchSize = 100
	batch := make([]interface{}, 0, batchSize)
	approvedCount := 0
	total := 0
	ranked := 0
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		if _, err := tmp.InsertMany(ctx, batch); err != nil {
			return err
		}
		batch = make([]interface{}, 0, batchSize)
		return nil
	}

	cur, err := config.CollegeCollection.Find(ctx, bson.M{"approval_status": "approved"})
	if err != nil {
		return Stats{}, fmt.Errorf("load approved colleges: %w", err)
	}
	defer cur.Close(ctx)
	for cur.Next(ctx) {
		var raw map[string]interface{}
		if err := cur.Decode(&raw); err != nil {
			return Stats{}, fmt.Errorf("decode approved college: %w", err)
		}
		approvedCount++
		if !eligibleCollege(raw, deleted) {
			continue
		}
		doc, isRanked, keep := transformFindFitDoc(raw, qsByKey, qsByFoldCountry, now)
		if !keep {
			continue
		}
		batch = append(batch, doc)
		total++
		if isRanked {
			ranked++
		}
		if len(batch) >= batchSize {
			if err := flush(); err != nil {
				return Stats{}, fmt.Errorf("insert catalog batch: %w", err)
			}
		}
	}
	if err := cur.Err(); err != nil {
		return Stats{}, fmt.Errorf("iterate approved colleges: %w", err)
	}
	if err := flush(); err != nil {
		return Stats{}, fmt.Errorf("insert catalog batch: %w", err)
	}
	log.Printf("approved colleges=%d, eligible with all 12 approved sections=%d", approvedCount, total)

	if err := finishCatalog(ctx, tmp); err != nil {
		return Stats{}, fmt.Errorf("finish catalog: %w", err)
	}
	// If the streamed build inserted nothing, the renamed catalog is empty;
	// that only happens when no approved college is eligible, which callers
	// already surface via stats.Total.

	stats := Stats{
		Total: total, Ranked: ranked, Curated: total,
		Unranked: total - ranked, QSYear: year,
		QSRows: len(qsByKey), SourceRows: approvedCount, BuiltAt: now,
	}
	if err := writeMeta(ctx, stats); err != nil {
		return stats, err
	}
	_, _ = config.TruDB.Collection("rag_state").DeleteOne(ctx, bson.M{"_id": "colleges"})
	log.Printf("findfit_colleges built: %d eligible rows (%d QS-ranked, %d unranked), QS year %d",
		stats.Total, stats.Ranked, stats.Unranked, year)
	return stats, nil
}

// transformFindFitDoc converts one approved college_details document into a
// findfit_colleges row in place. The map is freshly decoded per cursor row,
// so mutating it directly is safe and avoids copying the full document set.
func transformFindFitDoc(cur map[string]interface{}, qsByKey, qsByFoldCountry map[string]map[string]interface{}, now time.Time) (map[string]interface{}, bool, bool) {
	name := text(cur["college_name"])
	if name == "" {
		return nil, false, false
	}
	country := normalizeCountry(text(cur["country"]))
	slug := text(cur["slug"])
	if slug == "" {
		slug = text(cur["college_slug"])
	}
	qsKey := text(cur["qs_key"])
	qs := qsByKey[qsKey]
	if qs == nil {
		qs = qsByFoldCountry[fold(name)+"|"+strings.ToLower(country)]
	}
	if qsKey == "" && qs != nil {
		qsKey = text(qs["key"])
	}

	doc := cur
	doc["_id"] = objectID(idString(cur["_id"]))
	doc["college_name"] = name
	doc["country"] = country
	doc["college_slug"] = slug
	doc["approval_status"] = "approved"
	doc["source"] = "college_details"
	doc["has_details"] = true
	doc["updated_at"] = now
	if qsKey != "" {
		doc["qs_key"] = qsKey
	}
	if qs != nil {
		doc["qs_year"] = intnum(qs["ranking_year"])
		doc["qs_rank_order"] = intnum(qs["rank_order"])
		doc["location"] = text(qs["location"])
		doc["logo_path"] = text(qs["logo_path"])
		doc["logo_url"] = text(qs["logo_url"])
		if list := stringsOf(qs["disciplines"]); len(list) > 0 {
			doc["disciplines"] = list
		}
		if list := stringsOf(qs["formats"]); len(list) > 0 {
			doc["formats"] = list
		}
		if list := stringsOf(qs["degrees"]); len(list) > 0 {
			doc["degrees"] = list
		}
		rankings := asMap(doc["rankings"])
		if rankings == nil {
			rankings = map[string]interface{}{}
		}
		rankings["qs_world_rank"] = text(qs["rank"])
		rankings["qs_world"] = text(qs["rank"])
		rankings["qs_year"] = intnum(qs["ranking_year"])
		rankings["qs_score"] = text(qs["score"])
		doc["rankings"] = rankings
	}
	return doc, intnum(doc["qs_rank_order"]) > 0, true
}

func eligibleCollege(doc map[string]interface{}, deleted map[string]map[string]bool) bool {
	slug := text(doc["slug"])
	if slug == "" {
		slug = text(doc["college_slug"])
	}
	if slug == "" || !hasAllSections(doc) {
		return false
	}
	for _, section := range requiredSections {
		if deleted[slug][section] {
			return false
		}
	}
	return true
}

func loadDeletedSections(ctx context.Context) (map[string]map[string]bool, error) {
	deleted := map[string]map[string]bool{}
	hcur, err := config.TruDB.Collection("catalog_section_history").
		Find(ctx, bson.M{"status": "deleted"})
	if err != nil {
		return nil, err
	}
	defer hcur.Close(ctx)
	for hcur.Next(ctx) {
		var row struct {
			CollegeSlug string `bson:"college_slug"`
			Section     string `bson:"section"`
		}
		if hcur.Decode(&row) != nil || row.CollegeSlug == "" || row.Section == "" {
			continue
		}
		if deleted[row.CollegeSlug] == nil {
			deleted[row.CollegeSlug] = map[string]bool{}
		}
		deleted[row.CollegeSlug][row.Section] = true
	}
	return deleted, hcur.Err()
}

func hasAllSections(doc map[string]interface{}) bool {
	files := asMap(doc["files"])
	if files == nil {
		return false
	}
	for _, section := range requiredSections {
		if files[section+".json"] == nil && files[section] == nil {
			return false
		}
	}
	return true
}

func latestQSYear(ctx context.Context) int {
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
	if err == nil {
		return row.RankingYear
	}
	return 0
}

func loadQS(ctx context.Context, year int) (map[string]map[string]interface{}, map[string]map[string]interface{}) {
	byKey := map[string]map[string]interface{}{}
	byFoldCountry := map[string]map[string]interface{}{}
	cur, err := config.QSRankingsCollection.Find(ctx, bson.M{"ranking_year": year})
	if err != nil {
		log.Fatalf("load qs_rankings: %v", err)
	}
	defer cur.Close(ctx)
	for cur.Next(ctx) {
		var row map[string]interface{}
		if err := cur.Decode(&row); err != nil {
			continue
		}
		key := text(row["key"])
		if key != "" {
			byKey[key] = row
		}
		f := fold(text(row["name"]))
		if f == "" {
			continue
		}
		key2 := f + "|" + strings.ToLower(normalizeCountry(text(row["country"])))
		if prev, ok := byFoldCountry[key2]; !ok || intnum(row["rank_order"]) < intnum(prev["rank_order"]) {
			byFoldCountry[key2] = row
		}
	}
	return byKey, byFoldCountry
}

func loadCurated(ctx context.Context) []map[string]interface{} {
	cur, err := config.CollegeCollection.Find(ctx, bson.M{})
	if err != nil {
		log.Fatalf("load college_details: %v", err)
	}
	defer cur.Close(ctx)
	var docs []map[string]interface{}
	if err := cur.All(ctx, &docs); err != nil {
		log.Fatalf("decode college_details: %v", err)
	}
	return docs
}

func loadMyColleges(ctx context.Context) ([]map[string]interface{}, error) {
	cur, err := config.MyCollegesCollection.Find(ctx, bson.M{"status": "active"})
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var docs []map[string]interface{}
	if err := cur.All(ctx, &docs); err != nil {
		return nil, err
	}
	return docs, nil
}

func beginCatalog(ctx context.Context) (*mongo.Collection, error) {
	// Build into a side collection, then swap it in. Dropping the live catalog
	// in place would make Find Your Fit return an empty page during the rebuild.
	tmpName := "findfit_colleges_build"
	tmp := config.TruDB.Collection(tmpName)
	if err := tmp.Drop(ctx); err != nil {
		return nil, err
	}
	return tmp, nil
}

func finishCatalog(ctx context.Context, tmp *mongo.Collection) error {
	tmpName := "findfit_colleges_build"
	if err := ensureIndexesOn(ctx, tmp); err != nil {
		return err
	}
	// renameCollection is an admin-database command even when both collections
	// live in tru-main.
	cmd := bson.D{
		{Key: "renameCollection", Value: config.TruDB.Name() + "." + tmpName},
		{Key: "to", Value: config.TruDB.Name() + ".findfit_colleges"},
		{Key: "dropTarget", Value: true},
	}
	return config.Client.Database("admin").RunCommand(ctx, cmd).Err()
}

func ensureIndexesOn(ctx context.Context, coll *mongo.Collection) error {
	models := []mongo.IndexModel{
		{Keys: bson.D{{Key: "college_name", Value: 1}}, Options: options.Index().SetCollation(&options.Collation{Locale: "en", Strength: 2})},
		{Keys: bson.D{{Key: "country", Value: 1}, {Key: "qs_rank_order", Value: 1}}, Options: options.Index().SetName("findfit_country_rank")},
		{Keys: bson.D{{Key: "qs_rank_order", Value: 1}}, Options: options.Index().SetName("findfit_qs_rank")},
		{Keys: bson.D{{Key: "college_slug", Value: 1}}, Options: options.Index().SetUnique(true).SetSparse(true).SetName("findfit_slug")},
		{Keys: bson.D{{Key: "qs_key", Value: 1}}, Options: options.Index().SetSparse(true).SetName("findfit_qs_key")},
		{Keys: bson.D{{Key: "disciplines", Value: 1}}, Options: options.Index().SetName("findfit_disciplines")},
	}
	_, err := coll.Indexes().CreateMany(ctx, models)
	return err
}

func countWhere(docs []interface{}, fn func(map[string]interface{}) bool) int {
	n := 0
	for _, v := range docs {
		if d, ok := v.(map[string]interface{}); ok && fn(d) {
			n++
		}
	}
	return n
}

func copyMap(src map[string]interface{}) map[string]interface{} {
	out := make(map[string]interface{}, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}

func asMap(v interface{}) map[string]interface{} {
	switch m := v.(type) {
	case map[string]interface{}:
		return m
	case primitive.M:
		return map[string]interface{}(m)
	}
	return nil
}

func text(v interface{}) string {
	s, _ := v.(string)
	return strings.TrimSpace(s)
}

func intnum(v interface{}) int {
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
		var out int
		for _, r := range n {
			if r < '0' || r > '9' {
				if out > 0 {
					break
				}
				continue
			}
			out = out*10 + int(r-'0')
		}
		return out
	}
	return 0
}

func stringsOf(v interface{}) []string {
	switch list := v.(type) {
	case []string:
		return list
	case primitive.A:
		out := make([]string, 0, len(list))
		for _, item := range list {
			if s := text(item); s != "" {
				out = append(out, s)
			}
		}
		return out
	case []interface{}:
		out := make([]string, 0, len(list))
		for _, item := range list {
			if s := text(item); s != "" {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

func idString(v interface{}) string {
	switch id := v.(type) {
	case string:
		return id
	case primitive.ObjectID:
		return id.Hex()
	}
	return ""
}

func objectID(id string) interface{} {
	if oid, err := primitive.ObjectIDFromHex(id); err == nil {
		return oid
	}
	return id
}

func normalizeCountry(country string) string {
	c := strings.TrimSpace(country)
	switch strings.ToLower(c) {
	case "united states of america", "usa", "us", "u.s.", "u.s.a.":
		return "United States"
	case "china (mainland)", "china mainland", "mainland china":
		return "China"
	case "uk", "great britain", "england", "britain", "united kingdom of great britain and northern ireland":
		return "United Kingdom"
	case "uae", "u.a.e.", "emirates":
		return "United Arab Emirates"
	case "south korea", "korea":
		return "South Korea"
	}
	return c
}

func fold(s string) string {
	s = norm.NFD.String(strings.ToLower(strings.TrimSpace(s)))
	var b strings.Builder
	space := false
	for _, r := range s {
		switch {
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
	out := strings.TrimSpace(b.String())
	for strings.HasPrefix(out, "the ") {
		out = strings.TrimSpace(strings.TrimPrefix(out, "the "))
	}
	if out == "austral university" {
		return "universidad austral"
	}
	return out
}

const metaID = "catalog"

type catalogMeta struct {
	ID         string    `bson:"_id"`
	QSYear     int       `bson:"qs_year"`
	QSRows     int       `bson:"qs_rows"`
	SourceRows int       `bson:"source_rows"`
	TargetRows int       `bson:"target_rows"`
	Ranked     int       `bson:"ranked"`
	Curated    int       `bson:"curated"`
	BuiltAt    time.Time `bson:"built_at"`
}

func writeMeta(ctx context.Context, stats Stats) error {
	_, err := config.TruDB.Collection("findfit_meta").UpdateOne(ctx,
		bson.M{"_id": metaID},
		bson.M{"$set": bson.M{
			"qs_year":     stats.QSYear,
			"qs_rows":     stats.QSRows,
			"source_rows": stats.SourceRows,
			"target_rows": stats.Total,
			"ranked":      stats.Ranked,
			"curated":     stats.Curated,
			"built_at":    stats.BuiltAt,
		}},
		options.Update().SetUpsert(true))
	return err
}

// NeedsRebuild reports whether the catalog is stale because the registry count
// changed, a new QS edition was imported, or the catalog itself was edited.
func NeedsRebuild(ctx context.Context) (bool, string, error) {
	var meta catalogMeta
	err := config.TruDB.Collection("findfit_meta").FindOne(ctx, bson.M{"_id": metaID}).Decode(&meta)
	if err == mongo.ErrNoDocuments {
		return true, "catalog meta is missing", nil
	}
	if err != nil {
		return false, "", err
	}
	year := latestQSYear(ctx)
	if year == 0 {
		return false, "", fmt.Errorf("no QS ranking year found")
	}
	if meta.QSYear != year {
		return true, fmt.Sprintf("QS year changed %d -> %d", meta.QSYear, year), nil
	}
	qsRows, err := config.QSRankingsCollection.CountDocuments(ctx, bson.M{"ranking_year": year})
	if err != nil {
		return false, "", err
	}
	if int(qsRows) != meta.QSRows {
		return true, fmt.Sprintf("QS %d row count changed %d -> %d", year, meta.QSRows, qsRows), nil
	}
	sourceRows, err := config.CollegeCollection.CountDocuments(ctx, bson.M{"approval_status": "approved"})
	if err != nil {
		return false, "", err
	}
	if int(sourceRows) != meta.SourceRows {
		return true, fmt.Sprintf("approved college count changed %d -> %d", meta.SourceRows, sourceRows), nil
	}
	targetRows, err := config.FindFitCollection.CountDocuments(ctx, bson.M{})
	if err != nil {
		return false, "", err
	}
	if int(targetRows) != meta.TargetRows {
		return true, fmt.Sprintf("catalog row count changed %d -> %d", meta.TargetRows, targetRows), nil
	}
	return false, "", nil
}

// BuildIfStale rebuilds only when the registry or QS edition changed.
func BuildIfStale(ctx context.Context) (Stats, bool, error) {
	stale, reason, err := NeedsRebuild(ctx)
	if err != nil {
		return Stats{}, false, err
	}
	if !stale {
		return Stats{}, false, nil
	}
	log.Printf("findfit catalog rebuild: %s", reason)
	stats, err := Build(ctx)
	if err != nil {
		return stats, false, err
	}
	return stats, true, nil
}

// StartWatcher checks for a new QS edition or a registry count change on an
// interval. The default is six hours; yearly QS imports therefore take effect
// without a deploy.
func StartWatcher(ctx context.Context) {
	interval := 6 * time.Hour
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			stats, rebuilt, err := BuildIfStale(ctx)
			if err != nil {
				log.Printf("findfit catalog refresh failed: %v", err)
				continue
			}
			if rebuilt {
				log.Printf("findfit catalog refreshed: %d rows (%d ranked), QS %d", stats.Total, stats.Ranked, stats.QSYear)
			}
		}
	}
}
