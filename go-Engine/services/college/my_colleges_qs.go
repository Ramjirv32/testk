package collegesvc

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"gobackend/config"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"
	"golang.org/x/text/unicode/norm"
)

// countryAliases folds the variants QS and the Excel list use for the same
// country so dedupe compares like with like.
var countryAliases = map[string]string{
	"united states of america": "united states",
	"usa":                      "united states",
	"us":                       "united states",
	"u s a":                    "united states",
	"great britain":            "united kingdom",
	"uk":                       "united kingdom",
	"u k":                      "united kingdom",
	"england":                  "united kingdom",
	"scotland":                 "united kingdom",
	"wales":                    "united kingdom",
	"northern ireland":         "united kingdom",
	"korea south":              "south korea",
	"korea republic of":        "south korea",
	"republic of korea":        "south korea",
	"korea north":              "north korea",
	"russian federation":       "russia",
	"czech republic":           "czechia",
	"uae":                      "united arab emirates",
	"u a e":                    "united arab emirates",
	"hong kong sar":            "hong kong",
	"hong kong sar china":      "hong kong",
	"macau sar":                "macau",
	"macao sar china":          "macau",
	"macau sar china":          "macau",
	"macao":                    "macau",
	"america":                  "united states",
	"u s":                      "united states",
	"emirates":                 "united arab emirates",
	"viet nam":                 "vietnam",
	"turkiye":                  "turkey",
	"cote d ivoire":            "cote divoire",
	// QS and the Excel registry label these countries differently. Without
	// these aliases the same university is inserted twice (one My College row
	// and one QS-only row) by SyncQSColleges.
	"china mainland":          "china",
	"china mainland region":   "china",
	"palestinian territories": "palestine",
	"palestinian territory":   "palestine",
	"west bank":               "palestine",
	"gaza strip":              "palestine",
}

// countryDisplay is the canonical label written back to the registry when a
// country alias or a wrong source country is corrected.
var countryDisplay = map[string]string{
	"india":                "India",
	"china":                "China",
	"palestine":            "Palestine",
	"turkey":               "Turkey",
	"united states":        "United States",
	"united kingdom":       "United Kingdom",
	"united arab emirates": "United Arab Emirates",
	"south korea":          "South Korea",
	"north korea":          "North Korea",
	"russia":               "Russia",
	"czechia":              "Czechia",
	"hong kong":            "Hong Kong",
	"macau":                "Macau",
	"vietnam":              "Vietnam",
}

// foldDiacritics removes accents before comparison. normalizeCollegeName
// intentionally keeps only ASCII letters, so "Türkiye" used to become
// "t rkiye" and never matched the "turkey" alias.
func foldDiacritics(s string) string {
	decomposed := norm.NFD.String(s)
	var b strings.Builder
	for _, r := range decomposed {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func normalizeCountry(s string) string {
	out := normalizeCollegeName(foldDiacritics(s))
	if alias, ok := countryAliases[out]; ok {
		return alias
	}
	return out
}

// canonicalCountry returns the human-readable, deduplicated country label.
func canonicalCountry(s string) string {
	trimmed := strings.TrimSpace(s)
	// Joint programmes carry several countries in one label
	// ("China / United States / Germany"); the first is the home country.
	if idx := strings.Index(trimmed, " / "); idx > 0 {
		trimmed = strings.TrimSpace(trimmed[:idx])
	}
	if isUnknownCountry(trimmed) {
		return trimmed
	}
	key := normalizeCountry(trimmed)
	if display, ok := countryDisplay[key]; ok {
		return display
	}
	// All-caps labels from folder-style imports ("INDIA") otherwise leak
	// through as duplicates of the proper-case country.
	if len(trimmed) > 2 && trimmed == strings.ToUpper(trimmed) {
		return titleCaseWords(strings.ToLower(trimmed))
	}
	return trimmed
}

func titleCaseWords(s string) string {
	words := strings.Fields(s)
	for i, w := range words {
		if w != "" {
			words[i] = strings.ToUpper(w[:1]) + w[1:]
		}
	}
	return strings.Join(words, " ")
}

// rawCountryVariants lists stored labels that canonicalize to a folded key.
// Rows written before the country backfill (and pending rows) may still carry
// any of these spellings, so read-side country matching must cover them all.
var rawCountryVariants = map[string][]string{
	"hong kong":            {"Hong Kong", "Hong Kong SAR", "Hong Kong SAR China"},
	"macau":                {"Macau", "Macao", "Macau SAR", "Macao SAR", "Macau SAR China", "Macao SAR China"},
	"united arab emirates": {"United Arab Emirates", "UAE", "U.A.E.", "Emirates"},
	"united states":        {"United States", "United States of America", "USA", "U.S.A.", "U.S.", "US", "America"},
	"china":                {"China", "China (Mainland)", "China Mainland", "Mainland China", "China / United States / Germany"},
	"united kingdom":       {"United Kingdom", "UK", "U.K.", "Great Britain", "England", "Scotland", "Wales", "Northern Ireland"},
	"south korea":          {"South Korea", "Korea", "Republic of Korea"},
	"north korea":          {"North Korea", "Korea North"},
	"russia":               {"Russia", "Russian Federation"},
	"czechia":              {"Czechia", "Czech Republic"},
	"turkey":               {"Turkey", "Türkiye", "Turkiye"},
	"vietnam":              {"Vietnam", "Viet Nam"},
	"palestine":            {"Palestine", "Palestinian Territories", "Palestinian Territory", "West Bank", "Gaza Strip"},
}

// countryMatchRegex builds an anchored, case-insensitive regex matching a
// country in any of its known stored spellings.
func countryMatchRegex(country string) string {
	canon := canonicalCountry(country)
	key := normalizeCountry(canon)
	variants := []string{canon}
	variants = append(variants, rawCountryVariants[key]...)
	seen := map[string]bool{}
	parts := []string{}
	for _, v := range variants {
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		parts = append(parts, regexp.QuoteMeta(v))
	}
	return "^(" + strings.Join(parts, "|") + ")$"
}

func collegeMatchKey(name, country string) string {
	return normalizeCollegeName(name) + "|" + normalizeCountry(country)
}

// isUnknownCountry marks registry rows imported without a usable country.
// QS can supply the real one, so these are also matched by name alone.
func isUnknownCountry(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "unverified", "unknown", "n/a", "na", "-", "not specified":
		return true
	}
	return false
}

// QSYearInfo describes which QS edition is in use and why.
type QSYearInfo struct {
	Year     int   `json:"year"`
	Years    []int `json:"years"`
	Fallback bool  `json:"fallback"`
}

// ResolveLatestQSYear always computes the edition dynamically:
//  1. the current edition year, if that QS edition exists;
//  2. otherwise the highest edition at or below it;
//  3. otherwise the highest edition available.
func ResolveLatestQSYear(preferred int) QSYearInfo {
	info := QSYearInfo{Years: []int{}}
	if err := initMyColleges(); err != nil {
		return info
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	raw, err := config.QSRankingsCollection.Distinct(ctx, "ranking_year", bson.M{})
	if err != nil {
		return info
	}
	for _, v := range raw {
		switch n := v.(type) {
		case int32:
			info.Years = append(info.Years, int(n))
		case int64:
			info.Years = append(info.Years, int(n))
		case float64:
			info.Years = append(info.Years, int(n))
		}
	}
	if len(info.Years) == 0 {
		return info
	}
	sort.Sort(sort.Reverse(sort.IntSlice(info.Years)))
	if preferred <= 0 {
		preferred = editionYear(time.Now())
	}
	for _, y := range info.Years {
		if y == preferred {
			info.Year = y
			return info
		}
	}
	for _, y := range info.Years {
		if y <= preferred {
			info.Year = y
			info.Fallback = y != preferred
			return info
		}
	}
	info.Year = info.Years[0]
	info.Fallback = true
	return info
}

// LatestQSYear is the edition the admin UI treats as current. The section
// scraper's target year (from the course server) is authoritative because that
// is the year new content is being built for; if that edition has not been
// scraped yet, fall back to the highest QS edition at or below it.
func LatestQSYear() int {
	if target := MyCollegeTargetYear(); target > 0 {
		if info := ResolveLatestQSYear(target); info.Year > 0 {
			return info.Year
		}
	}
	return ResolveLatestQSYear(0).Year
}

// sourceList normalises the two shapes sources is stored in (bson.A from the
// driver, []string from tests/JSON) into a plain list.
func sourceList(v interface{}) []string {
	switch x := v.(type) {
	case bson.A:
		out := make([]string, 0, len(x))
		for _, item := range x {
			if s := strings.TrimSpace(fmt.Sprintf("%v", item)); s != "" {
				out = append(out, s)
			}
		}
		return out
	case []interface{}:
		out := make([]string, 0, len(x))
		for _, item := range x {
			if s := strings.TrimSpace(fmt.Sprintf("%v", item)); s != "" {
				out = append(out, s)
			}
		}
		return out
	case []string:
		out := make([]string, 0, len(x))
		for _, item := range x {
			if s := strings.TrimSpace(item); s != "" {
				out = append(out, s)
			}
		}
		return out
	case string:
		if strings.TrimSpace(x) != "" {
			return []string{strings.TrimSpace(x)}
		}
	}
	return nil
}

func hasExcelSource(d bson.M) bool {
	src := strings.TrimSpace(fmt.Sprintf("%v", d["source"]))
	// Legacy My College rows were imported before `sources` existed and have
	// neither field; they are still registry rows, not QS-only rows.
	if (src == "" || src == "<nil>") && len(sourceList(d["sources"])) == 0 {
		return true
	}
	if src == "excel" || src == "excel-upload" {
		return true
	}
	for _, value := range sourceList(d["sources"]) {
		if value == "excel" || value == "excel-upload" {
			return true
		}
	}
	return false
}

func hasQSSource(d bson.M) bool {
	if src := strings.TrimSpace(fmt.Sprintf("%v", d["source"])); src == "qs" {
		return true
	}
	for _, src := range sourceList(d["sources"]) {
		if src == "qs" {
			return true
		}
	}
	return false
}

// QSSyncResult summarises a QS import run.
type QSSyncResult struct {
	QSYear   int      `json:"qs_year"`
	QSRows   int      `json:"qs_rows"`
	Matched  int      `json:"matched"`
	Inserted int      `json:"inserted"`
	Updated  int      `json:"updated"`
	Merged   int      `json:"merged"`
	Stale    int      `json:"stale"`
	Skipped  int      `json:"skipped"`
	Errors   []string `json:"errors"`
}

// isHTTPKey reports whether a QS row key is a real URL (not a legacy normalised
// name some update rows used).
func isHTTPKey(s string) bool {
	s = strings.TrimSpace(s)
	return strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://")
}

// syncQSMu serialises QS syncs (manual button, automatic worker and the
// post-scrape hook can all trigger at once; the upserts are idempotent but
// concurrent dedupe merges are not worth racing).
var syncQSMu sync.Mutex

// SyncQSColleges upserts the current QS edition into my_colleges. Overlapping
// universities become one row with source "both"; QS-only rows are inserted
// with source "qs" so they can be run and scheduled. Rows that disappear from
// the current edition are retired instead of lingering in the "QS only" view,
// and duplicate registry rows are collapsed first so one university is never
// inserted twice.
func SyncQSColleges() (QSSyncResult, error) {
	syncQSMu.Lock()
	defer syncQSMu.Unlock()
	res := QSSyncResult{Errors: []string{}}
	if err := initMyColleges(); err != nil {
		return res, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	// Collapse duplicates before matching. Country aliases and the name-only
	// fallback live in MergeDuplicateMyColleges, so a QS row is never inserted
	// as a second copy of an existing My College row.
	if merged, merr := MergeDuplicateMyColleges(false); merr != nil {
		res.Errors = append(res.Errors, "duplicate merge: "+merr.Error())
	} else {
		res.Merged = merged.Deleted
	}

	// Use the same target edition the section scraper is building for. If that
	// edition is not scraped yet, ResolveLatestQSYear falls back to the newest
	// available edition.
	yearInfo := ResolveLatestQSYear(LatestQSYear())
	if yearInfo.Year == 0 {
		return res, fmt.Errorf("no QS ranking data found")
	}
	res.QSYear = yearInfo.Year

	cur, err := config.QSRankingsCollection.Find(ctx,
		bson.M{"ranking_year": yearInfo.Year},
		options.Find().SetSort(bson.D{{Key: "rank_order", Value: 1}, {Key: "key", Value: 1}}))
	if err != nil {
		return res, err
	}
	type qsRow struct {
		Name      string `bson:"name"`
		Country   string `bson:"country"`
		Rank      string `bson:"rank"`
		RankOrder int    `bson:"rank_order"`
		Score     string `bson:"score"`
		Key       string `bson:"key"`
	}
	var rows []qsRow
	if err := cur.All(ctx, &rows); err != nil {
		return res, err
	}
	cur.Close(ctx)
	res.QSRows = len(rows)

	// Index the registry once. Inactive QS rows are included so a college that
	// returns to a later edition can be reactivated instead of duplicated.
	existingCur, err := config.MyCollegesCollection.Find(ctx, bson.M{"$or": []bson.M{
		{"status": "active"},
		{"status": "inactive", "sources": "qs"},
		{"status": "inactive", "source": "qs"},
	}})
	if err != nil {
		return res, err
	}
	var existing []bson.M
	if err := existingCur.All(ctx, &existing); err != nil {
		return res, err
	}
	existingCur.Close(ctx)
	byKey := make(map[string]bson.M, len(existing))
	byNameAll := make(map[string][]bson.M, len(existing))
	byNameUnknown := make(map[string]bson.M)
	for _, d := range existing {
		name := normalizeCollegeName(fmt.Sprintf("%v", d["college_name"]))
		byKey[collegeMatchKey(fmt.Sprintf("%v", d["college_name"]), fmt.Sprintf("%v", d["country"]))] = d
		byNameAll[name] = append(byNameAll[name], d)
		if isUnknownCountry(fmt.Sprintf("%v", d["country"])) {
			byNameUnknown[name] = d
		}
	}

	for _, row := range rows {
		name := strings.TrimSpace(row.Name)
		country := strings.TrimSpace(row.Country)
		if name == "" {
			res.Skipped++
			continue
		}
		key := collegeMatchKey(name, country)
		match, ok := byKey[key]
		nameOnly := false
		if !ok && country == "" {
			// The scraper sometimes leaves the country empty; fall back to the
			// college's name so it is not reported as a missing QS college.
			if list := byNameAll[normalizeCollegeName(name)]; len(list) > 0 {
				match, ok = list[0], true
			}
		}
		if !ok {
			// Name-only fallback for rows whose country was never verified.
			if cand, found := byNameUnknown[normalizeCollegeName(name)]; found {
				match, ok = cand, true
			}
		}
		if !ok {
			// A unique registry name is the same university even when the two
			// sources disagree about the country label ("China" vs
			// "China (Mainland)", "Spain" vs "United States" for a bad Excel
			// row). Duplicates are collapsed before this loop, so a unique
			// name is safe to adopt.
			if list := byNameAll[normalizeCollegeName(name)]; len(list) == 1 {
				match, ok = list[0], true
				nameOnly = true
			}
		}
		if ok {
			// Existing college: attach QS data without renaming it.
			add := bson.A{"qs"}
			if hasExcelSource(match) {
				add = bson.A{"excel", "qs"}
			}
			set := bson.M{
				"qs_year":       yearInfo.Year,
				"qs_rank":       row.Rank,
				"qs_rank_order": row.RankOrder,
				"qs_score":      row.Score,
				"qs_key":        row.Key,
				"status":        "active",
				"updated_at":    time.Now().UTC(),
			}
			// Fill a missing/placeholder country, or correct the country when
			// the match came from a unique name rather than the country key.
			if nameOnly || isUnknownCountry(fmt.Sprintf("%v", match["country"])) {
				set["country"] = canonicalCountry(country)
			}
			_, uerr := config.MyCollegesCollection.UpdateOne(ctx, bson.M{"_id": match["_id"]}, bson.M{
				"$set":      set,
				"$addToSet": bson.M{"sources": bson.M{"$each": add}},
			})
			if uerr != nil {
				res.Errors = append(res.Errors, name+": "+uerr.Error())
				res.Skipped++
				continue
			}
			res.Matched++
			res.Updated++
			byKey[key] = match
			continue
		}

		if country == "" {
			// A new college cannot be created without a country.
			res.Skipped++
			continue
		}
		label := canonicalCountry(country)
		slug, serr := uniqueMyCollegeSlug(ctx, name, label)
		if serr != nil {
			res.Errors = append(res.Errors, name+": "+serr.Error())
			res.Skipped++
			continue
		}
		doc := bson.M{
			"college_name":  name,
			"college_slug":  slug,
			"country":       label,
			"source":        "qs",
			"sources":       bson.A{"qs"},
			"status":        "active",
			"qs_year":       yearInfo.Year,
			"qs_rank":       row.Rank,
			"qs_rank_order": row.RankOrder,
			"qs_score":      row.Score,
			"qs_key":        row.Key,
			"created_at":    time.Now().UTC(),
			"updated_at":    time.Now().UTC(),
		}
		if _, ierr := config.MyCollegesCollection.InsertOne(ctx, doc); ierr != nil {
			res.Errors = append(res.Errors, name+": "+ierr.Error())
			res.Skipped++
			continue
		}
		res.Inserted++
		// Track it so a duplicate QS row in the same file does not insert twice.
		byKey[key] = doc
	}

	// Retire rows that were QS-linked in an older edition but are not in the
	// current one. Both rows stay visible as My College rows; QS-only rows are
	// hidden until they reappear in a later QS file.
	staleCur, err := config.MyCollegesCollection.Find(ctx, bson.M{
		"sources": "qs",
		"$or": []bson.M{
			{"qs_year": bson.M{"$ne": yearInfo.Year}},
			{"qs_year": bson.M{"$exists": false}},
		},
	})
	if err != nil {
		res.Errors = append(res.Errors, "stale QS scan: "+err.Error())
		return res, nil
	}
	var stale []bson.M
	if err := staleCur.All(ctx, &stale); err != nil {
		staleCur.Close(ctx)
		res.Errors = append(res.Errors, "stale QS decode: "+err.Error())
		return res, nil
	}
	staleCur.Close(ctx)
	now := time.Now().UTC()
	for _, d := range stale {
		id := d["_id"]
		if hasExcelSource(d) {
			set := bson.M{"updated_at": now}
			if strings.TrimSpace(fmt.Sprintf("%v", d["source"])) == "qs" {
				set["source"] = "excel"
			}
			_, _ = config.MyCollegesCollection.UpdateOne(ctx, bson.M{"_id": id}, bson.M{
				"$pull":  bson.M{"sources": "qs"},
				"$unset": bson.M{"qs_year": "", "qs_rank": "", "qs_rank_order": "", "qs_score": "", "qs_key": ""},
				"$set":   set,
			})
		} else {
			_, _ = config.MyCollegesCollection.UpdateOne(ctx, bson.M{"_id": id}, bson.M{
				"$set": bson.M{"status": "inactive", "updated_at": now},
			})
		}
		res.Stale++
	}
	return res, nil
}
