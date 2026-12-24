package aichat

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"gobackend/services/aiagent"
)

// ---------- Response scope, small talk and format helpers ----------
//
// TRU AI answers questions about colleges and universities (fees, placements,
// rankings, admissions, scholarships, campus, student statistics, departments,
// courses and overviews). Everything else — writing code, general knowledge,
// jokes, maths homework — gets a short, friendly refusal.

const (
	greetingAnswer = "Hi! I'm TRU AI — your university guide. Ask me about any college or university: fees, placements, rankings, admissions, scholarships, campus, courses and more.\n\nTry: \"student stats of PSG College of Technology\", \"NIRF rank of Amrita Vishwa Vidyapeetham\", or \"fees of University of Melbourne\"."

	codeRequestRefusal = "I'm TRU AI, a university information assistant, so I can't write or debug code. I'm happy to help with college and university questions — fees, placements, rankings, admissions, scholarships, campus and courses. Try asking: \"fees of Amrita Vishwa Vidyapeetham\"."

	offTopicRefusal = "I can only help with university and college questions — fees, placements, rankings, admissions, scholarships, campus and courses. Try asking about a college, for example \"fees of PSG College of Technology\" or \"placements of Amrita Vishwa Vidyapeetham\"."
)

var (
	// codeRequestPatterns catch explicit programming / code-generation requests.
	// They are intentionally specific so college queries such as "courses
	// offered", "programme details" or "placement code" are never refused.
	codeRequestPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)\b(write|create|generate|build|make|develop|design|produce|fix|debug|refactor|complete)\b.{0,40}\b(code|program|programming|script|function|snippet|algorithm|regex|html|css|javascript|typescript|python|java|c\+\+|c#|php|golang|rust|react|node\.?js|next\.?js|sql|api|endpoint|component|class|website|web\s*app|mobile\s*app)\b`),
		regexp.MustCompile(`(?i)\b(source\s+code|code\s+snippet|code\s+for\s+(a|an|the|my)\b|write\s+code|generate\s+code|pseudo\s*code|programming\s+help|coding\s+help)\b`),
		regexp.MustCompile(`(?i)\b(python|java|javascript|typescript|c\+\+|c#|php|golang|rust|sql|html|css|react|node\.?js|next\.?js)\s+(program|code|script|function|class|project|app|application)\b`),
		regexp.MustCompile(`(?i)\b(how\s+to\s+(code|program|write\s+code)|learn\s+(python|java|javascript|coding|programming)|debug\s+(my|this|the)\b|compile\s+error|syntax\s+error|stack\s*overflow|leetcode|hackerrank)\b`),
		regexp.MustCompile(`(?i)\b(give|show|write|send)\b.{0,20}\b(python|java|javascript|sql|html|css|react)\b.{0,20}\b(code|program|script)\b`),
	}

	// offTopicPatterns catch clearly unrelated requests when no college matches.
	offTopicPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)\b(tell|say|give|share|write)\b.{0,20}\b(joke|jokes|poem|poems|story|stories|essay|essays|song|songs|lyrics|quote|quotes)\b`),
		regexp.MustCompile(`(?i)\b(recipe|how\s+to\s+cook|biryani|pasta\s+recipe|cake\s+recipe)\b`),
		regexp.MustCompile(`(?i)\b(weather|forecast|temperature\s+today|horoscope|astrology)\b`),
		regexp.MustCompile(`(?i)\b(cricket|football|soccer|ipl|fifa|world\s+cup|who\s+won|match\s+score|movie|movies|film|bollywood|tollywood|kollywood|netflix)\b`),
		regexp.MustCompile(`(?i)\b(capital\s+of|president\s+of|prime\s+minister\s+of|population\s+of|currency\s+of|translate|meaning\s+of\s+the\s+word)\b`),
		regexp.MustCompile(`(?i)^\s*(solve|simplify|calculate|evaluate|integrate|differentiate)\b`),
	}

	// academicCueRe finds words that signal a college/university question.
	academicCueRe = regexp.MustCompile(`(?i)\b(college|colleges|university|universities|institute|institution|deemed|campus|campuses|admission|admissions|eligib\w*|entrance|exam|exams|cutoff|cutoffs|cut[\s-]?off|cut[\s-]?offs|counsel\w*|fee|fees|tuition|hostel|hostels|mess|scholarship|scholarships|placement|placements|package|packages|recruiter|recruiters|salary|stipend|ranking|rankings|rank|ranked|nirf|qs|course|courses|program|programs|programme|programmes|degree|degrees|btech|mtech|mba|bba|bca|mca|bsc|msc|phd|ug|pg|department|departments|faculty|student|students|seat|seats|intake|duration|accredit\w*|naac|aicte|ugc|semester|syllabus|curriculum|apply|application|deadline|brochure|review|reviews|percentage|average|median|highest|lowest|stats|statistics|enrollment|enrolment|gender|ratio|established|founded|affiliation|approved|approval)\b`)

	// aboutQueryRe catches "tell me about X", "details of X", "profile of X".
	aboutQueryRe = regexp.MustCompile(`(?i)\b(tell\s+me\s+(more\s+)?about|about|profile|details?\s+(of|about|for)|info(rmation)?\s+(on|about|of|for)|overview\s+(of|for)|know\s+(about|more\s+about)|full\s+form\s+of)\b`)

	tableFormatRe = regexp.MustCompile(`(?i)\b(table|tables|tabular|table[- ]?wise|tabulate|in\s+a\s+table|as\s+a\s+table)\b`)
	chartFormatRe = regexp.MustCompile(`(?i)\b(chart|charts|graph|graphs|plot|plots|visual|visualize|visualise|diagram|pie\s+chart|bar\s+chart|line\s+chart|in\s+a\s+chart|as\s+a\s+chart|as\s+a\s+graph)\b`)
)

// detectCodeRequest reports whether the message asks for code or programming
// help (which TRU AI must never generate).
func detectCodeRequest(message string) bool {
	for _, re := range codeRequestPatterns {
		if re.MatchString(message) {
			return true
		}
	}
	return false
}

func detectOffTopic(message string) bool {
	for _, re := range offTopicPatterns {
		if re.MatchString(message) {
			return true
		}
	}
	return false
}

func hasAcademicCue(message string) bool {
	return academicCueRe.MatchString(message)
}

func isAboutQuery(message string) bool {
	return aboutQueryRe.MatchString(message)
}

// smallTalkReply answers thanks / goodbye / acknowledgement messages that do
// not ask about a college.
func smallTalkReply(message string) (string, bool) {
	m := strings.ToLower(strings.TrimSpace(message))
	m = strings.Trim(m, "!?., ")
	switch m {
	case "thanks", "thank you", "thankyou", "thank u", "thx", "tq", "ok", "okay", "ok thanks", "ok thank you", "great", "nice", "cool", "awesome", "good":
		return "You're welcome! Ask me about any college — fees, placements, rankings, admissions, scholarships, campus and courses.", true
	case "bye", "goodbye", "good bye", "see you", "see ya":
		return "Goodbye! Come back anytime to explore colleges with TRU AI.", true
	}
	if strings.HasPrefix(m, "thank") && len(strings.Fields(m)) <= 3 {
		return "You're welcome! Ask me about any college — fees, placements, rankings, admissions, scholarships, campus and courses.", true
	}
	return "", false
}

// detectFormatPreference reads an explicit output-format request:
// "show fees in a table" -> "table", "show placements as a chart" -> "chart".
func detectFormatPreference(message string) string {
	t := tableFormatRe.MatchString(message)
	c := chartFormatRe.MatchString(message)
	switch {
	case t && !c:
		return "table"
	case c && !t:
		return "chart"
	default:
		return ""
	}
}

func isChartBlockType(t string) bool {
	return t == "bar_chart" || t == "line_chart" || t == "pie_chart"
}

// shapeBlocksForFormat honours an explicit table/chart request when the topic
// has that kind of block: tables request -> stat cards + tables, chart
// request -> stat cards + charts. When the requested block type is not
// available for the topic, the default block mix is returned unchanged.
var (
	programRowLimitRe1 = regexp.MustCompile(`(?i)\b(?:give|show|list|display|send|need|want|get|first|top|only|just)\s+(?:me\s+)?(\d{1,3})\b`)
	programRowLimitRe2 = regexp.MustCompile(`(?i)\b(\d{1,3})\s+(?:pg|ug|phd|postgraduate|undergraduate|doctoral|bachelor'?s?|master'?s?)?\s*(?:courses?|programs?|programmes?|degrees?)\b`)
	programNamesOnlyRe = regexp.MustCompile(`(?i)\b(?:course|programme|program)?\s*names?\s+(?:alone|only)\b|\bonly\s+(?:the\s+)?(?:course|programme|program)?\s*names?\b|\bjust\s+(?:the\s+)?(?:course\s+|programme\s+|program\s+)?names?\b`)
	programShowingRe   = regexp.MustCompile(`^(.+?) \(showing \d+ of (\d+)\)$`)
)

var programRowColGuardRe = regexp.MustCompile(`(?i)\b\d{1,3}\s+(?:columns?|cols?|links?|fields?|urls?)\b`)

// requestedProgramLimit reads an explicit row count from prompts like
// "give me 50 PG courses" (capped to the single-section display limit).
func requestedProgramLimit(message string) int {
	for i, re := range []*regexp.Regexp{programRowLimitRe1, programRowLimitRe2} {
		if i == 0 && programRowColGuardRe.MatchString(message) {
			continue
		}
		if m := re.FindStringSubmatch(message); len(m) == 2 {
			if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
				if n > maxSectionRowsSingle {
					n = maxSectionRowsSingle
				}
				return n
			}
		}
	}
	return 0
}

// wantsProgramNamesOnly reports an explicit "course name alone" / "names only"
// column request for programme tables.
func wantsProgramNamesOnly(message string) bool {
	return programNamesOnlyRe.MatchString(message)
}

// programShapeCacheSuffix keeps shaped programme responses (custom row limit /
// name-only columns) in separate section-cache keys.
func programShapeCacheSuffix(message string) string {
	s := ""
	if l := requestedProgramLimit(message); l > 0 {
		s += fmt.Sprintf("_l%d", l)
	}
	if wantsProgramNamesOnly(message) {
		s += "_names"
	}
	for _, c := range requestedColumns(message) {
		if c != "name" {
			s += "_" + c
		}
	}
	return s
}

// resolvedColumnRole normalizes raw column names (including LLM-emitted labels
// like "Course Link") into canonical programme column roles.
func resolvedColumnRole(raw string) string {
	low := strings.ToLower(strings.TrimSpace(raw))
	low = strings.ReplaceAll(low, "-", "_")
	low = strings.ReplaceAll(low, " ", "_")
	switch low {
	case "name", "course", "course_name", "program", "programme", "program_name", "courses", "programs", "programmes":
		return "name"
	case "link", "links", "url", "urls", "course_link", "program_link", "programme_link":
		return "link"
	case "degree", "degrees":
		return "degree"
	case "duration", "durations":
		return "duration"
	case "department", "departments", "faculty":
		return "department"
	case "fee", "fees", "domestic_fee", "tuition", "tuition_fee":
		return "domestic_fee"
	case "international_fee", "intl_fee", "international":
		return "international_fee"
	case "entry", "entry_requirement", "entry_requirements", "eligibility", "requirements":
		return "entry"
	}
	return columnRoleByKey(low)
}

// normalizeColumnList maps raw/LLM column labels to canonical roles, keeping
// order and removing duplicates.
func normalizeColumnList(cols []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(cols))
	for _, c := range cols {
		r := resolvedColumnRole(c)
		if r == "" || seen[r] {
			continue
		}
		seen[r] = true
		out = append(out, r)
	}
	return out
}

// resolvedProgramShapeSuffix builds the section-cache shape suffix from the
// final resolved row limit and column roles (including LLM-resolved filters and
// inherited shape refinements) so shaped responses never collide with the
// unshaped section cache entry.
func resolvedProgramShapeSuffix(limit int, cols []string, namesOnly bool) string {
	s := ""
	if limit > 0 {
		s += fmt.Sprintf("_l%d", limit)
	}
	if namesOnly {
		s += "_names"
	}
	seen := map[string]bool{}
	norm := make([]string, 0, len(cols))
	for _, c := range cols {
		r := resolvedColumnRole(c)
		if r == "" || r == "name" || seen[r] {
			continue
		}
		seen[r] = true
		norm = append(norm, r)
	}
	sort.Strings(norm)
	for _, r := range norm {
		s += "_" + r
	}
	return s
}

// shapeProgramTables honours explicit row-count and "course name alone"
// requests on programme tables while preserving the real total in the title.
// columnRoleByKey maps a programme table column key to its canonical role.
func columnRoleByKey(key string) string {
	switch {
	case strings.Contains(key, "course_name") || strings.Contains(key, "program_name"):
		return "name"
	case strings.Contains(key, "course_link") || strings.Contains(key, "program_link"):
		return "link"
	case strings.Contains(key, "degree"):
		return "degree"
	case strings.Contains(key, "duration"):
		return "duration"
	case strings.Contains(key, "department"):
		return "department"
	case strings.Contains(key, "domestic_fee"):
		return "domestic_fee"
	case strings.Contains(key, "international_fee"):
		return "international_fee"
	case strings.Contains(key, "entry") || strings.Contains(key, "requirement"):
		return "entry"
	}
	return key
}

// canonicalColumnOrder is the display order for selected programme columns.
var canonicalColumnOrder = []string{"name", "degree", "duration", "department", "domestic_fee", "international_fee", "entry", "link"}

// requestedColumns reads explicit column requests from a message, e.g.
// "course link for each course available add as column two" -> [name link],
// "duration and domestic fee" -> [name duration domestic_fee]. A names-only
// request yields [name]. Empty means no column shaping requested.
func requestedColumns(message string) []string {
	low := strings.ToLower(message)
	want := map[string]bool{}
	add := func(role string) { want[role] = true }
	if regexp.MustCompile(`(?i)\b(course|programme|program)?\s*links?\b|\burl\b`).MatchString(low) {
		add("link")
	} else {
		for _, tok := range strings.Fields(strings.Map(func(r rune) rune {
			if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
				return r
			}
			return ' '
		}, low)) {
			if aiagent.NearToken(tok, "link") || aiagent.NearToken(tok, "links") {
				add("link")
				break
			}
		}
	}
	if strings.Contains(low, "duration") {
		add("duration")
	}
	if strings.Contains(low, "degree") {
		add("degree")
	}
	if strings.Contains(low, "department") || strings.Contains(low, "faculty") {
		add("department")
	}
	if strings.Contains(low, "domestic fee") {
		add("domestic_fee")
	}
	if strings.Contains(low, "international fee") {
		add("international_fee")
	}
	if !want["domestic_fee"] && !want["international_fee"] &&
		regexp.MustCompile(`(?i)\bfees?\b`).MatchString(low) &&
		regexp.MustCompile(`(?i)\b(add|include|column|show|with)\b`).MatchString(low) {
		add("domestic_fee")
		add("international_fee")
	}
	if strings.Contains(low, "eligibility") || strings.Contains(low, "entry requirement") {
		add("entry")
	}
	if len(want) == 0 {
		if wantsProgramNamesOnly(message) {
			return []string{"name"}
		}
		return nil
	}
	// Any explicit column request always keeps the course name first.
	want["name"] = true
	out := []string{}
	for _, r := range canonicalColumnOrder {
		if want[r] {
			out = append(out, r)
		}
	}
	return out
}

// isShapeRefinement reports whether a message only refines the previous
// table shape (columns/limit/format) rather than asking a new question.
func isShapeRefinement(message string) bool {
	return regexp.MustCompile(`(?i)\b(column|columns|link|links|table|tab|name|names|alone|only|rows?|add|include)\b`).MatchString(message)
}

// inheritedProgramShape scans recent user history for the shaping choices
// (level, row limit, columns) of the previous programme request so follow-ups
// like "add course link as column two" keep PG + 50 rows.
func inheritedProgramShape(history []ChatMessage) (level string, limit int, cols []string) {
	for i := len(history) - 1; i >= 0; i-- {
		if !strings.EqualFold(history[i].Role, "user") {
			continue
		}
		m := history[i].Content
		if level == "" {
			level = programLevelPreference(m)
		}
		if limit == 0 {
			limit = requestedProgramLimit(m)
		}
		if len(cols) == 0 {
			cols = requestedColumns(m)
		}
		if level != "" && limit > 0 && len(cols) > 0 {
			break
		}
	}
	return level, limit, cols
}

func shapeProgramTables(blocks []Block, message string) []Block {
	cols := requestedColumns(message)
	// Explicit names-only wins over inherited/explicit fee-column heuristics
	// only when no concrete column (link/duration/...) was requested.
	if len(cols) == 0 && wantsProgramNamesOnly(message) {
		cols = []string{"name"}
	}
	return shapeProgramTablesCtx(blocks, requestedProgramLimit(message), cols)
}

// shapeProgramTablesCtx applies a row limit and column-role selection to
// programme tables, preserving the real total in the title.
func shapeProgramTablesCtx(blocks []Block, limit int, roles []string) []Block {
	if limit <= 0 && len(roles) == 0 {
		return blocks
	}
	want := map[string]bool{}
	for _, r := range roles {
		want[r] = true
	}
	out := make([]Block, len(blocks))
	copy(out, blocks)
	for i := range out {
		b := &out[i]
		if b.Type != "table" || b.Section != "programs" {
			continue
		}
		base := b.Title
		total := len(b.Rows)
		if m := programShowingRe.FindStringSubmatch(b.Title); len(m) == 3 {
			base = m[1]
			if n, err := strconv.Atoi(m[2]); err == nil {
				total = n
			}
		}
		if len(want) > 0 && len(b.Columns) > 1 {
			cols := []TableCol{}
			for _, c := range b.Columns {
				if want[columnRoleByKey(c.Key)] {
					cols = append(cols, c)
				}
			}
			if len(cols) > 0 && len(cols) < len(b.Columns) {
				keep := map[string]bool{}
				for _, c := range cols {
					keep[c.Key] = true
				}
				rows := make([]map[string]string, len(b.Rows))
				for j, r := range b.Rows {
					rows[j] = map[string]string{}
					for k := range keep {
						if v, ok := r[k]; ok {
							rows[j][k] = v
						}
					}
				}
				b.Columns = cols
				b.Rows = rows
			}
		}
		if limit > 0 && len(b.Rows) > limit {
			b.Rows = b.Rows[:limit]
		}
		if limit > 0 && total > limit {
			b.Title = fmt.Sprintf("%s (showing %d of %d)", base, limit, total)
		}
	}
	return out
}

func shapeBlocksForFormat(blocks []Block, pref string) []Block {
	if pref == "" || len(blocks) == 0 {
		return blocks
	}
	switch pref {
	case "table":
		has := false
		for _, b := range blocks {
			if b.Type == "table" {
				has = true
				break
			}
		}
		if !has {
			return blocks
		}
		out := make([]Block, 0, len(blocks))
		for _, b := range blocks {
			if b.Type == "table" || b.Type == "stat_cards" {
				out = append(out, b)
			}
		}
		return out
	case "chart":
		has := false
		for _, b := range blocks {
			if isChartBlockType(b.Type) {
				has = true
				break
			}
		}
		if !has {
			return blocks
		}
		out := make([]Block, 0, len(blocks))
		for _, b := range blocks {
			if isChartBlockType(b.Type) || b.Type == "stat_cards" {
				out = append(out, b)
			}
		}
		return out
	}
	return blocks
}
