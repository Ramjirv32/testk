package aichat

import (
	"context"
	"fmt"
	"log"
	"math"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"gobackend/config"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// ---------- College matching ----------
//
// Matching runs against an in-memory catalogue of every college (projected to
// the fields needed for identification). The catalogue is refreshed every few
// minutes and lets TRU AI resolve college names the way people actually type
// them:
//
//   - full names           "Amrita Vishwa Vidyapeetham"
//   - short names/acronyms "PSG", "VIT", "KPRIET", "IITM"
//   - common institute forms "IIT Madras", "NIT Trichy"
//   - partial names        "amrita fees", "psg"
//   - small typos          "amirtha"
//   - city aliases         "trichy" -> Tiruchirappalli

const collegeCatalogTTL = 5 * time.Minute

// collegeFillerWords never identify a college: prompt verbs, question words,
// topic words, formatting words and generic institution words.
var collegeFillerWords = func() map[string]bool {
	m := map[string]bool{}
	for k := range matchStopwords {
		m[k] = true
	}
	for k := range topicWords {
		m[k] = true
	}
	for k := range followUpWords {
		m[k] = true
	}
	for k := range genericQualifiers {
		m[k] = true
	}
	for _, w := range []string{
		"about", "above", "after", "again", "against", "all", "also", "am", "around", "as", "at",
		"available", "be", "because", "been", "before", "being", "below", "between", "both", "but", "by",
		"can", "check", "colleges", "come", "comes", "could", "describe", "description", "detail", "details",
		"did", "do", "does", "down", "entire", "etc", "exact", "exactly", "explain", "explanation",
		"facilities", "facility", "find", "finds", "format", "from", "full", "get", "gets", "give", "gives",
		"given", "graph", "graphs", "had", "has", "have", "here", "how", "if", "image", "in", "include",
		"includes", "including", "info", "information", "institutes", "institutions", "into", "is", "it", "just",
		"kindly", "know", "knows", "like", "link", "links", "list", "listed", "lists", "look", "looking",
		"many", "me", "more", "most", "much", "my", "near", "nearby", "need", "needs", "no", "offer",
		"offered", "offering", "offers", "official", "ok", "okay", "on", "only", "or", "our", "over",
		"overview", "page", "pages", "pdf", "per", "plot", "please", "profile", "provide", "provided",
		"provides", "providing", "regarding", "related", "see", "share", "should", "show", "site", "some",
		"source", "sources", "structure", "such", "summary", "table", "tables", "tabular", "tell", "than",
		"thank", "thanks", "that", "the", "their", "them", "then", "there", "these", "they", "this", "those",
		"through", "to", "too", "under", "up", "us", "versus", "very", "via", "view", "visual", "vs",
		"want", "wants", "was", "we", "website", "were", "what", "when", "where", "whether", "which", "who",
		"whom", "whose", "why", "will", "with", "within", "without", "wise", "world", "would", "yes",
		// Request-meta words ("show first 7 ... names only") must never dilute
		// the college coverage score: they identify a LIMIT, not a college.
		"first", "second", "third", "fourth", "fifth", "sixth", "seventh", "eighth", "ninth", "tenth",
		"one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten", "eleven", "twelve",
		"bro", "machan", "name", "names", "alone", "fine", "tab", "tabs", "column", "columns", "row", "rows",
		"your", "you", "breakup", "break", "format", "chart", "charts", "table", "tabulate", "schools",
		"campuses", "hostels", "programmes", "programs", "universities", "college", "university",
		"tech", "hons", "honours",
	} {
		m[w] = true
	}
	return m
}()

// cityEquivalents maps common city-name spellings that appear in college
// names (mostly Indian cities that were renamed or are popularly spelled
// differently). Matching expands both the query token and the college tokens.
var cityEquivalents = map[string][]string{
	"trichy":             {"tiruchirappalli", "tiruchy", "tiruchi"},
	"tiruchirappalli":    {"trichy", "tiruchy", "tiruchi"},
	"tiruchy":            {"tiruchirappalli", "trichy", "tiruchi"},
	"tiruchi":            {"tiruchirappalli", "trichy", "tiruchy"},
	"bangalore":          {"bengaluru"},
	"bengaluru":          {"bangalore"},
	"bombay":             {"mumbai"},
	"mumbai":             {"bombay"},
	"madras":             {"chennai"},
	"chennai":            {"madras"},
	"calcutta":           {"kolkata"},
	"kolkata":            {"calcutta"},
	"cochin":             {"kochi", "ernakulam"},
	"kochi":              {"cochin", "ernakulam"},
	"ernakulam":          {"kochi", "cochin"},
	"mysore":             {"mysuru"},
	"mysuru":             {"mysore"},
	"vizag":              {"visakhapatnam"},
	"visakhapatnam":      {"vizag"},
	"trivandrum":         {"thiruvananthapuram"},
	"thiruvananthapuram": {"trivandrum"},
	"pune":               {"poona"},
	"poona":              {"pune"},
	"baroda":             {"vadodara"},
	"vadodara":           {"baroda"},
	"banaras":            {"varanasi", "benares"},
	"benares":            {"varanasi", "banaras"},
	"varanasi":           {"banaras", "benares"},
	"allahabad":          {"prayagraj"},
	"prayagraj":          {"allahabad"},
	"trichur":            {"thrissur"},
	"thrissur":           {"trichur"},
	"calicut":            {"kozhikode"},
	"kozhikode":          {"calicut"},
	"mangalore":          {"mangaluru"},
	"mangaluru":          {"mangalore"},
	"belgaum":            {"belagavi"},
	"belagavi":           {"belgaum"},
	"hubli":              {"hubballi"},
	"hubballi":           {"hubli"},
	"shimoga":            {"shivamogga"},
	"shivamogga":         {"shimoga"},
	"tumkur":             {"tumakuru"},
	"tumakuru":           {"tumkur"},
	"gurgaon":            {"gurugram"},
	"gurugram":           {"gurgaon"},
	"pondicherry":        {"puducherry"},
	"puducherry":         {"pondicherry"},
	"ooty":               {"udhagamandalam", "ootacamund"},
	"ootacamund":         {"udhagamandalam", "ooty"},
	"udhagamandalam":     {"ooty", "ootacamund"},
}

var parenRe = regexp.MustCompile(`\(([^)]*)\)`)
var nonAlnumRe = regexp.MustCompile(`[^a-zA-Z0-9]+`)

// catalogEntry is one college with everything precomputed for matching.
type catalogEntry struct {
	ref          CollegeRef
	nameFold     string
	nameTokens   []string        // non-stopword tokens from the name (deduplicated)
	coreTokens   []string        // distinctive name tokens (generic qualifiers removed)
	aliasPhrases []string        // folded alias phrases used for phrase containment
	strongAlias  map[string]bool // aliases stated in the name/short_name, not derived
	allTokens    map[string]bool // name + alias + location + country tokens
	nameAlias    map[string]bool // name + alias tokens only
	tokenList    []string
	// fuzzyTokens holds only name/alias tokens (never location or country):
	// typo tolerance is safe for names but would produce false positives on
	// place names (e.g. "amrita" ~ "africa").
	fuzzyTokens []string
}

// aliasCandidate is one alias with a flag marking whether it is explicitly
// present in the college name (short_name, parenthetical acronym, all-caps
// acronym) rather than derived. Explicit aliases outrank derived initialisms
// (e.g. "(IITM)" on IIT Madras beats the initials of IIT Mandi).
type aliasCandidate struct {
	phrase string
	strong bool
}

type collegeCatalog struct {
	entries []*catalogEntry
	df      map[string]int
	n       int
}

type scoredCollege struct {
	ref   CollegeRef
	score int
}

// protectedAcronymSlugs lists well-known acronyms and the slug fragments of
// the institutions that legitimately own them. A single-token alias matching
// one of these acronyms is ignored for any other institution.
var protectedAcronymSlugs = map[string][]string{
	"mit":  {"mit", "massachusetts-institute-of-technology"},
	"psg":  {"psg", "psg-college-of-technology"},
	"vit":  {"vit", "vellore-institute-of-technology"},
	"srm":  {"srm", "srm-institute-of-science-and-technology"},
	"bits": {"bits", "birla-institute-of-technology"},
}

func isProtectedAcronymCollision(alias, slug, name string) bool {
	folded := fold(alias)
	allowed, ok := protectedAcronymSlugs[folded]
	if !ok {
		return false
	}
	slug = strings.ToLower(strings.TrimSpace(slug))
	name = strings.ToLower(strings.TrimSpace(name))
	if slug == "" && name == "" {
		return true
	}
	hayTokens := map[string]bool{}
	for _, w := range tokenize(slug + " " + name) {
		hayTokens[w] = true
	}
	hay := strings.ReplaceAll(slug+" "+name, " ", "-")
	for _, a := range allowed {
		if a == "" {
			continue
		}
		la := strings.ToLower(a)
		if la == folded {
			// The acronym itself must appear as a standalone word in the
			// institution's slug/name (e.g. "PSG" in "PSG College of Technology").
			if hayTokens[la] {
				return false
			}
			continue
		}
		// Explicit slug fragment for the legitimate owner (e.g.
		// "massachusetts-institute-of-technology").
		if strings.Contains(hay, strings.ReplaceAll(la, " ", "-")) {
			return false
		}
	}
	return true
}

func sliceHasString(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

func isAllCapsWord(w string) bool {
	if len(w) < 2 {
		return false
	}
	hasLetter := false
	for _, r := range w {
		if unicodeIsLetter(r) {
			hasLetter = true
			break
		}
	}
	return hasLetter && w == strings.ToUpper(w) && w != strings.ToLower(w)
}

func unicodeIsLetter(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r > 127
}

// initialismOf builds an acronym from a name. Words already written in caps
// (e.g. "SRM", "KPR", "VIT") contribute their full text, other words their
// first letter; stopwords are skipped. "Indian Institute of Technology
// Madras" -> "iitm", "SRM Institute of Science and Technology" -> "srmist".
func initialismOf(s string) string {
	var b strings.Builder
	for _, w := range nonAlnumRe.Split(strings.TrimSpace(s), -1) {
		if w == "" {
			continue
		}
		lw := strings.ToLower(w)
		if matchStopwords[lw] {
			continue
		}
		if isAllCapsWord(w) {
			b.WriteString(lw)
			continue
		}
		b.WriteByte(lw[0])
	}
	return b.String()
}

// significantInitialismOf is initialismOf that also skips generic qualifiers
// (college/university/institute/technology/...), e.g. "PSG College of
// Technology" -> "psg".
func significantInitialismOf(s string) string {
	var b strings.Builder
	for _, w := range nonAlnumRe.Split(strings.TrimSpace(s), -1) {
		if w == "" {
			continue
		}
		lw := strings.ToLower(w)
		if matchStopwords[lw] || genericQualifiers[lw] {
			continue
		}
		if isAllCapsWord(w) {
			b.WriteString(lw)
			continue
		}
		b.WriteByte(lw[0])
	}
	return b.String()
}

// buildAliases derives the names people use for a college: stored short
// names, parenthetical acronyms, capitalised acronyms, initialisms and
// "IIT <city>" style institute short forms.
func buildAliases(name, shortName string) []aliasCandidate {
	out := []aliasCandidate{}
	index := map[string]int{}
	add := func(s string, strong bool) {
		s = strings.TrimSpace(s)
		if s == "" {
			return
		}
		key := fold(s)
		if key == "" {
			return
		}
		// Single-token aliases must look like identifiers, not common words
		// (e.g. the word "its" must never become a college alias).
		if !strings.Contains(key, " ") {
			if len(key) < 3 || matchStopwords[key] || collegeFillerWords[key] {
				return
			}
		}
		if i, ok := index[key]; ok {
			if strong {
				out[i].strong = true
			}
			return
		}
		index[key] = len(out)
		out = append(out, aliasCandidate{phrase: s, strong: strong})
	}

	name = strings.TrimSpace(name)
	if shortName != "" {
		add(shortName, true)
	}

	// Parenthetical aliases: "(VIT)", "(IITM)", "(ITS Surabaya)", "(Indian School of Mines)".
	for _, m := range parenRe.FindAllStringSubmatch(name, -1) {
		inner := strings.TrimSpace(m[1])
		words := strings.Fields(inner)
		if inner != "" && len(inner) <= 28 && len(words) <= 5 {
			add(inner, true)
			if len(words) >= 2 && len(words) <= 4 {
				add(initialismOf(inner), true)
			}
		}
	}

	stripped := strings.TrimSpace(parenRe.ReplaceAllString(name, " "))
	// Capitalised words are usually established acronyms: SRM, KPR, VIT, NUI.
	// Scan the name with parentheticals removed so a compound acronym like
	// "(IIT-KGP)" does not leak bare "iit" as a standalone alias of one campus.
	for _, w := range nonAlnumRe.Split(stripped, -1) {
		if isAllCapsWord(w) && len(w) >= 3 {
			add(w, true)
		}
	}
	base := name
	if i := strings.Index(name, "("); i > 0 {
		base = strings.TrimSpace(name[:i])
	}
	for _, form := range []string{base, stripped} {
		if form == "" {
			continue
		}
		add(initialismOf(form), false)
		add(significantInitialismOf(form), false)
	}

	// Institute short forms: "Indian Institute of Technology Madras" ->
	// "IIT Madras", "National Institute of Technology, Tiruchirappalli" ->
	// "NIT Tiruchirappalli" (and the city-alias variant "NIT Trichy" below).
	instituteRules := []struct{ prefix, short string }{
		{"indian institute of technology", "iit"},
		{"national institute of technology", "nit"},
		{"indian institute of information technology", "iiit"},
		{"international institute of information technology", "iiit"},
		{"indian institute of management", "iim"},
		{"indian institute of science", "iisc"},
		{"indian statistical institute", "isi"},
		{"vellore institute of technology", "vit"},
		{"birla institute of technology and science", "bits"},
		{"kalinga institute of industrial technology", "kiit"},
	}
	lowerStripped := strings.ToLower(strings.Join(strings.Fields(stripped), " "))
	for _, rule := range instituteRules {
		if !strings.HasPrefix(lowerStripped, rule.prefix) {
			continue
		}
		rest := ""
		if len(stripped) >= len(rule.prefix) {
			rest = strings.TrimSpace(stripped[len(rule.prefix):])
		}
		rest = strings.TrimLeft(rest, " ,-–—")
		if rest == "" {
			add(rule.short, false)
			continue
		}
		restToks := []string{}
		for _, t := range tokenize(rest) {
			if collegeFillerWords[t] || t == rule.short {
				continue
			}
			restToks = append(restToks, t)
		}
		if len(restToks) > 2 {
			restToks = restToks[:2]
		}
		if len(restToks) == 0 {
			add(rule.short, false)
		} else {
			add(rule.short+" "+strings.Join(restToks, " "), false)
		}
	}

	// City-alias variants of every phrase: "nit tiruchirappalli" -> "nit trichy".
	for _, a := range append([]aliasCandidate(nil), out...) {
		toks := strings.Fields(fold(a.phrase))
		for i, t := range toks {
			for _, eq := range cityEquivalents[t] {
				cp := append([]string(nil), toks...)
				cp[i] = eq
				add(strings.Join(cp, " "), a.strong)
			}
		}
	}
	return out
}

func buildCatalogEntry(ref CollegeRef) *catalogEntry {
	e := &catalogEntry{
		ref:         ref,
		nameFold:    fold(ref.Name),
		allTokens:   map[string]bool{},
		nameAlias:   map[string]bool{},
		strongAlias: map[string]bool{},
	}
	fuzzySet := map[string]bool{}
	addToken := func(t string) {
		if t == "" || e.allTokens[t] {
			return
		}
		e.allTokens[t] = true
		e.tokenList = append(e.tokenList, t)
	}
	addNameToken := func(t string) {
		addToken(t)
		if t == "" {
			return
		}
		e.nameAlias[t] = true
		if !fuzzySet[t] {
			fuzzySet[t] = true
			e.fuzzyTokens = append(e.fuzzyTokens, t)
		}
	}
	addPhraseTokens := func(s string) {
		for _, t := range tokenize(s) {
			addToken(t)
		}
	}
	addPhraseTokens(ref.Location)
	addPhraseTokens(ref.Country)

	for _, t := range tokenize(ref.Name) {
		if matchStopwords[t] {
			continue
		}
		if !sliceHasString(e.nameTokens, t) {
			e.nameTokens = append(e.nameTokens, t)
		}
		addNameToken(t)
	}
	for _, t := range e.nameTokens {
		if !genericQualifiers[t] {
			e.coreTokens = append(e.coreTokens, t)
		}
	}
	if len(e.coreTokens) == 0 {
		e.coreTokens = append([]string(nil), e.nameTokens...)
	}

	for _, a := range buildAliases(ref.Name, ref.ShortName) {
		f := fold(a.phrase)
		if f == "" {
			continue
		}
		if !sliceHasString(e.aliasPhrases, f) {
			e.aliasPhrases = append(e.aliasPhrases, f)
		}
		if a.strong {
			e.strongAlias[f] = true
		}
		for _, t := range tokenize(f) {
			addNameToken(t)
		}
	}

	// Expand city equivalents for everything already in the token set.
	for _, t := range append([]string(nil), e.tokenList...) {
		for _, eq := range cityEquivalents[t] {
			addToken(eq)
		}
	}
	return e
}

func newCollegeCatalog(refs []CollegeRef) *collegeCatalog {
	c := &collegeCatalog{
		entries: make([]*catalogEntry, 0, len(refs)),
		df:      map[string]int{},
	}
	for _, ref := range refs {
		if strings.TrimSpace(ref.Name) == "" {
			continue
		}
		e := buildCatalogEntry(ref)
		c.entries = append(c.entries, e)
		for t := range e.allTokens {
			c.df[t]++
		}
	}
	c.n = len(c.entries)
	return c
}

func (c *collegeCatalog) idf(tok string) float64 {
	df := c.df[tok]
	if df <= 0 {
		// Unknown token (not part of any college name): give it a small
		// weight so a stray prompt word does not dominate the coverage.
		return 1.0
	}
	return math.Log(float64(c.n)/float64(df) + 1.0)
}

// ---------- token equivalence ----------

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func isAdjacentSwap(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	diff := []int{}
	for i := 0; i < len(a); i++ {
		if a[i] != b[i] {
			diff = append(diff, i)
			if len(diff) > 2 {
				return false
			}
		}
	}
	return len(diff) == 2 && diff[1] == diff[0]+1 && a[diff[0]] == b[diff[1]] && a[diff[1]] == b[diff[0]]
}

// levenshteinAtMost reports whether the Damerau-Levenshtein (optimal string
// alignment) distance between a and b is at most limit. Counting an adjacent
// transposition as one edit catches common typos like "amirtha" ~ "amrita".
func levenshteinAtMost(a, b string, limit int) bool {
	if a == b {
		return true
	}
	if absInt(len(a)-len(b)) > limit {
		return false
	}
	prev2 := make([]int, len(b)+1)
	prev := make([]int, len(b)+1)
	for j := 0; j <= len(b); j++ {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur := make([]int, len(b)+1)
		cur[0] = i
		rowMin := cur[0]
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			m := prev[j] + 1
			if cur[j-1]+1 < m {
				m = cur[j-1] + 1
			}
			if prev[j-1]+cost < m {
				m = prev[j-1] + cost
			}
			// Adjacent transposition: a[i-2..i-1] == b[j-2..j-1] swapped.
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				if prev2[j-2]+1 < m {
					m = prev2[j-2] + 1
				}
			}
			cur[j] = m
			if m < rowMin {
				rowMin = m
			}
		}
		if rowMin > limit {
			return false
		}
		prev2 = prev
		prev = cur
	}
	return prev[len(b)] <= limit
}

// swapWithinOneEdit reports whether swapping one adjacent pair in a produces
// a string within edit distance 1 of b.
func swapWithinOneEdit(a, b string) bool {
	if len(a) < 2 {
		return false
	}
	for i := 0; i+1 < len(a); i++ {
		if a[i] == a[i+1] {
			continue
		}
		s := a[:i] + string(a[i+1]) + string(a[i]) + a[i+2:]
		if levenshteinAtMost(s, b, 1) {
			return true
		}
	}
	return false
}

// tokensFuzzyMatch reports whether two tokens are equal or a small typo apart.
// Distance-2 matches are deliberately strict so different colleges are never
// conflated (e.g. "harvard" must not match "hamdard"):
//   - an adjacent transposition plus one edit ("amirtha" ~ "amrita"), or
//   - long (>= 10 chars) tokens that share their first three letters and are
//     within two edits ("vidyapeetham" ~ "vidyapitham").
func tokensFuzzyMatch(a, b string) bool {
	if a == b {
		return true
	}
	la, lb := len(a), len(b)
	if la < 5 || lb < 5 {
		return false
	}
	if absInt(la-lb) > 2 {
		return false
	}
	// One edit (substitution, insertion, deletion or adjacent transposition).
	if absInt(la-lb) <= 1 && (isAdjacentSwap(a, b) || levenshteinAtMost(a, b, 1)) {
		return true
	}
	if la < 6 || lb < 6 || a[0] != b[0] || a[1] != b[1] {
		return false
	}
	if swapWithinOneEdit(a, b) || swapWithinOneEdit(b, a) {
		return true
	}
	if la >= 10 && lb >= 10 && a[:3] == b[:3] {
		return levenshteinAtMost(a, b, 2)
	}
	return false
}

func isCityEquivalent(a, b string) bool {
	if a == b {
		return true
	}
	for _, eq := range cityEquivalents[a] {
		if eq == b {
			return true
		}
	}
	return false
}

func tokenEquivalent(a, b string) bool {
	return a == b || isCityEquivalent(a, b) || tokensFuzzyMatch(a, b)
}

// entryMatchesToken checks one query token against an entry. Returns
// (matched, viaFuzzy, viaNameOrAlias). Location/country tokens can add
// confidence to an existing name match but never identify a college alone.
func entryMatchesToken(e *catalogEntry, qt string) (bool, bool, bool) {
	matched := false
	nameLevel := false
	if e.allTokens[qt] {
		matched = true
		if e.nameAlias[qt] {
			nameLevel = true
		}
	}
	for _, eq := range cityEquivalents[qt] {
		if e.allTokens[eq] {
			matched = true
			if e.nameAlias[eq] {
				nameLevel = true
			}
		}
	}
	if nameLevel || len(qt) < 5 {
		return matched, false, nameLevel
	}
	// Fuzzy typo tolerance only against name/alias tokens, never location or
	// country tokens.
	for _, t := range e.fuzzyTokens {
		if tokensFuzzyMatch(qt, t) {
			return true, true, true
		}
	}
	return matched, false, false
}

// scoreCatalogEntry scores how well an entry matches the message.
//   - 100: full college name appears in the message
//   - 96: a multi-word alias appears ("IIT Madras", "VIT Vellore")
//   - 72-97: every query identifier token matches this college; the score
//     rises with how much of the college's distinctive name was covered
//   - 82: a single-token alias matches ("PSG", "VIT", "IITM")
//   - <56: partial token matches (suggestions only, never auto-selected)
func scoreCatalogEntry(msgFold string, e *catalogEntry, qTokens []string, idf func(string) float64) (int, bool) {
	if msgFold == "" {
		return 0, false
	}
	padded := " " + msgFold + " "

	// 1) Exact full name.
	if len(e.nameTokens) >= 2 && e.nameFold != "" && strings.Contains(padded, " "+e.nameFold+" ") {
		return 100, false
	}

	// 2) Alias phrases.
	bestAlias := ""
	for _, a := range e.aliasPhrases {
		if a == "" || len(a) <= len(bestAlias) {
			continue
		}
		if strings.Contains(padded, " "+a+" ") {
			bestAlias = a
		}
	}
	if bestAlias != "" && strings.Contains(bestAlias, " ") {
		return 96, true
	}
	// Protect well-known acronyms from derived-initialism collisions. For
	// example "Monterrey Institute of Technology" derives the initialism "mit",
	// but a user typing "MIT" means Massachusetts Institute of Technology, not
	// Monterrey. Only institutions whose slug matches the well-known acronym's
	// allowed slugs may claim that single-token alias.
	if bestAlias != "" && isProtectedAcronymCollision(bestAlias, e.ref.Slug, e.ref.Name) {
		bestAlias = ""
	}
	singleAliasScore := 0
	if bestAlias != "" {
		if e.strongAlias[bestAlias] {
			// Explicit alias: short_name, parenthetical acronym, all-caps acronym.
			singleAliasScore = 92
		} else {
			// Derived initialism (e.g. "iitm" from IIT Mandi) is weaker than an
			// explicit one like "(IITM)" in the IIT Madras name.
			singleAliasScore = 84
		}
	}

	if len(qTokens) == 0 {
		return singleAliasScore, singleAliasScore > 0
	}

	// 3) Token coverage.
	totalWeight := 0.0
	matchedWeight := 0.0
	fuzzyUsed := false
	matchedName := false
	matchedQ := make([]string, 0, len(qTokens))
	for _, qt := range qTokens {
		w := idf(qt)
		totalWeight += w
		// Never let a protected well-known acronym (e.g. "mit") identify a
		// different institution through a derived initialism.
		if isProtectedAcronymCollision(qt, e.ref.Slug, e.ref.Name) {
			continue
		}
		ok, fuzzy, nameLevel := entryMatchesToken(e, qt)
		if ok {
			matchedWeight += w
			matchedQ = append(matchedQ, qt)
			if fuzzy {
				fuzzyUsed = true
			}
			if nameLevel {
				matchedName = true
			}
		}
	}
	if len(matchedQ) == 0 || !matchedName {
		// A college is never identified by its location/country alone: a
		// query like "fees of Oxford University" must not answer with an
		// unrelated college that happens to list Oxford as a campus location.
		return singleAliasScore, singleAliasScore > 0
	}
	coverage := matchedWeight / totalWeight

	if coverage < 1 {
		// Partial: below the auto-select threshold so it only surfaces as a
		// suggestion (or resolves ambiguity). An alias hit alone (e.g. "vit"
		// while another query token is unmatched) stays a suggestion too.
		score := int(64 * coverage * coverage)
		if singleAliasScore > 0 {
			partialAlias := singleAliasScore - 12 // strong 80, derived 72
			if partialAlias > score {
				score = partialAlias
			}
		}
		return score, singleAliasScore > 0
	}

	// Every query token identifies this college: measure how much of its
	// distinctive name the query covered.
	coreWeight := 0.0
	coreMatched := 0.0
	for _, ct := range e.coreTokens {
		w := idf(ct)
		coreWeight += w
		for _, qt := range matchedQ {
			if tokenEquivalent(qt, ct) {
				coreMatched += w
				break
			}
		}
	}
	nameCoverage := 0.0
	if coreWeight > 0 {
		nameCoverage = coreMatched / coreWeight
	}
	if nameCoverage > 1 {
		nameCoverage = 1
	}
	score := 72 + int(25*nameCoverage)
	if fuzzyUsed {
		score -= 4
	}
	if score < 70 {
		score = 70
	}
	// A single-token alias that covers every query token floors the score
	// (92 for explicit aliases, 84 for derived initialisms).
	if singleAliasScore > score {
		score = singleAliasScore
	}
	return score, singleAliasScore > 0
}

// queryMatchTokens returns the tokens of a message that can identify a
// college (prompt words, topic words and formatting words removed).
func queryMatchTokens(message string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, t := range tokenize(message) {
		if len(t) < 3 || collegeFillerWords[t] || seen[t] {
			continue
		}
		seen[t] = true
		out = append(out, t)
		if len(out) >= 8 {
			break
		}
	}
	return out
}

// ScoreCollegeMatch scores how well a candidate matches a free-text message.
// Exposed for tests; production matching uses the weighted catalogue scorer.
func ScoreCollegeMatch(message string, cand CollegeRef) int {
	e := buildCatalogEntry(cand)
	q := queryMatchTokens(message)
	score, _ := scoreCatalogEntry(fold(message), e, q, func(string) float64 { return 1.0 })
	return score
}

// ---------- catalogue cache ----------

var (
	catalogMu         sync.Mutex
	catalogCache      *collegeCatalog
	catalogLoadedAt   time.Time
	catalogRefreshErr time.Time
)

// loadCollegeCatalog returns the cached catalogue of all colleges, refreshing
// it from MongoDB when it is older than collegeCatalogTTL.
func loadCollegeCatalog(ctx context.Context) (*collegeCatalog, error) {
	catalogMu.Lock()
	defer catalogMu.Unlock()

	if catalogCache != nil && time.Since(catalogLoadedAt) < collegeCatalogTTL {
		return catalogCache, nil
	}
	if config.CollegeCollection == nil {
		return nil, fmt.Errorf("college collection not initialized")
	}

	cur, err := config.CollegeCollection.Find(ctx, bson.M{}, options.Find().SetProjection(candidateProjection))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)

	refs := make([]CollegeRef, 0, 1500)
	for cur.Next(ctx) {
		var doc map[string]interface{}
		if err := cur.Decode(&doc); err != nil {
			continue
		}
		refs = append(refs, refFromDoc(doc))
	}
	if err := cur.Err(); err != nil {
		return nil, err
	}

	catalogCache = newCollegeCatalog(refs)
	catalogLoadedAt = time.Now()
	return catalogCache, nil
}

// invalidateCollegeCatalog drops the cached catalogue (called when the
// catalogue is reindexed).
func invalidateCollegeCatalog() {
	catalogMu.Lock()
	catalogCache = nil
	catalogLoadedAt = time.Time{}
	catalogMu.Unlock()
}

// matchColleges ranks every college in the catalogue against the message.
// Only entries with a positive score are returned, highest first. Ties prefer
// the more specific (longer) name.
func matchColleges(ctx context.Context, message string) []scoredCollege {
	catalog, err := loadCollegeCatalog(ctx)
	if err != nil {
		log.Printf(" ai-chat catalogue load failed: %v", err)
		return nil
	}
	msgFold := fold(message)
	qTokens := queryMatchTokens(message)
	if msgFold == "" {
		return nil
	}
	ranked := make([]scoredCollege, 0, 16)
	for _, e := range catalog.entries {
		s, _ := scoreCatalogEntry(msgFold, e, qTokens, catalog.idf)
		if s > 0 {
			ranked = append(ranked, scoredCollege{ref: e.ref, score: s})
		}
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		if ranked[i].score != ranked[j].score {
			return ranked[i].score > ranked[j].score
		}
		return len(ranked[i].ref.Name) > len(ranked[j].ref.Name)
	})
	return ranked
}

// namedColleges returns catalog colleges whose full name or alias phrase
// appears verbatim in the message, ordered by first appearance and deduped by
// institution core name. Used by multi-task execution (compare + list) where
// several colleges can be named in one request. Short-name-only mentions are
// resolved by the caller via matchColleges scoring.
func namedColleges(ctx context.Context, message string) []CollegeRef {
	catalog, err := loadCollegeCatalog(ctx)
	if err != nil || catalog == nil {
		return nil
	}
	padded := " " + fold(message) + " "
	type hit struct {
		ref CollegeRef
		pos int
	}
	hits := []hit{}
	for _, e := range catalog.entries {
		if e.ref.ID == "" {
			continue
		}
		pos := -1
		if len(e.nameTokens) >= 2 && e.nameFold != "" {
			if i := strings.Index(padded, " "+e.nameFold+" "); i >= 0 {
				pos = i
			}
		}
		if pos < 0 {
			for _, a := range e.aliasPhrases {
				if a == "" {
					continue
				}
				if isProtectedAcronymCollision(a, e.ref.Slug, e.ref.Name) {
					continue
				}
				if i := strings.Index(padded, " "+a+" "); i >= 0 && (pos < 0 || i < pos) {
					pos = i
				}
			}
		}
		if pos >= 0 {
			hits = append(hits, hit{ref: e.ref, pos: pos})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].pos < hits[j].pos })
	out := []CollegeRef{}
	seen := map[string]bool{}
	for _, h := range hits {
		key := "name:" + suggestionNameCore(h.ref.Name)
		slugKey := ""
		if strings.TrimSpace(h.ref.Slug) != "" {
			slugKey = "slug:" + fold(h.ref.Slug)
		}
		if seen[key] || (slugKey != "" && seen[slugKey]) {
			continue
		}
		seen[key] = true
		if slugKey != "" {
			seen[slugKey] = true
		}
		out = append(out, h.ref)
	}
	return out
}

// suggestionNameCore normalizes a college name for suggestion dedup:
// lowercase folded, parenthetical suffix removed, leading "ACRONYM - " prefix
// removed, "&" expanded to "and", punctuation collapsed to single spaces.
// Duplicate catalog records for the same institution (e.g. three KAIST
// spellings) collapse to one core key.
func suggestionNameCore(name string) string {
	// Surgery on the RAW name first: fold() strips punctuation, so searching
	// for "(" or " - " after folding never matches. Normalize dashes, drop
	// any parenthetical suffix and any leading "ACRONYM - " prefix (catalog
	// duplicates of the same institution), expand "&", then fold.
	s := strings.TrimSpace(name)
	s = strings.ReplaceAll(s, "–", "-")
	s = strings.ReplaceAll(s, "—", "-")
	if i := strings.Index(s, "("); i >= 0 {
		s = strings.TrimSpace(s[:i])
	}
	if i := strings.Index(s, " - "); i > 0 && i <= 24 {
		s = strings.TrimSpace(s[i+3:])
	}
	s = strings.ReplaceAll(s, "&", " and ")
	s = fold(s)
	var b strings.Builder
	lastSpace := true
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastSpace = false
		} else if !lastSpace {
			b.WriteByte(' ')
			lastSpace = true
		}
	}
	return strings.TrimSpace(b.String())
}

func suggestionRefs(ranked []scoredCollege, minScore, limit int) []CollegeRef {
	out := []CollegeRef{}
	seen := map[string]bool{}
	for _, r := range ranked {
		if r.score < minScore {
			break
		}
		if r.ref.ID == "" {
			continue
		}
		nameKey := "name:" + suggestionNameCore(r.ref.Name)
		slugKey := ""
		if strings.TrimSpace(r.ref.Slug) != "" {
			slugKey = "slug:" + fold(r.ref.Slug)
		}
		if seen[nameKey] || (slugKey != "" && seen[slugKey]) {
			continue
		}
		seen[nameKey] = true
		if slugKey != "" {
			seen[slugKey] = true
		}
		out = append(out, r.ref)
		if len(out) >= limit {
			break
		}
	}
	return out
}
