package studentsvc

import (
	"regexp"
	"strconv"
	"strings"

	"gobackend/models"
)

// Academic levels the survey offers. Stored lowercase so values are stable.
const (
	LevelBachelor  = "bachelor"
	LevelMaster    = "master"
	LevelDoctorate = "doctorate"
)

// NormalizeAcademicLevel maps free text ("Master's", "MSc", "PG") onto the
// three stored levels. Unknown values return "" (no level constraint).
func NormalizeAcademicLevel(raw string) string {
	v := strings.ToLower(strings.TrimSpace(raw))
	switch {
	case v == "":
		return ""
	case strings.HasPrefix(v, "bach"), strings.Contains(v, "undergrad"), v == "ug", v == "bachelors":
		return LevelBachelor
	case strings.HasPrefix(v, "mast"), strings.Contains(v, "postgrad"), v == "pg", v == "msc", v == "ma", v == "mba":
		return LevelMaster
	case strings.HasPrefix(v, "doc"), strings.Contains(v, "phd"), strings.Contains(v, "ph.d"):
		return LevelDoctorate
	}
	return ""
}

// LevelLabel is the human form used in notes and UI.
func LevelLabel(level string) string {
	switch level {
	case LevelBachelor:
		return "Bachelor's"
	case LevelMaster:
		return "Master's"
	case LevelDoctorate:
		return "Doctorate"
	}
	return ""
}

// NormalizeAcademic validates the submitted academic block and returns nil when
// nothing useful was provided.
func NormalizeAcademic(a *models.AcademicBackground) *models.AcademicBackground {
	if a == nil {
		return nil
	}
	out := &models.AcademicBackground{
		Level:    NormalizeAcademicLevel(a.Level),
		Field:    strings.TrimSpace(a.Field),
		GPAScore: a.GPAScore,
		GPAScale: a.GPAScale,
		Backlogs: a.Backlogs,
	}
	// Only the scales we offer are meaningful; anything else drops the GPA
	// rather than comparing 8/10 with 3.5/4.
	switch out.GPAScale {
	case 4, 5, 10, 100:
	default:
		out.GPAScore, out.GPAScale = 0, 0
	}
	if out.GPAScore < 0 || out.GPAScore > out.GPAScale {
		out.GPAScore, out.GPAScale = 0, 0
	}
	if out.Backlogs < 0 {
		out.Backlogs = 0
	}
	if out.Level == "" && out.Field == "" && out.GPAScore == 0 && out.Backlogs == 0 {
		return nil
	}
	return out
}

// levelCheck is what the catalogue can say about a level for one college.
type levelCheck struct {
	Known   bool // the college publishes programme data at all
	Offers  bool // it teaches this level
	Matched bool // and at least one programme is in the student's field
}

func levelProgramPath(level string) string {
	switch level {
	case LevelBachelor:
		return "ug_programs"
	case LevelMaster:
		return "pg_programs"
	case LevelDoctorate:
		return "phd_programs"
	}
	return ""
}

// checkLevel inspects the programme list for the requested level. When the
// college publishes no programmes for that level we report Known=false instead
// of pretending it does not teach it.
func checkLevel(doc map[string]interface{}, level string, keywords []string) levelCheck {
	path := levelProgramPath(level)
	if path == "" {
		return levelCheck{}
	}
	programs := stringSlice(nested(doc, path))
	if len(programs) == 0 {
		return levelCheck{}
	}

	out := levelCheck{Known: true, Offers: true}
	if len(keywords) == 0 {
		out.Matched = true
		return out
	}
	for _, program := range programs {
		lower := strings.ToLower(program)
		for _, kw := range keywords {
			if kw != "" && strings.Contains(lower, strings.ToLower(kw)) {
				out.Matched = true
				return out
			}
		}
	}
	return out
}

// preferLevel keeps the colleges that teach the requested level *in the chosen
// field*. If none qualify the list is left intact with an explanation, so a
// level filter can never produce an empty shortlist.
func preferLevel(candidates []shortlistCandidate, level string, keywords []string) ([]shortlistCandidate, string) {
	if level == "" || len(candidates) == 0 {
		return candidates, ""
	}
	matched := make([]shortlistCandidate, 0, len(candidates))
	for _, c := range candidates {
		if checkLevel(c.doc, level, keywords).Matched {
			matched = append(matched, c)
		}
	}
	if len(matched) > 0 {
		return matched, ""
	}
	return candidates, "We could not find a " + LevelLabel(level) + " programme in these fields, so the list also includes colleges that teach other levels — check each programme page."
}

// levelNote is the per-row explanation shown next to a university.
func levelNote(doc map[string]interface{}, level string) string {
	if level == "" {
		return ""
	}
	check := checkLevel(doc, level, nil)
	switch {
	case !check.Known:
		return ""
	case check.Offers:
		return LevelLabel(level) + " programmes listed"
	default:
		return "No " + LevelLabel(level) + " programmes listed"
	}
}

// ---------------------------------------------------------------------------
// Structured English requirements
// ---------------------------------------------------------------------------

var reBandNumber = regexp.MustCompile(`[4-9](?:[.,][05])?`)

// structuredEnglishMin reads admissions.english_proficiency_requirements and
// returns the lowest published IELTS overall band. This is more reliable than
// parsing the prose summary, so it is preferred when present.
func structuredEnglishMin(doc map[string]interface{}) float64 {
	rows := mapSlice(nested(doc, "admissions.english_proficiency_requirements"))
	best := 0.0
	for _, entry := range rows {
		name := strings.ToLower(str(entry["test_name"]))
		if !strings.Contains(name, "ielts") {
			continue
		}
		raw := str(entry["minimum_overall_score"])
		for _, match := range reBandNumber.FindAllString(raw, -1) {
			v, err := strconv.ParseFloat(strings.Replace(match, ",", ".", 1), 64)
			if err != nil || v < 4 || v > 9 {
				continue
			}
			if best == 0 || v < best {
				best = v
			}
		}
	}
	return best
}
