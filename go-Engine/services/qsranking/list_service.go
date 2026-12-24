package qsranking

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"gobackend/config"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo/options"
	"golang.org/x/text/unicode/norm"
)

type RankingListItem struct {
	RankingYear int    `bson:"ranking_year" json:"ranking_year"`
	Rank        string `bson:"rank" json:"rank"`
	RankOrder   int    `bson:"rank_order" json:"rank_order"`
	Score       string `bson:"score" json:"score"`
	Name        string `bson:"name" json:"name"`
	InnerURL    string `bson:"inner_url" json:"inner_url"`
	Location    string `bson:"location" json:"location"`
	Country     string `bson:"country" json:"country"`
	LogoURL     string `bson:"logo_url" json:"logo_url"`
	LogoPath    string `bson:"logo_path" json:"logo_path"`
	IsQSRanked  bool   `bson:"is_qs_ranked" json:"is_qs_ranked"`
	// Source tells the UI whether a row is a detailed college profile
	// (college_details) or a QS ranking row. The All colleges tab lists the
	// profiles first, then the QS rows.
	Source string `bson:"-" json:"source"`
	// RankLabel / ScoreLabel let a college profile show whichever ranking body
	// it actually has (QS, THE, ARWU, a regional table, a subject table, ...)
	// while the QS rows keep their existing "Rank" / "Overall score" labels.
	RankLabel  string `json:"rank_label,omitempty"`
	RankDetail string `json:"rank_detail,omitempty"`
	ScoreLabel string `json:"score_label,omitempty"`
	// Tied records QS's "=" marker, which is stripped from Rank so the UI can
	// print a plain number next to a short "tied" hint.
	Tied bool `bson:"tied" json:"tied"`
}

func ListDirectory(ctx context.Context, page, perPage, year int, filters RankingFilters) (*RankingListResponse, error) {
	if page < 1 {
		page = 1
	}
	if perPage < 1 {
		perPage = 25
	}
	if perPage > 100 {
		perPage = 100
	}
	if year < 1 {
		year = latestRankingYear(ctx)
	}
	search := strings.TrimSpace(filters.Search)
	country := strings.TrimSpace(filters.Country)

	// The All colleges tab is the detailed college_details collection first,
	// followed by the QS rows for the selected edition. The two are counted and
	// paginated together so the page shows a single, continuous list.
	collegeFilter := bson.M{}
	qsFilter := bson.M{"ranking_year": year}
	if search != "" {
		safe := regexp.QuoteMeta(search)
		pattern := bson.M{"$regex": safe, "$options": "i"}
		collegeFilter["$or"] = bson.A{
			bson.M{"college_name": pattern},
			bson.M{"location": pattern},
			bson.M{"country": pattern},
		}
		qsFilter["$or"] = bson.A{
			bson.M{"name": pattern},
			bson.M{"location": pattern},
			bson.M{"country": pattern},
		}
	}
	if country != "" {
		collegeFilter["country"] = country
		qsFilter["country"] = country
	}

	var collegeConds []bson.M
	var qsConds []bson.M
	if discipline := strings.TrimSpace(filters.Discipline); discipline != "" {
		if cond := collegeDisciplineFilter(discipline); cond != nil {
			collegeConds = append(collegeConds, cond)
		}
		qsConds = append(qsConds, bson.M{"disciplines": discipline})
	}
	if format := strings.TrimSpace(filters.Format); format != "" {
		if cond := collegeFormatFilter(format); cond != nil {
			collegeConds = append(collegeConds, cond)
		}
		qsConds = append(qsConds, bson.M{"formats": format})
	}
	if degree := strings.TrimSpace(filters.Degree); degree != "" {
		if cond := collegeDegreeFilter(degree); cond != nil {
			collegeConds = append(collegeConds, cond)
		}
		qsConds = append(qsConds, bson.M{"degrees": degree})
	}
	if program := strings.TrimSpace(filters.SpecialProgram); program != "" {
		if cond := collegeSpecialProgramFilter(program); cond != nil {
			collegeConds = append(collegeConds, cond)
		}
		qsConds = append(qsConds, bson.M{"special_programs": program})
	}
	if len(collegeConds) > 0 {
		collegeFilter["$and"] = bsonA(collegeConds)
	}
	if len(qsConds) > 0 {
		qsFilter["$and"] = bsonA(qsConds)
	}

	collegeTotal, err := config.CollegeCollection.CountDocuments(ctx, collegeFilter)
	if err != nil {
		return nil, fmt.Errorf("count college profiles: %w", err)
	}
	qsTotal, err := config.QSRankingsCollection.CountDocuments(ctx, qsFilter)
	if err != nil {
		return nil, fmt.Errorf("count QS rankings: %w", err)
	}

	skip := int64((page - 1) * perPage)
	items := make([]RankingListItem, 0, perPage)

	// 1. Detailed college profiles first.
	if skip < collegeTotal {
		limit := int64(perPage)
		if remaining := collegeTotal - skip; remaining < limit {
			limit = remaining
		}
		projection := bson.M{
			"_id": 0, "college_name": 1, "country": 1, "location": 1, "slug": 1,
			"rankings": 1,
		}
		cursor, ferr := config.CollegeCollection.Find(ctx, collegeFilter,
			options.Find().
				SetSort(bson.D{{Key: "college_name", Value: 1}}).
				SetSkip(skip).
				SetLimit(limit).
				SetProjection(projection))
		if ferr != nil {
			return nil, fmt.Errorf("find college profiles: %w", ferr)
		}
		for cursor.Next(ctx) {
			var row struct {
				CollegeName string                 `bson:"college_name"`
				Country     string                 `bson:"country"`
				Location    string                 `bson:"location"`
				Slug        string                 `bson:"slug"`
				Rankings    map[string]interface{} `bson:"rankings"`
			}
			if cursor.Decode(&row) != nil || strings.TrimSpace(row.CollegeName) == "" {
				continue
			}
			rankInfo := deriveCollegeRank(row.Rankings)
			items = append(items, RankingListItem{
				RankingYear: year,
				Name:        row.CollegeName,
				Country:     row.Country,
				Location:    row.Location,
				InnerURL:    "/college-details/" + url.PathEscape(row.CollegeName),
				Source:      "college",
				Rank:        rankInfo.Rank,
				RankLabel:   rankInfo.Label,
				RankDetail:  rankInfo.Detail,
				Score:       rankInfo.Score,
				ScoreLabel:  rankInfo.ScoreLabel,
			})
		}
		cursor.Close(ctx)
	}

	// 2. QS rows follow, continuing the same page window.
	if remaining := perPage - len(items); remaining > 0 {
		qsSkip := int64(0)
		if skip > collegeTotal {
			qsSkip = skip - collegeTotal
		}
		projection := bson.M{
			"_id": 0, "ranking_year": 1, "rank": 1, "rank_order": 1,
			"score": 1, "tied": 1, "name": 1, "inner_url": 1, "location": 1,
			"country": 1, "logo_url": 1, "logo_path": 1,
		}
		cursor, ferr := config.QSRankingsCollection.Find(ctx, qsFilter,
			options.Find().
				SetSort(bson.D{{Key: "rank_order", Value: 1}, {Key: "name", Value: 1}}).
				SetSkip(qsSkip).
				SetLimit(int64(remaining)).
				SetProjection(projection))
		if ferr != nil {
			return nil, fmt.Errorf("find QS rankings: %w", ferr)
		}
		var qsItems []RankingListItem
		if derr := cursor.All(ctx, &qsItems); derr != nil {
			cursor.Close(ctx)
			return nil, fmt.Errorf("decode QS rankings: %w", derr)
		}
		cursor.Close(ctx)
		for i := range qsItems {
			qsItems[i].Source = "qs"
		}
		items = append(items, qsItems...)
	}

	// Copy the selected edition's rank onto the college profile cards so a
	// profile shows its QS standing without hiding that it is a profile.
	attachDirectoryRanks(ctx, items, year)

	countries := collegeAndRankingCountries(ctx, year)
	total := collegeTotal + qsTotal
	return &RankingListResponse{
		Items:          items,
		Countries:      countries,
		Page:           page,
		PerPage:        perPage,
		TotalItems:     total,
		CollegeItems:   collegeTotal,
		QSItems:        qsTotal,
		TotalPages:     int(math.Ceil(float64(total) / float64(perPage))),
		Year:           year,
		AvailableYears: rankingYears(ctx),
		Cache:          "mongodb",
	}, nil
}

// collegeAndRankingCountries merges the country values the filter can target:
// every country present in the selected QS edition plus the countries used by
// the detailed college profiles.
func collegeAndRankingCountries(ctx context.Context, year int) []string {
	set := make(map[string]struct{}, 128)
	if values, err := rankingCountries(ctx, year); err == nil {
		for _, value := range values {
			set[value] = struct{}{}
		}
	}
	if values, err := config.CollegeCollection.Distinct(ctx, "country", bson.M{"country": bson.M{"$ne": ""}}); err == nil {
		for _, value := range values {
			if country, ok := value.(string); ok && strings.TrimSpace(country) != "" {
				set[country] = struct{}{}
			}
		}
	}
	countries := make([]string, 0, len(set))
	for country := range set {
		countries = append(countries, country)
	}
	sort.Strings(countries)
	return countries
}

func bsonA(conditions []bson.M) bson.A {
	out := make(bson.A, 0, len(conditions))
	for _, condition := range conditions {
		out = append(out, condition)
	}
	return out
}

var disciplinePatterns = map[string]string{
	"Business & Management":    `business|management|finance|economic|account|marketing|mba|commerce|entrepreneur`,
	"Engineering & Technology": `engineering|technology|technical|computer|information|data|electronic|mechanical|civil|chemical|industrial`,
	"Computer Science":         `computer|software|information technology|data science|artificial intelligence|computing|cyber`,
	"Medicine & Health":        `medic|health|nursing|pharmacy|dent|clinical|biomedical|physiotherap`,
	"Arts & Humanities":        `arts|humanities|history|philosoph|literature|language|linguistic|theology|design|music|theatre`,
	"Natural Sciences":         `science|physics|chemistry|biology|mathemat|statistic|environment|geolog|astronom`,
	"Social Sciences":          `social|sociolog|psycholog|politic|international relations|communication|journalism|anthropolog|economic`,
	"Law":                      `law|legal`,
	"Education":                `education|teaching|pedagog`,
}

// collegeDisciplineFilter maps the QS discipline names to the college_details
// programme/department text, because the detailed collection has no
// disciplines column of its own.
func collegeDisciplineFilter(discipline string) bson.M {
	pattern, ok := disciplinePatterns[discipline]
	if !ok {
		return nil
	}
	re := bson.M{"$regex": pattern, "$options": "i"}
	return bson.M{"$or": bson.A{
		bson.M{"departments": re},
		bson.M{"ug_programs": re},
		bson.M{"pg_programs": re},
		bson.M{"phd_programs": re},
	}}
}

func collegeFormatFilter(format string) bson.M {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "on-campus":
		return bson.M{"$or": bson.A{
			bson.M{"location": bson.M{"$exists": true, "$ne": ""}},
			bson.M{"campus_area": bson.M{"$exists": true, "$ne": ""}},
		}}
	case "blended":
		re := bson.M{"$regex": `blended|hybrid|online`, "$options": "i"}
		return bson.M{"$or": bson.A{
			bson.M{"about": re},
			bson.M{"summary": re},
			bson.M{"ug_programs": re},
			bson.M{"pg_programs": re},
			bson.M{"phd_programs": re},
		}}
	}
	return nil
}

func collegeDegreeFilter(degree string) bson.M {
	var field string
	switch strings.ToLower(strings.TrimSpace(degree)) {
	case "undergraduate":
		field = "ug_programs"
	case "postgraduate":
		field = "pg_programs"
	case "phd":
		field = "phd_programs"
	default:
		return nil
	}
	return bson.M{field: bson.M{"$exists": true, "$ne": bson.A{}}}
}

func collegeSpecialProgramFilter(program string) bson.M {
	var pattern string
	switch strings.ToLower(strings.TrimSpace(program)) {
	case "executive":
		pattern = `executive|emba|exec ed`
	case "joint":
		pattern = `joint|dual degree|dual-degree|collaborat`
	default:
		return nil
	}
	re := bson.M{"$regex": pattern, "$options": "i"}
	return bson.M{"$or": bson.A{
		bson.M{"ug_programs": re},
		bson.M{"pg_programs": re},
		bson.M{"phd_programs": re},
		bson.M{"about": re},
		bson.M{"summary": re},
	}}
}

// attachDirectoryRanks copies the current edition's QS rank onto college
// profile rows. College names and QS names differ just enough (aliases in
// parentheses, "Universidad Austral" vs "Austral University") that an exact
// lookup leaves real rows unranked, so matching falls back to a normalised
// alias and then to a unique token set.
func attachDirectoryRanks(ctx context.Context, items []RankingListItem, year int) {
	if year < 1 || len(items) == 0 {
		return
	}
	hasCollege := false
	for _, item := range items {
		if item.Source == "college" {
			hasCollege = true
			break
		}
	}
	if !hasCollege {
		return
	}

	projection := options.Find().SetProjection(bson.M{
		"_id": 0, "name": 1, "rank": 1, "rank_order": 1, "score": 1, "tied": 1,
	})
	cursor, err := config.QSRankingsCollection.Find(ctx, bson.M{"ranking_year": year}, projection)
	if err != nil {
		return
	}
	defer cursor.Close(ctx)

	exact := make(map[string]RankingListItem, 1600)
	alias := make(map[string]RankingListItem, 1600)
	tokens := make(map[string][]RankingListItem, 1600)
	for cursor.Next(ctx) {
		var row RankingListItem
		if cursor.Decode(&row) != nil {
			continue
		}
		exact[directoryNameKey(row.Name)] = row
		aliasKey := aliasNameKey(row.Name)
		if _, exists := alias[aliasKey]; !exists {
			alias[aliasKey] = row
		}
		if tokenKey := tokenNameKey(row.Name); tokenKey != "" {
			tokens[tokenKey] = append(tokens[tokenKey], row)
		}
	}

	for i := range items {
		if items[i].Source != "college" {
			continue
		}
		row, found := exact[directoryNameKey(items[i].Name)]
		if !found {
			row, found = alias[aliasNameKey(items[i].Name)]
		}
		if !found {
			if candidates := tokens[tokenNameKey(items[i].Name)]; len(candidates) == 1 {
				row, found = candidates[0], true
			}
		}
		if !found {
			continue
		}
		items[i].Rank = row.Rank
		items[i].RankOrder = row.RankOrder
		items[i].RankingYear = year
		items[i].Tied = row.Tied
		items[i].RankLabel = "QS rank"
		items[i].RankDetail = fmt.Sprintf("QS World University Rankings %d", year)
		if score := strings.TrimSpace(row.Score); score != "" && !strings.EqualFold(score, "n/a") {
			items[i].Score = score
			items[i].ScoreLabel = "Overall score"
		}
	}
}

var (
	rankValueRe   = regexp.MustCompile(`\d[\d,]*(?:\s*[-–]\s*\d+)?\+?`)
	parenthetical = regexp.MustCompile(`\([^)]*\)`)
)

func directoryNameKey(name string) string {
	return foldDirectoryName(name)
}

func aliasNameKey(name string) string {
	return foldDirectoryName(parenthetical.ReplaceAllString(name, " "))
}

var rankNameStopwords = map[string]struct{}{
	"the": {}, "of": {}, "and": {}, "for": {}, "at": {}, "in": {}, "on": {},
	"de": {}, "del": {}, "la": {}, "el": {}, "los": {}, "las": {},
	"university": {}, "universidad": {}, "universite": {}, "universitat": {},
	"college": {}, "school": {}, "institute": {}, "academy": {},
}

func tokenNameKey(name string) string {
	parts := strings.Fields(aliasNameKey(name))
	kept := make([]string, 0, len(parts))
	for _, part := range parts {
		if _, skip := rankNameStopwords[part]; skip {
			continue
		}
		kept = append(kept, part)
	}
	sort.Strings(kept)
	return strings.Join(kept, " ")
}

func foldDirectoryName(name string) string {
	name = norm.NFD.String(strings.ToLower(strings.TrimSpace(name)))
	var b strings.Builder
	for _, r := range name {
		switch {
		case unicode.Is(unicode.Mn, r):
			continue
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		default:
			b.WriteByte(' ')
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

// collegeRankInfo is the fallback ranking a college profile can show when the
// QS overall table has no row for it.
type collegeRankInfo struct {
	Rank       string
	Label      string
	Detail     string
	Score      string
	ScoreLabel string
}

func deriveCollegeRank(rankings map[string]interface{}) collegeRankInfo {
	info := collegeRankInfo{}
	if len(rankings) == 0 {
		return info
	}

	priority := []struct {
		key   string
		label string
	}{
		{"qs_world_rank", "QS rank"},
		{"qs_world", "QS rank"},
		{"the_world_rank", "THE rank"},
		{"the_world", "THE rank"},
		{"arwu_shanghai_rank", "ARWU rank"},
		{"us_news_global_rank", "US News rank"},
		{"qs_regional_rank", "QS regional rank"},
		{"qs_asia_rank", "QS Asia rank"},
		{"qs_asia", "QS Asia rank"},
		{"national_rank", "National rank"},
		{"state_rank", "State rank"},
		{"nirf_rank_or_band", "NIRF rank"},
		{"nirf_rank", "NIRF rank"},
		{"nirf_2025", "NIRF rank"},
	}
	for _, candidate := range priority {
		text := rankText(rankings[candidate.key])
		if text == "" {
			continue
		}
		info.Rank = shortRank(text)
		info.Label = refineRankLabel(candidate.label, text)
		info.Detail = rankDetailText(text)
		break
	}

	if info.Rank == "" {
		info = fallbackRankFromPath(rankings, info)
	}
	info.Score, info.ScoreLabel = deriveCollegeScore(rankings)
	return info
}

func fallbackRankFromPath(rankings map[string]interface{}, info collegeRankInfo) collegeRankInfo {
	if entries := asSlice(rankings["five_year_ranking_path"]); entries != nil {
		bestYear := -1
		for _, raw := range entries {
			entry := asMap(raw)
			if entry == nil {
				continue
			}
			text := rankText(entry["rank_or_band"])
			category := toText(entry["category"])
			if text == "" || strings.Contains(strings.ToLower(category), "accredit") {
				continue
			}
			year := toInt(entry["year"])
			if year < bestYear {
				continue
			}
			info.Rank = shortRank(text)
			info.Label = fallbackRankLabel(toText(entry["ranking_body"]), category)
			info.Detail = joinRankDetail(toText(entry["ranking_body"]), category, year)
			bestYear = year
		}
		if info.Rank != "" {
			return info
		}
	}
	if entries := asSlice(rankings["department_rankings"]); entries != nil {
		for _, raw := range entries {
			entry := asMap(raw)
			if entry == nil {
				continue
			}
			text := rankText(entry["rank"])
			if text == "" {
				continue
			}
			body := toText(entry["ranking_body"])
			info.Rank = shortRank(text)
			info.Label = fallbackRankLabel(body, toText(entry["department"]))
			info.Detail = joinRankDetail(body, toText(entry["department"]), toInt(entry["year"]))
			return info
		}
	}
	return info
}

func fallbackRankLabel(body, category string) string {
	combined := strings.ToLower(body + " " + category)
	switch {
	case strings.Contains(combined, "qs") && strings.Contains(combined, "mba"):
		return "QS MBA rank"
	case strings.Contains(combined, "qs") && (strings.Contains(combined, "subject") || strings.Contains(combined, "master")):
		return "QS subject rank"
	case strings.Contains(combined, "qs"):
		return "QS rank"
	case strings.Contains(combined, "financial times") || strings.Contains(combined, " ft "):
		return "FT rank"
	case strings.Contains(combined, "the") || strings.Contains(combined, "times higher"):
		return "THE rank"
	case strings.Contains(combined, "arwu") || strings.Contains(combined, "shanghai"):
		return "ARWU rank"
	case strings.Contains(combined, "national"):
		return "National rank"
	default:
		return "Rank"
	}
}

func refineRankLabel(base, text string) string {
	first := text
	if index := strings.Index(first, ";"); index >= 0 {
		first = first[:index]
	}
	low := strings.ToLower(first)
	baseLow := strings.ToLower(base)
	switch {
	case strings.Contains(low, "impact"):
		return base + " Impact rank"
	case strings.Contains(low, "international trade"), strings.Contains(low, "subject"):
		return base + " subject rank"
	case strings.Contains(low, "mba"), strings.Contains(low, "master"):
		if strings.Contains(baseLow, "qs") {
			return "QS MBA rank"
		}
		return base + " programme rank"
	case strings.Contains(low, "regional"), strings.Contains(low, "eeca"),
		strings.Contains(low, "arab region"), strings.Contains(low, "latin america"),
		strings.Contains(low, "asia"):
		if strings.Contains(baseLow, "qs") {
			return "QS regional rank"
		}
		return base + " regional rank"
	}
	return base
}

func shortRank(text string) string {
	text = strings.TrimSpace(text)
	match := rankValueRe.FindString(text)
	if match == "" {
		return text
	}
	return strings.ReplaceAll(match, " ", "")
}

func rankDetailText(text string) string {
	text = strings.TrimSpace(text)
	if index := strings.Index(text, ";"); index >= 0 {
		text = text[:index]
	}
	if open := strings.Index(text, "("); open >= 0 {
		if close := strings.LastIndex(text, ")"); close > open {
			return strings.TrimSpace(text[open+1 : close])
		}
	}
	if len(text) > 80 {
		return text[:77] + "…"
	}
	return text
}

func joinRankDetail(body, category string, year int) string {
	body = strings.TrimSpace(body)
	category = strings.TrimSpace(category)
	// The category usually already names the table ("Master in Management
	// (QS Rankings 2027)"), so a generic body would only repeat it.
	switch strings.ToLower(body) {
	case "qs subject", "qs regional", "qs", "the", "national":
		body = ""
	}
	parts := make([]string, 0, 2)
	for _, part := range []string{body, category} {
		if part != "" {
			parts = append(parts, part)
		}
	}
	detail := strings.Join(parts, " — ")
	if year > 0 && !strings.Contains(category, strconv.Itoa(year)) {
		detail = fmt.Sprintf("%s %d", detail, year)
	}
	if len(detail) > 90 {
		return detail[:87] + "…"
	}
	return detail
}

func deriveCollegeScore(rankings map[string]interface{}) (string, string) {
	for _, key := range []string{"academic_reputation_score", "employer_reputation_score"} {
		if score := scoreText(rankings[key]); score != "" {
			if key == "academic_reputation_score" {
				return score, "Academic reputation"
			}
			return score, "Employer reputation"
		}
	}
	if entries := asSlice(rankings["five_year_ranking_path"]); entries != nil {
		bestYear := -1
		best := ""
		for _, raw := range entries {
			entry := asMap(raw)
			if entry == nil {
				continue
			}
			score := scoreText(entry["score"])
			if score == "" {
				continue
			}
			year := toInt(entry["year"])
			if year >= bestYear {
				bestYear = year
				best = score
			}
		}
		if best != "" {
			return best, "Ranking score"
		}
	}
	if dimensions := asSlice(rankings["ranking_dimensions"]); dimensions != nil {
		for _, raw := range dimensions {
			entry := asMap(raw)
			if entry == nil {
				continue
			}
			if !strings.Contains(strings.ToLower(toText(entry["dimension"])), "qs stars") {
				continue
			}
			if score := scoreText(entry["score"]); score != "" {
				return score, "QS Stars"
			}
		}
	}
	return "", ""
}

func asSlice(value interface{}) []interface{} {
	switch v := value.(type) {
	case []interface{}:
		return v
	case primitive.A:
		return []interface{}(v)
	}
	return nil
}

func asMap(value interface{}) map[string]interface{} {
	switch v := value.(type) {
	case map[string]interface{}:
		return v
	case primitive.M:
		return map[string]interface{}(v)
	}
	return nil
}

func rankText(value interface{}) string {
	switch v := value.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(v)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case int:
		return strconv.Itoa(v)
	default:
		return strings.TrimSpace(fmt.Sprint(v))
	}
}

func scoreText(value interface{}) string {
	text := rankText(value)
	if text == "" || strings.EqualFold(text, "n/a") || strings.EqualFold(text, "null") {
		return ""
	}
	return text
}

func toText(value interface{}) string {
	return rankText(value)
}

func toInt(value interface{}) int {
	switch v := value.(type) {
	case int:
		return v
	case int32:
		return int(v)
	case int64:
		return int(v)
	case float64:
		return int(v)
	case string:
		n, _ := strconv.Atoi(strings.TrimSpace(v))
		return n
	default:
		return 0
	}
}

type RankingListResponse struct {
	Items        []RankingListItem `json:"items"`
	Countries    []string          `json:"countries"`
	Page         int               `json:"page"`
	PerPage      int               `json:"per_page"`
	TotalItems   int64             `json:"total_items"`
	CollegeItems int64             `json:"college_total"`
	QSItems      int64             `json:"qs_total"`
	TotalPages   int               `json:"total_pages"`
	Year         int               `json:"ranking_year"`
	// AvailableYears powers the public year selector; sorted ascending.
	AvailableYears []int  `json:"available_years"`
	Cache          string `json:"cache"`
}

type RankingFilters struct {
	Search         string
	Country        string
	RankMin        int
	RankMax        int
	ScoreMin       float64
	Discipline     string
	TuitionMax     int
	UniversityType string
	Format         string
	Degree         string
	SpecialProgram string
}

func ListRankings(ctx context.Context, page, perPage, year int, filters RankingFilters) (*RankingListResponse, error) {
	if page < 1 {
		page = 1
	}
	if perPage < 1 {
		perPage = 25
	}
	if perPage > 100 {
		perPage = 100
	}
	if year < 1 {
		year = latestRankingYear(ctx)
	}
	filters.Search = strings.TrimSpace(filters.Search)
	filters.Country = strings.TrimSpace(filters.Country)

	cacheKey := rankingListCacheKey(page, perPage, year, filters)
	if config.RedisClient != nil {
		if cached, err := config.RedisClient.Get(ctx, cacheKey).Bytes(); err == nil {
			var response RankingListResponse
			if json.Unmarshal(cached, &response) == nil {
				response.Cache = "redis"
				response.AvailableYears = rankingYears(ctx)
				return &response, nil
			}
		}
	}

	filter := bson.M{"ranking_year": year}
	if filters.Search != "" {
		safeSearch := regexp.QuoteMeta(filters.Search)
		filter["$or"] = bson.A{
			bson.M{"name": bson.M{"$regex": safeSearch, "$options": "i"}},
			bson.M{"location": bson.M{"$regex": safeSearch, "$options": "i"}},
		}
	}
	if filters.Country != "" {
		filter["country"] = filters.Country
	}
	if filters.RankMin > 0 || filters.RankMax > 0 {
		rankFilter := bson.M{}
		if filters.RankMin > 0 {
			rankFilter["$gte"] = filters.RankMin
		}
		if filters.RankMax > 0 {
			rankFilter["$lte"] = filters.RankMax
		}
		filter["rank_order"] = rankFilter
	}
	if filters.ScoreMin > 0 {
		filter["score_number"] = bson.M{"$gte": filters.ScoreMin}
	}
	if filters.Discipline != "" {
		filter["disciplines"] = filters.Discipline
	}
	if filters.TuitionMax > 0 {
		filter["tuition_fee_min"] = bson.M{"$lte": filters.TuitionMax}
	}
	if filters.UniversityType != "" {
		filter["university_type"] = filters.UniversityType
	}
	if filters.Format != "" {
		filter["formats"] = filters.Format
	}
	if filters.Degree != "" {
		filter["degrees"] = filters.Degree
	}
	if filters.SpecialProgram != "" {
		filter["special_programs"] = filters.SpecialProgram
	}

	total, err := config.QSRankingsCollection.CountDocuments(ctx, filter)
	if err != nil {
		return nil, fmt.Errorf("count QS rankings: %w", err)
	}
	findOptions := options.Find().
		SetSort(bson.D{{Key: "rank_order", Value: 1}, {Key: "name", Value: 1}}).
		SetSkip(int64((page - 1) * perPage)).
		SetLimit(int64(perPage)).
		SetProjection(bson.M{
			"_id": 0, "ranking_year": 1, "rank": 1, "rank_order": 1,
			"score": 1, "tied": 1, "name": 1, "inner_url": 1, "location": 1,
			"country": 1, "logo_url": 1, "logo_path": 1,
		})
	cursor, err := config.QSRankingsCollection.Find(ctx, filter, findOptions)
	if err != nil {
		return nil, fmt.Errorf("find QS rankings: %w", err)
	}
	defer cursor.Close(ctx)
	items := make([]RankingListItem, 0, perPage)
	if err := cursor.All(ctx, &items); err != nil {
		return nil, fmt.Errorf("decode QS rankings: %w", err)
	}

	countries, err := rankingCountries(ctx, year)
	if err != nil {
		return nil, err
	}
	response := &RankingListResponse{
		Items:          items,
		Countries:      countries,
		Page:           page,
		PerPage:        perPage,
		TotalItems:     total,
		TotalPages:     int(math.Ceil(float64(total) / float64(perPage))),
		Year:           year,
		AvailableYears: rankingYears(ctx),
		Cache:          "mongodb",
	}
	if config.RedisClient != nil {
		if encoded, err := json.Marshal(response); err == nil {
			_ = config.RedisClient.Set(ctx, cacheKey, encoded, 30*time.Minute).Err()
		}
	}
	return response, nil
}

func latestRankingYear(ctx context.Context) int {
	var meta struct {
		RankingYear int `bson:"ranking_year"`
	}
	if err := config.TruDB.Collection("qs_rankings_meta").FindOne(ctx, bson.M{"_id": "latest"}).Decode(&meta); err == nil && meta.RankingYear > 0 {
		return meta.RankingYear
	}
	return currentQSEdition(time.Now())
}

// rankingYears lists every year that has ranking rows, ascending. Compound
// indexes whose first key is ranking_year make this a cheap index scan.
func rankingYears(ctx context.Context) []int {
	values, err := config.QSRankingsCollection.Distinct(ctx, "ranking_year", bson.M{})
	if err != nil {
		return nil
	}
	years := make([]int, 0, len(values))
	for _, value := range values {
		switch n := value.(type) {
		case int32:
			years = append(years, int(n))
		case int64:
			years = append(years, int(n))
		case int:
			years = append(years, n)
		case float64:
			if n >= 2000 {
				years = append(years, int(n))
			}
		}
	}
	sort.Ints(years)
	return years
}

func rankingCountries(ctx context.Context, year int) ([]string, error) {
	values, err := config.QSRankingsCollection.Distinct(ctx, "country", bson.M{"ranking_year": year, "country": bson.M{"$ne": ""}})
	if err != nil {
		return nil, fmt.Errorf("list QS ranking countries: %w", err)
	}
	countries := make([]string, 0, len(values))
	for _, value := range values {
		if country, ok := value.(string); ok && strings.TrimSpace(country) != "" {
			countries = append(countries, country)
		}
	}
	sort.Strings(countries)
	return countries, nil
}

func rankingListCacheKey(page, perPage, year int, filters RankingFilters) string {
	filterText, _ := json.Marshal(filters)
	digest := sha256.Sum256(filterText)
	return fmt.Sprintf("qs:rankings:v1:%d:%d:%d:%s", year, page, perPage, hex.EncodeToString(digest[:8]))
}

func InvalidateRankingListCache(ctx context.Context) {
	if config.RedisClient == nil {
		return
	}
	var cursor uint64
	for {
		keys, next, err := config.RedisClient.Scan(ctx, cursor, "qs:rankings:v1:*", 200).Result()
		if err != nil {
			return
		}
		if len(keys) > 0 {
			_ = config.RedisClient.Del(ctx, keys...).Err()
		}
		cursor = next
		if cursor == 0 {
			return
		}
	}
}
