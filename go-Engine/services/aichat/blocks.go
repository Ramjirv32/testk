package aichat

import (
	"fmt"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// Block is one rendered unit in the chat answer. Shapes mirror the
// GenerativeUIContainer props used on the frontend.
type Block struct {
	Type    string                   `json:"type"` // stat_cards | table | bar_chart | line_chart | pie_chart | list
	Section string                   `json:"section,omitempty"`
	Title   string                   `json:"title,omitempty"`
	Items   []StatItem               `json:"items,omitempty"`
	Columns []TableCol               `json:"columns,omitempty"`
	Rows    []map[string]string      `json:"rows,omitempty"`
	Data    []map[string]interface{} `json:"data,omitempty"`
	XKey    string                   `json:"xKey,omitempty"`
	Series  []ChartSeriesMeta        `json:"series,omitempty"`
	Unit    string                   `json:"unit,omitempty"`
	Pie     []PieItem                `json:"pie,omitempty"`
	List    []string                 `json:"list,omitempty"`
}

type StatItem struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

type TableCol struct {
	Header string `json:"header"`
	Key    string `json:"key"`
}

type ChartSeriesMeta struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

type PieItem struct {
	Name  string  `json:"name"`
	Value float64 `json:"value"`
}

// ---------- value helpers ----------

func asMap(v interface{}) map[string]interface{} {
	switch m := v.(type) {
	case map[string]interface{}:
		return m
	case primitive.M:
		return map[string]interface{}(m)
	case primitive.D:
		out := make(map[string]interface{}, len(m))
		for _, elem := range m {
			out[elem.Key] = elem.Value
		}
		return out
	case nil:
		return nil
	default:
		return nil
	}
}

func asSlice(v interface{}) []interface{} {
	switch s := v.(type) {
	case []interface{}:
		return s
	case primitive.A:
		return []interface{}(s)
	case []string:
		out := make([]interface{}, len(s))
		for i, item := range s {
			out[i] = item
		}
		return out
	case []primitive.M:
		out := make([]interface{}, len(s))
		for i, item := range s {
			out[i] = item
		}
		return out
	case []primitive.D:
		out := make([]interface{}, len(s))
		for i, item := range s {
			out[i] = item
		}
		return out
	case []map[string]interface{}:
		out := make([]interface{}, len(s))
		for i, item := range s {
			out[i] = item
		}
		return out
	case nil:
		return nil
	default:
		return nil
	}
}

func textVal(v interface{}) string {
	if v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case float64:
		return formatFloat(t)
	case float32:
		return formatFloat(float64(t))
	case int64:
		return strconv.FormatInt(t, 10)
	case int32:
		return strconv.FormatInt(int64(t), 10)
	case int:
		return strconv.Itoa(t)
	case bool:
		if t {
			return "Yes"
		}
		return "No"
	default:
		return ""
	}
}

func isPresent(v interface{}) bool {
	if v == nil {
		return false
	}
	switch t := v.(type) {
	case string:
		s := strings.TrimSpace(strings.ToLower(t))
		return s != "" && s != "-" && s != "—" && s != "–" && s != "null" && s != "n/a" && s != "na"
	case []interface{}:
		return len(t) > 0
	case primitive.A:
		return len(t) > 0
	case []string:
		return len(t) > 0
	case []primitive.M:
		return len(t) > 0
	case []primitive.D:
		return len(t) > 0
	case []map[string]interface{}:
		return len(t) > 0
	case map[string]interface{}:
		return len(t) > 0
	case primitive.M:
		return len(t) > 0
	case primitive.D:
		return len(t) > 0
	case int:
		return t != 0
	case int32:
		return t != 0
	case int64:
		return t != 0
	case float64:
		return t != 0
	case float32:
		return t != 0
	default:
		return true
	}
}

func intVal(v interface{}) int {
	switch n := v.(type) {
	case int:
		return n
	case int32:
		return int(n)
	case int64:
		return int(n)
	case float64:
		return int(n)
	case float32:
		return int(n)
	case string:
		i, _ := strconv.Atoi(strings.TrimSpace(n))
		return i
	default:
		return 0
	}
}

var numRe = regexp.MustCompile(`-?\d+(?:\.\d+)?`)

func parseNum(v interface{}) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int64:
		return float64(n), true
	case int32:
		return float64(n), true
	case int:
		return float64(n), true
	case string:
		s := strings.ReplaceAll(strings.TrimSpace(n), ",", "")
		m := numRe.FindString(s)
		if m == "" {
			return 0, false
		}
		f, err := strconv.ParseFloat(m, 64)
		return f, err == nil
	default:
		return 0, false
	}
}

func formatFloat(f float64) string {
	if f == float64(int64(f)) {
		return groupNum(int64(f))
	}
	s := strconv.FormatFloat(f, 'f', 2, 64)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	return s
}

func groupNum(n int64) string {
	neg := n < 0
	if neg {
		n = -n
	}
	s := strconv.FormatInt(n, 10)
	if len(s) <= 3 {
		if neg {
			return "-" + s
		}
		return s
	}
	var parts []string
	for len(s) > 3 {
		parts = append([]string{s[len(s)-3:]}, parts...)
		s = s[:len(s)-3]
	}
	parts = append([]string{s}, parts...)
	out := strings.Join(parts, ",")
	if neg {
		out = "-" + out
	}
	return out
}

// formatByKind renders a present value as display text.
func formatByKind(v interface{}, kind, currency string) string {
	if !isPresent(v) {
		return ""
	}
	switch kind {
	case "percent":
		if s, ok := v.(string); ok && strings.Contains(s, "%") {
			return strings.TrimSpace(s)
		}
		if n, ok := parseNum(v); ok {
			if n > 0 && n < 1 {
				n = n * 100
			}
			return formatFloat(n) + "%"
		}
		return textVal(v)
	case "money":
		if s, ok := v.(string); ok {
			if _, isNum := parseNum(s); isNum && numRe.ReplaceAllString(strings.ReplaceAll(s, ",", ""), "") == "" {
				// pure-ish numeric string handled below
			} else if strings.ContainsAny(s, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ") {
				return strings.TrimSpace(s) // e.g. "INR 11 LPA" already carries text
			}
		}
		if n, ok := parseNum(v); ok {
			out := formatFloat(n)
			if currency != "" {
				out = currency + " " + out
			}
			return out
		}
		return textVal(v)
	case "number":
		if n, ok := parseNum(v); ok {
			return formatFloat(n)
		}
		return textVal(v)
	default:
		if s := textVal(v); s != "" {
			return s
		}
		return valueToText(v)
	}
}

func valueToText(v interface{}) string {
	if !isPresent(v) {
		return ""
	}
	if sl := asSlice(v); sl != nil {
		parts := []string{}
		for _, item := range sl {
			if s := valueToText(item); s != "" {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, ", ")
	}
	if m := asMap(v); m != nil {
		v = m
	}
	switch t := v.(type) {
	case map[string]interface{}:
		// Prefer a name-ish field, else join "k: v" pairs.
		for _, k := range []string{"name", "title", "label", "company", "department", "program", "course_name"} {
			if isPresent(t[k]) {
				if s := valueToText(t[k]); s != "" {
					return s
				}
			}
		}
		parts := []string{}
		for k, val := range t {
			if isPresent(val) {
				if s := valueToText(val); s != "" {
					parts = append(parts, titleLabel(k)+": "+s)
				}
			}
		}
		sort.Strings(parts)
		return strings.Join(parts, " · ")
	default:
		return textVal(v)
	}
}

func titleLabel(key string) string {
	s := regexp.MustCompile(`[_-]+`).ReplaceAllString(key, " ")
	words := strings.Fields(s)
	for i, w := range words {
		if w != "" {
			words[i] = strings.ToUpper(w[:1]) + w[1:]
		}
	}
	return strings.Join(words, " ")
}

func dig(m map[string]interface{}, path ...string) interface{} {
	var cur interface{} = m
	for _, p := range path {
		mm := asMap(cur)
		if mm == nil {
			return nil
		}
		cur = mm[p]
	}
	return cur
}

// firstPresent returns the first present value among keys.
func firstPresent(m map[string]interface{}, keys ...string) interface{} {
	for _, k := range keys {
		if v, ok := m[k]; ok && isPresent(v) {
			return v
		}
	}
	return nil
}

// ---------- section resolution ----------

var topicFiles = map[string][]string{
	"student_statistics": {"student_statistics.json"},
	"placements":         {"placements.json", "placements_statistics.json"},
	"fees":               {"fees.json"},
	"rankings":           {"rankings.json", "ranking.json"},
	"admissions":         {"admissions.json"},
	"scholarships":       {"scholarships.json"},
	"campus":             {"campus.json", "infrastructure_accommodations.json"},
	"programs":           {"ug.json", "pg.json", "phd.json"},
	"departments":        {"departments.json"},
	"overview":           {"overview.json"},
}

var topicBaseKeys = map[string][]string{
	"student_statistics": {"student_statistics"},
	"placements":         {"placements"},
	"fees":               {"fees"},
	"rankings":           {"rankings", "ranking"},
	"admissions":         {"admissions"},
	"scholarships":       {"scholarships"},
	"campus":             {"campus", "infrastructure_accommodations"},
	"departments":        {"departments"},
	"overview":           {"overview"},
}

var topicTopLevel = map[string]string{
	"student_statistics": "student_statistics_detail",
	"placements":         "placements",
	"fees":               "fees",
	"rankings":           "rankings",
	"admissions":         "admissions",
	"scholarships":       "scholarships_detail",
	"campus":             "campus",
	"overview":           "overview",
}

// sectionData merges a topic's file payload over the flattened top-level
// field of the same name (file wins, mirroring the frontend resolvers).
func sectionData(doc map[string]interface{}, topic string) map[string]interface{} {
	merged := map[string]interface{}{}
	if topKey, ok := topicTopLevel[topic]; ok {
		if m := asMap(doc[topKey]); m != nil {
			for k, v := range m {
				merged[k] = v
			}
		} else if sl := asSlice(doc[topKey]); len(sl) > 0 {
			// Top-level fields like scholarships_detail are array-valued in MongoDB.
			merged["items"] = sl
		}
	}
	files := asMap(doc["files"])
	for _, fk := range topicFiles[topic] {
		fileObj := asMap(files[fk])
		if fileObj == nil {
			if sl := asSlice(files[fk]); len(sl) > 0 && !isPresent(merged["items"]) {
				merged["items"] = sl
			}
			continue
		}
		unwrapped := fileObj
		for _, base := range topicBaseKeys[topic] {
			if nested := asMap(fileObj[base]); nested != nil {
				unwrapped = map[string]interface{}{}
				for k, v := range nested {
					unwrapped[k] = v
				}
				for k, v := range fileObj {
					if k != base {
						unwrapped[k] = v
					}
				}
				break
			}
		}
		for k, v := range unwrapped {
			if existing, ok := merged[k]; ok && isPresent(existing) && !isPresent(v) {
				continue
			}
			merged[k] = v
		}
	}
	return merged
}

func formatYearVal(v interface{}) string {
	if v == nil {
		return ""
	}
	if n, ok := parseNum(v); ok && n == float64(int64(n)) && n >= 1900 && n <= 2100 {
		return strconv.Itoa(int(n))
	}
	return textVal(v)
}

func normalizeSourceURL(raw string) string {
	u := strings.TrimSpace(raw)
	if u == "" {
		return ""
	}
	if parsed, err := url.Parse(u); err == nil && parsed.Host != "" {
		host := strings.ToLower(strings.TrimPrefix(parsed.Host, "www."))
		pth := strings.TrimRight(parsed.EscapedPath(), "/")
		if pth == "" {
			return host
		}
		return host + pth
	}
	return strings.TrimRight(strings.ToLower(u), "/")
}

func titleCaseSegment(seg string) string {
	seg = strings.TrimSpace(seg)
	if seg == "" {
		return ""
	}
	segs := strings.FieldsFunc(seg, func(r rune) bool {
		return r == '-' || r == '_' || unicode.IsSpace(r)
	})
	out := make([]string, 0, len(segs))
	for _, w := range segs {
		if w == "" {
			continue
		}
		low := strings.ToLower(w)
		switch low {
		case "ug":
			out = append(out, "UG")
		case "pg":
			out = append(out, "PG")
		case "phd":
			out = append(out, "PhD")
		case "nirf":
			out = append(out, "NIRF")
		case "naac":
			out = append(out, "NAAC")
		case "nba":
			out = append(out, "NBA")
		case "aicte":
			out = append(out, "AICTE")
		case "csbs":
			out = append(out, "CSBS")
		case "cs":
			out = append(out, "CS")
		case "ai":
			out = append(out, "AI")
		case "ca", "pdf", "html", "php":
			out = append(out, strings.ToUpper(low))
		default:
			rs := []rune(low)
			if len(rs) > 0 {
				rs[0] = unicode.ToUpper(rs[0])
			}
			out = append(out, string(rs))
		}
	}
	return strings.Join(out, " ")
}

func sourceTitleFromURL(rawURL string) string {
	u := strings.TrimSpace(rawURL)
	parsed, err := url.Parse(u)
	if err != nil || parsed.Host == "" {
		return "Official source"
	}
	host := strings.ToLower(strings.TrimPrefix(parsed.Host, "www."))
	p := strings.Trim(parsed.Path, "/")
	if p == "" {
		return host + " — Official website"
	}
	ext := strings.ToLower(path.Ext(p))
	cleanPath := strings.TrimSuffix(p, ext)
	rawSegs := strings.Split(cleanPath, "/")
	var labels []string
	for i := len(rawSegs) - 1; i >= 0 && len(labels) < 2; i-- {
		seg := strings.TrimSpace(rawSegs[i])
		if seg == "" || len(seg) > 40 || len(seg) < 2 {
			continue
		}
		// Skip opaque numeric / hash / UUID segments.
		allDigits := true
		for _, r := range seg {
			if !unicode.IsDigit(r) {
				allDigits = false
				break
			}
		}
		if allDigits || strings.Count(seg, "-") >= 4 {
			continue
		}
		if tc := titleCaseSegment(seg); tc != "" {
			labels = append([]string{tc}, labels...)
		}
	}
	if len(labels) == 0 {
		return host + " — Official page"
	}
	return host + " — " + strings.Join(labels, " / ")
}

func extractURLFromSourceString(s string) (rawURL, title string) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", ""
	}
	if idx := strings.Index(s, "http://"); idx >= 0 {
		s = s[idx:]
	} else if idx := strings.Index(s, "https://"); idx >= 0 {
		s = s[idx:]
	} else {
		return "", ""
	}
	// Split trailing parenthetical annotation if present: "https://... (Official website)"
	if sp := strings.Index(s, " ("); sp > 0 {
		rawURL = strings.TrimSpace(s[:sp])
		title = strings.TrimSpace(strings.Trim(s[sp+2:], "()"))
	} else if sp := strings.IndexAny(s, " \t"); sp > 0 {
		rawURL = strings.TrimSpace(s[:sp])
	} else {
		rawURL = strings.TrimSpace(s)
	}
	return rawURL, title
}

func sectionSources(data map[string]interface{}) []Source {
	raw := asSlice(data["data_sources"])
	if len(raw) == 0 {
		raw = asSlice(data["sources"])
	}
	out := []Source{}
	seenURL := map[string]bool{}
	for _, item := range raw {
		m := asMap(item)
		var title, rawURL, typ string
		if m != nil {
			title = firstText(m, "title", "name", "label")
			rawURL = firstText(m, "url", "link", "source_url")
			typ = firstText(m, "type", "category")
		} else if s, ok := item.(string); ok {
			rawURL, title = extractURLFromSourceString(s)
		}
		rawURL = strings.TrimSpace(rawURL)
		if rawURL == "" || !(strings.HasPrefix(rawURL, "http://") || strings.HasPrefix(rawURL, "https://")) {
			continue
		}
		norm := normalizeSourceURL(rawURL)
		if norm == "" || seenURL[norm] {
			continue
		}
		seenURL[norm] = true
		title = strings.TrimSpace(title)
		if title == "" || title == "Official source" {
			title = sourceTitleFromURL(rawURL)
		}
		if typ == "" {
			typ = "source"
		}
		out = append(out, Source{Title: title, URL: rawURL, Type: typ})
		if len(out) >= 5 {
			break
		}
	}
	return out
}

func firstText(m map[string]interface{}, keys ...string) string {
	v := firstPresent(m, keys...)
	if v == nil {
		return ""
	}
	return textVal(v)
}

// BuildBlocks is the per-topic dispatcher. Returns renderable blocks, plain
// fact lines (for the LLM / fallback answer) and external sources.
func BuildBlocks(topic string, doc map[string]interface{}) ([]Block, []string, []Source) {
	if doc == nil {
		return nil, nil, nil
	}
	switch topic {
	case "student_statistics":
		return buildStudentStats(doc)
	case "placements":
		return buildPlacements(doc)
	case "fees":
		return buildFees(sectionData(doc, "fees"))
	case "rankings":
		return buildRankings(doc)
	case "admissions":
		return buildAdmissions(sectionData(doc, "admissions"))
	case "scholarships":
		return buildScholarships(sectionData(doc, "scholarships"))
	case "campus":
		return buildCampus(doc)
	case "departments":
		return buildDepartments(doc)
	case "programs":
		return buildPrograms(doc)
	default:
		return buildOverview(doc)
	}
}

type statSpec struct {
	label        string
	keys         []string
	kind         string
	currencyFrom string
}

func statCardsFrom(data map[string]interface{}, specs []statSpec) ([]StatItem, []string) {
	currency := ""
	items := []StatItem{}
	facts := []string{}
	for _, sp := range specs {
		v := firstPresent(data, sp.keys...)
		if v == nil {
			continue
		}
		cur := currency
		if sp.currencyFrom != "" {
			cur = firstText(data, sp.currencyFrom)
		}
		val := formatByKind(v, sp.kind, cur)
		if val == "" {
			continue
		}
		items = append(items, StatItem{Label: sp.label, Value: val})
		facts = append(facts, fmt.Sprintf("%s: %s", sp.label, val))
	}
	return items, facts
}

func currencyOf(data map[string]interface{}) string {
	return firstText(data, "salary_currency", "package_currency", "currency")
}

// ---------- student statistics ----------

func buildStudentStats(doc map[string]interface{}) ([]Block, []string, []Source) {
	data := sectionData(doc, "student_statistics")
	demo := asMap(dig(data, "student_statistics", "data", "student_demographics"))
	if demo == nil {
		demo = asMap(dig(data, "data", "student_demographics"))
	}
	if demo == nil {
		demo = asMap(data["student_demographics"])
	}
	if demo == nil {
		demo = data
	}

	items, facts := statCardsFrom(demo, []statSpec{
		{"Total students", []string{"total_students", "total_enrolled", "total_enrollment", "total"}, "number", ""},
		{"UG students", []string{"undergraduate_students", "ug_students", "ug"}, "number", ""},
		{"PG students", []string{"postgraduate_students", "pg_students", "pg"}, "number", ""},
		{"PhD students", []string{"phd_students", "phd_researchers", "phd"}, "number", ""},
		{"Faculty", []string{"total_faculty", "faculty", "faculty_staff"}, "number", ""},
		{"Male", []string{"male_percent", "male_percentage"}, "percent", ""},
		{"Female", []string{"female_percent", "female_percentage"}, "percent", ""},
		{"International students", []string{"international_students", "international"}, "number", ""},
	})
	// Faculty often lives on the flattened doc, not in this section file.
	if firstPresent(demo, "total_faculty", "faculty") == nil {
		if fd := asMap(doc["faculty_staff_detail"]); fd != nil {
			if v := firstPresent(fd, "total_faculty", "faculty_count"); v != nil {
				if val := formatByKind(v, "number", ""); val != "" {
					items = append(items, StatItem{"Faculty", val})
					facts = append(facts, "Faculty: "+val)
				}
			}
		} else if v := doc["faculty_staff"]; isPresent(v) {
			if val := formatByKind(v, "number", ""); val != "" {
				items = append(items, StatItem{"Faculty", val})
				facts = append(facts, "Faculty: "+val)
			}
		}
	}

	blocks := []Block{}
	if len(items) > 0 {
		blocks = append(blocks, Block{Type: "stat_cards", Title: "Student Statistics", Items: items})
	}

	// Gender pie (numeric male/female only).
	male := firstPresent(demo, "male_percent", "male_percentage")
	female := firstPresent(demo, "female_percent", "female_percentage")
	if male == nil || female == nil {
		if gb := asMap(firstPresent(demo, "gender_breakdown", "overall_gender_ratio", "gender_ratio")); gb != nil {
			if male == nil {
				male = firstPresent(gb, "male_percent", "male", "male_percentage")
			}
			if female == nil {
				female = firstPresent(gb, "female_percent", "female", "female_percentage")
			}
		}
	}
	if mv, ok1 := parseNum(male); ok1 {
		if fv, ok2 := parseNum(female); ok2 && mv > 0 && fv > 0 {
			blocks = append(blocks, Block{
				Type:  "pie_chart",
				Title: "Gender Ratio",
				Pie:   []PieItem{{Name: "Male", Value: mv}, {Name: "Female", Value: fv}},
			})
		}
	}

	// History: chart + table when at least two years carry numbers.
	history := asSlice(firstPresent(demo,
		"demographics_history_3yr", "student_count_comparison_last_3_years", "history", "demographics_history"))
	if history == nil {
		history = asSlice(firstPresent(data, "student_count_comparison_last_3_years", "demographics_history_3yr"))
	}
	type histRow struct {
		year  string
		total float64
		ok    bool
	}
	rows := []map[string]string{}
	chartRows := []map[string]interface{}{}
	points := 0
	for _, raw := range history {
		m := asMap(raw)
		if m == nil {
			continue
		}
		year := formatYearVal(firstPresent(m, "year", "academic_year"))
		row := map[string]string{}
		if year != "" {
			row["year"] = year
		}
		for _, spec := range []struct{ key, header, kind string }{
			{"total_students", "Total", "number"},
			{"total_enrolled", "Total", "number"},
			{"undergraduate_students", "UG", "number"},
			{"ug_students", "UG", "number"},
			{"postgraduate_students", "PG", "number"},
			{"pg_students", "PG", "number"},
			{"phd_researchers", "PhD", "number"},
			{"phd_students", "PhD", "number"},
		} {
			if v := firstPresent(m, spec.key); v != nil && row[spec.header] == "" {
				row[spec.header] = formatByKind(v, spec.kind, "")
			}
		}
		if len(row) <= 1 {
			continue
		}
		rows = append(rows, row)
		if tv, ok := parseNum(firstPresent(m, "total_students", "total_enrolled", "total")); ok && tv > 0 && year != "" {
			chartRows = append(chartRows, map[string]interface{}{"label": year, "total": tv})
			points++
		}
	}
	if len(rows) >= 2 || len(rows) == 1 && points >= 2 {
		cols := []TableCol{}
		seen := map[string]bool{}
		for _, r := range rows {
			for k := range r {
				if !seen[k] {
					seen[k] = true
					cols = append(cols, TableCol{Header: titleLabel(k), Key: k})
				}
			}
		}
		// Stable column order: year first, then Total/UG/PG/PhD as present.
		order := []string{"year", "Total", "UG", "PG", "PhD"}
		ordered := []TableCol{}
		for _, k := range order {
			for _, c := range cols {
				if c.Key == k {
					ordered = append(ordered, c)
				}
			}
		}
		for _, c := range cols {
			found := false
			for _, o := range ordered {
				if o.Key == c.Key {
					found = true
				}
			}
			if !found {
				ordered = append(ordered, c)
			}
		}
		blocks = append(blocks, Block{Type: "table", Title: "Student History (3-Year)", Columns: ordered, Rows: rows})
	}
	if points >= 2 {
		sort.Slice(chartRows, func(i, j int) bool {
			return fmt.Sprint(chartRows[i]["label"]) < fmt.Sprint(chartRows[j]["label"])
		})
		blocks = append(blocks, Block{
			Type:   "line_chart",
			Title:  "Total Students by Year",
			Data:   chartRows,
			XKey:   "label",
			Series: []ChartSeriesMeta{{Key: "total", Name: "Total students"}},
		})
	}
	if len(rows) > 0 {
		latest := rows[0]
		bestY, _ := strconv.Atoi(latest["year"])
		for _, r := range rows[1:] {
			if y, err := strconv.Atoi(r["year"]); err == nil && y > bestY {
				bestY = y
				latest = r
			}
		}
		if latest["Total"] != "" {
			facts = append(facts, fmt.Sprintf("Latest year (%s) total students: %s", latest["year"], latest["Total"]))
		}
	}
	return blocks, facts, sectionSources(data)
}

// ---------- placements ----------

func buildPlacements(doc map[string]interface{}) ([]Block, []string, []Source) {
	data := sectionData(doc, "placements")
	currency := currencyOf(data)

	items, facts := statCardsFrom(data, []statSpec{
		{"Placement rate", []string{"placement_rate_percent", "placement_percentage", "overall_placement_rate"}, "percent", ""},
		{"Average package", []string{"average_package"}, "money", "salary_currency"},
		{"Highest package", []string{"highest_package"}, "money", "salary_currency"},
		{"Median package", []string{"median_package"}, "money", "salary_currency"},
		{"Students placed", []string{"total_students_placed", "students_placed", "placed_students"}, "number", ""},
		{"Companies visited", []string{"companies_visited", "total_companies_visited", "companies_count"}, "number", ""},
		{"Total offers", []string{"total_offers", "offers_made"}, "number", ""},
	})
	blocks := []Block{}
	if len(items) > 0 {
		blocks = append(blocks, Block{Type: "stat_cards", Title: "Placement Statistics", Items: items})
	}
	for _, extra := range []struct {
		label string
		keys  []string
	}{
		{"Highlights", []string{"highlights_summary", "placement_highlights", "summary", "placement_overview", "overview"}},
		{"Trend", []string{"trends_summary", "placement_trends_summary"}},
		{"Process", []string{"placement_process", "recruitment_process"}},
		{"Internships", []string{"internship_details", "internships_summary"}},
	} {
		if txt := firstText(data, extra.keys...); txt != "" {
			facts = append(facts, extra.label+": "+truncateStr(txt, 380))
		}
	}

	rows3 := asSlice(firstPresent(data,
		"placement_statistics_3year",
		"placement_comparison_last_3_years",
		"placement_comparison_3yr",
		"yearly_statistics",
		"year_wise_placements",
		"placement_trends",
		"yearly_data",
		"statistics_by_year",
	))
	if len(rows3) > 0 {
		tableRows := []map[string]string{}
		pkgChartRows := []map[string]interface{}{}
		rateChartRows := []map[string]interface{}{}
		hasAvg, hasMed, hasHigh := false, false, false
		for _, raw := range rows3 {
			m := asMap(raw)
			if m == nil {
				continue
			}
			row := map[string]string{}
			year := formatYearVal(firstPresent(m, "year", "academic_year", "batch"))
			if year != "" {
				row["year"] = year
			}
			factParts := []string{}
			for _, spec := range []struct{ key, header, kind string }{
				{"placement_rate_percent", "Placement rate", "percent"},
				{"employment_rate_percent", "Employment rate", "percent"},
				{"students_placed", "Students placed", "number"},
				{"placed_students", "Placed students", "number"},
				{"students_registered", "Registered", "number"},
				{"companies_count", "Companies", "number"},
				{"average_package", "Average package", "money"},
				{"highest_package", "Highest package", "money"},
				{"median_package", "Median package", "money"},
				{"total_offers", "Offers", "number"},
			} {
				if v := firstPresent(m, spec.key); v != nil {
					fmtVal := formatByKind(v, spec.kind, currency)
					row[spec.key] = fmtVal
					factParts = append(factParts, spec.header+" "+fmtVal)
				}
			}
			if len(row) > 1 {
				tableRows = append(tableRows, row)
				if year != "" {
					facts = append(facts, fmt.Sprintf("Year %s: %s", year, strings.Join(factParts, ", ")))
				}
			}
			if year != "" {
				pt := map[string]interface{}{"label": year}
				addedPkg := false
				if av, ok := parseNum(firstPresent(m, "average_package")); ok && av > 0 {
					pt["average_package"] = av
					hasAvg = true
					addedPkg = true
				}
				if mv, ok := parseNum(firstPresent(m, "median_package")); ok && mv > 0 {
					pt["median_package"] = mv
					hasMed = true
					addedPkg = true
				}
				if hv, ok := parseNum(firstPresent(m, "highest_package")); ok && hv > 0 {
					pt["highest_package"] = hv
					hasHigh = true
					addedPkg = true
				}
				if addedPkg {
					pkgChartRows = append(pkgChartRows, pt)
				}
				if rv, ok := parseNum(firstPresent(m, "placement_rate_percent", "employment_rate_percent")); ok && rv > 0 {
					rateChartRows = append(rateChartRows, map[string]interface{}{"label": year, "rate": rv})
				}
			}
		}
		if len(tableRows) > 0 {
			cols := []TableCol{
				{Header: "Year", Key: "year"},
				{Header: "Placement rate", Key: "placement_rate_percent"},
				{Header: "Employment rate", Key: "employment_rate_percent"},
				{Header: "Students placed", Key: "students_placed"},
				{Header: "Placed students", Key: "placed_students"},
				{Header: "Registered", Key: "students_registered"},
				{Header: "Companies", Key: "companies_count"},
				{Header: "Average package", Key: "average_package"},
				{Header: "Highest package", Key: "highest_package"},
				{Header: "Median package", Key: "median_package"},
				{Header: "Offers", Key: "total_offers"},
			}
			presentCols := filterColsWithData(cols, tableRows)
			if len(presentCols) > 1 {
				blocks = append(blocks, Block{Type: "table", Title: "Placement Statistics (3-Year)", Columns: presentCols, Rows: tableRows})
			}
		}
		if len(pkgChartRows) >= 2 {
			sort.Slice(pkgChartRows, func(i, j int) bool {
				return fmt.Sprint(pkgChartRows[i]["label"]) < fmt.Sprint(pkgChartRows[j]["label"])
			})
			series := []ChartSeriesMeta{}
			if hasAvg {
				series = append(series, ChartSeriesMeta{Key: "average_package", Name: "Average package"})
			}
			if hasMed {
				series = append(series, ChartSeriesMeta{Key: "median_package", Name: "Median package"})
			}
			if hasHigh {
				series = append(series, ChartSeriesMeta{Key: "highest_package", Name: "Highest package"})
			}
			if len(series) > 0 {
				blocks = append(blocks, Block{
					Type:   "bar_chart",
					Title:  "Placement Packages by Year",
					Data:   pkgChartRows,
					XKey:   "label",
					Series: series,
					Unit:   currency,
				})
			}
		}
		if len(rateChartRows) >= 2 {
			sort.Slice(rateChartRows, func(i, j int) bool {
				return fmt.Sprint(rateChartRows[i]["label"]) < fmt.Sprint(rateChartRows[j]["label"])
			})
			blocks = append(blocks, Block{
				Type:   "line_chart",
				Title:  "Placement Rate Trend (%)",
				Data:   rateChartRows,
				XKey:   "label",
				Series: []ChartSeriesMeta{{Key: "rate", Name: "Placement rate (%)"}},
				Unit:   "%",
			})
		}
	}

	// Sector / department placement breakdown (when available).
	sectors := asSlice(firstPresent(data, "sector_wise_placements", "sector_distribution", "top_sectors", "department_wise_placements", "branch_wise_placements"))
	if len(sectors) > 0 {
		pie := []PieItem{}
		secList := []string{}
		for _, raw := range sectors {
			if m := asMap(raw); m != nil {
				name := firstText(m, "sector", "name", "department", "branch", "industry")
				val, ok := parseNum(firstPresent(m, "percentage", "percent", "share", "students_placed", "count", "value"))
				if name != "" && ok && val > 0 {
					pie = append(pie, PieItem{Name: name, Value: val})
					secList = append(secList, fmt.Sprintf("%s (%s)", name, formatFloat(val)))
				} else if name != "" {
					secList = append(secList, name)
				}
			} else if name := valueToText(raw); name != "" && name != "—" {
				secList = append(secList, name)
			}
		}
		if len(pie) >= 2 {
			blocks = append(blocks, Block{Type: "pie_chart", Title: "Placement Breakdown by Sector", Pie: pie})
			facts = append(facts, "Sector breakdown: "+strings.Join(secList[:minInt(10, len(secList))], ", "))
		} else if len(secList) > 0 {
			blocks = append(blocks, Block{Type: "list", Title: "Top Sectors", List: secList[:minInt(10, len(secList))]})
			facts = append(facts, "Top sectors: "+strings.Join(secList[:minInt(10, len(secList))], ", "))
		}
	}

	// Recruiters list (deduped, names only).
	recruiters := []string{}
	seen := map[string]bool{}
	for _, key := range []string{"top_recruiters", "top_employers", "major_recruiters", "notable_recruiters", "recruiters"} {
		for _, item := range asSlice(data[key]) {
			name := valueToText(item)
			if name == "" || name == "—" {
				continue
			}
			k := strings.ToLower(strings.TrimSpace(name))
			if seen[k] {
				continue
			}
			seen[k] = true
			recruiters = append(recruiters, name)
		}
	}
	if len(recruiters) > 0 {
		blocks = append(blocks, Block{Type: "list", Title: "Top Recruiters", List: recruiters})
		facts = append(facts, fmt.Sprintf("Top recruiters (%d): %s", len(recruiters), strings.Join(recruiters[:minInt(16, len(recruiters))], ", ")))
	}
	return blocks, facts, sectionSources(data)
}

func filterColsWithData(cols []TableCol, rows []map[string]string) []TableCol {
	out := []TableCol{}
	for _, c := range cols {
		for _, r := range rows {
			if strings.TrimSpace(r[c.Key]) != "" {
				out = append(out, c)
				break
			}
		}
	}
	return out
}

// ---------- fees ----------

func buildFees(data map[string]interface{}) ([]Block, []string, []Source) {
	type levelSpec struct{ label, key string }
	levels := []levelSpec{{"UG", "UG"}, {"PG", "PG"}, {"PhD", "PhD"}}
	items := []StatItem{}
	rows := []map[string]string{}
	facts := []string{}
	for _, lv := range levels {
		m := asMap(data[lv.key])
		if m == nil {
			// try lowercase variants
			m = asMap(data[strings.ToLower(lv.key)])
		}
		if m == nil {
			continue
		}
		cur := firstText(m, "currency")
		perYear := firstPresent(m, "per_year", "annual_fee", "yearly_fee")
		total := firstPresent(m, "total_course", "total_fee", "course_fee")
		if perYear != nil {
			val := formatByKind(perYear, "money", cur)
			items = append(items, StatItem{Label: lv.label + " fee / year", Value: val})
			facts = append(facts, fmt.Sprintf("%s fee per year: %s", lv.label, val))
		}
		row := map[string]string{"level": lv.label}
		if perYear != nil {
			row["per_year"] = formatByKind(perYear, "money", cur)
		}
		if total != nil {
			row["total_course"] = formatByKind(total, "money", cur)
		}
		if cur != "" {
			row["currency"] = cur
		}
		if len(row) > 1 {
			rows = append(rows, row)
		}
	}
	blocks := []Block{}
	if len(items) > 0 {
		blocks = append(blocks, Block{Type: "stat_cards", Title: "Fees", Items: items})
	}
	if len(rows) > 0 {
		cols := filterColsWithData([]TableCol{
			{Header: "Level", Key: "level"},
			{Header: "Per year", Key: "per_year"},
			{Header: "Total course", Key: "total_course"},
			{Header: "Currency", Key: "currency"},
		}, rows)
		if len(cols) > 0 {
			blocks = append(blocks, Block{Type: "table", Title: "Fee Structure", Columns: cols, Rows: rows})
		}
	}
	// Keep every published fee field available to both the LLM answer and the
	// rendered response. The compact cards above are useful summaries, but fee
	// sections often contain programme, campus, quota, hostel, and deposit
	// details that do not fit the normalized UG/PG/PhD fields.
	details := collectFeeDetails(data)
	if len(details) > 0 {
		blocks = append(blocks, Block{Type: "list", Title: "All Fee Details", List: details})
		facts = append(facts, details...)
	}
	// Extra fee components table when available (e.g., tuition, hostel, exam fees).
	if comps := asSlice(firstPresent(data, "fee_components", "components", "other_fees")); len(comps) > 0 {
		cRows := []map[string]string{}
		for _, raw := range comps[:minInt(10, len(comps))] {
			m := asMap(raw)
			if m == nil {
				continue
			}
			name := firstText(m, "name", "component", "label", "title", "type")
			amt := firstText(m, "amount", "fee", "value", "per_year")
			freq := firstText(m, "frequency", "period", "duration")
			if name != "" && amt != "" {
				row := map[string]string{"component": name, "amount": amt}
				if freq != "" {
					row["frequency"] = freq
				}
				cRows = append(cRows, row)
			}
		}
		if len(cRows) > 0 {
			cols := filterColsWithData([]TableCol{
				{Header: "Component", Key: "component"},
				{Header: "Amount", Key: "amount"},
				{Header: "Period", Key: "frequency"},
			}, cRows)
			blocks = append(blocks, Block{Type: "table", Title: "Fee Breakdown", Columns: cols, Rows: cRows})
		}
	}
	// Fee trends bar chart when multi-year numeric data exists.
	if trends := asSlice(firstPresent(data, "fee_trends", "yearly_fees")); len(trends) >= 2 {
		tRows := []map[string]interface{}{}
		cur := currencyOf(data)
		for _, raw := range trends {
			m := asMap(raw)
			if m == nil {
				continue
			}
			yr := firstText(m, "year", "academic_year")
			amt, ok := parseNum(firstPresent(m, "amount", "fee", "annual_fee", "per_year", "value"))
			if yr != "" && ok && amt > 0 {
				tRows = append(tRows, map[string]interface{}{"label": yr, "fee": amt})
			}
		}
		if len(tRows) >= 2 {
			sort.Slice(tRows, func(i, j int) bool { return fmt.Sprint(tRows[i]["label"]) < fmt.Sprint(tRows[j]["label"]) })
			blocks = append(blocks, Block{
				Type:   "bar_chart",
				Title:  "Fee Trend by Year",
				Data:   tRows,
				XKey:   "label",
				Series: []ChartSeriesMeta{{Key: "fee", Name: "Annual fee"}},
				Unit:   cur,
			})
		}
	}
	return blocks, facts, sectionSources(data)
}

var feeMetadataKeys = map[string]bool{
	"data_sources": true, "sources": true, "source_url": true, "source_name": true,
	"source_type": true, "verified_at": true, "last_updated": true, "updated_at": true,
	"created_at": true, "approval_status": true,
}

func collectFeeDetails(data map[string]interface{}) []string {
	lines := []string{}
	seen := map[string]bool{}
	var visit func(interface{}, []string, int)
	visit = func(value interface{}, path []string, depth int) {
		if depth > 10 || !isPresent(value) {
			return
		}
		if m := asMap(value); m != nil {
			keys := make([]string, 0, len(m))
			for key := range m {
				if !feeMetadataKeys[strings.ToLower(strings.ReplaceAll(key, "-", "_"))] {
					keys = append(keys, key)
				}
			}
			sort.Strings(keys)
			for _, key := range keys {
				visit(m[key], append(path, titleLabel(key)), depth+1)
			}
			return
		}
		if values := asSlice(value); values != nil {
			for i, item := range values {
				itemPath := append([]string{}, path...)
				if itemMap := asMap(item); itemMap != nil {
					label := firstText(itemMap, "program", "program_type", "program_name", "course", "course_name", "campus", "category", "fee_category", "name", "year")
					if label != "" {
						itemPath = append(itemPath, label)
					} else {
						itemPath = append(itemPath, fmt.Sprintf("Item %d", i+1))
					}
				} else if len(values) > 1 {
					itemPath = append(itemPath, fmt.Sprintf("Item %d", i+1))
				}
				visit(item, itemPath, depth+1)
			}
			return
		}
		text := textVal(value)
		if text == "" {
			return
		}
		label := strings.Join(path, " — ")
		line := text
		if label != "" {
			line = label + ": " + text
		}
		if !seen[line] {
			seen[line] = true
			lines = append(lines, line)
		}
	}
	visit(data, nil, 0)
	return lines
}

// ---------- rankings ----------

func shortRankText(v interface{}) string {
	s := textVal(v)
	if s == "" {
		return ""
	}
	if len(s) <= 40 {
		return s
	}
	if idx := strings.IndexAny(s, ";("); idx > 3 {
		return strings.TrimSpace(s[:idx])
	}
	return truncateStr(s, 40)
}

func buildRankings(doc map[string]interface{}) ([]Block, []string, []Source) {
	data := sectionData(doc, "rankings")
	items, facts := statCardsFrom(data, []statSpec{
		{"QS World Rank", []string{"qs_world_rank", "qs_world"}, "text", ""},
		{"THE World Rank", []string{"the_world_rank", "the_world"}, "text", ""},
		{"ARWU / Shanghai Rank", []string{"arwu_shanghai_rank"}, "text", ""},
		{"NIRF Rank", []string{"nirf_rank_or_band", "nirf_rank", "nirf_latest"}, "text", ""},
		{"National Rank", []string{"national_rank"}, "text", ""},
		{"State Rank", []string{"state_rank"}, "text", ""},
	})
	for i := range items {
		items[i].Value = shortRankText(items[i].Value)
	}
	for i := range facts {
		parts := strings.SplitN(facts[i], ": ", 2)
		if len(parts) == 2 {
			facts[i] = parts[0] + ": " + shortRankText(parts[1])
		}
	}

	blocks := []Block{}
	if len(items) > 0 {
		blocks = append(blocks, Block{Type: "stat_cards", Title: "Rankings", Items: items})
	}

	path := asSlice(firstPresent(data,
		"five_year_ranking_path",
		"ranking_history_5_year",
		"rankings_history_5yr",
		"ranking_history",
		"historical_rankings",
		"current_rankings_list",
		"course_wise_rankings",
	))
	// Fallback: pull nested slices from doc["rankings"] if path is empty.
	if len(path) == 0 {
		for _, rKey := range []string{"rankings", "nirf_rankings", "qs_rankings", "the_rankings", "list"} {
			if sl := asSlice(data[rKey]); len(sl) > 0 {
				path = append(path, sl...)
			}
		}
	}
	type entry struct {
		year     int
		body     string
		category string
		rank     string
		rankNum  float64
		hasRank  bool
		score    string
		scoreNum float64
		hasScore bool
	}
	entries := []entry{}
	seenEntry := map[string]bool{}
	for _, raw := range path {
		m := asMap(raw)
		if m == nil {
			continue
		}
		rankRaw := firstPresent(m, "rank_or_band", "rank", "rank_band", "world_rank", "overall_rank")
		rank := firstText(m, "rank_or_band", "rank", "rank_band", "world_rank", "overall_rank")
		if rank == "" {
			continue
		}
		yr := intVal(firstPresent(m, "year", "ranking_year", "edition"))
		body := firstText(m, "ranking_body", "body", "source")
		cat := firstText(m, "category", "ranking_category", "ranking_edition")
		shortR := shortRankText(rank)
		dKey := fmt.Sprintf("%d|%s|%s|%s", yr, strings.ToLower(body), strings.ToLower(cat), strings.ToLower(shortR))
		if seenEntry[dKey] {
			continue
		}
		seenEntry[dKey] = true
		rn, hr := parseNum(rankRaw)
		scRaw := firstPresent(m, "score", "overall_score")
		sn, hs := parseNum(scRaw)
		entries = append(entries, entry{
			year:     yr,
			body:     body,
			category: cat,
			rank:     shortR,
			rankNum:  rn,
			hasRank:  hr && rn > 0,
			score:    textVal(scRaw),
			scoreNum: sn,
			hasScore: hs && sn > 0,
		})
	}
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].year > entries[j].year })
	if len(entries) > 0 {
		rows := []map[string]string{}
		for _, e := range entries[:minInt(15, len(entries))] {
			row := map[string]string{
				"year": fmt.Sprint(e.year), "body": e.body, "category": e.category, "rank": e.rank,
			}
			if e.year <= 0 {
				row["year"] = "Latest"
			}
			if e.score != "" {
				row["score"] = e.score
			}
			rows = append(rows, row)
			factLine := fmt.Sprintf("%s %s %s: %s", e.body, e.category, row["year"], e.rank)
			if e.score != "" {
				factLine += " (score " + e.score + ")"
			}
			facts = append(facts, strings.TrimSpace(factLine))
		}
		cols := []TableCol{
			{Header: "Year", Key: "year"}, {Header: "Ranking body", Key: "body"},
			{Header: "Category", Key: "category"}, {Header: "Rank", Key: "rank"}, {Header: "Score", Key: "score"},
		}
		blocks = append(blocks, Block{
			Type:    "table",
			Title:   "5-Year Ranking History",
			Columns: filterColsWithData(cols, rows),
			Rows:    rows,
		})
		// Build a 5-year ranking trend line chart using the best numeric series by year.
		byYearScore := map[int]float64{}
		byYearRank := map[int]float64{}
		for _, e := range entries {
			if e.year <= 0 {
				continue
			}
			if e.hasScore {
				if prev, ok := byYearScore[e.year]; !ok || e.scoreNum > prev {
					byYearScore[e.year] = e.scoreNum
				}
			}
			if e.hasRank {
				if prev, ok := byYearRank[e.year]; !ok || e.rankNum < prev {
					byYearRank[e.year] = e.rankNum
				}
			}
		}
		if len(byYearRank) >= 2 {
			years := make([]int, 0, len(byYearRank))
			for y := range byYearRank {
				years = append(years, y)
			}
			sort.Ints(years)
			chartRows := make([]map[string]interface{}, 0, len(years))
			for _, y := range years {
				chartRows = append(chartRows, map[string]interface{}{"label": fmt.Sprint(y), "rank": byYearRank[y]})
			}
			blocks = append(blocks, Block{
				Type:   "line_chart",
				Title:  "Ranking Trend Over Time (lower is better)",
				Data:   chartRows,
				XKey:   "label",
				Series: []ChartSeriesMeta{{Key: "rank", Name: "Best rank"}},
			})
		} else if len(byYearScore) >= 2 {
			years := make([]int, 0, len(byYearScore))
			for y := range byYearScore {
				years = append(years, y)
			}
			sort.Ints(years)
			chartRows := make([]map[string]interface{}, 0, len(years))
			for _, y := range years {
				chartRows = append(chartRows, map[string]interface{}{"label": fmt.Sprint(y), "score": byYearScore[y]})
			}
			blocks = append(blocks, Block{
				Type:   "bar_chart",
				Title:  "Ranking Score Over Time",
				Data:   chartRows,
				XKey:   "label",
				Series: []ChartSeriesMeta{{Key: "score", Name: "Score"}},
			})
		}
	}
	if s := firstText(data, "ranking_summary", "summary"); s != "" {
		facts = append(facts, "Summary: "+truncateStr(s, 300))
	}
	return blocks, facts, sectionSources(data)
}

// ---------- admissions / scholarships / campus / departments / programs / overview ----------

func buildAdmissions(data map[string]interface{}) ([]Block, []string, []Source) {
	blocks := []Block{}
	facts := []string{}
	if v := firstPresent(data, "acceptance_rate", "acceptance_percentage"); v != nil {
		if val := formatByKind(v, "percent", ""); val != "" {
			blocks = append(blocks, Block{Type: "stat_cards", Title: "Admissions", Items: []StatItem{{Label: "Acceptance rate", Value: val}}})
			facts = append(facts, "Acceptance rate: "+val)
		}
	}
	dates := asSlice(firstPresent(data, "important_dates", "key_dates", "deadlines"))
	lines := []string{}
	for _, raw := range dates {
		m := asMap(raw)
		if m != nil {
			event := firstText(m, "event", "event_name", "title", "name")
			date := firstText(m, "date", "deadline")
			if event != "" {
				line := event
				if date != "" {
					line += " — " + date
				}
				lines = append(lines, line)
			}
		} else if s := textVal(raw); s != "" {
			lines = append(lines, s)
		}
	}
	if len(lines) > 0 {
		blocks = append(blocks, Block{Type: "list", Title: "Important Dates", List: lines})
		facts = append(facts, "Important dates: "+strings.Join(lines[:minInt(6, len(lines))], "; "))
	}
	for _, spec := range []struct{ label, key string }{
		{"Eligibility", "eligibility_criteria"},
		{"Eligibility", "eligibility"},
		{"General requirements", "general_requirements"},
	} {
		if v := firstPresent(data, spec.key); v != nil {
			if s := valueToText(v); s != "" {
				facts = append(facts, spec.label+": "+truncateStr(s, 300))
				break
			}
		}
	}
	return blocks, facts, sectionSources(data)
}

var scholarshipURLRe = regexp.MustCompile(`https?://\S+`)

func cleanScholarshipText(s string, max int) string {
	s = strings.TrimSpace(scholarshipURLRe.ReplaceAllString(s, ""))
	s = strings.TrimRight(s, " ·-,")
	if len([]rune(s)) <= max {
		return s
	}
	cut := string([]rune(s)[:max])
	if sp := strings.LastIndex(cut, " "); sp > max/2 {
		cut = cut[:sp]
	}
	return strings.TrimRight(cut, " ·-,") + "…"
}

func buildScholarships(data map[string]interface{}) ([]Block, []string, []Source) {
	raw := asSlice(firstPresent(data, "scholarships", "scholarship_list", "items", "data", "awards"))
	rows := []map[string]string{}
	facts := []string{}
	for _, item := range raw {
		if sl := asSlice(item); len(sl) > 0 {
			// Nested positional row: [name, amount, type, eligibility, ...]
			row := map[string]string{}
			if v := valueToText(sl[0]); v != "" {
				row["name"] = v
			}
			if len(sl) > 1 {
				if v := valueToText(sl[1]); v != "" {
					row["amount"] = v
				}
			}
			if len(sl) > 2 {
				if v := valueToText(sl[2]); v != "" {
					row["type"] = v
				}
			}
			if len(sl) > 3 {
				rest := []string{}
				for _, extra := range sl[3:] {
					if v := valueToText(extra); v != "" {
						rest = append(rest, v)
					}
				}
				if len(rest) > 0 {
					row["eligibility"] = cleanScholarshipText(strings.Join(rest, " · "), 120)
				}
			}
			if len(row) > 0 {
				rows = append(rows, row)
			}
			continue
		}
		m := asMap(item)
		if m == nil {
			if s := textVal(item); s != "" {
				rows = append(rows, map[string]string{"name": s})
			}
			continue
		}
		row := map[string]string{}
		if v := firstText(m, "name", "scholarship_name", "title"); v != "" {
			row["name"] = v
		}
		if v := firstText(m, "amount", "award_amount", "value"); v != "" {
			row["amount"] = v
		}
		if v := firstText(m, "type"); v != "" {
			row["type"] = v
		}
		if v := firstText(m, "eligibility", "description", "details"); v != "" {
			row["eligibility"] = cleanScholarshipText(v, 120)
		}
		if len(row) > 0 {
			rows = append(rows, row)
		}
	}
	blocks := []Block{}
	if len(rows) > 0 {
		cols := filterColsWithData([]TableCol{
			{Header: "Scholarship", Key: "name"},
			{Header: "Amount", Key: "amount"},
			{Header: "Type", Key: "type"},
			{Header: "Eligibility", Key: "eligibility"},
		}, rows)
		if len(cols) > 0 {
			limit := sectionDisplayLimit(false)
			shown := rows
			title := "Scholarships"
			if len(rows) > limit {
				shown = rows[:limit]
				title = fmt.Sprintf("Scholarships (showing %d of %d)", limit, len(rows))
			}
			blocks = append(blocks, Block{Type: "table", Title: title, Columns: cols, Rows: shown})
		}
		names := []string{}
		for _, r := range rows[:minInt(8, len(rows))] {
			if r["name"] != "" {
				names = append(names, r["name"])
			}
		}
		if len(names) > 0 {
			facts = append(facts, fmt.Sprintf("%d scholarships listed, including: %s", len(rows), strings.Join(names, ", ")))
		}
	}
	return blocks, facts, sectionSources(data)
}

func buildCampus(doc map[string]interface{}) ([]Block, []string, []Source) {
	data := sectionData(doc, "campus")
	blocks := []Block{}
	facts := []string{}
	area := textVal(dig(data, "campus_overview", "area"))
	if area == "" {
		area = firstText(doc, "campus_area")
	}
	if area != "" {
		blocks = append(blocks, Block{Type: "stat_cards", Title: "Campus", Items: []StatItem{{Label: "Campus Area", Value: area}}})
		facts = append(facts, "Campus area: "+area)
	}
	names := []string{}
	seen := map[string]bool{}
	for _, key := range []string{"facilities", "facilities_list", "campus_facilities", "amenities", "infrastructure", "items", "data"} {
		for _, item := range asSlice(data[key]) {
			name := valueToText(item)
			if name == "" {
				continue
			}
			k := strings.ToLower(name)
			if seen[k] {
				continue
			}
			seen[k] = true
			names = append(names, name)
		}
	}
	if len(names) > 0 {
		blocks = append(blocks, Block{Type: "list", Title: "Campus Facilities", List: names})
		facts = append(facts, fmt.Sprintf("Campus facilities include: %s", strings.Join(names[:minInt(10, len(names))], ", ")))
	}
	if intro := firstText(data, "campus_overview", "overview", "description"); intro != "" {
		facts = append(facts, "Campus overview: "+truncateStr(intro, 300))
	}
	return blocks, facts, sectionSources(data)
}

func buildDepartments(doc map[string]interface{}) ([]Block, []string, []Source) {
	data := sectionData(doc, "departments")
	names := []string{}
	seen := map[string]bool{}
	add := func(v interface{}) {
		name := ""
		if m := asMap(v); m != nil {
			name = firstText(m, "department_name", "name", "title", "department", "course_name")
		} else {
			name = textVal(v)
		}
		if name == "" {
			return
		}
		k := strings.ToLower(strings.TrimSpace(name))
		if seen[k] {
			return
		}
		seen[k] = true
		names = append(names, name)
	}
	for _, item := range asSlice(firstPresent(data, "departments", "items", "data")) {
		add(item)
	}
	if len(names) == 0 {
		for _, item := range asSlice(doc["departments"]) {
			add(item)
		}
	}
	blocks := []Block{}
	facts := []string{}
	if len(names) > 0 {
		limit := sectionDisplayLimit(false)
		shown := names
		title := fmt.Sprintf("Departments (%d)", len(names))
		if len(names) > limit {
			shown = names[:limit]
			title = fmt.Sprintf("Departments (showing %d of %d)", limit, len(names))
		}
		blocks = append(blocks, Block{Type: "list", Title: title, List: shown})
		facts = append(facts, fmt.Sprintf("%d departments: %s", len(names), strings.Join(names[:minInt(15, len(names))], ", ")))
	}
	return blocks, facts, sectionSources(data)
}

func findCourseNames(v interface{}) []string {
	names := []string{}
	var walk func(x interface{}, depth int)
	walk = func(x interface{}, depth int) {
		if depth > 3 || len(names) >= 40 {
			return
		}
		if sl := asSlice(x); sl != nil {
			for _, item := range sl {
				walk(item, depth+1)
			}
			return
		}
		if m := asMap(x); m != nil {
			name := firstText(m, "course_name", "canonical_name", "title", "name", "program", "program_name")
			if name != "" {
				names = append(names, name)
				return
			}
			for _, val := range m {
				walk(val, depth+1)
			}
			return
		}
		if s, ok := x.(string); ok {
			if strings.TrimSpace(s) != "" {
				names = append(names, strings.TrimSpace(s))
			}
		}
	}
	walk(v, 0)
	// dedupe preserve order
	out := []string{}
	seen := map[string]bool{}
	for _, n := range names {
		k := strings.ToLower(n)
		if !seen[k] {
			seen[k] = true
			out = append(out, n)
		}
	}
	return out
}

// notAvailableText is the neutral placeholder used inside table cells when a
// value is missing. It must stay a plain dash — never wording like "Not
// available"/"not published" that exposes internal data handling.
const notAvailableText = "—"

// scraped-artifact scrubbing rules: remove database/extraction meta language
// from source data before it reaches answers, tables, lists or facts.
var dataArtifactRules = []struct {
	re   *regexp.Regexp
	repl string
}{
	{regexp.MustCompile(`(?i)\(?\s*partial_list\s*:\s*(?:true|false)\s*\)?`), ""},
	{regexp.MustCompile(`(?i)\b(?:the\s+)?(?:official\s+)?[^.\n]{0,90}?\bsources?\s+(?:were|was)\s+consulted(?:\s+first)?\.?\s*`), ""},
	{regexp.MustCompile(`(?i)\s*\bin\s+(?:the\s+)?(?:consulted\s+)?sources?(?:\s+consulted)?\b`), ""},
	{regexp.MustCompile(`(?i)\bnot found on (?:the )?primary pages\b`), "not specified"},
	{regexp.MustCompile(`(?i)\bnot found in (?:the )?(?:consulted )?sources?(?: consulted)?\b`), "not specified"},
	{regexp.MustCompile(`(?i)\bnot published\b`), "not specified"},
	{regexp.MustCompile(`(?i)\bnot available\b`), "unavailable"},
	{regexp.MustCompile(`(?i)\s*[—-]\s*/empty\b`), ""},
	{regexp.MustCompile(`(?i)\(\s*\)`), ""},
	{regexp.MustCompile(`[ \t]{2,}`), " "},
	{regexp.MustCompile(`\s+([,.;:])`), "$1"},
}

// scrubDataArtifacts makes scraped/LLM text sound like a normal answer: no
// "not published"/"not available"/"sources consulted"/"partial_list" artifacts.
func scrubDataArtifacts(s string) string {
	if s == "" {
		return s
	}
	out := s
	for _, rule := range dataArtifactRules {
		out = rule.re.ReplaceAllString(out, rule.repl)
	}
	out = strings.TrimSpace(out)
	return out
}

// cleanDisplayText normalizes a data value for user-facing tables/facts.
// Missing, null, nil, N/A, none and dash values become "—", and scraped meta
// language is scrubbed so it never reaches the UI.
func cleanDisplayText(v interface{}) string {
	s := strings.TrimSpace(textVal(v))
	if s == "" {
		return notAvailableText
	}
	switch strings.ToLower(s) {
	case "null", "nil", "undefined", "n/a", "na", "none", "-", "—", "–":
		return notAvailableText
	}
	s = scrubDataArtifacts(s)
	s = stripDataNull(s)
	s = strings.Join(strings.Fields(s), " ")
	if s == "" {
		return notAvailableText
	}
	return s
}

// cleanNameList reads a flat array of programme names (ug_programs/pg_programs/
// phd_programs). It never walks arbitrary nested maps such as scraped files.
func cleanNameList(v interface{}) []string {
	raw := asSlice(v)
	if raw == nil {
		return nil
	}
	out := make([]string, 0, len(raw))
	seen := map[string]bool{}
	for _, item := range raw {
		s, ok := item.(string)
		if !ok {
			continue
		}
		s = cleanDisplayText(s)
		if s == notAvailableText {
			continue
		}
		key := strings.ToLower(s)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, s)
	}
	return out
}

// extractCourseRows converts structured *_courses_detail rows into clean table
// rows keyed by column key. Supports positional arrays (the canonical 8-cell
// schema) and object maps, mapping every missing/null cell to "Not available".
func extractCourseRows(v interface{}, keys []string) []map[string]string {
	raw := asSlice(v)
	if raw == nil || len(keys) == 0 {
		return nil
	}
	rows := make([]map[string]string, 0, len(raw))
	for _, item := range raw {
		row := make(map[string]string, len(keys))
		if m := asMap(item); m != nil {
			for _, key := range keys {
				val, ok := m[key]
				if !ok || val == nil {
					// tolerate a couple of common aliases
					for _, alt := range courseKeyAliases(key) {
						if av, aok := m[alt]; aok && av != nil {
							val = av
							ok = true
							break
						}
					}
				}
				row[key] = cleanDisplayText(val)
			}
		} else if cells := asSlice(item); cells != nil {
			for i, key := range keys {
				var val interface{}
				if i < len(cells) {
					val = cells[i]
				}
				row[key] = cleanDisplayText(val)
			}
		} else {
			continue
		}
		if row[keys[0]] == notAvailableText {
			continue
		}
		rows = append(rows, row)
	}
	return rows
}

func courseKeyAliases(key string) []string {
	switch key {
	case "course_name", "program_name":
		return []string{"name", "course", "program", "programme", "title"}
	case "department_faculty":
		return []string{"department", "faculty", "school", "department_faculty"}
	case "domestic_fee_per_year":
		return []string{"domestic_fee", "fee", "tuition", "domestic_fee_per_year"}
	case "international_fee_per_year":
		return []string{"international_fee", "international_fee_per_year"}
	case "typical_entry_requirements":
		return []string{"entry_requirements", "eligibility", "requirements"}
	case "course_link", "program_link":
		return []string{"link", "url", "course_url", "program_url"}
	case "funding_notes":
		return []string{"funding", "fee_notes", "funding_notes"}
	default:
		return nil
	}
}

// hasProgramTables reports whether the programs section built at least one
// structured course table (used to choose the deterministic summary answer).
func hasProgramTables(blocks []Block) bool {
	for _, b := range blocks {
		if b.Type == "table" && len(b.Rows) > 0 &&
			(strings.HasPrefix(b.Title, "UG Programmes") ||
				strings.HasPrefix(b.Title, "PG Programmes") ||
				strings.HasPrefix(b.Title, "PhD Programmes")) {
			return true
		}
	}
	return false
}

// programsSummaryAnswer builds a concise deterministic summary for course
// questions from the real row counts, without calling the LLM (fast, exact,
// and never dumps raw scraped notes).
func programsSummaryAnswer(college CollegeRef, blocks []Block) string {
	parseCount := func(s string) int {
		s = strings.ReplaceAll(strings.TrimSpace(s), ",", "")
		n := 0
		for _, r := range s {
			if r < '0' || r > '9' {
				return 0
			}
			n = n*10 + int(r-'0')
		}
		return n
	}
	type levelCount struct {
		label string
		count int
	}
	levelOrder := []struct{ itemLabel, display string }{
		{"UG programmes", "undergraduate (UG)"},
		{"PG programmes", "postgraduate (PG)"},
		{"PhD programmes", "PhD"},
	}
	counts := map[string]int{}
	total := 0
	for _, b := range blocks {
		if b.Type != "stat_cards" {
			continue
		}
		for _, it := range b.Items {
			switch it.Label {
			case "UG programmes", "PG programmes", "PhD programmes", "Total programmes":
				if n := parseCount(it.Value); n > 0 {
					counts[it.Label] = n
				}
			}
		}
	}
	levels := []levelCount{}
	for _, lo := range levelOrder {
		if n := counts[lo.itemLabel]; n > 0 {
			levels = append(levels, levelCount{label: lo.display, count: n})
		}
	}
	total = counts["Total programmes"]
	if total == 0 {
		for _, lv := range levels {
			total += lv.count
		}
	}
	if len(levels) == 0 {
		return ""
	}
	parts := make([]string, 0, len(levels))
	for _, lv := range levels {
		word := "programmes"
		if lv.count == 1 {
			word = "programme"
		}
		parts = append(parts, fmt.Sprintf("%d %s %s", lv.count, lv.label, word))
	}
	name := strings.TrimSpace(college.Name)
	if name == "" {
		name = "This university"
	}
	word := "programmes"
	if total == 1 {
		word = "programme"
	}
	return fmt.Sprintf("%s offers %d %s: %s. Here are the details:",
		name, total, word, strings.Join(parts, ", "))
}

// cleanBlockText scrubs a literal null/nil from a block title/label/cell text.
func cleanBlockText(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return s
	}
	switch strings.ToLower(s) {
	case "null", "nil":
		return notAvailableText
	}
	s = scrubDataArtifacts(s)
	s = stripDataNull(s)
	return strings.Join(strings.Fields(s), " ")
}

// Maximum rows/items rendered in one large section block. Keeps responses
// compact and token-friendly; heavy sections (programmes, departments,
// scholarships) are also cached by section so repeat requests don't rebuild.
const (
	maxSectionRowsSingle   = 70
	maxSectionRowsCombined = 40
)

func sectionDisplayLimit(combined bool) int {
	if combined {
		return maxSectionRowsCombined
	}
	return maxSectionRowsSingle
}

// sanitizeBlock normalizes all user-visible text in a block so empty/null
// values render as "—" instead of literal "null", and enforces the hard
// display cap on very large tables/lists.
func sanitizeBlock(b *Block) {
	if b == nil {
		return
	}
	b.Title = cleanBlockText(b.Title)
	for i := range b.Items {
		b.Items[i].Label = cleanBlockText(b.Items[i].Label)
		b.Items[i].Value = cleanDisplayText(b.Items[i].Value)
	}
	if len(b.Rows) > maxSectionRowsSingle {
		b.Rows = b.Rows[:maxSectionRowsSingle]
	}
	for i := range b.Rows {
		for k, v := range b.Rows[i] {
			b.Rows[i][k] = cleanDisplayText(v)
		}
	}
	if len(b.List) > 0 {
		cleaned := make([]string, 0, len(b.List))
		for _, item := range b.List {
			s := cleanDisplayText(item)
			if s == notAvailableText {
				continue
			}
			cleaned = append(cleaned, s)
		}
		if len(cleaned) > maxSectionRowsSingle {
			cleaned = cleaned[:maxSectionRowsSingle]
		}
		b.List = cleaned
	}
	for i := range b.Pie {
		b.Pie[i].Name = cleanBlockText(b.Pie[i].Name)
	}
	for i := range b.Data {
		for k, v := range b.Data[i] {
			if s, ok := v.(string); ok {
				b.Data[i][k] = cleanBlockText(s)
			}
		}
	}
}

// SanitizeResponse scrubs final answer text and every block before the response
// is cached or sent to the client.
func SanitizeResponse(resp *Response) {
	if resp == nil {
		return
	}
	resp.Answer = SanitizeOutput(resp.Answer)
	for i := range resp.Blocks {
		sanitizeBlock(&resp.Blocks[i])
	}
}

// programLevelPreference detects an explicit level in the user's question:
// "UG courses" -> "UG", "PG courses" -> "PG", "PhD programmes" -> "PhD".
// Empty means show all levels together.
func programLevelPreference(message string) string {
	low := " " + strings.ToLower(strings.TrimSpace(message)) + " "
	has := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(low, w) {
				return true
			}
		}
		return false
	}
	isPhD := has(" phd ", " ph.d ", " ph.d. ", " doctorate ", " doctoral ", " doctor of philosophy ")
	isUG := has(" ug ", " undergraduate ", " undergraduates ", " bachelor ", " bachelors ")
	isPG := has(" pg ", " postgraduate ", " post graduate ", " master ", " masters ", " master's ")
	// If multiple levels are explicitly mentioned, show the combined view.
	count := 0
	for _, v := range []bool{isPhD, isUG, isPG} {
		if v {
			count++
		}
	}
	if count != 1 {
		return ""
	}
	switch {
	case isPhD:
		return "PhD"
	case isUG:
		return "UG"
	default:
		return "PG"
	}
}

func buildPrograms(doc map[string]interface{}) ([]Block, []string, []Source) {
	return buildProgramsWithPref(doc, "")
}

func buildProgramsWithPref(doc map[string]interface{}, pref string) ([]Block, []string, []Source) {
	ugpgKeys := []string{
		"course_name", "degree_type", "duration", "department_faculty",
		"domestic_fee_per_year", "international_fee_per_year",
		"typical_entry_requirements", "course_link",
	}
	ugpgCols := []TableCol{
		{Header: "Course", Key: "course_name"},
		{Header: "Degree", Key: "degree_type"},
		{Header: "Duration", Key: "duration"},
		{Header: "Department / Faculty", Key: "department_faculty"},
		{Header: "Domestic Fee / Year", Key: "domestic_fee_per_year"},
		{Header: "International Fee / Year", Key: "international_fee_per_year"},
		{Header: "Entry Requirements", Key: "typical_entry_requirements"},
		{Header: "Course Link", Key: "course_link"},
	}
	phdKeys := []string{
		"program_name", "degree_type", "field_of_study", "duration",
		"department_faculty", "funding_notes", "typical_entry_requirements",
		"program_link",
	}
	phdCols := []TableCol{
		{Header: "Programme", Key: "program_name"},
		{Header: "Degree", Key: "degree_type"},
		{Header: "Field of Study", Key: "field_of_study"},
		{Header: "Duration", Key: "duration"},
		{Header: "Department / Faculty", Key: "department_faculty"},
		{Header: "Funding / Fee Notes", Key: "funding_notes"},
		{Header: "Entry Requirements", Key: "typical_entry_requirements"},
		{Header: "Programme Link", Key: "program_link"},
	}
	levels := []struct {
		label, title, programsKey, detailKey, linkKey string
		keys                                          []string
		cols                                          []TableCol
	}{
		{"UG", "UG Programmes", "ug_programs", "ug_courses_detail", "course_link", ugpgKeys, ugpgCols},
		{"PG", "PG Programmes", "pg_programs", "pg_courses_detail", "course_link", ugpgKeys, ugpgCols},
		{"PhD", "PhD Programmes", "phd_programs", "phd_courses_detail", "program_link", phdKeys, phdCols},
	}

	type levelData struct {
		label, title, linkKey string
		nameKey               string
		rows                  []map[string]string
		cols                  []TableCol
	}
	prepared := make([]levelData, 0, len(levels))
	for _, lv := range levels {
		if pref != "" && !strings.EqualFold(lv.label, pref) {
			continue
		}
		// Primary source: authoritative structured course-detail rows.
		rows := extractCourseRows(doc[lv.detailKey], lv.keys)
		cols := lv.cols
		if len(rows) == 0 {
			// Fallback: clean programme-name array (never scrape scraped files JSON).
			names := cleanNameList(doc[lv.programsKey])
			if len(names) == 0 {
				continue
			}
			nameKey := lv.keys[0]
			rows = make([]map[string]string, 0, len(names))
			for _, n := range names {
				rows = append(rows, map[string]string{nameKey: n})
			}
			cols = []TableCol{{Header: "Course / Programme", Key: nameKey}}
		}
		if len(rows) == 0 {
			continue
		}
		prepared = append(prepared, levelData{
			label: lv.label, title: lv.title, linkKey: lv.linkKey,
			nameKey: lv.keys[0], rows: rows, cols: cols,
		})
	}
	// Print at most 70 rows for a single section; when several programme tables
	// are returned together, trim each to 40 so the response stays compact.
	rowLimit := sectionDisplayLimit(len(prepared) > 1)

	blocks := []Block{}
	facts := []string{}
	items := []StatItem{}
	var sources []Source
	seenSources := map[string]bool{}
	total := 0

	for _, ld := range prepared {
		full := ld.rows
		total += len(full)
		items = append(items, StatItem{Label: ld.label + " programmes", Value: groupNum(int64(len(full)))})
		shown := full
		title := ld.title
		if len(shown) > rowLimit {
			shown = shown[:rowLimit]
			title = fmt.Sprintf("%s (showing %d of %d)", ld.title, rowLimit, len(full))
		}
		blocks = append(blocks, Block{
			Type:    "table",
			Section: "programs",
			Title:   title,
			Columns: ld.cols,
			Rows:    shown,
		})
		// Concise facts: full counts + first few real course names only.
		sample := make([]string, 0, 8)
		for _, r := range full {
			name := r[ld.nameKey]
			if name != "" && name != notAvailableText {
				sample = append(sample, name)
			}
			if len(sample) >= 8 {
				break
			}
		}
		if len(sample) > 0 {
			facts = append(facts, fmt.Sprintf("%s programmes (%d total; examples: %s)", ld.label, len(full), strings.Join(sample, ", ")))
		} else {
			facts = append(facts, fmt.Sprintf("%s programmes: %d total", ld.label, len(full)))
		}
		// Collect distinct official course links for the sources panel.
		for _, r := range full {
			u := strings.TrimSpace(r[ld.linkKey])
			if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
				continue
			}
			if seenSources[u] || len(sources) >= 5 {
				continue
			}
			seenSources[u] = true
			courseName := strings.TrimSpace(r[ld.nameKey])
			srcTitle := ""
			if courseName != "" && courseName != notAvailableText {
				srcTitle = fmt.Sprintf("%s (%s)", truncateStr(courseName, 70), ld.label)
			} else {
				srcTitle = sourceTitleFromURL(u)
			}
			sources = append(sources, Source{
				Title: srcTitle,
				URL:   u,
				Type:  "Course page",
			})
		}
	}

	if len(items) > 0 {
		if len(prepared) > 1 {
			items = append(items, StatItem{Label: "Total programmes", Value: groupNum(int64(total))})
		}
		blocks = append([]Block{{Type: "stat_cards", Section: "programs", Title: "Programmes Offered", Items: items}}, blocks...)
		facts = append([]string{fmt.Sprintf("Total programmes: %d", total)}, facts...)
	}
	if len(blocks) == 0 {
		// Departments file often carries the programme list.
		if b2, f2, _ := buildDepartments(doc); len(b2) > 0 {
			return b2, f2, nil
		}
	}
	return blocks, facts, sources
}

func plainYearText(v interface{}) string {
	s := strings.TrimSpace(textVal(v))
	// Strip grouping commas from 4-digit years like "1,951" -> "1951".
	candidate := strings.ReplaceAll(s, ",", "")
	if len(candidate) == 4 {
		allDigits := true
		for _, ch := range candidate {
			if ch < '0' || ch > '9' {
				allDigits = false
				break
			}
		}
		if allDigits {
			return candidate
		}
	}
	return s
}

func appendUniqueSources(dst []Source, seen map[string]bool, add []Source) []Source {
	for _, s := range add {
		normURL := normalizeSourceURL(s.URL)
		if normURL == "" {
			normURL = strings.TrimSpace(s.URL)
		}
		if normURL == "" || seen[normURL] {
			continue
		}
		seen[normURL] = true
		dst = append(dst, s)
	}
	return dst
}

func appendLimitedFacts(dst []string, tag string, src []string, limit int) []string {
	added := 0
	for _, f := range src {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		dst = append(dst, "["+tag+"] "+truncateStr(f, 220))
		added++
		if added >= limit {
			break
		}
	}
	return dst
}

func pickOverviewBlocks(secBlocks []Block, maxCharts int, maxLists int, maxTables int, includeStats bool, statsTitle string, maxStats int) []Block {
	out := []Block{}
	charts := 0
	lists := 0
	tables := 0
	statsAdded := false
	for _, b := range secBlocks {
		switch b.Type {
		case "stat_cards":
			if includeStats && !statsAdded && len(b.Items) > 0 {
				items := b.Items
				if len(items) > maxStats {
					items = items[:maxStats]
				}
				title := b.Title
				if statsTitle != "" {
					title = statsTitle
				}
				out = append(out, Block{Type: "stat_cards", Title: title, Items: items})
				statsAdded = true
			}
		case "table":
			if tables < maxTables && len(b.Rows) > 0 && len(b.Columns) > 0 {
				rows := b.Rows
				if len(rows) > 5 {
					rows = rows[:5]
				}
				out = append(out, Block{Type: "table", Title: b.Title, Columns: b.Columns, Rows: rows})
				tables++
			}
		case "pie_chart":
			if charts < maxCharts && len(b.Pie) > 0 {
				out = append(out, b)
				charts++
			}
		case "bar_chart", "line_chart":
			if charts < maxCharts && len(b.Data) > 0 {
				out = append(out, b)
				charts++
			}
		case "list":
			if lists < maxLists && len(b.List) > 0 {
				list := b.List
				if len(list) > 6 {
					list = list[:6]
				}
				out = append(out, Block{Type: "list", Title: b.Title, List: list})
				lists++
			}
		}
	}
	return out
}

func buildOverview(doc map[string]interface{}) ([]Block, []string, []Source) {
	data := sectionData(doc, "overview")
	items, facts := statCardsFrom(data, []statSpec{
		{"Established", []string{"established", "established_year"}, "text", ""},
		{"Institution type", []string{"institution_type", "type"}, "text", ""},
		{"Location", []string{"location"}, "text", ""},
		{"Country", []string{"country"}, "text", ""},
		{"Website", []string{"website", "official_website"}, "text", ""},
	})
	// Clean up comma-grouped years in Established.
	for i := range items {
		if items[i].Label == "Established" {
			items[i].Value = plainYearText(items[i].Value)
		}
	}
	// Doc-level fallbacks.
	for _, spec := range []struct{ label, key string }{
		{"Established", "established"},
		{"Institution type", "institution_type"},
		{"Location", "location"},
		{"Country", "country"},
		{"Website", "website"},
	} {
		found := false
		for _, it := range items {
			if it.Label == spec.label {
				found = true
			}
		}
		if !found && isPresent(doc[spec.key]) {
			v := textVal(doc[spec.key])
			if v == "" {
				v = valueToText(doc[spec.key])
			}
			if spec.label == "Established" {
				v = plainYearText(v)
			}
			if v != "" {
				items = append(items, StatItem{Label: spec.label, Value: v})
				facts = append(facts, spec.label+": "+v)
			}
		}
	}
	if about := firstText(data, "about", "summary", "overview_summary"); about != "" {
		facts = append([]string{"About: " + truncateStr(about, 480)}, facts...)
	} else if about := firstText(doc, "about", "summary", "short_summary"); about != "" {
		facts = append([]string{"About: " + truncateStr(about, 480)}, facts...)
	}

	tagSection := func(bs []Block, sec string) []Block {
		for i := range bs {
			if bs[i].Section == "" {
				bs[i].Section = sec
			}
		}
		return bs
	}

	blocks := []Block{}
	if len(items) > 0 {
		blocks = append(blocks, Block{Type: "stat_cards", Section: "overview", Title: "Overview", Items: items})
	}
	allSources := []Source{}
	seenSrc := map[string]bool{}
	allSources = appendUniqueSources(allSources, seenSrc, sectionSources(data))

	// Pull structured UI blocks (cards, tables, charts, lists) + concise facts from ALL populated sections.
	// 1) Rankings
	rBlocks, rFacts, rSrc := buildRankings(doc)
	if len(rFacts) > 0 {
		facts = appendLimitedFacts(facts, "Rankings", rFacts, 4)
		allSources = appendUniqueSources(allSources, seenSrc, rSrc)
		blocks = append(blocks, tagSection(pickOverviewBlocks(rBlocks, 1, 0, 1, true, "Rankings", 4), "rankings")...)
	}

	// 2) Student Statistics & Demographics (cards + pie/bar charts)
	sBlocks, sFacts, sSrc := buildStudentStats(doc)
	if len(sFacts) > 0 {
		facts = appendLimitedFacts(facts, "Student Statistics", sFacts, 5)
		allSources = appendUniqueSources(allSources, seenSrc, sSrc)
		blocks = append(blocks, tagSection(pickOverviewBlocks(sBlocks, 2, 0, 0, true, "Student Demographics", 4), "student_statistics")...)
	}

	// 3) Placements (cards + 3-year table + package/rate charts + recruiters list)
	pBlocks, pFacts, pSrc := buildPlacements(doc)
	if len(pFacts) > 0 {
		facts = appendLimitedFacts(facts, "Placements", pFacts, 6)
		allSources = appendUniqueSources(allSources, seenSrc, pSrc)
		blocks = append(blocks, tagSection(pickOverviewBlocks(pBlocks, 2, 1, 1, true, "Placements", 4), "placements")...)
	}

	// 4) Fees (cards + compact table)
	fBlocks, fFacts, fSrc := buildFees(sectionData(doc, "fees"))
	if len(fFacts) > 0 {
		facts = appendLimitedFacts(facts, "Fees", fFacts, 4)
		allSources = appendUniqueSources(allSources, seenSrc, fSrc)
		blocks = append(blocks, tagSection(pickOverviewBlocks(fBlocks, 1, 0, 1, true, "Fees Snapshot", 4), "fees")...)
	}

	// 5) Admissions (cards + list/table)
	aBlocks, aFacts, aSrc := buildAdmissions(sectionData(doc, "admissions"))
	if len(aFacts) > 0 {
		facts = appendLimitedFacts(facts, "Admissions", aFacts, 3)
		allSources = appendUniqueSources(allSources, seenSrc, aSrc)
		blocks = append(blocks, tagSection(pickOverviewBlocks(aBlocks, 0, 1, 1, true, "Admissions", 4), "admissions")...)
	}

	// 6) Scholarships (cards + list)
	schBlocks, schFacts, schSrc := buildScholarships(sectionData(doc, "scholarships"))
	if len(schFacts) > 0 {
		facts = appendLimitedFacts(facts, "Scholarships", schFacts, 3)
		allSources = appendUniqueSources(allSources, seenSrc, schSrc)
		blocks = append(blocks, tagSection(pickOverviewBlocks(schBlocks, 0, 1, 1, true, "Scholarships", 3), "scholarships")...)
	}

	// 7) Campus & Infrastructure (cards + list)
	cBlocks, cFacts, cSrc := buildCampus(doc)
	if len(cFacts) > 0 {
		facts = appendLimitedFacts(facts, "Campus & Facilities", cFacts, 4)
		allSources = appendUniqueSources(allSources, seenSrc, cSrc)
		blocks = append(blocks, tagSection(pickOverviewBlocks(cBlocks, 0, 1, 0, true, "Campus & Facilities", 4), "campus")...)
	}

	// 8) Departments (list/table)
	dBlocks, dFacts, dSrc := buildDepartments(doc)
	if len(dFacts) > 0 {
		facts = appendLimitedFacts(facts, "Departments", dFacts, 3)
		allSources = appendUniqueSources(allSources, seenSrc, dSrc)
		blocks = append(blocks, tagSection(pickOverviewBlocks(dBlocks, 0, 1, 1, false, "", 0), "departments")...)
	}

	// 9) Programs (UG / PG / PhD) (cards + list/table)
	prBlocks, prFacts, prSrc := buildPrograms(doc)
	if len(prFacts) > 0 {
		facts = appendLimitedFacts(facts, "Programs (UG/PG/PhD)", prFacts, 4)
		allSources = appendUniqueSources(allSources, seenSrc, prSrc)
		blocks = append(blocks, tagSection(pickOverviewBlocks(prBlocks, 0, 1, 1, true, "Programmes Offered", 3), "programs")...)
	}

	// Cap overview sources to a compact, scannable list.
	if len(allSources) > 12 {
		allSources = allSources[:12]
	}
	return blocks, facts, allSources
}
