package studentsvc

import (
	"context"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"gobackend/config"
	"gobackend/models"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo/options"
	"golang.org/x/text/unicode/norm"
)

// MaxSurveyDisciplines caps the multi-select so a student cannot ask for the
// whole catalogue at once (which would make every college a "match").
const MaxSurveyDisciplines = 3

// ---------------------------------------------------------------------------
// Discipline multi-select
// ---------------------------------------------------------------------------

// normalizeDisciplineIDs merges the legacy single value with the new list,
// trims, de-duplicates (case-insensitively), preserves order and caps the
// result. The first entry is always what DisciplineID should be set to.
func normalizeDisciplineIDs(primary string, ids []string) []string {
	out := make([]string, 0, MaxSurveyDisciplines)
	seen := map[string]bool{}
	add := func(raw string) {
		v := strings.TrimSpace(raw)
		if v == "" {
			return
		}
		key := strings.ToLower(v)
		if seen[key] || len(out) >= MaxSurveyDisciplines {
			return
		}
		seen[key] = true
		out = append(out, v)
	}
	add(primary)
	for _, id := range ids {
		add(id)
	}
	return out
}

// NormalizeDisciplineIDs is the exported form of the multi-select normaliser,
// used by callers outside this package (the RAG controller).
func NormalizeDisciplineIDs(primary string, ids []string) []string {
	return normalizeDisciplineIDs(primary, ids)
}

// surveyDisciplineIDs returns the stored disciplines of a survey, tolerating
// rows written before the multi-select existed.
func surveyDisciplineIDs(s *models.StudentSurvey) []string {
	if s == nil {
		return nil
	}
	if len(s.DisciplineIDs) > 0 {
		return normalizeDisciplineIDs("", s.DisciplineIDs)
	}
	return normalizeDisciplineIDs(s.DisciplineID, nil)
}

// disciplineKeywordsFor unions the keyword lists of every selected discipline.
// Matching on any of them makes a college a candidate; the number of distinct
// disciplines that matched is used as a small tie-break bonus later.
func disciplineKeywordsFor(ctx context.Context, ids []string) (names []string, keywords []string) {
	seen := map[string]bool{}
	for _, set := range disciplineKeywordSets(ctx, ids) {
		if strings.TrimSpace(set.Name) != "" {
			names = append(names, set.Name)
		}
		for _, kw := range set.Keywords {
			key := strings.ToLower(strings.TrimSpace(kw))
			if key == "" || seen[key] {
				continue
			}
			seen[key] = true
			keywords = append(keywords, kw)
		}
	}
	return names, keywords
}

// DisciplineKeywords is one selected discipline with the text it should match.
type DisciplineKeywords struct {
	Name     string
	Keywords []string
}

// disciplineKeywordSets resolves every selected discipline once so the matcher
// can count how many of them a single college satisfies.
func disciplineKeywordSets(ctx context.Context, ids []string) []DisciplineKeywords {
	out := make([]DisciplineKeywords, 0, len(ids))
	for _, id := range ids {
		name, kws := disciplineKeywords(ctx, id)
		out = append(out, DisciplineKeywords{Name: name, Keywords: kws})
	}
	return out
}

// countDisciplineMatches reports how many of the selected disciplines a college
// plausibly serves, using the same text fields as the shortlist query.
func countDisciplineMatches(doc map[string]interface{}, sets []DisciplineKeywords) int {
	if len(sets) == 0 {
		return 0
	}
	haystack := strings.ToLower(strings.Join([]string{
		str(doc["college_name"]),
		strings.Join(stringSlice(doc["departments"]), " "),
		strings.Join(stringSlice(doc["ug_programs"]), " "),
		strings.Join(stringSlice(doc["pg_programs"]), " "),
	}, " "))
	if strings.TrimSpace(haystack) == "" {
		return 0
	}
	matches := 0
	for _, set := range sets {
		for _, kw := range set.Keywords {
			if kw == "" {
				continue
			}
			if strings.Contains(haystack, strings.ToLower(kw)) {
				matches++
				break
			}
		}
	}
	return matches
}

// ---------------------------------------------------------------------------
// Ranking filter (Top N / explicit band)
// ---------------------------------------------------------------------------

var (
	reRankTop   = regexp.MustCompile(`(?i)top\s*([0-9]+)`)
	reRankRange = regexp.MustCompile(`([0-9]+)\s*[-–—to]{1,3}\s*([0-9]+)`)
	reRankAny   = regexp.MustCompile(`[0-9]+`)
)

// rankFilterFromAnswers recovers the ranking the student picked in the
// "Quality/ranking" block. Older surveys only stored the answer text, and the
// wizard could post any priority combination, so every block is scanned.
func rankFilterFromAnswers(answers map[string]map[string]string) *models.RankFilter {
	// "Do you prefer world ranking?" = No means the student opted out, even if a
	// band is still recorded in the follow-up question.
	for _, block := range answers {
		for question, value := range block {
			if strings.Contains(strings.ToLower(question), "world ranking") &&
				strings.EqualFold(strings.TrimSpace(value), "no") {
				return nil
			}
		}
	}
	for _, block := range answers {
		for question, value := range block {
			if !strings.Contains(strings.ToLower(question), "rank") &&
				!strings.Contains(strings.ToLower(question), "university") {
				continue
			}
			if f := parseRankAnswer(value); f != nil {
				return f
			}
		}
	}
	// Second pass: any answer that is *exactly* "Top N". A loose numeric scan
	// here used to read a budget ("10-20 lakhs") as a ranking band.
	reTopOnly := regexp.MustCompile(`(?i)^\s*top\s*[0-9]+\s*$`)
	for _, block := range answers {
		for _, value := range block {
			if !reTopOnly.MatchString(value) {
				continue
			}
			if f := parseRankAnswer(value); f != nil {
				return f
			}
		}
	}
	return nil
}

// parseRankAnswer turns "Top 500", "top 50" or "300 - 800" into a filter.
func parseRankAnswer(raw string) *models.RankFilter {
	v := strings.TrimSpace(raw)
	if v == "" {
		return nil
	}
	// Exact phrases only: a free-text answer like "Dubai" must not become an
	// AI request.
	if lower := strings.ToLower(v); lower == "ai" || lower == "decide by ai" {
		return &models.RankFilter{Mode: "ai"}
	}
	if m := reRankTop.FindStringSubmatch(v); m != nil {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
			return normalizeRankFilter(&models.RankFilter{Mode: "top", Max: n})
		}
	}
	if m := reRankRange.FindStringSubmatch(v); m != nil {
		lo, err1 := strconv.Atoi(m[1])
		hi, err2 := strconv.Atoi(m[2])
		if err1 == nil && err2 == nil && lo > 0 && hi >= lo {
			return normalizeRankFilter(&models.RankFilter{Mode: "range", Min: lo, Max: hi})
		}
	}
	return nil
}

// MaxRankBand bounds what "Top N" / "a–b" can ask for. Beyond this the filter
// is meaningless (the catalogue has a few thousand ranked universities) and a
// typo like "Top 5000000" should not reach the query.
const MaxRankBand = 5000

// normalizeRankFilter fills the missing bound of a band, clamps it to a sane
// range and rejects nonsense.
func normalizeRankFilter(f *models.RankFilter) *models.RankFilter {
	if f == nil {
		return nil
	}
	out := &models.RankFilter{Mode: strings.ToLower(strings.TrimSpace(f.Mode)), Min: f.Min, Max: f.Max}
	switch out.Mode {
	case "top":
		if out.Max <= 0 {
			return nil
		}
		out.Min = 1
		if out.Max > MaxRankBand {
			out.Max = MaxRankBand
		}
	case "range":
		if out.Min <= 0 && out.Max > 0 {
			out.Min = 1
		}
		if out.Max <= 0 && out.Min > 0 {
			out.Max = out.Min
		}
		if out.Min <= 0 || out.Max < out.Min {
			return nil
		}
		if out.Min > MaxRankBand {
			return nil
		}
		if out.Max > MaxRankBand {
			out.Max = MaxRankBand
		}
	case "ai":
		// "Decide by AI" applies no ranking restriction; the recommender
		// chooses from every candidate.
		return out
	case "", "all", "any":
		return nil
	default:
		return nil
	}
	return out
}

// containsRank reports whether a rank falls inside the band.
func containsRank(f *models.RankFilter, rank int) bool {
	if f == nil {
		return true
	}
	if rank <= 0 {
		return false
	}
	if f.Min > 0 && rank < f.Min {
		return false
	}
	if f.Max > 0 && rank > f.Max {
		return false
	}
	return true
}

// ---------------------------------------------------------------------------
// QS ranking index (name -> best world rank)
// ---------------------------------------------------------------------------

var (
	qsRankMu     sync.RWMutex
	qsRankCache  map[string]int
	qsRankYear   int
	qsRankExpiry time.Time
)

const qsRankTTL = 10 * time.Minute

// qsRankIndex is the QS world ranking keyed by a folded university name. It is
// cached because the survey history resolves a shortlist per row. The map is
// published once and never mutated, so readers need no lock beyond RLock.
func qsRankIndex(ctx context.Context) map[string]int {
	// Find Your Fit must rank against the *current* edition, never a blend of
	// every imported year. Read the latest year first; a new import invalidates
	// the cached map immediately even before the TTL expires.
	year := latestQSYearForStudents(ctx)

	qsRankMu.RLock()
	if qsRankCache != nil && qsRankYear == year && time.Now().Before(qsRankExpiry) {
		cached := qsRankCache
		qsRankMu.RUnlock()
		return cached
	}
	qsRankMu.RUnlock()

	qsRankMu.Lock()
	defer qsRankMu.Unlock()
	if qsRankCache != nil && qsRankYear == year && time.Now().Before(qsRankExpiry) {
		return qsRankCache
	}

	filter := bson.M{"rank_order": bson.M{"$gt": 0}}
	if year > 0 {
		filter["ranking_year"] = year
	}
	cur, err := config.QSRankingsCollection.Find(ctx, filter,
		options.Find().SetProjection(bson.M{"name": 1, "rank_order": 1}))
	if err != nil {
		// Keep whatever we had rather than dropping ranking entirely.
		if qsRankCache != nil {
			return qsRankCache
		}
		return map[string]int{}
	}
	defer cur.Close(ctx)

	index := make(map[string]int, 2048)
	for cur.Next(ctx) {
		var row struct {
			Name      string `bson:"name"`
			RankOrder int    `bson:"rank_order"`
		}
		if err := cur.Decode(&row); err != nil {
			continue
		}
		key := foldUniversityName(row.Name)
		if key == "" || row.RankOrder <= 0 {
			continue
		}
		if prev, ok := index[key]; !ok || row.RankOrder < prev {
			index[key] = row.RankOrder
		}
	}
	qsRankCache = index
	qsRankYear = year
	qsRankExpiry = time.Now().Add(qsRankTTL)
	return index
}

// latestQSYearForStudents returns the edition the rank index must use. The
// importer keeps qs_rankings_meta._id=latest in sync; the max distinct year is
// the fallback for databases seeded without the meta document.
func latestQSYearForStudents(ctx context.Context) int {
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

// qsRankYearNow reports the edition the cached rank index was built from.
func qsRankYearNow() int {
	qsRankMu.RLock()
	defer qsRankMu.RUnlock()
	return qsRankYear
}

// foldUniversityName lowercases, strips accents and keeps only alphanumerics so
// "Badji Mokhtar University – Annaba" and "badji mokhtar university - annaba"
// compare equal.
func foldUniversityName(s string) string {
	s = norm.NFD.String(strings.ToLower(strings.TrimSpace(s)))
	var b strings.Builder
	space := false
	for _, r := range s {
		switch {
		case unicode.Is(unicode.Mn, r): // combining accent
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
	// QS writes "The University of Melbourne"; the catalogue writes "University
	// of Melbourne". A leading article is not part of the institution's name.
	for strings.HasPrefix(folded, "the ") {
		folded = strings.TrimSpace(strings.TrimPrefix(folded, "the "))
	}
	// Names that are translated or ordered differently in QS. Keep this list
	// small and explicit; guessing from substrings is how the wrong university
	// gets the wrong rank.
	if alias, ok := qsUniversityAliases[folded]; ok {
		return alias
	}
	return folded
}

var qsUniversityAliases = map[string]string{
	"austral university": "universidad austral",
}

// worldRankOf returns the QS world ranking for a college. Other ranking bodies
// (THE, ARWU, US News, QS Asia) are deliberately not used here: a "QS Top 500"
// filter must never accept a THE rank simply because QS is missing.
func worldRankOf(doc map[string]interface{}, qsIndex map[string]int) int {
	if rank, ok := qsIndex[foldUniversityName(str(doc["college_name"]))]; ok && rank > 0 {
		return rank
	}
	return qsRankFromDoc(doc)
}

// qsRankFromDoc reads only QS-labelled fields from a college document.
func qsRankFromDoc(doc map[string]interface{}) int {
	for _, path := range []string{"rankings.qs_world_rank", "rankings.qs_world"} {
		if r, ok := rankFromValue(nested(doc, path)); ok {
			return r
		}
	}
	if v := nested(doc, "global_ranking"); v != nil {
		if s := str(v); s != "" && strings.Contains(strings.ToUpper(s), "QS") {
			if r, ok := rankFromValue(v); ok {
				return r
			}
		}
	}
	return 0
}

// ---------------------------------------------------------------------------
// Country resolution
// ---------------------------------------------------------------------------

// resolveCountryName converts whatever the survey stored into the country name
// used by college_details. New surveys store the name, but imported rows and
// older API clients could store the countries-master ObjectID.
// isAllCountries reports whether a stored country value is the wizard's
// "All countries" choice rather than a real country.
func isAllCountries(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "all", "all countries", "any", "any country":
		return true
	}
	return false
}

func resolveCountryName(ctx context.Context, value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	// The survey offers "All countries" as its first choice; it means "no
	// country filter", not a country literally named "all".
	if isAllCountries(value) {
		return ""
	}

	// 1. Countries master by _id (hex ObjectID or plain string key).
	filters := []bson.M{{"_id": value}}
	if oid, err := primitive.ObjectIDFromHex(value); err == nil {
		filters = append(filters, bson.M{"_id": oid})
	}
	for _, filter := range filters {
		var row struct {
			Name string `bson:"name"`
		}
		if config.CountriesCollection.FindOne(ctx, filter).Decode(&row) == nil && strings.TrimSpace(row.Name) != "" {
			return strings.TrimSpace(row.Name)
		}
	}

	// 2. Already a name — return the catalogue's own spelling when it differs
	// only by case ("united states" -> "United States").
	var doc struct {
		Country string `bson:"country"`
	}
	err := config.CollegeCollection.FindOne(ctx,
		bson.M{"country": bson.M{"$regex": "^" + regexpQuote(value) + "$", "$options": "i"}},
		options.FindOne().SetProjection(bson.M{"country": 1})).Decode(&doc)
	if err == nil && strings.TrimSpace(doc.Country) != "" {
		return strings.TrimSpace(doc.Country)
	}

	// 3. Legacy rows stored the college's _id instead of a country.
	if oid, err := primitive.ObjectIDFromHex(value); err == nil {
		var col struct {
			Country string `bson:"country"`
		}
		if config.CollegeCollection.FindOne(ctx, bson.M{"_id": oid},
			options.FindOne().SetProjection(bson.M{"country": 1})).Decode(&col) == nil {
			return strings.TrimSpace(col.Country)
		}
	}

	return value
}

// aliasedCountry matches a country name against a whitelist of common aliases
// so "USA" and "United States" never silently produce an empty shortlist.
func countryAliases(name string) []string {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "usa", "us", "u.s.", "u.s.a.", "united states of america":
		return []string{"United States"}
	case "uk", "u.k.", "great britain", "england", "britain":
		return []string{"United Kingdom"}
	case "uae", "u.a.e.", "emirates":
		return []string{"United Arab Emirates"}
	case "south korea", "korea":
		return []string{"South Korea"}
	}
	return nil
}
