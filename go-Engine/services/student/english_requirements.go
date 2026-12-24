package studentsvc

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"gobackend/models"

	"go.mongodb.org/mongo-driver/bson"
)

// testRequirement is one published English (or GRE) requirement for a college.
// The catalogue mixes structured rows with prose; this type is the normalised
// shape the eligibility comparison uses.
type testRequirement struct {
	Test        string // IELTS | TOEFL | GRE
	Format      string // Academic | General | iBT | Paper
	OverallMin  float64
	OverallMax  float64 // display-only range ceiling; 0 when not published
	SectionMins map[string]float64
	NoTest      bool
	Note        string
	Source      string
}

var (
	reReqNumber = regexp.MustCompile(`[0-9]+(?:[.,][0-9]+)?`)
	reIELTSText = regexp.MustCompile(`(?i)ielts[^0-9]{0,70}?([0-9](?:[.,][0-9])?)(?:\s*[–\-]\s*([0-9](?:[.,][0-9])?))?`)
	reTOEFLText = regexp.MustCompile(`(?i)toefl(?:\s*(ibt|paper[- ]?based|pbt))?[^0-9]{0,70}?([0-9]{2,3})`)
	reGREText   = regexp.MustCompile(`(?i)gre(?:\s*(?:new|old|revised))?[^0-9]{0,50}?([0-9]{3})`)
)

// parseCollegeRequirements builds the normalised requirement list for one
// college document. Structured rows win; prose is only used for tests that the
// structured rows do not cover.
func parseCollegeRequirements(doc map[string]interface{}) []testRequirement {
	rows := mapSlice(nested(doc, "admissions.english_proficiency_requirements"))
	out := make([]testRequirement, 0, len(rows)+2)
	seen := map[string]bool{}

	for _, row := range rows {
		test, format := normalizeTestName(str(row["test_name"]))
		note := str(row["notes"])
		if test == "" {
			// An interview/placement row can still carry the useful policy:
			// "no external certificate is required".
			if isNoTestText(note) {
				out = append(out, testRequirement{
					NoTest: true,
					Note:   "No external English certificate required",
					Source: "structured",
				})
			}
			continue
		}
		rawScore := str(row["minimum_overall_score"])
		min, max := parseScoreRange(rawScore)
		sections := parseSectionMins(row["minimum_section_scores"])
		if test == "TOEFL" && (min >= 400 || strings.Contains(strings.ToLower(rawScore+" "+note), "paper")) {
			format = "Paper"
		}
		if min <= 0 && len(sections) == 0 && !isNoTestText(note) {
			continue
		}
		out = append(out, testRequirement{
			Test:        test,
			Format:      format,
			OverallMin:  min,
			OverallMax:  max,
			SectionMins: sections,
			Note:        note,
			Source:      "structured",
		})
		seen[test+"|"+format] = true
	}

	prose := str(nested(doc, "admissions.english_proficiency"))
	if isNoTestText(prose) {
		out = append(out, testRequirement{
			NoTest: true,
			Note:   "No external English certificate required",
			Source: "prose",
		})
	}
	for _, req := range proseRequirements(prose) {
		key := req.Test + "|" + req.Format
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, req)
	}
	return out
}

func normalizeTestName(name string) (test, format string) {
	n := strings.ToLower(strings.TrimSpace(name))
	switch {
	case strings.Contains(n, "ielts"):
		if strings.Contains(n, "general") {
			return "IELTS", "General"
		}
		return "IELTS", "Academic"
	case strings.Contains(n, "toefl"):
		if strings.Contains(n, "paper") || strings.Contains(n, "pbt") {
			return "TOEFL", "Paper"
		}
		return "TOEFL", "iBT"
	case strings.Contains(n, "gre"):
		return "GRE", ""
	}
	return "", ""
}

func isNoTestText(text string) bool {
	lower := strings.ToLower(text)
	return strings.Contains(lower, "no external english certificate") ||
		strings.Contains(lower, "english certificate is not required") ||
		strings.Contains(lower, "no ielts/toefl/pte requirement") ||
		strings.Contains(lower, "no ielts or toefl requirement")
}

func parseScoreNumber(raw string) float64 {
	v, err := strconv.ParseFloat(strings.Replace(raw, ",", ".", 1), 64)
	if err != nil {
		return 0
	}
	return v
}

// parseScoreRange extracts the lowest and highest published number. "6.5"
// becomes 6.5/6.5; "79–93" becomes 79/93; "B2" becomes 0/0 (not a band).
func parseScoreRange(raw string) (min, max float64) {
	for _, match := range reReqNumber.FindAllString(raw, -1) {
		v := parseScoreNumber(match)
		if v <= 0 {
			continue
		}
		// Ignore years such as 2026/2027 that can appear in a notes field.
		if v >= 2000 && v <= 2100 {
			continue
		}
		if min == 0 || v < min {
			min = v
		}
		if v > max {
			max = v
		}
	}
	return min, max
}

func parseSectionMins(v interface{}) map[string]float64 {
	var m map[string]interface{}
	switch x := v.(type) {
	case map[string]interface{}:
		m = x
	case bson.M:
		m = map[string]interface{}(x)
	default:
		return nil
	}
	out := map[string]float64{}
	for key, raw := range m {
		section := canonicalSection(key)
		if section == "" {
			continue
		}
		n := parseAnyNumber(raw)
		if n > 0 {
			out[section] = n
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func canonicalSection(key string) string {
	switch strings.ToLower(strings.TrimSpace(key)) {
	case "listening", "listening_score", "listening_band":
		return "listening"
	case "reading", "reading_score", "reading_band":
		return "reading"
	case "writing", "writing_score", "writing_band":
		return "writing"
	case "speaking", "speaking_score", "speaking_band":
		return "speaking"
	}
	return ""
}

func parseAnyNumber(v interface{}) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case float32:
		return float64(n)
	case int:
		return float64(n)
	case int32:
		return float64(n)
	case int64:
		return float64(n)
	case string:
		return parseScoreNumber(strings.TrimSpace(n))
	}
	return 0
}

// proseRequirements parses the common "IELTS 6.5 / TOEFL 90 / GRE 310" prose
// shapes. It is deliberately conservative: when a number cannot be read with
// confidence, the requirement is left out and the college becomes "unknown"
// rather than inventing a threshold.
func proseRequirements(text string) []testRequirement {
	raw := strings.TrimSpace(text)
	if raw == "" {
		return nil
	}
	lower := strings.ToLower(raw)
	out := make([]testRequirement, 0, 3)

	if matches := reIELTSText.FindAllStringSubmatch(raw, -1); len(matches) > 0 {
		min, max := 0.0, 0.0
		for _, m := range matches {
			v := parseScoreNumber(m[1])
			if v <= 0 {
				continue
			}
			if min == 0 || v < min {
				min = v
			}
			if v > max {
				max = v
			}
			if len(m) > 2 && m[2] != "" {
				hi := parseScoreNumber(m[2])
				if hi > max {
					max = hi
				}
			}
		}
		format := "Academic"
		if strings.Contains(lower, "general training") || strings.Contains(lower, "ielts general") {
			format = "General"
		}
		sections := map[string]float64{}
		if sm := regexp.MustCompile(`(?i)min(?:imum)?\s*([0-9](?:[.,][0-9])?)\s*(?:in\s*)?each`).FindStringSubmatch(raw); sm != nil {
			v := parseScoreNumber(sm[1])
			sections["listening"], sections["reading"], sections["writing"], sections["speaking"] = v, v, v, v
		}
		out = append(out, testRequirement{
			Test: "IELTS", Format: format, OverallMin: min, OverallMax: max,
			SectionMins: sections, Note: "Parsed from published prose", Source: "prose",
		})
	}

	if m := reTOEFLText.FindStringSubmatch(raw); m != nil {
		format := "iBT"
		if strings.EqualFold(m[1], "paper-based") || strings.EqualFold(m[1], "paper") || strings.EqualFold(m[1], "pbt") {
			format = "Paper"
		}
		min := parseScoreNumber(m[2])
		// A "TOEFL 550" value is paper-based even when the words "paper-based"
		// follow the number rather than the test name.
		if min >= 400 {
			format = "Paper"
		}
		out = append(out, testRequirement{
			Test: "TOEFL", Format: format, OverallMin: min, OverallMax: min,
			SectionMins: parseTOEFLSections(raw), Note: "Parsed from published prose", Source: "prose",
		})
	}

	if m := reGREText.FindStringSubmatch(raw); m != nil {
		min := parseScoreNumber(m[1])
		out = append(out, testRequirement{
			Test: "GRE", OverallMin: min, OverallMax: min,
			Note: "Parsed from published prose", Source: "prose",
		})
	}
	return out
}

func parseTOEFLSections(text string) map[string]float64 {
	out := map[string]float64{}
	for _, section := range []string{"writing", "reading", "listening", "speaking"} {
		re := regexp.MustCompile(`(?i)min(?:imum)?\s*([0-9]{1,2})\s*(?:in\s*)?` + section)
		if m := re.FindStringSubmatch(text); m != nil {
			if v := parseScoreNumber(m[1]); v > 0 {
				out[section] = v
			}
		}
	}
	// "23 reading/listening/speaking" is one shared minimum for three sections.
	combined := regexp.MustCompile(`(?i)min(?:imum)?\s*([0-9]{1,2})\s*(?:in\s*)?(?:reading\s*/\s*listening\s*/\s*speaking|reading,\s*listening\s*(?:and|&)\s*speaking)`)
	if m := combined.FindStringSubmatch(text); m != nil {
		if v := parseScoreNumber(m[1]); v > 0 {
			out["reading"], out["listening"], out["speaking"] = v, v, v
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func fitRank(fit string) int {
	switch fit {
	case "meets":
		return 0
	case "below":
		return 1
	case "unknown":
		return 2
	}
	return 3
}

// displayFitRank is the student-facing order: meet first, then universities
// whose requirement could not be verified, then below-requirement ones.
func displayFitRank(fit string) int {
	switch fit {
	case "meets":
		return 0
	case "unknown":
		return 1
	case "below":
		return 2
	}
	return 3
}

func formatBand(test string, v float64) string {
	if test == "IELTS" {
		return fmt.Sprintf("%.1f", v)
	}
	return fmt.Sprintf("%.0f", v)
}

func titleWord(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func formatSections(test string, mins map[string]float64) string {
	if len(mins) == 0 {
		return ""
	}
	keys := make([]string, 0, len(mins))
	for k := range mins {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s %s", titleWord(k), formatBand(test, mins[k])))
	}
	return " (" + strings.Join(parts, ", ") + ")"
}

func fitAgainst(req testRequirement, scores *models.TestScores) (fit, note string) {
	switch req.Test {
	case "IELTS":
		s := scores.IELTS
		if s == nil || !s.Complete || s.Expired || s.Overall <= 0 {
			return "", ""
		}
		if req.Format == "General" && s.Module != "General" {
			return "unknown", "This requirement is for IELTS General Training; your Academic result is not directly comparable."
		}
		sections := map[string]float64{
			"listening": s.Listening, "reading": s.Reading,
			"writing": s.Writing, "speaking": s.Speaking,
		}
		return compareRequirement(req, s.Overall, sections, "IELTS "+s.Module)
	case "TOEFL":
		s := scores.TOEFL
		if s == nil || !s.Complete || s.Expired || s.Overall <= 0 {
			return "", ""
		}
		if req.Format == "Paper" {
			return "unknown", "This is a TOEFL paper-based requirement; your iBT score is not directly comparable. Confirm with the university."
		}
		sections := map[string]float64{
			"listening": float64(s.Listening), "reading": float64(s.Reading),
			"writing": float64(s.Writing), "speaking": float64(s.Speaking),
		}
		return compareRequirement(req, float64(s.Overall), sections, "TOEFL iBT")
	case "GRE":
		s := scores.GRE
		if s == nil || !s.Complete || s.Expired || s.Overall <= 0 {
			return "", ""
		}
		// 200-800 is the old GRE scale. A new-scale 260-340 total cannot be
		// compared with it without a concordance table.
		if req.OverallMin >= 200 {
			return "unknown", "This GRE requirement appears to use the old 200-800 scale; confirm the current requirement with the university."
		}
		return compareRequirement(req, float64(s.Overall), nil, "GRE")
	}
	return "", ""
}

func compareRequirement(req testRequirement, overall float64, sections map[string]float64, label string) (fit, note string) {
	if req.OverallMin <= 0 && len(req.SectionMins) == 0 {
		return "unknown", "English requirement is not published as a comparable score."
	}

	parts := make([]string, 0, 2)
	if req.OverallMin > 0 {
		rangeText := ""
		if req.OverallMax > req.OverallMin {
			rangeText = "–" + formatBand(req.Test, req.OverallMax)
		}
		parts = append(parts, fmt.Sprintf("%s %s%s", label, formatBand(req.Test, req.OverallMin), rangeText))
		if overall < req.OverallMin {
			return "below", fmt.Sprintf("Requires %s%s; you have %s — consider a retake.",
				label, formatBand(req.Test, req.OverallMin)+rangeText, formatBand(req.Test, overall))
		}
	}
	for _, section := range []string{"listening", "reading", "writing", "speaking"} {
		min, ok := req.SectionMins[section]
		if !ok {
			continue
		}
		have, ok := sections[section]
		if !ok {
			return "unknown", "The university publishes a section minimum that your result does not include."
		}
		parts = append(parts, fmt.Sprintf("%s %s", titleWord(section), formatBand(req.Test, min)))
		if have < min {
			return "below", fmt.Sprintf("Requires %s; your %s is %s — consider a retake.",
				strings.Join(parts, ", "), titleWord(section), formatBand(req.Test, have))
		}
	}
	return "meets", fmt.Sprintf("Requires %s; you have %s.", strings.Join(parts, ", "), formatBand(req.Test, overall))
}

// scoreFitFor compares every usable test the student actually has with every
// published requirement on the college, and returns the best route. A pending
// or incomplete attempt never becomes a "meets" verdict.
func scoreFitFor(doc map[string]interface{}, scores *models.TestScores) (fit, note string) {
	if scores == nil || !scores.HasAny() {
		return "", ""
	}
	reqs := parseCollegeRequirements(doc)
	if len(reqs) == 0 {
		return "unknown", "English requirement not published — confirm with the university."
	}

	bestRankValue := 99
	bestFit, bestNote := "", ""
	for _, req := range reqs {
		if req.NoTest {
			return "meets", "This university does not require an external English certificate."
		}
		f, n := fitAgainst(req, scores)
		if f == "" {
			continue
		}
		if r := fitRank(f); r < bestRankValue {
			bestRankValue, bestFit, bestNote = r, f, n
		}
	}
	if bestFit != "" {
		return bestFit, bestNote
	}

	if scores.TOEFL != nil && scores.TOEFL.Pending {
		return "unknown", fmt.Sprintf("TOEFL objective %d/60; Writing and Speaking are awaiting evaluation, so no total is available yet.", scores.TOEFL.Objective)
	}
	if scores.IELTS != nil && !scores.IELTS.Complete {
		return "unknown", "IELTS is incomplete; the overall band is published once all four sections are evaluated."
	}
	return "unknown", "A requirement is published, but no matching complete score is available — confirm with the university."
}
