package collegesvc

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"

	"gobackend/config"
	"gobackend/services/cache"
	"gobackend/services/ragv2"
	"gobackend/services/storage"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func safeObjectPart(s string) string {
	return strings.NewReplacer("/", "-", "\\", "-").Replace(s)
}

// PublishCollegeDetail projects a completed 12/12 year into college_details.
// It never changes an existing approval_status; new rows are created "pending".
func PublishCollegeDetail(ctx context.Context, slug string, year int) (string, error) {
	var college bson.M
	if err := config.MyCollegesCollection.FindOne(ctx, bson.M{"college_slug": slug}).Decode(&college); err != nil {
		return "", fmt.Errorf("college %s: %w", slug, err)
	}
	name := strings.TrimSpace(fmt.Sprintf("%v", college["college_name"]))
	country := strings.TrimSpace(fmt.Sprintf("%v", college["country"]))
	if name == "" || country == "" {
		return "skipped", nil
	}

	var y bson.M
	if err := config.MyCollegeYearsCollection.FindOne(ctx, bson.M{"college_slug": slug, "year": year}).Decode(&y); err != nil {
		return "skipped", nil
	}
	if fmt.Sprintf("%v", y["status"]) != "done" {
		return "skipped", nil
	}
	secs, _ := y["sections"].(bson.M)
	done := 0
	for _, v := range secs {
		if fmt.Sprintf("%v", v) == "done" {
			done++
		}
	}
	if done < len(MyCollegeSections) {
		return "skipped", nil
	}

	// Pull all 12 sections from the scraper's MinIO mirror. Two key shapes are
	// tried so the engine works whether or not MINIO_PREFIX is configured.
	files := make(map[string]interface{}, len(MyCollegeSections))
	for _, sec := range MyCollegeSections {
		historyKey := ""
		if v, ok := y["history_key"].(string); ok {
			historyKey = v
		}
		raw, key, err := fetchSectionObject(ctx, year, country, name, slug, historyKey, sec)
		if err != nil {
			return "", err
		}
		_ = key
		var m map[string]interface{}
		if err := json.Unmarshal(raw, &m); err != nil {
			return "", fmt.Errorf("invalid json %s: %w", key, err)
		}
		files[sec+".json"] = m
	}

	doc := BuildCollegeDetail(files, name, country)
	doc["college_name"] = name
	// Store the canonical country label so variants (INDIA, Hong Kong SAR,
	// UAE, United States of America, ...) never re-enter college_details.
	// The raw registry country above is still used for section fetching.
	publishedCountry := canonicalCountry(country)
	if isUnknownCountry(publishedCountry) {
		publishedCountry = ""
	}
	doc["country"] = publishedCountry
	doc["slug"] = slug
	doc["files"] = files
	doc["source"] = "scraper"
	doc["published_year"] = year
	doc["updated_at"] = time.Now().UTC()

	var existing bson.M
	err := config.CollegeCollection.FindOne(ctx, bson.M{"college_name": name}).Decode(&existing)
	if err != nil {
		// The registry name can differ from the published name by accents or
		// a country suffix (Åbo Akademi vs Abo Akademi University), so an
		// exact-name miss must not insert a second copy. Try the slug
		// candidates the registry itself uses before inserting.
		candidates := []string{slug, slugifyUniversity(name), slugifyUniversity(name) + "-" + slugifyUniversity(country)}
		seenCand := map[string]bool{}
		for _, cand := range candidates {
			if cand == "" || seenCand[cand] {
				continue
			}
			seenCand[cand] = true
			if ferr := config.CollegeCollection.FindOne(ctx, bson.M{"slug": cand}).Decode(&existing); ferr == nil {
				err = nil
				break
			}
		}
	}
	if err != nil {
		doc["approval_status"] = "pending"
		doc["created_at"] = time.Now().UTC()
		if _, ierr := config.CollegeCollection.InsertOne(ctx, doc); ierr != nil {
			// A concurrent publish (job-sync hook vs the publish worker)
			// inserted the same college first. Refresh that document
			// instead of failing — preserving its approval fields.
			var raced bson.M
			if lerr := config.CollegeCollection.FindOne(ctx, bson.M{"college_name": name}).Decode(&raced); lerr == nil {
				if prev, ok := publishedYear(raced["published_year"]); ok && prev > year {
					return "skipped", nil
				}
				delete(doc, "approval_status")
				delete(doc, "created_at")
				if _, uerr := config.CollegeCollection.UpdateOne(ctx, bson.M{"_id": raced["_id"]}, bson.M{"$set": doc}); uerr != nil {
					return "", uerr
				}
				_, _ = config.MyCollegeYearsCollection.UpdateOne(ctx,
					bson.M{"college_slug": slug, "year": year},
					bson.M{"$set": bson.M{"published_at": time.Now().UTC()}})
				invalidateCollegeCache(name)
				enqueuePublishedRAGV2(ctx, raced["_id"], raced["approval_status"])
				return "refreshed", nil
			}
			return "", ierr
		}
		_, _ = config.MyCollegeYearsCollection.UpdateOne(ctx,
			bson.M{"college_slug": slug, "year": year},
			bson.M{"$set": bson.M{"published_at": time.Now().UTC()}})
		invalidateCollegeCache(name)
		return "inserted", nil
	}
	// Never let an older edition overwrite a newer published snapshot. Without
	// this guard a backfill/retry of 2027 could replace 2028 data on the live
	// college page.
	if prev, ok := publishedYear(existing["published_year"]); ok && prev > year {
		return "skipped", nil
	}
	// Refresh content only. approval_status / approved_at / approved_by are
	// deliberately absent so a re-scrape can never un-approve a live college.
	if _, uerr := config.CollegeCollection.UpdateOne(ctx, bson.M{"_id": existing["_id"]}, bson.M{"$set": doc}); uerr != nil {
		return "", uerr
	}
	_, _ = config.MyCollegeYearsCollection.UpdateOne(ctx,
		bson.M{"college_slug": slug, "year": year},
		bson.M{"$set": bson.M{"published_at": time.Now().UTC()}})
	invalidateCollegeCache(name)
	enqueuePublishedRAGV2(ctx, existing["_id"], existing["approval_status"])
	return "refreshed", nil
}

// enqueuePublishedRAGV2 queues an approved college refresh for incremental Qdrant
// v2 re-indexing. Pending documents are skipped (they have no indexed points yet).
func enqueuePublishedRAGV2(ctx context.Context, docID interface{}, approvalStatus interface{}) {
	status, _ := approvalStatus.(string)
	if !strings.EqualFold(strings.TrimSpace(status), "approved") {
		return
	}
	cid := ragv2.DocIDHex(docID)
	if cid == "" || config.TruDB == nil {
		return
	}
	ectx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if err := ragv2.NewMongoRepo(config.TruDB).EnqueueOutbox(ectx, cid, "upsert"); err != nil {
		log.Printf(" RAG v2 outbox enqueue failed for published college %s: %v", cid, err)
	}
}

// PublishReport summarises a backfill run.
type PublishReport struct {
	Colleges  int      `json:"colleges"`
	Inserted  int      `json:"inserted"`
	Refreshed int      `json:"refreshed"`
	Skipped   int      `json:"skipped"`
	Failed    int      `json:"failed"`
	Errors    []string `json:"errors"`
}

// BackfillCollegeDetails publishes every completed year that is missing (or
// stale) in college_details. Safe to run repeatedly.
func BackfillCollegeDetails() (PublishReport, error) {
	rep := PublishReport{Errors: []string{}}
	if err := initMyColleges(); err != nil {
		return rep, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	cur, err := config.MyCollegeYearsCollection.Find(ctx, bson.M{"status": "done"})
	if err != nil {
		return rep, err
	}
	type row struct {
		Slug string `bson:"college_slug"`
		Year int    `bson:"year"`
	}
	var rows []row
	if err := cur.All(ctx, &rows); err != nil {
		return rep, err
	}
	cur.Close(ctx)
	// Oldest first: the newest completed edition must be the one left in
	// college_details.
	sort.Slice(rows, func(i, j int) bool { return rows[i].Year < rows[j].Year })
	for _, r := range rows {
		rep.Colleges++
		status, perr := PublishCollegeDetail(ctx, r.Slug, r.Year)
		switch {
		case perr != nil:
			rep.Failed++
			if len(rep.Errors) < 50 {
				rep.Errors = append(rep.Errors, fmt.Sprintf("%s %d: %v", r.Slug, r.Year, perr))
			}
		case status == "inserted":
			rep.Inserted++
		case status == "refreshed":
			rep.Refreshed++
		default:
			rep.Skipped++
		}
	}
	return rep, nil
}

// PublishPendingCompleted publishes only done years that have never been
// published (or were completed again after their last publish). The
// automatic publish worker calls this; the admin Publish button still runs
// the full BackfillCollegeDetails refresh.
func PublishPendingCompleted(limit int) (PublishReport, error) {
	rep := PublishReport{Errors: []string{}}
	if err := initMyColleges(); err != nil {
		return rep, err
	}
	if limit <= 0 {
		limit = 50
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	filter := bson.M{
		"status": "done",
		"$or": []bson.M{
			{"published_at": bson.M{"$exists": false}},
			{"published_at": nil},
			{"$expr": bson.M{"$lt": []interface{}{"$published_at", "$completed_at"}}},
		},
	}
	cur, err := config.MyCollegeYearsCollection.Find(ctx, filter,
		options.Find().SetSort(bson.D{{Key: "year", Value: 1}}).SetLimit(int64(limit)))
	if err != nil {
		return rep, err
	}
	type row struct {
		Slug string `bson:"college_slug"`
		Year int    `bson:"year"`
	}
	var rows []row
	if err := cur.All(ctx, &rows); err != nil {
		cur.Close(ctx)
		return rep, err
	}
	cur.Close(ctx)
	for _, r := range rows {
		rep.Colleges++
		status, perr := PublishCollegeDetail(ctx, r.Slug, r.Year)
		switch {
		case perr != nil:
			rep.Failed++
			if len(rep.Errors) < 10 {
				rep.Errors = append(rep.Errors, fmt.Sprintf("%s %d: %v", r.Slug, r.Year, perr))
			}
		case status == "inserted":
			rep.Inserted++
		case status == "refreshed":
			rep.Refreshed++
		default:
			rep.Skipped++
		}
	}
	return rep, nil
}

func fetchSectionObject(ctx context.Context, year int, country, college, slug, historyKey, section string) ([]byte, string, error) {
	rel := fmt.Sprintf("%d/%s/%s/%s.json", year, safeObjectPart(country), safeObjectPart(college), section)
	// storage.Get applies MINIO_PREFIX itself. Try the course-server prefix
	// first (the UI config often omits MINIO_PREFIX), then the bare path for
	// deployments where storage already adds "data".
	const courseDataPrefix = "data"
	candidates := []string{courseDataPrefix + "/" + rel, rel}
	var lastErr error
	for _, key := range candidates {
		obj, err := storage.Get(ctx, key)
		if err != nil {
			lastErr = err
			continue
		}
		raw, rerr := io.ReadAll(obj)
		_ = obj.Close()
		if rerr != nil {
			lastErr = rerr
			continue
		}
		return raw, key, nil
	}
	// The course server now uploads sections to its own MinIO bucket while
	// the engine reads tru-storage, so MinIO alone misses most sections. The
	// same payloads were synced into Mongo history collections
	// (college_section_history / catalog_section_history); publish from
	// there before giving up.
	if raw, hk, herr := fetchSectionFromHistory(ctx, year, country, college, slug, historyKey, section); herr == nil {
		return raw, "mongo-history:" + hk, nil
	} else {
		lastErr = herr
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("object not found")
	}
	return nil, "", fmt.Errorf("minio %s: %w", rel, lastErr)
}

// historySlug mirrors the course server's college-key slugification
// (history_store.go): lowercase, keep Unicode letters/digits, dash-collapse
// everything else.
func historySlug(value string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(value)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			lastDash = false
		} else if !lastDash && b.Len() > 0 {
			b.WriteByte('-')
			lastDash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "unknown"
	}
	return out
}

// fetchSectionFromHistory loads one section payload from the synced history
// collections. Keys tried: the backfilled history_key, keys derived from
// country+name and country+slug, then an exact college_name match.
func fetchSectionFromHistory(ctx context.Context, year int, country, college, slug, historyKey, section string) ([]byte, string, error) {
	colls := []*mongo.Collection{
		config.TruDB.Collection("college_section_history"),
		config.TruDB.Collection("catalog_section_history"),
	}
	keys := make([]string, 0, 4)
	seen := map[string]bool{}
	addKey := func(k string) {
		if k != "" && !seen[k] {
			seen[k] = true
			keys = append(keys, k)
		}
	}
	addKey(historyKey)
	addKey(historySlug(country) + "|" + historySlug(college))
	if slug != "" {
		addKey(historySlug(country) + "|" + historySlug(slug))
	}
	// Country label variants between the registry and the scrape folders.
	for _, variant := range []string{"China", "China (Mainland)", "Turkey", "Türkiye", "Palestine", "Palestinian Territories", "United States", "USA", "United Kingdom", "UK"} {
		if strings.EqualFold(strings.TrimSpace(country), variant) || normalizeCountry(country) == normalizeCountry(variant) {
			addKey(historySlug(variant) + "|" + historySlug(college))
			if slug != "" {
				addKey(historySlug(variant) + "|" + historySlug(slug))
			}
		}
	}

	decode := func(coll *mongo.Collection, filter bson.M) ([]byte, string, error) {
		var doc struct {
			Data       interface{} `bson:"data"`
			CollegeKey string      `bson:"college_key"`
		}
		if err := coll.FindOne(ctx, filter).Decode(&doc); err != nil {
			return nil, "", err
		}
		if doc.Data == nil {
			return nil, "", fmt.Errorf("empty section data")
		}
		if s, ok := doc.Data.(string); ok {
			return []byte(s), doc.CollegeKey, nil
		}
		// BSON documents decode into primitive.D (a slice), which marshals to
		// a JSON array; PublishCollegeDetail expects each section file to be a
		// JSON object. Normalise D/M/A into plain maps/slices first.
		raw, err := json.Marshal(normalizeBSONValue(doc.Data))
		if err != nil {
			return nil, "", err
		}
		return raw, doc.CollegeKey, nil
	}

	// Pass 1: live (verified) sections only. Pass 2: any status — a handful
	// of colleges have real payloads under a "deleted" tombstone (their disk
	// files were skipped by disk-to-mongo because the tombstone existed), and
	// publishing that payload as "pending" is still better than dropping the
	// college. Approval stays a manual admin action either way.
	for pass := 0; pass < 2; pass++ {
		liveOnly := pass == 0
		withExtra := func(f bson.M) bson.M {
			if !liveOnly {
				return f
			}
			out := bson.M{}
			for k, v := range f {
				out[k] = v
			}
			out["$and"] = []bson.M{{"status": bson.M{"$ne": "deleted"}}}
			return out
		}
		for _, k := range keys {
			for _, coll := range colls {
				filter := withExtra(bson.M{"college_key": k, "year": year, "section": section})
				if raw, hk, err := decode(coll, filter); err == nil {
					return raw, hk, nil
				}
			}
		}
		// Exact (case-insensitive) college_name for this year/section.
		nameRx := bson.M{"$regex": "^" + regexp.QuoteMeta(strings.TrimSpace(college)) + "$", "$options": "i"}
		for _, coll := range colls {
			filter := withExtra(bson.M{"year": year, "section": section, "college_name": nameRx})
			if raw, hk, err := decode(coll, filter); err == nil {
				return raw, hk, nil
			}
		}
		// Folded-key scan: the catalog collection keys colleges by their
		// accented scrape-folder names ("finland|åbo-akademi-university")
		// while the profile collection uses ASCII ("finland|abo-akademi-…"),
		// so exact keys and names miss. Scan this section's keys (projection
		// only, no payloads) and match on diacritic-folded slug or name.
		slugFold := foldHistorySlug(slug)
		nameFold := normalizeCollegeName(foldDiacritics(college))
		countryFold := normalizeCountry(country)
		var candidates []string
		seenCand := map[string]bool{}
		for _, coll := range colls {
			cur, err := coll.Find(ctx, withExtra(bson.M{"year": year, "section": section}),
				options.Find().SetProjection(bson.M{"college_key": 1, "college_name": 1, "country": 1}))
			if err != nil {
				continue
			}
			for cur.Next(ctx) {
				var light struct {
					CollegeKey  string `bson:"college_key"`
					CollegeName string `bson:"college_name"`
					Country     string `bson:"country"`
				}
				if err := cur.Decode(&light); err != nil {
					continue
				}
				parts := strings.Split(light.CollegeKey, "|")
				keySlugFold := foldHistorySlug(parts[len(parts)-1])
				nameHit := slugFold != "" && keySlugFold == slugFold
				if !nameHit && light.CollegeName != "" {
					nameHit = normalizeCollegeName(foldDiacritics(light.CollegeName)) == nameFold &&
						normalizeCountry(light.Country) == countryFold
				}
				if nameHit && !seenCand[light.CollegeKey] {
					seenCand[light.CollegeKey] = true
					candidates = append(candidates, light.CollegeKey)
				}
			}
			_ = cur.Close(ctx)
		}
		for _, k := range candidates {
			for _, coll := range colls {
				filter := withExtra(bson.M{"college_key": k, "year": year, "section": section})
				if raw, hk, err := decode(coll, filter); err == nil {
					return raw, hk, nil
				}
			}
		}
	}
	return nil, "", fmt.Errorf("no history section %s for %s (%s)", section, college, country)
}

// foldHistorySlug folds a history key's slug part (and registry slugs) to
// lowercase ASCII dashes for comparison across accented/ascii key variants.
func foldHistorySlug(s string) string {
	folded := strings.ToLower(foldDiacritics(s))
	var b strings.Builder
	lastDash := false
	for _, r := range folded {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastDash = false
		} else if !lastDash && b.Len() > 0 {
			b.WriteByte('-')
			lastDash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

// normalizeBSONValue converts driver BSON containers (primitive.D/M/A) into
// plain Go maps/slices so encoding/json produces the same shapes as the
// original section files.
func normalizeBSONValue(v interface{}) interface{} {
	switch x := v.(type) {
	case primitive.D:
		out := make(map[string]interface{}, len(x))
		for _, e := range x {
			out[e.Key] = normalizeBSONValue(e.Value)
		}
		return out
	case primitive.M:
		out := make(map[string]interface{}, len(x))
		for k, val := range x {
			out[k] = normalizeBSONValue(val)
		}
		return out
	case primitive.A:
		out := make([]interface{}, len(x))
		for i, val := range x {
			out[i] = normalizeBSONValue(val)
		}
		return out
	case []interface{}:
		out := make([]interface{}, len(x))
		for i, val := range x {
			out[i] = normalizeBSONValue(val)
		}
		return out
	case map[string]interface{}:
		out := make(map[string]interface{}, len(x))
		for k, val := range x {
			out[k] = normalizeBSONValue(val)
		}
		return out
	default:
		return v
	}
}

// publishedYear coerces the stored published_year (int/int32/int64/float64).
func publishedYear(v interface{}) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int32:
		return int(n), true
	case int64:
		return int(n), true
	case float64:
		return int(n), true
	}
	return 0, false
}

// invalidateCollegeCache drops the public Redis copy after a publish so the
// next stats request rehydrates from the refreshed college_details document.
func invalidateCollegeCache(collegeName string) {
	if strings.TrimSpace(collegeName) == "" {
		return
	}
	if err := cache.NewRedisService().DeleteCollegeFromRedis(collegeName); err != nil {
		log.Printf(" [PUBLISH] cache invalidation failed for %s: %v", collegeName, err)
	}
}
