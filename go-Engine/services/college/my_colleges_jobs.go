package collegesvc

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"

	"gobackend/config"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// ScrapeJobView is a flattened job row for the admin run log.
type ScrapeJobView struct {
	JobID             string     `json:"job_id"`
	CollegeSlug       string     `json:"college_slug"`
	CollegeName       string     `json:"college_name"`
	Country           string     `json:"country"`
	Year              int        `json:"year"`
	Force             bool       `json:"force"`
	Status            string     `json:"status"`
	SectionsDone      int        `json:"sections_done"`
	SectionsRequested int        `json:"sections_requested"`
	Error             string     `json:"error,omitempty"`
	CreatedAt         *time.Time `json:"created_at,omitempty"`
	StartedAt         *time.Time `json:"started_at,omitempty"`
	FinishedAt        *time.Time `json:"finished_at,omitempty"`
}

func asInt(v interface{}) int {
	switch n := v.(type) {
	case int:
		return n
	case int32:
		return int(n)
	case int64:
		return int(n)
	case float64:
		return int(n)
	}
	return 0
}

func asTime(v interface{}) *time.Time {
	switch t := v.(type) {
	case time.Time:
		return &t
	case interface{ Time() time.Time }:
		tt := t.Time()
		return &tt
	}
	return nil
}

// ListScrapeJobs returns the most recent jobs, newest first.
func ListScrapeJobs(slug, status string, limit int) ([]ScrapeJobView, error) {
	if err := initMyColleges(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	filter := bson.M{}
	if strings.TrimSpace(slug) != "" {
		filter["college_slug"] = strings.TrimSpace(slug)
	}
	if strings.TrimSpace(status) != "" {
		filter["status"] = strings.TrimSpace(status)
	}
	cur, err := config.ScrapeJobsCollection.Find(ctx, filter,
		options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}}).SetLimit(int64(limit)))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	out := make([]ScrapeJobView, 0, limit)
	for cur.Next(ctx) {
		var doc bson.M
		if cur.Decode(&doc) != nil {
			continue
		}
		v := ScrapeJobView{
			JobID:       fmt.Sprintf("%v", doc["job_id"]),
			CollegeSlug: fmt.Sprintf("%v", doc["college_slug"]),
			CollegeName: fmt.Sprintf("%v", doc["college_name"]),
			Country:     fmt.Sprintf("%v", doc["country"]),
			Year:        asInt(doc["year"]),
			Status:      fmt.Sprintf("%v", doc["status"]),
			CreatedAt:   asTime(doc["created_at"]),
			StartedAt:   asTime(doc["started_at"]),
			FinishedAt:  asTime(doc["finished_at"]),
		}
		if f, ok := doc["force"].(bool); ok {
			v.Force = f
		}
		if e, ok := doc["error"].(string); ok {
			v.Error = e
		}
		var requested []string
		switch arr := doc["requested_sections"].(type) {
		case primitive.A:
			for _, x := range arr {
				requested = append(requested, fmt.Sprintf("%v", x))
			}
		case []interface{}:
			for _, x := range arr {
				requested = append(requested, fmt.Sprintf("%v", x))
			}
		}
		v.SectionsRequested = len(requested)
		if secs, ok := doc["sections"].(bson.M); ok {
			done := 0
			for _, sec := range requested {
				if fmt.Sprintf("%v", secs[sec]) == "done" {
					done++
				}
			}
			v.SectionsDone = done
		}
		out = append(out, v)
	}
	return out, cur.Err()
}

// ---------------------------------------------------------------- duplicates

func normalizeCollegeName(s string) string {
	var b strings.Builder
	prevSpace := true
	// Fold accents first so "Åbo" and "Abo" (and "Pécs"/"Pecs") normalise to
	// the same key; otherwise accent-variant duplicates never merge.
	for _, r := range strings.ToLower(foldDiacritics(s)) {
		if unicode.IsLetter(r) && r < 128 || unicode.IsDigit(r) {
			b.WriteRune(r)
			prevSpace = false
			continue
		}
		if !prevSpace {
			b.WriteByte(' ')
			prevSpace = true
		}
	}
	out := strings.TrimSpace(b.String())
	out = strings.Join(strings.Fields(out), " ")
	if strings.HasPrefix(out, "the ") {
		out = out[4:]
	}
	return out
}

// DuplicateMyCollegeGroup describes one duplicate cluster.
type DuplicateMyCollegeGroup struct {
	Country    string   `json:"country"`
	Normalized string   `json:"normalized"`
	Keep       string   `json:"keep"`
	KeepSlug   string   `json:"keep_slug"`
	Remove     []string `json:"remove"`
}

// MergeResult summarises a duplicate merge run.
type MergeResult struct {
	DryRun         bool                      `json:"dry_run"`
	Groups         int                       `json:"groups"`
	Merged         int                       `json:"merged"`
	Deleted        int                       `json:"deleted"`
	YearsMoved     int                       `json:"years_moved"`
	JobsMoved      int                       `json:"jobs_moved"`
	SchedulesMoved int                       `json:"schedules_moved"`
	Details        []DuplicateMyCollegeGroup `json:"details"`
}

// MergeDuplicateMyColleges merges registry rows whose names normalise to the
// same value within the same country. Year state, jobs and schedules follow the
// kept document; nothing is dropped silently.
func MergeDuplicateMyColleges(dryRun bool) (MergeResult, error) {
	res := MergeResult{DryRun: dryRun, Details: []DuplicateMyCollegeGroup{}}
	if err := initMyColleges(); err != nil {
		return res, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	cur, err := config.MyCollegesCollection.Find(ctx, bson.M{"status": "active"},
		options.Find().SetSort(bson.D{{Key: "college_name", Value: 1}}))
	if err != nil {
		return res, err
	}
	var docs []bson.M
	if err := cur.All(ctx, &docs); err != nil {
		return res, err
	}
	cur.Close(ctx)

	groups := map[string][]bson.M{}
	for _, d := range docs {
		name := normalizeCollegeName(fmt.Sprintf("%v", d["college_name"]))
		country := normalizeCountry(fmt.Sprintf("%v", d["country"]))
		key := name + "|" + country
		groups[key] = append(groups[key], d)
	}

	// Cross-country pass: the same unique name appearing as one QS row and one
	// My College row is the same university even when the two sources disagree
	// about the country label (for example University of Toledo: Spain in the
	// Excel registry, United States in QS). Only merge a 2-row name group where
	// exactly one side is QS, so two genuinely different same-name colleges are
	// left alone.
	byName := map[string][]string{}
	for key := range groups {
		name := strings.SplitN(key, "|", 2)[0]
		byName[name] = append(byName[name], key)
	}
	for _, keys := range byName {
		if len(keys) != 2 {
			continue
		}
		a, b := groups[keys[0]], groups[keys[1]]
		if len(a) != 1 || len(b) != 1 {
			continue
		}
		if hasQSSource(a[0]) == hasQSSource(b[0]) {
			continue
		}
		groups[keys[0]] = append(groups[keys[0]], groups[keys[1]]...)
		delete(groups, keys[1])
	}

	// Deterministic order keeps dry-run output stable.
	groupKeys := make([]string, 0, len(groups))
	for key := range groups {
		groupKeys = append(groupKeys, key)
	}
	sort.Strings(groupKeys)

	// Which slugs have year data? Used to pick the canonical document.
	withYears := map[string]bool{}
	ycur, yerr := config.MyCollegeYearsCollection.Find(ctx, bson.M{})
	if yerr == nil {
		for ycur.Next(ctx) {
			var y bson.M
			if ycur.Decode(&y) == nil {
				withYears[fmt.Sprintf("%v", y["college_slug"])] = true
			}
		}
		ycur.Close(ctx)
	}

	for _, key := range groupKeys {
		list := groups[key]
		if len(list) < 2 {
			continue
		}
		sort.SliceStable(list, func(i, j int) bool {
			return scoreCollegeDoc(list[i], withYears) > scoreCollegeDoc(list[j], withYears)
		})
		keep := list[0]
		keepSlug := fmt.Sprintf("%v", keep["college_slug"])
		g := DuplicateMyCollegeGroup{
			Country:    fmt.Sprintf("%v", keep["country"]),
			Normalized: strings.Split(key, "|")[0],
			Keep:       fmt.Sprintf("%v", keep["college_name"]),
			KeepSlug:   keepSlug,
		}
		res.Groups++
		for _, dup := range list[1:] {
			dupSlug := fmt.Sprintf("%v", dup["college_slug"])
			g.Remove = append(g.Remove, fmt.Sprintf("%v", dup["college_name"]))
			res.Merged++
			if dryRun {
				continue
			}
			// Carry the duplicate's QS badge/rank/sources onto the kept row
			// before deleting it; otherwise merging a My College row with its
			// QS twin would lose the QS data.
			if merge := collegeMergeSet(keep, dup); len(merge) > 0 {
				if _, uerr := config.MyCollegesCollection.UpdateOne(ctx, bson.M{"_id": keep["_id"]}, bson.M{"$set": merge}); uerr == nil {
					for k, v := range merge {
						keep[k] = v
					}
				}
			}
			// Year state: move if the canonical does not already have that year.
			ycur, _ := config.MyCollegeYearsCollection.Find(ctx, bson.M{"college_slug": dupSlug})
			var ydocs []bson.M
			if ycur != nil {
				_ = ycur.All(ctx, &ydocs)
				ycur.Close(ctx)
			}
			for _, y := range ydocs {
				exists, _ := config.MyCollegeYearsCollection.CountDocuments(ctx, bson.M{"college_slug": keepSlug, "year": y["year"]})
				if exists > 0 {
					_, _ = config.MyCollegeYearsCollection.DeleteOne(ctx, bson.M{"_id": y["_id"]})
					continue
				}
				_, uerr := config.MyCollegeYearsCollection.UpdateOne(ctx, bson.M{"_id": y["_id"]}, bson.M{"$set": bson.M{
					"college_id": keep["_id"], "college_slug": keepSlug, "college_name": keep["college_name"], "country": keep["country"],
				}})
				if uerr == nil {
					res.YearsMoved++
				}
			}
			// Jobs.
			ju, _ := config.ScrapeJobsCollection.UpdateMany(ctx, bson.M{"college_slug": dupSlug}, bson.M{"$set": bson.M{
				"college_id": keep["_id"], "college_slug": keepSlug, "college_name": keep["college_name"], "country": keep["country"],
			}})
			if ju != nil {
				res.JobsMoved += int(ju.ModifiedCount)
			}
			// Schedules: keep the canonical one if present.
			hasKeep, _ := config.MyCollegeSchedulesCollection.CountDocuments(ctx, bson.M{"college_slug": keepSlug})
			if hasKeep > 0 {
				_, _ = config.MyCollegeSchedulesCollection.DeleteMany(ctx, bson.M{"college_slug": dupSlug})
			} else {
				su, _ := config.MyCollegeSchedulesCollection.UpdateMany(ctx, bson.M{"college_slug": dupSlug}, bson.M{"$set": bson.M{
					"college_id": keep["_id"], "college_slug": keepSlug,
				}})
				if su != nil {
					res.SchedulesMoved += int(su.ModifiedCount)
				}
			}
			if _, derr := config.MyCollegesCollection.DeleteOne(ctx, bson.M{"_id": dup["_id"]}); derr == nil {
				res.Deleted++
			}
		}
		res.Details = append(res.Details, g)
	}
	return res, nil
}

// collegeMergeSet carries QS fields and the source union from a duplicate onto
// the row that will be kept. A My College row that has no QS badge must gain
// the duplicate's badge, otherwise the merge would silently drop the QS link.
func collegeMergeSet(keep, dup bson.M) bson.M {
	set := bson.M{}

	union := map[string]bool{}
	for _, s := range sourceList(keep["sources"]) {
		union[s] = true
	}
	for _, s := range sourceList(dup["sources"]) {
		union[s] = true
	}
	for _, d := range []bson.M{keep, dup} {
		if src := strings.TrimSpace(fmt.Sprintf("%v", d["source"])); src != "" && src != "<nil>" {
			union[src] = true
		}
		// A legacy My College row has no source fields at all; make sure the
		// merged row still carries the registry link.
		if hasExcelSource(d) {
			union["excel"] = true
		}
	}
	if len(union) > 0 {
		ordered := make([]string, 0, len(union))
		for _, s := range []string{"excel", "excel-upload", "qs"} {
			if union[s] {
				ordered = append(ordered, s)
				delete(union, s)
			}
		}
		rest := make([]string, 0, len(union))
		for s := range union {
			rest = append(rest, s)
		}
		sort.Strings(rest)
		ordered = append(ordered, rest...)
		set["sources"] = ordered
	}

	keepYear, dupYear := asInt(keep["qs_year"]), asInt(dup["qs_year"])
	if dupYear > 0 && dupYear >= keepYear {
		for _, key := range []string{"qs_year", "qs_rank", "qs_rank_order", "qs_score", "qs_key"} {
			if v, ok := dup[key]; ok {
				set[key] = v
			}
		}
	}

	if dupYear > 0 {
		keepCountry := canonicalCountry(fmt.Sprintf("%v", keep["country"]))
		dupCountry := canonicalCountry(fmt.Sprintf("%v", dup["country"]))
		if dupCountry != "" && (isUnknownCountry(fmt.Sprintf("%v", keep["country"])) || normalizeCountry(keepCountry) != normalizeCountry(dupCountry)) {
			set["country"] = dupCountry
		}
	}

	if len(set) > 0 {
		set["updated_at"] = time.Now().UTC()
	}
	return set
}

func scoreCollegeDoc(d bson.M, withYears map[string]bool) int {
	score := 0
	if hasExcelSource(d) {
		score += 20
	}
	if hasQSSource(d) {
		score += 5
	}
	if d["latest_completed_year"] != nil {
		score += 100
	}
	if withYears[fmt.Sprintf("%v", d["college_slug"])] {
		score += 50
	}
	slug := fmt.Sprintf("%v", d["college_slug"])
	country := normalizeCollegeName(fmt.Sprintf("%v", d["country"]))
	if country != "" && !strings.HasSuffix(slug, "-"+country) {
		score += 10
	}
	if d["source_id"] != nil {
		score += 1
	}
	return score
}
