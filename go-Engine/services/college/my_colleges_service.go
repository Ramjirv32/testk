package collegesvc

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"gobackend/config"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

var MyCollegeSections = []string{
	"overview", "admissions", "campus", "fees", "placements", "rankings", "student_statistics",
	"ug", "pg", "phd", "scholarships", "departments",
}

var myCollegeInit sync.Once

func initMyColleges() error {
	var err error
	myCollegeInit.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_, err = config.MyCollegesCollection.Indexes().CreateMany(ctx, []mongo.IndexModel{
			{Keys: bson.D{{Key: "college_slug", Value: 1}}, Options: options.Index().SetUnique(true).SetName("uniq_my_college_slug")},
			{Keys: bson.D{{Key: "country", Value: 1}, {Key: "college_name", Value: 1}}, Options: options.Index().SetName("my_college_country_name")},
			{Keys: bson.D{{Key: "country", Value: 1}, {Key: "latest_completed_year", Value: -1}}, Options: options.Index().SetName("my_college_country_year")},
		})
		if err != nil {
			return
		}
		_, err = config.MyCollegeYearsCollection.Indexes().CreateMany(ctx, []mongo.IndexModel{
			{Keys: bson.D{{Key: "college_id", Value: 1}, {Key: "year", Value: 1}}, Options: options.Index().SetUnique(true).SetName("uniq_my_college_year")},
			{Keys: bson.D{{Key: "year", Value: 1}, {Key: "status", Value: 1}}, Options: options.Index().SetName("my_college_year_status")},
			// ListMyColleges joins years by college_slug, so without this index
			// every row scans the whole collection (12s lists once thousands
			// of year rows exist).
			{Keys: bson.D{{Key: "college_slug", Value: 1}, {Key: "year", Value: 1}}, Options: options.Index().SetName("my_college_slug_year")},
		})
		if err != nil {
			return
		}
		_, err = config.ScrapeJobsCollection.Indexes().CreateMany(ctx, []mongo.IndexModel{
			{Keys: bson.D{{Key: "job_id", Value: 1}}, Options: options.Index().SetUnique(true).SetName("uniq_scrape_job")},
			{Keys: bson.D{{Key: "college_id", Value: 1}, {Key: "year", Value: 1}}, Options: options.Index().SetName("job_college_year")},
			{Keys: bson.D{{Key: "status", Value: 1}, {Key: "created_at", Value: -1}}, Options: options.Index().SetName("job_status_created")},
		})
		if err != nil {
			return
		}
		_, err = config.MyCollegeSchedulesCollection.Indexes().CreateMany(ctx, []mongo.IndexModel{
			{Keys: bson.D{{Key: "college_id", Value: 1}}, Options: options.Index().SetUnique(true).SetName("uniq_my_college_schedule")},
			{Keys: bson.D{{Key: "enabled", Value: 1}, {Key: "next_run_at", Value: 1}}, Options: options.Index().SetName("schedule_due")},
			{Keys: bson.D{{Key: "college_slug", Value: 1}}, Options: options.Index().SetName("my_college_schedule_slug")},
		})
	})
	return err
}

var (
	myCollegeCutoffMu sync.RWMutex
	myCollegeCutoff   = ""
)

// cutoffValue returns the configured MM-DD edition switch date.
func cutoffValue() string {
	myCollegeCutoffMu.RLock()
	v := myCollegeCutoff
	myCollegeCutoffMu.RUnlock()
	if v != "" {
		return v
	}
	if env := strings.TrimSpace(os.Getenv("MY_COLLEGE_CUTOFF")); env != "" {
		return env
	}
	return "07-07"
}

func editionYear(now time.Time) int {
	cutoff := cutoffValue()
	if now.Format("01-02") >= cutoff {
		return now.Year() + 1
	}
	return now.Year()
}

// LoadMyCollegeSettings restores the saved cutoff from MongoDB (env fallback).
func LoadMyCollegeSettings() {
	if err := initMyColleges(); err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var doc bson.M
	if err := config.MyCollegeSchedulesCollection.Database().Collection("my_college_settings").
		FindOne(ctx, bson.M{"key": "edition"}).Decode(&doc); err == nil {
		if v, ok := doc["cutoff"].(string); ok && strings.TrimSpace(v) != "" {
			myCollegeCutoffMu.Lock()
			myCollegeCutoff = strings.TrimSpace(v)
			myCollegeCutoffMu.Unlock()
		}
	}
}

// GetMyCollegeSettings describes the current edition rule.
func GetMyCollegeSettings() bson.M {
	now := time.Now()
	// The course server's target year is what section scrapes actually use;
	// editionYear is only the QS edition switch fallback. Reporting editionYear
	// here made the page say "Target now: 2027" while the table header and the
	// scraper were on 2028.
	target := MyCollegeTargetYear()
	return bson.M{
		"cutoff":      cutoffValue(),
		"target_year": target,
		"today":       now.Format("2006-01-02"),
		"rule":        fmt.Sprintf("before %s -> %d, on/after -> %d", cutoffValue(), target-1, target),
	}
}

// SetMyCollegeCutoff persists a new MM-DD switch date.
func SetMyCollegeCutoff(cutoff string) error {
	cutoff = strings.TrimSpace(cutoff)
	if len(cutoff) != 5 || cutoff[2] != '-' {
		return fmt.Errorf("cutoff must be MM-DD")
	}
	if _, err := time.Parse("01-02", cutoff); err != nil {
		return fmt.Errorf("cutoff must be a valid MM-DD date")
	}
	if err := initMyColleges(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, err := config.MyCollegeSchedulesCollection.Database().Collection("my_college_settings").
		UpdateOne(ctx, bson.M{"key": "edition"},
			bson.M{"$set": bson.M{"key": "edition", "cutoff": cutoff, "updated_at": time.Now().UTC()}},
			options.Update().SetUpsert(true))
	if err != nil {
		return err
	}
	myCollegeCutoffMu.Lock()
	myCollegeCutoff = cutoff
	myCollegeCutoffMu.Unlock()
	return nil
}

func uniqueMyCollegeSlug(ctx context.Context, name, country string) (string, error) {
	base := slugifyUniversity(name)
	if base == "" {
		base = "college"
	}
	candidates := []string{base, base + "-" + slugifyUniversity(country)}
	for i := 2; i < 1000; i++ {
		candidates = append(candidates, fmt.Sprintf("%s-%d", base+"-"+slugifyUniversity(country), i))
	}
	for _, candidate := range candidates {
		var existing bson.M
		err := config.MyCollegesCollection.FindOne(ctx, bson.M{"college_slug": candidate}).Decode(&existing)
		if err == nil {
			if fmt.Sprintf("%v", existing["college_name"]) == name && fmt.Sprintf("%v", existing["country"]) == country {
				return candidate, nil
			}
			continue
		}
		return candidate, nil
	}
	return base + "-" + fmt.Sprintf("%d", time.Now().UnixNano()), nil
}

var (
	targetYearMu     sync.RWMutex
	targetYearCache  int
	targetYearCached time.Time

	courseTargetMu     sync.RWMutex
	courseTargetCache  int
	courseTargetCached time.Time
)

// courseRawTargetYear returns the course server's configured target year
// (e.g. 2028) regardless of whether its yearly update window is open yet.
// Returns 0 when the course server is unreachable.
func courseRawTargetYear() int {
	courseTargetMu.RLock()
	if courseTargetCache > 0 && time.Since(courseTargetCached) < 5*time.Minute {
		v := courseTargetCache
		courseTargetMu.RUnlock()
		return v
	}
	courseTargetMu.RUnlock()

	base := strings.TrimRight(os.Getenv("SCRAPER_URL"), "/")
	if base == "" {
		base = "http://localhost:5600"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	target := 0
	if req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/health", nil); err == nil {
		if res, err := http.DefaultClient.Do(req); err == nil {
			defer res.Body.Close()
			var payload struct {
				TargetYear int `json:"target_year"`
			}
			if res.StatusCode == http.StatusOK && json.NewDecoder(res.Body).Decode(&payload) == nil {
				target = payload.TargetYear
			}
		}
	}
	if target > 0 {
		courseTargetMu.Lock()
		courseTargetCache = target
		courseTargetCached = time.Now()
		courseTargetMu.Unlock()
	}
	return target
}

// MyCollegeTargetYear uses the course-search update_meta target year so the
// admin dashboard, manual runs and the annual schedule all agree with the
// scraper. Falls back to the local edition rule if the service is unreachable.
func MyCollegeTargetYear() int {
	targetYearMu.RLock()
	if targetYearCache > 0 && time.Since(targetYearCached) < 5*time.Minute {
		v := targetYearCache
		targetYearMu.RUnlock()
		return v
	}
	targetYearMu.RUnlock()

	// Fetch outside the lock: holding the mutex across the course-server
	// health call made every concurrent admin request queue behind one slow
	// (or hanging) fetch. Duplicate concurrent fetches are harmless.
	target := 0
	base := strings.TrimRight(os.Getenv("SCRAPER_URL"), "/")
	if base == "" {
		base = "http://localhost:5600"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/health", nil); err == nil {
		if res, err := http.DefaultClient.Do(req); err == nil {
			defer res.Body.Close()
			var payload struct {
				TargetYear      int    `json:"target_year"`
				SourceYear      int    `json:"source_year"`
				UpdateStartDate string `json:"update_start_date"`
			}
			if res.StatusCode == http.StatusOK && json.NewDecoder(res.Body).Decode(&payload) == nil && payload.TargetYear > 0 {
				target = payload.TargetYear
				// The course server reports its future target year (2028) at
				// all times; the yearly update window only opens on
				// update_start_date. Before that, scrapes still build the
				// source edition (2027).
				if payload.SourceYear > 0 && payload.UpdateStartDate != "" {
					if start, err := time.Parse("2006-01-02", payload.UpdateStartDate); err == nil && time.Now().Before(start) {
						target = payload.SourceYear
					}
				}
			}
		}
	}
	if target <= 0 {
		// Fallback when the course server is unreachable: the local edition
		// rule. Never call MyCollegeTargetYear() recursively here.
		target = editionYear(time.Now())
	}
	targetYearMu.Lock()
	targetYearCache = target
	targetYearCached = time.Now()
	targetYearMu.Unlock()
	return target
}

func myCollegeJSONPath() string {
	if p := strings.TrimSpace(os.Getenv("MY_COLLEGES_JSON")); p != "" {
		return p
	}
	return "../../university_xlsx_all.json"
}

// ImportMyColleges seeds my_colleges from the Excel-extracted JSON.
func ImportMyColleges() (int, error) {
	if err := initMyColleges(); err != nil {
		return 0, err
	}
	raw, err := os.ReadFile(myCollegeJSONPath())
	if err != nil {
		return 0, fmt.Errorf("read my colleges JSON: %w", err)
	}
	var byCountry map[string][]struct {
		UniversityID int    `json:"university_id"`
		University   string `json:"university"`
		Country      string `json:"country"`
	}
	if err := json.Unmarshal(raw, &byCountry); err != nil {
		return 0, fmt.Errorf("parse my colleges JSON: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	count := 0
	for country, rows := range byCountry {
		for _, row := range rows {
			name := strings.TrimSpace(row.University)
			if name == "" {
				continue
			}
			c := strings.TrimSpace(row.Country)
			if c == "" {
				c = country
			}
			slug, slugErr := uniqueMyCollegeSlug(ctx, name, c)
			if slugErr != nil {
				return count, slugErr
			}
			doc := bson.M{
				"college_name": name,
				"college_slug": slug,
				"country":      c,
				"source":       "excel",
				"source_id":    row.UniversityID,
				"status":       "active",
				"updated_at":   time.Now().UTC(),
			}
			_, err := config.MyCollegesCollection.UpdateOne(ctx,
				bson.M{"college_slug": slug},
				bson.M{"$set": doc, "$setOnInsert": bson.M{"created_at": time.Now().UTC()}},
				options.Update().SetUpsert(true))
			if err != nil {
				return count, err
			}
			count++
		}
	}
	return count, nil
}

// ListMyColleges returns a page with current edition status.
func ListMyColleges(query, country, status, source string, page, limit int) ([]bson.M, int64, error) {
	if err := initMyColleges(); err != nil {
		return nil, 0, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 200 {
		limit = 25
	}
	target := MyCollegeTargetYear()

	base := bson.M{"status": "active"}
	if country != "" {
		base["country"] = bson.M{"$regex": "^" + regexpQuote(country) + "$", "$options": "i"}
	}
	and := []bson.M{}
	if term := strings.TrimSpace(query); term != "" {
		rx := bson.M{"$regex": regexpQuote(term), "$options": "i"}
		and = append(and, bson.M{"$or": []bson.M{{"college_name": rx}, {"country": rx}, {"college_slug": rx}}})
	}
	switch strings.ToLower(strings.TrimSpace(source)) {
	case "qs":
		and = append(and, bson.M{"sources": "qs"})
		// "QS only (latest)" must not include a college that was QS-linked in
		// an older edition but dropped out of the current one.
		if y := LatestQSYear(); y > 0 {
			and = append(and, bson.M{"qs_year": y})
		}
	case "mine":
		and = append(and, bson.M{"$or": []bson.M{
			{"sources": "excel"}, {"sources": "excel-upload"}, {"sources": bson.M{"$exists": false}},
		}})
	}
	if len(and) > 0 {
		base["$and"] = and
	}

	pipeline := mongo.Pipeline{
		{{Key: "$match", Value: base}},
		{{Key: "$lookup", Value: bson.M{
			"from": "my_college_years",
			"let":  bson.M{"slug": "$college_slug"},
			"pipeline": mongo.Pipeline{
				{{Key: "$match", Value: bson.M{"$expr": bson.M{"$and": []interface{}{
					bson.M{"$eq": []interface{}{"$college_slug", "$$slug"}},
					bson.M{"$eq": []interface{}{bson.M{"$toInt": "$year"}, target}},
				}}}}},
				{{Key: "$limit", Value: 1}},
			},
			"as": "year_state",
		}}},
		{{Key: "$addFields", Value: bson.M{
			"target_year": target,
			"target_status": bson.M{"$ifNull": []interface{}{
				bson.M{"$arrayElemAt": []interface{}{"$year_state.status", 0}}, "missing",
			}},
			"sections_done": bson.M{"$ifNull": []interface{}{
				bson.M{"$arrayElemAt": []interface{}{"$year_state.sections_done", 0}}, 0,
			}},
			"year_sections": bson.M{"$arrayElemAt": []interface{}{"$year_state.sections", 0}},
		}}},
	}

	// Status filter, applied in the database so pagination stays correct.
	if st := strings.ToLower(strings.TrimSpace(status)); st != "" && st != "all" {
		switch st {
		case "not_done", "pending", "missing_or_partial":
			pipeline = append(pipeline, bson.D{{Key: "$match", Value: bson.M{"target_status": bson.M{"$ne": "done"}}}})
		case "scheduled":
			// Handled by the schedule lookup below; no year-status constraint.
		default:
			pipeline = append(pipeline, bson.D{{Key: "$match", Value: bson.M{"target_status": st}}})
		}
	}

	if strings.EqualFold(strings.TrimSpace(status), "scheduled") {
		pipeline = append(pipeline,
			bson.D{{Key: "$lookup", Value: bson.M{
				"from": "my_college_schedules", "localField": "college_slug",
				"foreignField": "college_slug", "as": "schedule_state",
			}}},
			bson.D{{Key: "$match", Value: bson.M{"schedule_state": bson.M{"$elemMatch": bson.M{"enabled": true}}}}},
		)
	}

	countPipe := append(append(mongo.Pipeline{}, pipeline...), bson.D{{Key: "$count", Value: "total"}})
	countCur, err := config.MyCollegesCollection.Aggregate(ctx, countPipe)
	if err != nil {
		return nil, 0, err
	}
	var countRows []struct {
		Total int64 `bson:"total"`
	}
	_ = countCur.All(ctx, &countRows)
	countCur.Close(ctx)
	var total int64
	if len(countRows) > 0 {
		total = countRows[0].Total
	}

	dataPipe := append(append(mongo.Pipeline{}, pipeline...),
		bson.D{{Key: "$sort", Value: bson.D{{Key: "college_name", Value: 1}}}},
		bson.D{{Key: "$skip", Value: int64((page - 1) * limit)}},
		bson.D{{Key: "$limit", Value: int64(limit)}},
		bson.D{{Key: "$project", Value: bson.M{"year_state": 0}}},
	)
	cur, err := config.MyCollegesCollection.Aggregate(ctx, dataPipe)
	if err != nil {
		return nil, 0, err
	}
	defer cur.Close(ctx)
	rows := make([]bson.M, 0, limit)
	for cur.Next(ctx) {
		var row bson.M
		if err := cur.Decode(&row); err != nil {
			continue
		}
		if secs, ok := row["year_sections"].(bson.M); ok {
			done := 0
			for _, v := range secs {
				if fmt.Sprintf("%v", v) == "done" {
					done++
				}
			}
			row["sections_done"] = done
			// Keep the per-section states so the UI can show which sections
			// remain and run only those.
			row["sections"] = secs
		}
		delete(row, "year_sections")
		rows = append(rows, row)
	}
	attachSchedules(ctx, rows)
	attachPublishStatus(ctx, rows)

	return rows, total, cur.Err()
}

// attachSchedules fills schedule fields for a page of colleges in one query.
func attachSchedules(ctx context.Context, rows []bson.M) {
	if len(rows) == 0 {
		return
	}
	slugs := make([]string, 0, len(rows))
	for _, r := range rows {
		if s, ok := r["college_slug"].(string); ok && s != "" {
			slugs = append(slugs, s)
		}
	}
	if len(slugs) == 0 {
		return
	}
	cur, err := config.MyCollegeSchedulesCollection.Find(ctx, bson.M{"college_slug": bson.M{"$in": slugs}})
	if err != nil {
		return
	}
	defer cur.Close(ctx)
	byCol := map[string]bson.M{}
	for cur.Next(ctx) {
		var doc bson.M
		if cur.Decode(&doc) == nil {
			if s, ok := doc["college_slug"].(string); ok {
				byCol[s] = doc
			}
		}
	}
	for _, r := range rows {
		s, _ := r["college_slug"].(string)
		if doc, ok := byCol[s]; ok {
			r["schedule_enabled"] = doc["enabled"]
			r["scheduled_for"] = doc["next_run_at"]
			r["schedule_force"] = doc["force"]
		}
	}
}

func GetMyCollege(id string) (bson.M, error) {
	if err := initMyColleges(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var doc bson.M
	err := config.MyCollegesCollection.FindOne(ctx, bson.M{"college_slug": id}).Decode(&doc)
	if err != nil {
		return nil, err
	}
	return doc, nil
}

// RunMyCollege creates a job and calls the course-search server.
func normalizeMyCollegeSection(sec string) string {
	switch strings.ToLower(strings.TrimSpace(sec)) {
	case "statistics", "stats", "student_stats":
		return "student_statistics"
	case "ranking":
		return "rankings"
	case "fee":
		return "fees"
	case "placement":
		return "placements"
	case "scholarship":
		return "scholarships"
	case "department":
		return "departments"
	case "admission":
		return "admissions"
	case "infrastructure":
		return "campus"
	}
	return strings.ToLower(strings.TrimSpace(sec))
}

func normalizeMyCollegeSections(in []string) []string {
	for _, sec := range in {
		if strings.EqualFold(strings.TrimSpace(sec), "all") {
			return append([]string{}, MyCollegeSections...)
		}
	}
	valid := make(map[string]bool, len(MyCollegeSections))
	for _, sec := range MyCollegeSections {
		valid[sec] = true
	}
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, sec := range in {
		norm := normalizeMyCollegeSection(sec)
		if valid[norm] && !seen[norm] {
			seen[norm] = true
			out = append(out, norm)
		}
	}
	return out
}

func RunMyCollege(slug string, force bool, sections []string, year int) (bson.M, error) {
	if err := initMyColleges(); err != nil {
		return nil, err
	}
	doc, err := GetMyCollege(slug)
	if err != nil {
		return nil, err
	}
	targetYear := MyCollegeTargetYear()
	if year <= 0 {
		year = targetYear
	}
	if year > targetYear {
		year = targetYear
	}
	sections = normalizeMyCollegeSections(sections)
	if len(sections) == 0 {
		sections = append([]string{}, MyCollegeSections...)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if !force {
		var y bson.M
		if err := config.MyCollegeYearsCollection.FindOne(ctx, bson.M{"college_slug": slug, "year": year}).Decode(&y); err == nil {
			if fmt.Sprintf("%v", y["status"]) == "done" {
				return bson.M{"skipped": true, "reason": "already done", "year": year}, nil
			}
			// A non-force run only scrapes sections that are not already done
			// for this college/year, whatever the caller preselected. This is
			// what makes bulk "Start" remaining-only per college.
			if secsMap, ok := y["sections"].(bson.M); ok {
				missing := make([]string, 0, len(sections))
				for _, sec := range sections {
					if fmt.Sprintf("%v", secsMap[sec]) != "done" {
						missing = append(missing, sec)
					}
				}
				if len(missing) == 0 {
					return bson.M{"skipped": true, "reason": "already done", "year": year}, nil
				}
				sections = missing
			}
		}
	}
	// Never start a second run for a college+year that is already in flight;
	// report the existing job instead so the UI stays consistent.
	var inFlight bson.M
	if err := config.ScrapeJobsCollection.FindOne(ctx,
		bson.M{
			"college_slug": slug, "year": year,
			"status":     bson.M{"$in": []string{"queued", "running"}},
			"created_at": bson.M{"$gte": time.Now().UTC().Add(-45 * time.Minute)},
		},
		options.FindOne().SetSort(bson.D{{Key: "created_at", Value: -1}})).Decode(&inFlight); err == nil {
		return bson.M{"deduplicated": true, "reason": "already running", "job": inFlight}, nil
	}
	jobID := fmt.Sprintf("job_%d_%s", time.Now().UnixNano(), slug)
	job := bson.M{
		"job_id": jobID, "college_id": doc["_id"], "college_slug": slug,
		"college_name": doc["college_name"], "country": doc["country"],
		"year": year, "force": force, "requested_sections": sections,
		"status": "queued", "created_at": time.Now().UTC(),
	}
	if _, err := config.ScrapeJobsCollection.InsertOne(ctx, job); err != nil {
		return nil, err
	}
	_, _ = config.MyCollegeYearsCollection.UpdateOne(ctx,
		bson.M{"college_slug": slug, "year": year},
		bson.M{"$set": bson.M{"college_name": doc["college_name"], "country": doc["country"], "status": "running", "started_at": time.Now().UTC()},
			"$setOnInsert": bson.M{"college_id": doc["_id"], "year": year, "created_at": time.Now().UTC()}},
		options.Update().SetUpsert(true))

	body := map[string]interface{}{
		"college_name": doc["college_name"], "country": doc["country"],
		"sections": sections, "year": year, "force": force,
	}
	// Yearly update/force modes are only valid for the course server's raw
	// target year. Before its update window opens the effective year is the
	// source year (e.g. 2027 vs target 2028), and sending mode=update for it
	// is rejected with a 400 — those runs go out as normal runs instead.
	if rawTarget := courseRawTargetYear(); rawTarget > 0 && year == rawTarget {
		body["mode"] = "update"
		if force {
			body["mode"] = "force"
		}
	}
	raw, _ := json.Marshal(body)
	base := strings.TrimRight(os.Getenv("SCRAPER_URL"), "/")
	if base == "" {
		base = "http://localhost:5600"
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, base+"/search", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		_, _ = config.ScrapeJobsCollection.UpdateOne(ctx, bson.M{"job_id": jobID}, bson.M{"$set": bson.M{"status": "failed", "error": err.Error()}})
		_, _ = config.MyCollegeYearsCollection.UpdateOne(ctx, bson.M{"college_slug": slug, "year": year}, bson.M{"$set": bson.M{"status": "failed", "last_error": err.Error()}})
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		_, _ = config.ScrapeJobsCollection.UpdateOne(ctx, bson.M{"job_id": jobID}, bson.M{"$set": bson.M{"status": "failed", "error": fmt.Sprintf("course server HTTP %d", res.StatusCode)}})
		return nil, fmt.Errorf("course server returned %d", res.StatusCode)
	}
	_, _ = config.ScrapeJobsCollection.UpdateOne(ctx, bson.M{"job_id": jobID}, bson.M{"$set": bson.M{"status": "running", "started_at": time.Now().UTC()}})
	return job, nil
}

// SyncRunningJobs polls the course server for section completion.
func SyncRunningJobs() {
	if err := initMyColleges(); err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cur, err := config.ScrapeJobsCollection.Find(ctx, bson.M{"status": bson.M{"$in": []string{"queued", "running"}}})
	if err != nil {
		return
	}
	defer cur.Close(ctx)
	base := strings.TrimRight(os.Getenv("SCRAPER_URL"), "/")
	if base == "" {
		base = "http://localhost:5600"
	}
	for cur.Next(ctx) {
		var job bson.M
		if err := cur.Decode(&job); err != nil {
			continue
		}
		slug, _ := job["college_slug"].(string)
		college, _ := job["college_name"].(string)
		country, _ := job["country"].(string)
		year := 0
		switch n := job["year"].(type) {
		case int32:
			year = int(n)
		case int64:
			year = int(n)
		case float64:
			year = int(n)
		}
		if slug == "" || year == 0 {
			continue
		}
		u := fmt.Sprintf("%s/run-status?college_name=%s&country=%s&year=%d", base, urlQuery(college), urlQuery(country), year)
		res, err := http.Get(u)
		if err != nil {
			continue
		}
		var status struct {
			Sections  map[string]bool      `json:"sections"`
			UpdatedAt map[string]time.Time `json:"updated_at"`
			Complete  bool                 `json:"complete"`
			Done      int                  `json:"done"`
			Total     int                  `json:"total"`
		}
		_ = json.NewDecoder(res.Body).Decode(&status)
		res.Body.Close()

		// A section only counts as done for THIS run when its file was written
		// at or after the run started. A failed force-run leaves the previous
		// file in place, which must not be reported as success.
		jobStart := time.Now().UTC().Add(-24 * time.Hour)
		switch t := job["started_at"].(type) {
		case time.Time:
			jobStart = t.UTC()
		case primitive.DateTime:
			jobStart = t.Time().UTC()
		}
		grace := jobStart.Add(-2 * time.Minute)
		requested := map[string]bool{}
		if arr, ok := job["requested_sections"].(primitive.A); ok {
			for _, v := range arr {
				requested[normalizeMyCollegeSection(fmt.Sprintf("%v", v))] = true
			}
		} else if arr, ok := job["requested_sections"].([]interface{}); ok {
			for _, v := range arr {
				requested[normalizeMyCollegeSection(fmt.Sprintf("%v", v))] = true
			}
		}

		// Merge this job's requested sections into the year's existing state.
		// A single-section retry must not wipe the other eleven.
		var existing bson.M
		_ = config.MyCollegeYearsCollection.FindOne(ctx, bson.M{"college_slug": slug, "year": year}).Decode(&existing)
		sections := bson.M{}
		prevSections, hasPrev := existing["sections"].(bson.M)
		if hasPrev {
			for k, v := range prevSections {
				sections[k] = v
			}
		}
		// A brand-new year doc can be seeded from files that already exist for
		// this college/year (e.g. a QS college with older on-disk sections).
		seedFromDisk := !hasPrev || len(prevSections) == 0
		for _, sec := range MyCollegeSections {
			if _, ok := sections[sec]; !ok {
				sections[sec] = "pending"
			}
			if seedFromDisk && !requested[sec] && status.Sections[sec] {
				sections[sec] = "done"
			}
		}
		jobForce := false
		if v, ok := job["force"].(bool); ok {
			jobForce = v
		}
		stale, pending := 0, 0
		for _, sec := range MyCollegeSections {
			if !requested[sec] {
				continue
			}
			if !status.Sections[sec] {
				sections[sec] = "pending"
				pending++
				continue
			}
			// An existing file left untouched by a non-force run was skipped
			// by the course server because it is already complete — that is
			// "done", not "stale". Only force runs can stale a section.
			if ts, ok := status.UpdatedAt[sec]; ok && jobForce && ts.Before(grace) {
				sections[sec] = "stale"
				stale++
				continue
			}
			sections[sec] = "done"
		}
		// Year completion is judged over all 12 sections, not just this job.
		doneCount, allDone := 0, true
		for _, sec := range MyCollegeSections {
			if fmt.Sprintf("%v", sections[sec]) == "done" {
				doneCount++
			} else {
				allDone = false
			}
		}
		update := bson.M{"sections": sections, "sections_done": doneCount, "sections_requested": len(MyCollegeSections)}
		switch {
		case allDone:
			update["status"] = "done"
			update["completed_at"] = time.Now().UTC()
			update["last_error"] = ""
		case stale == 0 && pending == 0:
			// The job finished; the year is simply not complete yet.
			update["status"] = "partial"
			update["last_error"] = fmt.Sprintf("%d/%d sections done", doneCount, len(MyCollegeSections))
		case time.Since(jobStart) > 60*time.Minute:
			// The run has clearly stopped making progress; report what we have.
			update["status"] = "partial"
			update["last_error"] = fmt.Sprintf("%d stale, %d pending", stale, pending)
		default:
			update["status"] = "running"
		}
		_, _ = config.MyCollegeYearsCollection.UpdateOne(ctx, bson.M{"college_slug": slug, "year": year}, bson.M{"$set": update})

		// A job's own progress is measured over the sections it requested, not
		// the whole year (a single-section retry is 1/1, not 12/1).
		jobDone := 0
		for _, sec := range MyCollegeSections {
			if requested[sec] && fmt.Sprintf("%v", sections[sec]) == "done" {
				jobDone++
			}
		}
		jobUpdate := bson.M{"sections": sections, "sections_done": jobDone}
		switch {
		case stale == 0 && pending == 0:
			jobUpdate["status"] = "done"
			jobUpdate["finished_at"] = time.Now().UTC()
		case time.Since(jobStart) > 60*time.Minute:
			jobUpdate["status"] = "partial"
			jobUpdate["finished_at"] = time.Now().UTC()
			jobUpdate["error"] = fmt.Sprintf("%d stale, %d pending", stale, pending)
		}
		_, _ = config.ScrapeJobsCollection.UpdateOne(ctx, bson.M{"job_id": job["job_id"]}, bson.M{"$set": jobUpdate})

		if allDone {
			_, _ = config.MyCollegesCollection.UpdateOne(ctx, bson.M{"college_slug": slug}, bson.M{
				"$set":      bson.M{"latest_completed_year": year, "last_run_at": time.Now().UTC()},
				"$addToSet": bson.M{"available_years": year},
			})
			// Project the finished year into college_details (Pending queue).
			// Best-effort: a publish failure must not break job syncing.
			go func(collegeSlug string, collegeYear int) {
				pctx, pcancel := context.WithTimeout(context.Background(), 3*time.Minute)
				defer pcancel()
				status, perr := PublishCollegeDetail(pctx, collegeSlug, collegeYear)
				if perr != nil {
					log.Printf("❌ [PUBLISH] %s %d: %v", collegeSlug, collegeYear, perr)
					return
				}
				log.Printf("📤 [PUBLISH] %s %s %d", status, collegeSlug, collegeYear)
			}(slug, year)
		}
	}
}

// attachPublishStatus marks whether each row already exists in college_details
// and with which approval status.
func attachPublishStatus(ctx context.Context, rows []bson.M) {
	if len(rows) == 0 {
		return
	}
	names := make([]string, 0, len(rows))
	for _, r := range rows {
		if n, ok := r["college_name"].(string); ok && n != "" {
			names = append(names, n)
		}
	}
	if len(names) == 0 {
		return
	}
	cur, err := config.CollegeCollection.Find(ctx,
		bson.M{"college_name": bson.M{"$in": names}},
		options.Find().SetProjection(bson.M{"college_name": 1, "approval_status": 1}))
	if err != nil {
		return
	}
	defer cur.Close(ctx)
	byName := map[string]string{}
	for cur.Next(ctx) {
		var doc bson.M
		if cur.Decode(&doc) == nil {
			byName[fmt.Sprintf("%v", doc["college_name"])] = fmt.Sprintf("%v", doc["approval_status"])
		}
	}
	for _, r := range rows {
		name := fmt.Sprintf("%v", r["college_name"])
		if st, ok := byName[name]; ok {
			r["published_status"] = st
		} else {
			r["published_status"] = "not_published"
		}
	}
}

// MyCollegeYearState is one edition year for a college.
type MyCollegeYearState struct {
	Year          int        `bson:"year" json:"year"`
	Status        string     `bson:"status" json:"status"`
	SectionsDone  int        `bson:"sections_done" json:"sections_done"`
	SectionsTotal int        `bson:"sections_requested" json:"sections_requested"`
	CompletedAt   *time.Time `bson:"completed_at,omitempty" json:"completed_at,omitempty"`
	LastError     string     `bson:"last_error,omitempty" json:"last_error,omitempty"`
	Sections      bson.M     `bson:"sections,omitempty" json:"sections,omitempty"`
}

// GetMyCollegeYears lists every stored edition year for a college, newest first.
func GetMyCollegeYears(slug string) (bson.M, error) {
	if err := initMyColleges(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	var college bson.M
	_ = config.MyCollegesCollection.FindOne(ctx, bson.M{"college_slug": slug}).Decode(&college)
	cur, err := config.MyCollegeYearsCollection.Find(ctx, bson.M{"college_slug": slug},
		options.Find().SetSort(bson.D{{Key: "year", Value: -1}}))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	years := make([]MyCollegeYearState, 0, 8)
	for cur.Next(ctx) {
		var y MyCollegeYearState
		if cur.Decode(&y) == nil {
			years = append(years, y)
		}
	}
	out := bson.M{"college_slug": slug, "years": years, "target_year": editionYear(time.Now())}
	if college != nil {
		out["college_name"] = college["college_name"]
		out["country"] = college["country"]
		out["latest_completed_year"] = college["latest_completed_year"]
		out["available_years"] = college["available_years"]
	}
	return out, nil
}

// GetMyCollegeSchedule returns the saved schedule for a college, or nil.
func GetMyCollegeSchedule(slug string) (bson.M, error) {
	if err := initMyColleges(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var doc bson.M
	err := config.MyCollegeSchedulesCollection.FindOne(ctx, bson.M{"college_slug": slug}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return doc, nil
}

// BulkScheduleMyColleges applies one schedule to many colleges.
func BulkScheduleMyColleges(slugs []string, enabled, force bool, nextRun time.Time, sections []string) (int, []string) {
	ok := 0
	errs := make([]string, 0)
	seen := map[string]bool{}
	for _, slug := range slugs {
		slug = strings.TrimSpace(slug)
		if slug == "" || seen[slug] {
			continue
		}
		seen[slug] = true
		if len(seen) > 500 {
			break
		}
		if err := SetMyCollegeSchedule(slug, enabled, force, nextRun, sections); err != nil {
			errs = append(errs, slug+": "+err.Error())
			continue
		}
		ok++
	}
	return ok, errs
}

func SetMyCollegeSchedule(slug string, enabled bool, force bool, nextRun time.Time, sections []string) error {
	if err := initMyColleges(); err != nil {
		return err
	}
	doc, err := GetMyCollege(slug)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if len(sections) == 0 {
		sections = append([]string{}, MyCollegeSections...)
	}
	_, err = config.MyCollegeSchedulesCollection.UpdateOne(ctx,
		bson.M{"college_id": doc["_id"]},
		bson.M{"$set": bson.M{"college_id": doc["_id"], "college_slug": slug, "enabled": enabled, "force": force, "next_run_at": nextRun, "sections": sections, "updated_at": time.Now().UTC()},
			"$setOnInsert": bson.M{"created_at": time.Now().UTC()}},
		options.Update().SetUpsert(true))
	return err
}

func urlQuery(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, " ", "%20"), "#", "%23")
}

func regexpQuote(s string) string {
	// Quote every metacharacter: callers embed this in a MongoDB $regex, and a
	// partial escape (the old backslash+dot only) allowed regex injection and
	// catastrophic backtracking from search/country query params.
	return regexp.QuoteMeta(s)
}

// StartMyCollegeWorkers polls running jobs and fires due per-college schedules.
func StartMyCollegeWorkers(ctx context.Context) {
	LoadMyCollegeSettings()
	startAutoSyncWorkers(ctx)
	go func() {
		t := time.NewTicker(45 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				advanceBulkRuns()
			}
		}
	}()
	go func() {
		t := time.NewTicker(30 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				SyncRunningJobs()
			}
		}
	}()
	go func() {
		t := time.NewTicker(time.Minute)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if err := initMyColleges(); err != nil {
					continue
				}
				c, cancel := context.WithTimeout(context.Background(), 20*time.Second)
				cur, err := config.MyCollegeSchedulesCollection.Find(c, bson.M{
					"enabled": true, "next_run_at": bson.M{"$lte": time.Now().UTC()},
				})
				if err == nil {
					for cur.Next(c) {
						var sch struct {
							ID          interface{} `bson:"_id"`
							CollegeSlug string      `bson:"college_slug"`
							Force       bool        `bson:"force"`
							Sections    []string    `bson:"sections"`
						}
						if cur.Decode(&sch) != nil || strings.TrimSpace(sch.CollegeSlug) == "" {
							continue
						}
						job, runErr := RunMyCollege(sch.CollegeSlug, sch.Force, sch.Sections, 0)
						now := time.Now().UTC()
						set := bson.M{
							"last_run_at": now,
							"next_run_at": now.AddDate(1, 0, 0),
						}
						switch {
						case runErr != nil:
							// Keep retrying a failed enqueue; never wait a year.
							set["next_run_at"] = now.Add(15 * time.Minute)
							set["last_error"] = runErr.Error()
							log.Printf(" [Schedule] %s failed: %v (retry in 15m)", sch.CollegeSlug, runErr)
						case job != nil && job["deduplicated"] == true:
							set["next_run_at"] = now.Add(15 * time.Minute)
						case job != nil && job["skipped"] == true:
							// Already done for the target edition: next annual cycle.
						default:
							// Give the async scraper a day to finish; the next
							// tick either advances the year or retries a failed run.
							set["next_run_at"] = now.Add(24 * time.Hour)
							set["last_error"] = ""
						}
						_, _ = config.MyCollegeSchedulesCollection.UpdateOne(c, bson.M{"_id": sch.ID}, bson.M{"$set": set})
					}
					cur.Close(c)
				}
				cancel()
			}
		}
	}()
}

func ListMyCollegeCountries() ([]string, error) {
	if err := initMyColleges(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	values, err := config.MyCollegesCollection.Distinct(ctx, "country", bson.M{"status": "active"})
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(values))
	for _, v := range values {
		if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
			out = append(out, s)
		}
	}
	return out, nil
}

// BulkRun is a durable cursor over the My Colleges registry. It lets the
// admin submit "run all 3,397 colleges" without flooding the worker queues:
// a background loop releases a few colleges at a time.
type BulkRun struct {
	ID        primitive.ObjectID `bson:"_id,omitempty" json:"id"`
	BulkID    string             `bson:"bulk_id" json:"bulk_id"`
	Status    string             `bson:"status" json:"status"` // running | done | cancelled
	Force     bool               `bson:"force" json:"force"`
	Sections  []string           `bson:"sections" json:"sections"`
	Year      int                `bson:"year" json:"year"`
	Cursor    int64              `bson:"cursor" json:"cursor"`
	Total     int64              `bson:"total" json:"total"`
	Submitted int64              `bson:"submitted" json:"submitted"`
	Skipped   int64              `bson:"skipped" json:"skipped"`
	Failed    int64              `bson:"failed" json:"failed"`
	Query     string             `bson:"query,omitempty" json:"query,omitempty"`
	Country   string             `bson:"country,omitempty" json:"country,omitempty"`
	FStatus   string             `bson:"filter_status,omitempty" json:"filter_status,omitempty"`
	FSource   string             `bson:"filter_source,omitempty" json:"filter_source,omitempty"`
	Slugs     []string           `bson:"slugs,omitempty" json:"-"`
	LastError string             `bson:"last_error,omitempty" json:"last_error,omitempty"`
	CreatedAt time.Time          `bson:"created_at" json:"created_at"`
	UpdatedAt time.Time          `bson:"updated_at" json:"updated_at"`
}

// StartBulkRun records a run-all request. Concurrency is deliberately small.
func StartBulkRun(force bool, sections []string, year int, query, country, status, source string) (BulkRun, error) {
	if err := initMyColleges(); err != nil {
		return BulkRun{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	targetYear := MyCollegeTargetYear()
	if year <= 0 {
		year = targetYear
	}
	if year > targetYear {
		year = targetYear
	}
	if len(sections) == 0 {
		sections = append([]string{}, MyCollegeSections...)
	}
	// Snapshot the slugs once. Filtering by live status during the run would
	// skip colleges as they move from missing -> running -> done.
	slugs, err := ResolveMyCollegeSlugs(query, country, status, source, 5000)
	if err != nil {
		return BulkRun{}, err
	}
	run := BulkRun{
		BulkID:    fmt.Sprintf("bulk_%d", time.Now().UnixNano()),
		Status:    "running",
		Force:     force,
		Sections:  sections,
		Year:      year,
		Query:     query,
		Country:   country,
		FStatus:   status,
		FSource:   source,
		Slugs:     slugs,
		Total:     int64(len(slugs)),
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}
	res, err := config.MyCollegeBulkRunsCollection.InsertOne(ctx, run)
	if err != nil {
		return BulkRun{}, err
	}
	run.ID = res.InsertedID.(primitive.ObjectID)
	return run, nil
}

// ResolveMyCollegeSlugs returns every college matching the filters (capped).
func ResolveMyCollegeSlugs(query, country, status, source string, cap int) ([]string, error) {
	if err := initMyColleges(); err != nil {
		return nil, err
	}
	if cap <= 0 || cap > 10000 {
		cap = 5000
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	base := bson.M{"status": "active"}
	if country != "" {
		base["country"] = bson.M{"$regex": "^" + regexpQuote(country) + "$", "$options": "i"}
	}
	and := []bson.M{}
	if term := strings.TrimSpace(query); term != "" {
		rx := bson.M{"$regex": regexpQuote(term), "$options": "i"}
		and = append(and, bson.M{"$or": []bson.M{{"college_name": rx}, {"country": rx}, {"college_slug": rx}}})
	}
	switch strings.ToLower(strings.TrimSpace(source)) {
	case "qs":
		and = append(and, bson.M{"sources": "qs"})
		// "QS only (latest)" must not include a college that was QS-linked in
		// an older edition but dropped out of the current one.
		if y := LatestQSYear(); y > 0 {
			and = append(and, bson.M{"qs_year": y})
		}
	case "mine":
		and = append(and, bson.M{"$or": []bson.M{
			{"sources": "excel"}, {"sources": "excel-upload"}, {"sources": bson.M{"$exists": false}},
		}})
	}
	if len(and) > 0 {
		base["$and"] = and
	}
	target := MyCollegeTargetYear()
	pipeline := mongo.Pipeline{
		{{Key: "$match", Value: base}},
		{{Key: "$lookup", Value: bson.M{
			"from": "my_college_years",
			"let":  bson.M{"slug": "$college_slug"},
			"pipeline": mongo.Pipeline{
				{{Key: "$match", Value: bson.M{"$expr": bson.M{"$and": []interface{}{
					bson.M{"$eq": []interface{}{"$college_slug", "$$slug"}},
					bson.M{"$eq": []interface{}{bson.M{"$toInt": "$year"}, target}},
				}}}}},
				{{Key: "$limit", Value: 1}},
			},
			"as": "year_state",
		}}},
		{{Key: "$addFields", Value: bson.M{
			"target_status": bson.M{"$ifNull": []interface{}{bson.M{"$arrayElemAt": []interface{}{"$year_state.status", 0}}, "missing"}},
		}}},
	}
	if st := strings.ToLower(strings.TrimSpace(status)); st != "" && st != "all" {
		if st == "not_done" {
			pipeline = append(pipeline, bson.D{{Key: "$match", Value: bson.M{"target_status": bson.M{"$ne": "done"}}}})
		} else if st != "scheduled" {
			pipeline = append(pipeline, bson.D{{Key: "$match", Value: bson.M{"target_status": st}}})
		}
	}
	pipeline = append(pipeline,
		bson.D{{Key: "$sort", Value: bson.D{{Key: "college_name", Value: 1}}}},
		bson.D{{Key: "$limit", Value: int64(cap)}},
		bson.D{{Key: "$project", Value: bson.M{"college_slug": 1}}},
	)
	cursor, err := config.MyCollegesCollection.Aggregate(ctx, pipeline)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)
	slugs := make([]string, 0, 256)
	for cursor.Next(ctx) {
		var row struct {
			Slug string `bson:"college_slug"`
		}
		if cursor.Decode(&row) == nil && row.Slug != "" {
			slugs = append(slugs, row.Slug)
		}
	}
	return slugs, cursor.Err()
}

func ListBulkRuns(limit int) ([]BulkRun, error) {
	if err := initMyColleges(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if limit <= 0 || limit > 50 {
		limit = 10
	}
	cur, err := config.MyCollegeBulkRunsCollection.Find(ctx, bson.M{},
		options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}}).SetLimit(int64(limit)))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var out []BulkRun
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func CancelBulkRun(bulkID string) error {
	if err := initMyColleges(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, err := config.MyCollegeBulkRunsCollection.UpdateOne(ctx, bson.M{"bulk_id": bulkID},
		bson.M{"$set": bson.M{"status": "cancelled", "updated_at": time.Now().UTC()}})
	return err
}

// advanceBulkRuns releases at most `perTick` new colleges for each active run.
func advanceBulkRuns() {
	if err := initMyColleges(); err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cur, err := config.MyCollegeBulkRunsCollection.Find(ctx, bson.M{"status": "running"})
	if err != nil {
		return
	}
	var runs []BulkRun
	_ = cur.All(ctx, &runs)
	cur.Close(ctx)

	perTick := 4
	if v := strings.TrimSpace(os.Getenv("MY_COLLEGE_BULK_PER_TICK")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			perTick = n
		}
	}
	for _, run := range runs {
		if run.Cursor >= run.Total {
			_, _ = config.MyCollegeBulkRunsCollection.UpdateOne(ctx, bson.M{"_id": run.ID},
				bson.M{"$set": bson.M{"status": "done", "updated_at": time.Now().UTC()}})
			continue
		}
		if len(run.Slugs) == 0 {
			// Legacy run created before slugs were snapshotted.
			_, _ = config.MyCollegeBulkRunsCollection.UpdateOne(ctx, bson.M{"_id": run.ID},
				bson.M{"$set": bson.M{"status": "cancelled", "last_error": "legacy run without slug snapshot", "updated_at": time.Now().UTC()}})
			continue
		}
		start := int(run.Cursor)
		end := start + perTick
		if end > len(run.Slugs) {
			end = len(run.Slugs)
		}
		batch := run.Slugs[start:end]
		submitted, skipped, failed := run.Submitted, run.Skipped, run.Failed
		for _, slug := range batch {
			if slug == "" {
				continue
			}
			job, err := RunMyCollege(slug, run.Force, run.Sections, run.Year)
			switch {
			case err != nil:
				failed++
				run.LastError = slug + ": " + err.Error()
			case job["skipped"] == true || job["deduplicated"] == true:
				skipped++
			default:
				submitted++
			}
		}
		newCursor := run.Cursor + int64(len(batch))
		status := "running"
		if newCursor >= run.Total {
			status = "done"
		}
		_, _ = config.MyCollegeBulkRunsCollection.UpdateOne(ctx, bson.M{"_id": run.ID},
			bson.M{"$set": bson.M{
				"cursor": newCursor, "submitted": submitted, "skipped": skipped,
				"failed": failed, "status": status, "last_error": run.LastError,
				"updated_at": time.Now().UTC(),
			}})
	}
}
