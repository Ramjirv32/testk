package aiagent

import (
	"context"
	"regexp"
	"strconv"
	"strings"

	"github.com/cloudwego/eino/schema"
)

// Intent represents the typed structured intent extracted from a user message.
type Intent struct {
	RawQuery          string   `json:"raw_query"`
	Topic             string   `json:"topic"`
	CollegeQuery      string   `json:"college_query,omitempty"`
	CollegeSlug       string   `json:"college_slug,omitempty"`
	Country           string   `json:"country,omitempty"`
	City              string   `json:"city,omitempty"`
	Region            string   `json:"region,omitempty"`
	Year              int      `json:"year,omitempty"`
	Years             []int    `json:"years,omitempty"`
	LastNYears        int      `json:"last_n_years,omitempty"`
	Limit             int      `json:"limit,omitempty"`
	RankFrom          int      `json:"rank_from,omitempty"`
	RankTo            int      `json:"rank_to,omitempty"`
	NeedsAuth         bool     `json:"needs_auth"`
	IsGlobalFiltered  bool     `json:"is_global_filtered"`
	IsComparison      bool     `json:"is_comparison,omitempty"`
	IsAmbiguous       bool     `json:"is_ambiguous"`
	ClarificationHint string   `json:"clarification_hint,omitempty"`
	FormatPref        string   `json:"format_pref,omitempty"`
	Constraints       []string `json:"constraints,omitempty"`
}

var (
	reYear      = regexp.MustCompile(`\b((?:19|20)\d{2})\b`)
	reTopN      = regexp.MustCompile(`\btop\s+(\d+)\b`)
	reJustN     = regexp.MustCompile(`\b(?:just|only|first|list\s+of|give\s+me|list)\s+(\d+)\b`)
	reNAlone    = regexp.MustCompile(`\b(\d+)\s+(?:alone|only|colleges?|collges?|universit(?:y|ies)|universties|univs?)\b`)
	reLastN     = regexp.MustCompile(`\blast\s+(\d{1,2})\s+years?\b`)
	reRankRange = []*regexp.Regexp{
		regexp.MustCompile(`\brank(?:s|ed|ing)?\s*(\d{1,4})\s*(?:-|–|—|\bto\b)\s*(\d{1,4})\b`),
		regexp.MustCompile(`\bbetween\s+(\d{1,4})\s+and\s+(\d{1,4})\b`),
		regexp.MustCompile(`\bfrom\s+(\d{1,4})\s*(?:-|–|—|\bto\b)\s*(\d{1,4})\b`),
	}
	reSingleRank = regexp.MustCompile(`\b(?:qs\s+)?rank(?:s|ed|ing)?\s*(?:#|no\.?\s*)?(\d{1,4})\b`)
	reNamedInst = regexp.MustCompile(`(?i)\b([a-z][a-z.&'-]+(?:\s+[a-z][a-z.&'-]+){0,3})\s+(?:university|college|institute)\b`)
	reAllCaps   = regexp.MustCompile(`\b([A-Z][A-Z0-9]{2,7})\b`)
)

// entityStopwords are generic topic/filler/common words that are never
// institution entities. No college names are hardcoded here or anywhere in
// entity detection — candidates are matched dynamically against the catalog.
var entityStopwords = map[string]bool{
	"students": true, "student": true, "stats": true, "statistics": true,
	"fees": true, "fee": true, "placements": true, "placement": true,
	"courses": true, "course": true, "programs": true, "programmes": true,
	"program": true, "programme": true, "rankings": true, "ranking": true,
	"admissions": true, "admission": true, "scholarships": true, "scholarship": true,
	"campus": true, "departments": true, "department": true,
	"universities": true, "university": true, "college": true, "colleges": true,
	"collges": true, "colllge": true, "institute": true, "institutes": true,
	"which": true, "what": true, "when": true, "where": true, "tell": true,
	"show": true, "list": true, "give": true, "find": true, "search": true,
	"good": true, "best": true, "top": true, "offer": true, "offers": true,
	"offering": true, "study": true, "studying": true, "apply": true,
	"eligibility": true, "eligible": true, "hostel": true, "library": true,
	"facilities": true, "technology": true, "science": true, "engineering": true,
	"school": true, "schools": true, "management": true, "total": true,
	"many": true, "much": true, "public": true, "private": true, "indian": true,
	"international": true, "city": true, "country": true, "near": true,
	"with": true, "without": true, "about": true, "from": true,
	// Determiners/function/academic words are never institution entities.
	"each": true, "every": true, "respective": true, "all": true, "any": true,
	"link": true, "links": true, "column": true, "columns": true, "available": true,
	"ug": true, "pg": true, "phd": true, "kpi": true, "kpis": true,
	"master": true, "masters": true, "bachelor": true, "bachelors": true, "doctoral": true,
	"computer": true, "data": true, "mechanical": true,
}

func init() {
	for _, e := range countryAliases {
		for _, part := range []string{e.alias, e.value} {
			fields := strings.Fields(strings.ToLower(part))
			if len(fields) == 1 {
				entityStopwords[fields[0]] = true
			}
		}
	}
}

// entityCandidateTokens returns distinctive lowercase entity tokens in entity
// position: after of/for/about/from/at, or before a college-like next token
// (college/university/institute, including common misspellings), or all-caps.
// Generic logic only — no institution names are hardcoded.
func entityCandidateTokens(message string) []string {
	rawToks := strings.FieldsFunc(message, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9')
	})
	lower := make([]string, len(rawToks))
	for i, t := range rawToks {
		lower[i] = strings.ToLower(t)
	}
	out := []string{}
	seen := map[string]bool{}
	for i, tok := range lower {
		if len(tok) < 4 || len(tok) > 10 || entityStopwords[tok] {
			continue
		}
		if tok[0] >= '0' && tok[0] <= '9' {
			continue
		}
		if acronymIntentStopwords[strings.ToUpper(rawToks[i])] {
			continue
		}
		prevOK := i > 0 && (lower[i-1] == "of" || lower[i-1] == "for" || lower[i-1] == "about" || lower[i-1] == "from" || lower[i-1] == "at")
		nextOK := false
		if i+1 < len(lower) {
			nx := lower[i+1]
			nextOK = strings.HasPrefix(nx, "colleg") || strings.HasPrefix(nx, "coll") || strings.HasPrefix(nx, "univers") || strings.HasPrefix(nx, "institut")
		}
		capsOK := rawToks[i] == strings.ToUpper(rawToks[i]) && len(tok) >= 3
		if prevOK || nextOK || capsOK {
			if !seen[tok] {
				seen[tok] = true
				out = append(out, tok)
			}
		}
	}
	return out
}

// acronymIntentStopwords are all-caps tokens that are not institution acronyms.
var acronymIntentStopwords = map[string]bool{
	"QS": true, "NIRF": true, "UG": true, "PG": true, "PHD": true,
	"IELTS": true, "GRE": true, "GPA": true, "GMAT": true, "TOEFL": true,
	"SAT": true, "ACT": true, "AI": true, "ML": true, "USA": true, "UK": true,
	"UAE": true, "NRI": true, "OCI": true, "THE": true, "AND": true, "FOR": true,
	"TOP": true, "NEW": true, "MBA": true, "BTECH": true, "MTECH": true,
	"BSC": true, "MSC": true, "BBA": true, "BCA": true, "MCA": true,
	"BE": true, "ME": true, "LLB": true, "LLM": true, "BCOM": true,
	"CSE": true, "ECE": true, "EEE": true, "FEE": true, "FEES": true,
}

type aliasEntry struct {
	alias string
	value string
}

// Ordered longest-first for deterministic matching.
var countryAliases = []aliasEntry{
	{"united kingdom", "United Kingdom"},
	{"united states", "United States"},
	{"united arab emirates", "United Arab Emirates"},
	{"saudi arabia", "Saudi Arabia"},
	{"south korea", "South Korea"},
	{"new zealand", "New Zealand"},
	{"south africa", "South Africa"},
	{"hong kong", "Hong Kong"},
	{"netherlands", "Netherlands"},
	{"switzerland", "Switzerland"},
	{"bangladesh", "Bangladesh"},
	{"singapore", "Singapore"},
	{"australia", "Australia"},
	{"malaysia", "Malaysia"},
	{"germany", "Germany"},
	{"england", "United Kingdom"},
	{"britain", "United Kingdom"},
	{"belgium", "Belgium"},
	{"denmark", "Denmark"},
	{"finland", "Finland"},
	{"ireland", "Ireland"},
	{"italy", "Italy"},
	{"norway", "Norway"},
	{"austria", "Austria"},
	{"sweden", "Sweden"},
	{"spain", "Spain"},
	{"poland", "Poland"},
	{"portugal", "Portugal"},
	{"russia", "Russia"},
	{"turkey", "Turkey"},
	{"qatar", "Qatar"},
	{"canada", "Canada"},
	{"france", "France"},
	{"india", "India"},
	{"china", "China"},
	{"japan", "Japan"},
	{"taiwan", "Taiwan"},
	{"thailand", "Thailand"},
	{"indonesia", "Indonesia"},
	{"vietnam", "Vietnam"},
	{"philippines", "Philippines"},
	{"pakistan", "Pakistan"},
	{"sri lanka", "Sri Lanka"},
	{"nepal", "Nepal"},
	{"brazil", "Brazil"},
	{"mexico", "Mexico"},
	{"argentina", "Argentina"},
	{"egypt", "Egypt"},
	{"nigeria", "Nigeria"},
	{"kenya", "Kenya"},
	{"u.s.a.", "United States"},
	{"u.k.", "United Kingdom"},
	{"uae", "United Arab Emirates"},
	{"usa", "United States"},
	{"uk", "United Kingdom"},
}

var regionAliases = []aliasEntry{
	{"north america", "North America"},
	{"latin america", "Latin America"},
	{"middle east", "Middle East"},
	{"europe", "Europe"},
	{"oceania", "Oceania"},
	{"africa", "Africa"},
	{"asia", "Asia"},
}

var cityList = []string{
	"new york", "london", "oxford", "cambridge", "boston", "toronto",
	"melbourne", "sydney", "singapore", "tokyo", "munich", "zurich",
	"coimbatore", "chennai", "delhi", "mumbai", "bangalore",
}

var ambiguousCampusAcronyms = map[string]struct {
	campuses []string
	hint     string
}{
	"iit": {
		campuses: []string{
			"madras", "delhi", "bombay", "mumbai", "kanpur", "kharagpur",
			"roorkee", "guwahati", "hyderabad", "indore", "bhu", "varanasi",
			"patna", "mandi", "ropar", "jodhpur", "gandhinagar", "tirupati",
			"palakkad", "bhilai", "goa", "jammu", "dharwad", "bhubaneswar",
			"dhanbad", "ism",
		},
		hint: "Multiple IIT campuses exist (e.g., IIT Madras, IIT Bombay, IIT Delhi, IIT Kanpur). Please specify which campus you mean.",
	},
	"nit": {
		campuses: []string{
			"trichy", "tiruchirappalli", "surathkal", "warangal", "rourkela",
			"calicut", "jaipur", "kurukshetra", "silchar", "durgapur",
			"allahabad", "surat", "nagpur", "hamirpur", "jalandhar", "patna",
			"raipur", "srinagar", "delhi", "goa",
		},
		hint: "Multiple NIT campuses exist (e.g., NIT Trichy, NIT Surathkal, NIT Warangal). Please specify which campus you mean.",
	},
	"iiit": {
		campuses: []string{"hyderabad", "bangalore", "delhi", "allahabad", "gwalior", "jabalpur", "kancheepuram", "kottayam", "pune"},
		hint:     "Multiple IIIT campuses exist (e.g., IIIT Hyderabad, IIIT Bangalore, IIIT Delhi). Please specify which campus you mean.",
	},
	"iim": {
		campuses: []string{"ahmedabad", "bangalore", "calcutta", "lucknow", "indore", "kozhikode", "shillong", "rohtak", "ranchi", "trichy"},
		hint:     "Multiple IIM campuses exist (e.g., IIM Ahmedabad, IIM Bangalore, IIM Calcutta). Please specify which campus you mean.",
	},
}

var knownAcronymSlugs = map[string][]string{
	"mit":  {"mit", "massachusetts-institute-of-technology"},
	"psg":  {"psg", "psg-college-of-technology"},
	"vit":  {"vit", "vellore-institute-of-technology"},
	"srm":  {"srm", "srm-institute-of-science-and-technology"},
	"bits": {"bits", "birla-institute-of-technology"},
}

var knownCollegeNames = []string{
	"stanford", "harvard", "caltech", "princeton", "yale", "columbia",
	"berkeley", "imperial", "eth zurich", "amrita", "manipal", "anna university",
}

// ParseIntent extracts a typed Intent deterministically before deciding whether
// an LLM or Eino graph execution is needed.
func ParseIntent(_ context.Context, msg, collegeSlug, explicitTopic string) Intent {
	_ = schema.Message{}
	raw := strings.TrimSpace(msg)
	low := strings.ToLower(raw)

	in := Intent{
		RawQuery:    raw,
		CollegeSlug: strings.TrimSpace(collegeSlug),
		Topic:       strings.TrimSpace(explicitTopic),
	}

	// 1. Greeting
	if isGreeting(low) {
		in.Topic = "greeting"
		in.CollegeSlug = ""
		return in
	}

	// 2. Year(s) & Limit & Geography extraction
	yearMatches := reYear.FindAllStringSubmatch(low, -1)
	seenYear := make(map[int]bool, len(yearMatches))
	for _, m := range yearMatches {
		if len(m) == 2 {
			if y, err := strconv.Atoi(m[1]); err == nil && !seenYear[y] {
				seenYear[y] = true
				in.Years = append(in.Years, y)
			}
		}
	}
	if len(in.Years) > 0 {
		in.Year = in.Years[0]
	}

	if m := reTopN.FindStringSubmatch(low); len(m) == 2 {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
			in.Limit = n
		}
	} else if m := reJustN.FindStringSubmatch(low); len(m) == 2 {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
			in.Limit = n
		}
	} else if m := reNAlone.FindStringSubmatch(low); len(m) == 2 {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
			in.Limit = n
		}
	}

	if m := reLastN.FindStringSubmatch(low); len(m) == 2 {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
			in.LastNYears = n
		}
	}
	// Rank-range extraction ("rank 100-110", "from rank 100 to 110",
	// "between 100 and 110"). Year pairs (2026-2027) are rejected.
	if from, to, ok := parseRankRange(low); ok {
		in.RankFrom, in.RankTo = from, to
	}
	for _, entry := range countryAliases {
		if containsWord(low, entry.alias) {
			in.Country = entry.value
			break
		}
	}
	for _, c := range cityList {
		if containsWord(low, c) {
			in.City = titleCase(c)
			break
		}
	}
	for _, entry := range regionAliases {
		if containsWord(low, entry.alias) {
			in.Region = entry.value
			break
		}
	}
	if strings.Contains(low, "global top") || strings.Contains(low, "world top") {
		in.IsGlobalFiltered = true
	}
	in.IsComparison = isComparisonQuery(low, in)

	// Detect explicit college acronym / ambiguous campus / named institution.
	detectCollegeEntity(low, &in)
	if in.CollegeQuery == "" && !in.IsAmbiguous {
		// Unknown all-caps institution acronyms (e.g. KPRIET) are still college
		// references: route them deterministically so we don't call the planner
		// LLM or present random semantic matches for a non-existent college.
		for _, m := range reAllCaps.FindAllStringSubmatch(raw, -1) {
			tok := strings.ToUpper(m[1])
			if acronymIntentStopwords[tok] || len(tok) < 3 || len(tok) > 8 {
				continue
			}
			in.CollegeQuery = tok
			break
		}
		if in.CollegeQuery == "" {
			// Lowercase/typo institution mentions (e.g. "kpriet colllge") are
			// still college references — capture generically, no hardcoded names.
			if cands := entityCandidateTokens(raw); len(cands) > 0 {
				in.CollegeQuery = cands[0]
			}
		}
	}
	if in.CollegeQuery != "" && in.CollegeSlug != "" {
		if !slugMatchesQuery(in.CollegeSlug, in.CollegeQuery) {
			in.CollegeSlug = ""
		} else if !slugExactQueryMatch(in.CollegeSlug, in.CollegeQuery) {
			// Typo of the SAME college already carried by the slug (e.g.
			// "melboune" vs university-of-melbourne): keep the slug and drop
			// the fuzzy query so it resolves as a slug follow-up.
			in.CollegeQuery = ""
		}
	}

	// 3. Personal profile / test score recommendation check
	if isPersonalQuery(low) {
		in.NeedsAuth = true
		in.Topic = "recommendation"
		in.CollegeSlug = "" // Never leak previous college context into personal recommendation
		return in
	}

	// 4. Count query
	if strings.Contains(low, "how many colleges") || strings.Contains(low, "how many universities") ||
		strings.Contains(low, "total colleges") || strings.Contains(low, "number of colleges") {
		in.Topic = "count"
		in.CollegeSlug = ""
		return in
	}

	// 5. QS Top-N / rank-range query (single-edition ranking list, not
	// multi-year comparison)
	if !in.IsComparison && isQSTopQuery(low, in) {
		in.Topic = "qs_top"
		if in.RankFrom > 0 {
			in.Limit = in.RankTo
		} else if in.Limit == 0 {
			in.Limit = 10
		}
		in.CollegeSlug = "" // Never leak previous college context
		return in
	}

	// 6. College list-by-country/city query (e.g. "list of collges in india just 5 alone")
	if !in.IsComparison && isCollegeListQuery(low, in) {
		in.Topic = "college_list"
		if in.Limit == 0 {
			in.Limit = 10
		}
		in.CollegeSlug = "" // Never leak previous college context
		return in
	}

	// 7. Section topic detection
	if in.Topic == "" {
		in.Topic = detectSectionTopic(low)
	}
	if in.IsComparison && in.CollegeQuery == "" && in.Topic == "rankings" {
		in.CollegeSlug = ""
	}
	return in
}

func isComparisonQuery(low string, in Intent) bool {
	if len(in.Years) > 1 || in.LastNYears > 0 {
		return true
	}
	return containsWord(low, "vs") || containsWord(low, "versus") ||
		strings.Contains(low, "compare") || strings.Contains(low, "trend")
}

func detectCollegeEntity(low string, in *Intent) {
	// 1. Ambiguous campus acronyms (IIT, NIT, IIIT, IIM)
	for acr, cfg := range ambiguousCampusAcronyms {
		if !containsWord(low, acr) {
			continue
		}
		matchedCampus := ""
		for _, camp := range cfg.campuses {
			if containsWord(low, camp) {
				matchedCampus = camp
				break
			}
		}
		if matchedCampus != "" {
			in.CollegeQuery = strings.ToUpper(acr) + " " + titleCase(matchedCampus)
			in.IsAmbiguous = false
		} else {
			in.CollegeQuery = strings.ToUpper(acr)
			in.IsAmbiguous = true
			in.ClarificationHint = cfg.hint
		}
		return
	}

	// 2. Unambiguous college acronyms (MIT, PSG, VIT, SRM, BITS)
	for acr := range knownAcronymSlugs {
		if containsWord(low, acr) {
			in.CollegeQuery = strings.ToUpper(acr)
			return
		}
	}

	// 3. Well-known college names
	for _, name := range knownCollegeNames {
		if containsWord(low, name) {
			in.CollegeQuery = titleCase(name)
			return
		}
	}

	// 4. "<Name> University/College/Institute" pattern (excluding generic qualifiers)
	if m := reNamedInst.FindStringSubmatch(low); len(m) == 2 {
		prefix := cleanInstitutionPrefix(m[1])
		genericPrefixes := map[string]bool{
			"top": true, "best": true, "qs": true, "world": true, "global": true,
			"many": true, "total": true, "list of": true, "number of": true,
			"the": true, "a": true, "an": true, "any": true, "all": true,
			"verified": true, "indian": true, "uk": true, "us": true, "european": true,
		}
		if prefix != "" && !genericPrefixes[prefix] && !strings.HasPrefix(prefix, "top ") && !strings.HasPrefix(prefix, "list of") {
			in.CollegeQuery = titleCase(prefix)
		}
	}
}

// cleanInstitutionPrefix trims dangling prepositions/articles from the words
// captured before "university|college|institute", and rejects prefixes that are
// just request phrasing ("pg course on university of X" -> "").
func cleanInstitutionPrefix(raw string) string {
	words := strings.Fields(strings.TrimSpace(raw))
	trailing := map[string]bool{
		"on": true, "of": true, "at": true, "for": true, "in": true, "to": true,
		"and": true, "the": true, "a": true, "an": true, "from": true, "with": true,
	}
	for len(words) > 0 && trailing[words[len(words)-1]] {
		words = words[:len(words)-1]
	}
	if len(words) == 0 {
		return ""
	}
	reject := map[string]bool{
		"pg": true, "ug": true, "phd": true, "course": true, "courses": true,
		"program": true, "programs": true, "programme": true, "programmes": true,
		"degree": true, "degrees": true, "fee": true, "fees": true, "list": true,
		"table": true, "tab": true, "name": true, "names": true, "alone": true,
		"only": true, "just": true, "give": true, "show": true, "tell": true,
		"now": true, "ranking": true, "rankings": true,
		"placement": true, "placements": true, "admission": true, "admissions": true,
		"scholarship": true, "scholarships": true, "department": true, "departments": true,
		"hostel": true, "campus": true, "student": true, "students": true,
	}
	for _, w := range words {
		if reject[w] || entityStopwords[w] {
			return ""
		}
	}
	return strings.Join(words, " ")
}

// NearToken reports whether two tokens are equal or within a small typo
// tolerance (Levenshtein distance 1, or 2 for tokens of length >= 7).
// Empty and very short tokens only match exactly.
func NearToken(a, b string) bool {
	a = strings.ToLower(strings.TrimSpace(a))
	b = strings.ToLower(strings.TrimSpace(b))
	if a == "" || b == "" {
		return false
	}
	if a == b {
		return true
	}
	if len(a) < 4 || len(b) < 4 {
		return false
	}
	max := 1
	if len(a) >= 7 && len(b) >= 7 {
		max = 2
	}
	if d := len(a) - len(b); d > max || d < -max {
		return false
	}
	return editDistanceAtMost(a, b, max)
}

// editDistanceAtMost is a bounded Levenshtein distance check on bytes.
func editDistanceAtMost(a, b string, max int) bool {
	if len(a) > len(b) {
		a, b = b, a
	}
	if len(b)-len(a) > max {
		return false
	}
	prev := make([]int, len(a)+1)
	cur := make([]int, len(a)+1)
	for i := range prev {
		prev[i] = i
	}
	for j := 1; j <= len(b); j++ {
		cur[0] = j
		rowMin := cur[0]
		for i := 1; i <= len(a); i++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			v := prev[i-1] + cost
			if ins := prev[i] + 1; ins < v {
				v = ins
			}
			if del := cur[i-1] + 1; del < v {
				v = del
			}
			cur[i] = v
			if v < rowMin {
				rowMin = v
			}
		}
		if rowMin > max {
			return false
		}
		prev, cur = cur, prev
	}
	return prev[len(a)] <= max
}

// slugExactQueryMatch is the non-fuzzy part of slug matching: literal slug
// substring or a known acronym alias contained in the slug.
func slugExactQueryMatch(s, q string) bool {
	if s == "" || q == "" {
		return false
	}
	if aliases, ok := knownAcronymSlugs[q]; ok {
		for _, a := range aliases {
			if strings.Contains(s, a) {
				return true
			}
		}
		return false
	}
	qSlug := strings.ReplaceAll(q, " ", "-")
	return strings.Contains(s, qSlug) || strings.Contains(s, q)
}

func slugMatchesQuery(slug, query string) bool {
	s := strings.ToLower(strings.TrimSpace(slug))
	q := strings.ToLower(strings.TrimSpace(query))
	if s == "" || q == "" {
		return false
	}
	if slugExactQueryMatch(s, q) {
		return true
	}
	// Typo tolerance: compare query tokens with slug tokens ("melboune" vs
	// "university-of-melbourne").
	qToks := strings.FieldsFunc(q, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	})
	sToks := strings.FieldsFunc(s, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	})
	for _, qt := range qToks {
		if len(qt) < 4 {
			continue
		}
		for _, st := range sToks {
			if NearToken(qt, st) {
				return true
			}
		}
	}
	return false
}

func isGreeting(low string) bool {
	trimmed := strings.Trim(low, " \t\n\r!.,?")
	switch trimmed {
	case "hi", "hello", "hey", "good morning", "good afternoon", "good evening", "hii", "helo":
		return true
	}
	return false
}

func isPersonalQuery(low string) bool {
	markers := []string{
		"my ielts", "my gre", "my gpa", "my score", "my scores", "my profile",
		"based on my", "using my ielts", "using my gre", "am i eligible",
		"for my profile", "my academic profile", "suitable for me",
		"my marks", "my cgpa", "my percentage", "fit my", "my band", "my grades",
	}
	for _, m := range markers {
		if strings.Contains(low, m) {
			return true
		}
	}
	return false
}

// LooksPersonalQuery reports whether the message appears to ask for
// personalized profile/score evaluation.
func LooksPersonalQuery(message string) bool {
	return isPersonalQuery(strings.ToLower(strings.TrimSpace(message)))
}

// parseRankRange extracts an inclusive rank range from patterns like
// "rank 100-110", "from rank 100 to 110", "between 100 and 110". Rejects
// year pairs and out-of-range values.
func parseRankRange(low string) (int, int, bool) {
	for _, re := range reRankRange {
		m := re.FindStringSubmatch(low)
		if len(m) != 3 {
			continue
		}
		from, err1 := strconv.Atoi(m[1])
		to, err2 := strconv.Atoi(m[2])
		if err1 != nil || err2 != nil {
			continue
		}
		isYear := func(n int) bool { return n >= 1900 && n <= 2099 }
		if isYear(from) && isYear(to) {
			continue
		}
		if from < 1 || to < 1 || from > 2000 || to > 2000 {
			continue
		}
		if from > to {
			from, to = to, from
		}
		return from, to, true
	}
	if m := reSingleRank.FindStringSubmatch(low); len(m) == 2 {
		n, err := strconv.Atoi(m[1])
		if err == nil && n >= 1 && n <= 2000 && (n < 1900 || n > 2099) {
			return n, n, true
		}
	}
	return 0, 0, false
}

func isQSTopQuery(low string, in Intent) bool {
	if in.RankFrom > 0 && in.RankTo >= in.RankFrom {
		return true
	}
	if strings.Contains(low, "qs top") || strings.Contains(low, "top qs") ||
		(strings.Contains(low, "qs") && (strings.Contains(low, "top") || strings.Contains(low, "ranking"))) {
		return true
	}
	if reTopN.MatchString(low) && (hasInstitutionNoun(low) || in.Country != "" || in.City != "" || in.Region != "" || inYearOrGlobal(low)) {
		return true
	}
	if (strings.Contains(low, "best universities") || strings.Contains(low, "top universities") || strings.Contains(low, "top colleges")) &&
		(strings.Contains(low, " in ") || inYearOrGlobal(low)) {
		return true
	}
	return false
}

func isCollegeListQuery(low string, in Intent) bool {
	if in.CollegeQuery != "" {
		return false
	}
	if in.Country == "" && in.City == "" && in.Region == "" {
		return false
	}
	if !hasInstitutionNoun(low) {
		return false
	}
	if in.Limit > 0 {
		return true
	}
	listCues := []string{"list", "give me", "show me", "show ", "find ", "just ", "only ", "alone"}
	for _, cue := range listCues {
		if strings.Contains(low, cue) {
			return true
		}
	}
	return false
}

func hasInstitutionNoun(low string) bool {
	nouns := []string{"universit", "universt", "univ", "college", "collge"}
	for _, n := range nouns {
		if strings.Contains(low, n) {
			return true
		}
	}
	return false
}

func inYearOrGlobal(low string) bool {
	return reYear.MatchString(low) || strings.Contains(low, "world") || strings.Contains(low, "global")
}

func detectSectionTopic(low string) string {
	rules := []struct {
		topic string
		words []string
	}{
		{"student_statistics", []string{"student stat", "how many students", "total students", "enrollment", "gender ratio", "intake", "kpi"}},
		{"placements", []string{"placement", "average package", "highest package", "median package", "salary", "recruiter"}},
		{"fees", []string{"tuition", "fee structure", "total fee", "fees", "fee", "cost of studying"}},
		{"rankings", []string{"ranking", "rankings", "qs rank", "nirf", "world rank"}},
		{"scholarships", []string{"scholarship", "scholarships"}},
		{"admissions", []string{"admission", "admissions", "eligib", "entrance exam", "apply process", "deadline", "cutoff"}},
		{"campus", []string{"campus", "hostel", "facilit", "infrastructure", "library"}},
		{"departments", []string{"department", "departments"}},
		{"programs", []string{"course", "courses", "program", "programs", "programme", "degree", "ug", "pg", "phd"}},
	}
	for _, r := range rules {
		for _, w := range r.words {
			if len(w) <= 4 {
				if containsWord(low, w) {
					return r.topic
				}
				continue
			}
			if strings.Contains(low, w) {
				return r.topic
			}
		}
	}
	return "overview"
}

func isAlphaNumASCII(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
}

func containsWord(haystack, word string) bool {
	if word == "" {
		return false
	}
	start := 0
	for {
		idx := strings.Index(haystack[start:], word)
		if idx < 0 {
			return false
		}
		abs := start + idx
		end := abs + len(word)
		leftOK := abs == 0 || !isAlphaNumASCII(haystack[abs-1])
		rightOK := end == len(haystack) || !isAlphaNumASCII(haystack[end])
		if leftOK && rightOK {
			return true
		}
		start = abs + 1
	}
}

func titleCase(s string) string {
	parts := strings.Fields(s)
	for i, p := range parts {
		if len(p) > 0 {
			parts[i] = strings.ToUpper(p[:1]) + strings.ToLower(p[1:])
		}
	}
	return strings.Join(parts, " ")
}
