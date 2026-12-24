package aiagent

import (
	"context"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"gobackend/config"
	"gobackend/services/qshistory"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo/options"
	"go.mongodb.org/mongo-driver/mongo/readpref"
)

// Eligibility statuses (stable contract for the frontend table).
const (
	EligibilityEligible     = "Eligible"
	EligibilityBorderline   = "Borderline"
	EligibilityBelow        = "Below Requirement"
	EligibilityUnknown      = "Unknown — verify official admissions page"
	eligibilityQSDisclaimer = "QS rank does not imply admission eligibility."
)

// AdmissionCutoffs holds published, explicitly parsed admission thresholds for
// one college. A zero value means the catalog does not publish that cutoff; it
// is never guessed or inferred from QS rank or free marketing text.
type AdmissionCutoffs struct {
	IELTSOverall   float64 `json:"ielts_overall,omitempty"`
	IELTSMinBand   float64 `json:"ielts_min_band,omitempty"`
	IELTSAmbiguous bool    `json:"ielts_ambiguous,omitempty"`
	GRETotal       int     `json:"gre_total,omitempty"`
	GREQuant       int     `json:"gre_quant,omitempty"`
	GREVerbal      int     `json:"gre_verbal,omitempty"`
	GPA            float64 `json:"gpa,omitempty"`
	GPAScale       float64 `json:"gpa_scale,omitempty"`
	Source         string  `json:"source,omitempty"`
}

// HasAny reports whether at least one numeric cutoff was extracted.
func (c AdmissionCutoffs) HasAny() bool {
	return c.IELTSOverall > 0 || c.IELTSMinBand > 0 || c.GRETotal > 0 || c.GREQuant > 0 || c.GREVerbal > 0 || c.GPA > 0
}

// NormalizeInstitutionName normalizes a university name for matching QS ranking
// records (e.g. "The University of Melbourne") against college_details rows
// (e.g. "University of Melbourne").
func NormalizeInstitutionName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimPrefix(s, "the ")
	var b strings.Builder
	lastSpace := false
	for _, r := range s {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
			lastSpace = false
		default:
			if !lastSpace {
				b.WriteByte(' ')
				lastSpace = true
			}
		}
	}
	return strings.TrimSpace(b.String())
}

func asMap(v interface{}) map[string]interface{} {
	switch m := v.(type) {
	case bson.M:
		return map[string]interface{}(m)
	case map[string]interface{}:
		return m
	case primitive.D:
		out := make(map[string]interface{}, len(m))
		for _, e := range m {
			out[e.Key] = e.Value
		}
		return out
	default:
		return nil
	}
}

func asSlice(v interface{}) []interface{} {
	switch a := v.(type) {
	case primitive.A:
		return []interface{}(a)
	case []interface{}:
		return a
	case []bson.M:
		out := make([]interface{}, len(a))
		for i := range a {
			out[i] = a[i]
		}
		return out
	case []primitive.D:
		out := make([]interface{}, len(a))
		for i := range a {
			out[i] = a[i]
		}
		return out
	default:
		return nil
	}
}

func asString(v interface{}) string {
	if s, ok := v.(string); ok {
		return strings.TrimSpace(s)
	}
	return ""
}

var numberRe = regexp.MustCompile(`\d+(?:\.\d+)?`)

// parseSingleScore parses an unambiguous numeric score. It returns
// (value, ok, ambiguous): ambiguous is true when the text publishes multiple
// distinct numeric values (e.g. programme-specific thresholds), in which case
// the caller must NOT use a guessed cutoff.
func parseSingleScore(v interface{}) (float64, bool, bool) {
	switch x := v.(type) {
	case nil:
		return 0, false, false
	case float64:
		if x > 0 {
			return x, true, false
		}
		return 0, false, false
	case float32:
		if x > 0 {
			return float64(x), true, false
		}
		return 0, false, false
	case int:
		if x > 0 {
			return float64(x), true, false
		}
		return 0, false, false
	case int32:
		if x > 0 {
			return float64(x), true, false
		}
		return 0, false, false
	case int64:
		if x > 0 {
			return float64(x), true, false
		}
		return 0, false, false
	case string:
		s := strings.TrimSpace(x)
		if s == "" {
			return 0, false, false
		}
		// Ranges like "5.0–6.5" or "79-93" are ambiguous; don't pick an end.
		if strings.ContainsAny(s, "–—") || regexp.MustCompile(`\d\s*-\s*\d`).MatchString(s) {
			return 0, false, true
		}
		nums := numberRe.FindAllString(s, -1)
		distinct := map[string]bool{}
		for _, n := range nums {
			distinct[n] = true
		}
		if len(distinct) == 0 {
			return 0, false, false
		}
		if len(distinct) > 1 {
			return 0, false, true
		}
		f, err := strconv.ParseFloat(nums[0], 64)
		if err != nil || f <= 0 {
			return 0, false, false
		}
		return f, true, false
	default:
		return 0, false, false
	}
}

var (
	ieltsTextOverallRe = regexp.MustCompile(`(?i)\bIELTS(?:\s+Academic)?\s*(?:minimum\s*(?:score\s*)?(?:of\s*)?|overall\s*(?:score\s*)?(?:of\s*)?|score\s*(?:of\s*)?)?(\d(?:\.\d)?)\b`)
	ieltsEachBandRe    = regexp.MustCompile(`(?i)(?:(\d(?:\.\d)?)\s*(?:in\s+each|each|in\s+all)|(?:min(?:imum)?|each)\s*(?:band|subtest|section)?\s*(?:of\s*)?(\d(?:\.\d)?))`)
)

// parseIELTSFromText conservatively extracts an IELTS overall score (and band
// minimum when explicitly phrased) from a free-text sentence. It returns
// ambiguous=true when more than one distinct overall-level score appears near
// "IELTS" so programme-specific thresholds never collapse to one number.
func parseIELTSFromText(text string) (overall, band float64, ambiguous bool) {
	text = strings.TrimSpace(text)
	if text == "" || !strings.Contains(strings.ToUpper(text), "IELTS") {
		return 0, 0, false
	}
	locs := ieltsTextOverallRe.FindAllStringSubmatchIndex(text, -1)
	if len(locs) == 0 {
		return 0, 0, false
	}
	overallVals := map[float64]bool{}
	for _, loc := range locs {
		raw := text[loc[2]:loc[3]]
		f, err := strconv.ParseFloat(raw, 64)
		if err != nil || f <= 0 || f > 9 {
			continue
		}
		overallVals[f] = true
	}
	if len(overallVals) == 0 {
		return 0, 0, false
	}
	if len(overallVals) > 1 {
		return 0, 0, true
	}
	for v := range overallVals {
		overall = v
	}
	// Detect programme-specific variants such as "6.0 (Doctor of Medicine); 5.5 (...)".
	lower := strings.ToLower(text)
	ieltsIdx := strings.Index(lower, "ielts")
	tail := text[ieltsIdx:]
	// Limit the window to the IELTS clause (up to ~220 chars) and look for other
	// decimal scores not explained as the overall or the band minimum.
	if m := ieltsEachBandRe.FindStringSubmatch(tail); m != nil {
		raw := m[1]
		if raw == "" {
			raw = m[2]
		}
		if f, err := strconv.ParseFloat(raw, 64); err == nil && f > 0 && f <= 9 {
			band = f
		}
	}
	if len(tail) > 220 {
		tail = tail[:220]
	}
	// Only decimal score-like numbers (e.g. 5.5, 7.0) are considered here so
	// integers such as "2 years" or "TOEFL 81" never trigger false ambiguity.
	decimalRe := regexp.MustCompile(`\b\d\.\d\b`)
	seen := map[string]bool{}
	for _, n := range decimalRe.FindAllString(tail, -1) {
		f, err := strconv.ParseFloat(n, 64)
		if err != nil || f <= 0 || f > 9 {
			continue
		}
		if math.Abs(f-overall) < 1e-9 || (band > 0 && math.Abs(f-band) < 1e-9) {
			continue
		}
		seen[n] = true
	}
	if len(seen) > 0 {
		// Another score near the IELTS clause: could be TOEFL/PTE or a programme
		// variant; treat as ambiguous unless it's clearly another test name.
		ambiguous = true
	}
	return overall, band, ambiguous
}

// ExtractAdmissionCutoffs parses published admission thresholds from a
// college_details document. Only real, explicitly published numeric fields are
// parsed: structured admissions.english_proficiency_requirements, explicit
// numeric admissions keys, conservative IELTS fallbacks from the
// english_proficiency text, and explicit course-level requirement strings.
func ExtractAdmissionCutoffs(doc map[string]interface{}) AdmissionCutoffs {
	var out AdmissionCutoffs
	if doc == nil {
		return out
	}
	if st := strings.ToLower(strings.TrimSpace(asString(doc["approval_status"]))); st != "" && st != "approved" {
		return out // never derive cutoffs from unapproved documents
	}
	adm := asMap(doc["admissions"])
	if adm == nil {
		return out
	}

	// 1. Structured english_proficiency_requirements[] entries.
	if reqs := asSlice(adm["english_proficiency_requirements"]); len(reqs) > 0 {
		for _, raw := range reqs {
			entry := asMap(raw)
			if entry == nil {
				continue
			}
			name := asString(entry["test_name"])
			if !strings.Contains(strings.ToLower(name), "ielts") {
				continue
			}
			val, ok, amb := parseSingleScore(entry["minimum_overall_score"])
			if amb {
				out.IELTSAmbiguous = true
			}
			if ok && val > 0 && val <= 9 {
				if out.IELTSOverall == 0 {
					out.IELTSOverall = val
					out.Source = "admissions.english_proficiency_requirements"
				} else if math.Abs(out.IELTSOverall-val) > 1e-9 {
					out.IELTSAmbiguous = true
				}
			}
			if bands := asMap(entry["minimum_section_scores"]); bands != nil {
				for _, bv := range bands {
					b, bok, bamb := parseSingleScore(bv)
					if bamb {
						out.IELTSAmbiguous = true
						continue
					}
					if bok && b > 0 && b <= 9 && b > out.IELTSMinBand {
						out.IELTSMinBand = b
						out.Source = "admissions.english_proficiency_requirements"
					}
				}
			}
		}
	}

	// 2. Explicit numeric keys directly under admissions (present on some docs).
	explicitFloat := func(keys ...string) float64 {
		for _, k := range keys {
			if v, ok := adm[k]; ok {
				if f, fok, _ := parseSingleScore(v); fok {
					return f
				}
			}
		}
		return 0
	}
	if out.IELTSOverall == 0 {
		if v := explicitFloat("ielts_overall", "ielts_min_overall", "minimum_ielts"); v > 0 && v <= 9 {
			out.IELTSOverall = v
			out.Source = "admissions.ielts"
		}
	}
	if out.IELTSMinBand == 0 {
		if v := explicitFloat("ielts_min_band", "ielts_band", "minimum_ielts_band"); v > 0 && v <= 9 {
			out.IELTSMinBand = v
		}
	}
	if v := explicitFloat("gre_total", "gre_min_total", "minimum_gre", "gre_total_minimum"); v > 0 {
		out.GRETotal = int(v)
		out.Source = "admissions.gre"
	}
	if v := explicitFloat("gre_quant", "gre_quantitative", "gre_min_quant"); v > 0 {
		out.GREQuant = int(v)
	}
	if v := explicitFloat("gre_verbal", "gre_min_verbal"); v > 0 {
		out.GREVerbal = int(v)
	}
	if v := explicitFloat("gpa_min", "minimum_gpa", "gpa_requirement", "gpa"); v > 0 {
		out.GPA = v
		if sc := explicitFloat("gpa_scale"); sc > 0 {
			out.GPAScale = sc
		}
	}

	// 3. Conservative fallback: english_proficiency free text when the structured
	// requirements didn't provide an IELTS cutoff.
	if out.IELTSOverall == 0 && !out.IELTSAmbiguous {
		if overall, band, amb := parseIELTSFromText(asString(adm["english_proficiency"])); amb {
			out.IELTSAmbiguous = true
		} else if overall > 0 {
			out.IELTSOverall = overall
			if band > 0 {
				out.IELTSMinBand = band
			}
			out.Source = "admissions.english_proficiency"
		}
	}

	// 4. Course-level requirement strings (ug/pg/phd_courses_detail rows) when no
	// college-level cutoff was published. Only a single coherent IELTS value is
	// accepted; conflicting programme values leave the cutoff unknown.
	if out.IELTSOverall == 0 && !out.IELTSAmbiguous {
		courseVals := map[float64]bool{}
		for _, field := range []string{"ug_courses_detail", "pg_courses_detail", "phd_courses_detail"} {
			rows := asSlice(doc[field])
			for _, row := range rows {
				cells := asSlice(row)
				if cells == nil {
					continue
				}
				for _, cell := range cells {
					txt := asString(cell)
					if txt == "" || !strings.Contains(strings.ToUpper(txt), "IELTS") {
						continue
					}
					if overall, _, amb := parseIELTSFromText(txt); amb {
						out.IELTSAmbiguous = true
					} else if overall > 0 {
						courseVals[overall] = true
					}
				}
			}
		}
		if out.IELTSAmbiguous {
			courseVals = nil
		}
		if len(courseVals) == 1 {
			for v := range courseVals {
				out.IELTSOverall = v
				out.Source = "course_level_requirements"
			}
		} else if len(courseVals) > 1 {
			out.IELTSAmbiguous = true
		}
	}

	return out
}

// FetchCutoffsForCandidates batch-loads approved college_details admission
// cutoffs for QS ranking candidates in ONE SecondaryPreferred MongoDB query
// (no N+1). Cutoffs are keyed by NormalizeInstitutionName(candidate name).
func FetchCutoffsForCandidates(ctx context.Context, candidates []qshistory.RankingEditionRecord) (map[string]AdmissionCutoffs, error) {
	out := map[string]AdmissionCutoffs{}
	if len(candidates) == 0 || config.TruDB == nil {
		return out, nil
	}
	countrySet := map[string]bool{}
	for _, rec := range candidates {
		if c := strings.TrimSpace(rec.Country); c != "" {
			countrySet[c] = true
		}
	}
	countries := make([]string, 0, len(countrySet))
	for c := range countrySet {
		countries = append(countries, c)
	}
	sort.Strings(countries)

	filter := bson.M{"approval_status": "approved"}
	if len(countries) > 0 {
		filter["country"] = bson.M{"$in": countries}
	}
	col := config.TruDB.Collection("college_details", options.Collection().SetReadPreference(readpref.SecondaryPreferred()))
	proj := bson.M{
		"college_name":       1,
		"slug":               1,
		"country":            1,
		"approval_status":    1,
		"admissions":         1,
		"ug_courses_detail":  1,
		"pg_courses_detail":  1,
		"phd_courses_detail": 1,
	}
	cur, err := col.Find(ctx, filter, options.Find().SetProjection(proj))
	if err != nil {
		return out, err
	}
	defer cur.Close(ctx)
	var docs []bson.M
	if err := cur.All(ctx, &docs); err != nil {
		return out, err
	}
	byName := make(map[string]AdmissionCutoffs, len(docs))
	for _, d := range docs {
		name := asString(d["college_name"])
		if name == "" {
			continue
		}
		byName[NormalizeInstitutionName(name)] = ExtractAdmissionCutoffs(map[string]interface{}(d))
	}
	return byName, nil
}

// comparison dimension outcome
type dimResult int

const (
	dimMet dimResult = iota
	dimBorderline
	dimBelow
)

type dimCheck struct {
	label  string
	detail string
	result dimResult
}

// EvaluateEligibilityWithCutoffs compares a student profile against extracted
// published cutoffs deterministically. It never treats QS rank as admission
// eligibility, never fabricates missing cutoffs, and marks unverifiable rows as
// "Unknown — verify official admissions page".
func EvaluateEligibilityWithCutoffs(prof StudentAcademicProfile, candidates []qshistory.RankingEditionRecord, cutoffs map[string]AdmissionCutoffs) []EligibilityRow {
	rows := make([]EligibilityRow, 0, len(candidates))
	for _, c := range candidates {
		row := EligibilityRow{
			University: c.InstitutionName,
			Country:    c.Country,
			QSRank:     c.RankDisplay,
			Status:     EligibilityUnknown,
		}
		var co AdmissionCutoffs
		if cutoffs != nil {
			co = cutoffs[NormalizeInstitutionName(c.InstitutionName)]
		}
		if prof.ProfileIncomplete {
			row.Note = "Add your IELTS/GRE/GPA scores in your profile to compare with this university's requirements. " + eligibilityQSDisclaimer + " Check the official admissions page for details."
			rows = append(rows, row)
			continue
		}
		if !co.HasAny() {
			if co.IELTSAmbiguous {
				row.Note = "This university lists different English scores for different programmes; check your course's official cutoff. " + eligibilityQSDisclaimer
			} else {
				row.Note = "This university doesn't list a specific IELTS/GRE/GPA cutoff; check its official admissions page. " + eligibilityQSDisclaimer
			}
			rows = append(rows, row)
			continue
		}

		var checks []dimCheck
		var unknownNotes []string
		// IELTS overall
		if prof.IELTSOverall > 0 && co.IELTSOverall > 0 {
			diff := prof.IELTSOverall - co.IELTSOverall
			r := dimMet
			if diff < 0 {
				if diff >= -0.5 {
					r = dimBorderline
				} else {
					r = dimBelow
				}
			}
			checks = append(checks, dimCheck{"IELTS overall", formatScore(prof.IELTSOverall) + " vs required " + formatScore(co.IELTSOverall), r})
		} else if prof.IELTSOverall == 0 && co.IELTSOverall > 0 {
			unknownNotes = append(unknownNotes, "IELTS score not provided")
		}
		// IELTS band
		if prof.IELTSMinBand > 0 && co.IELTSMinBand > 0 {
			diff := prof.IELTSMinBand - co.IELTSMinBand
			r := dimMet
			if diff < 0 {
				if diff >= -0.5 {
					r = dimBorderline
				} else {
					r = dimBelow
				}
			}
			checks = append(checks, dimCheck{"IELTS band", formatScore(prof.IELTSMinBand) + " vs required min " + formatScore(co.IELTSMinBand), r})
		}
		// GRE total
		if prof.GRETotal > 0 && co.GRETotal > 0 {
			diff := prof.GRETotal - co.GRETotal
			r := dimMet
			if diff < 0 {
				if diff >= -5 {
					r = dimBorderline
				} else {
					r = dimBelow
				}
			}
			checks = append(checks, dimCheck{"GRE total", strconv.Itoa(prof.GRETotal) + " vs required " + strconv.Itoa(co.GRETotal), r})
		} else if prof.GRETotal == 0 && co.GRETotal > 0 {
			unknownNotes = append(unknownNotes, "GRE total not provided")
		}
		// GRE quant
		if prof.GREQuant > 0 && co.GREQuant > 0 {
			diff := prof.GREQuant - co.GREQuant
			r := dimMet
			if diff < 0 {
				if diff >= -2 {
					r = dimBorderline
				} else {
					r = dimBelow
				}
			}
			checks = append(checks, dimCheck{"GRE quant", strconv.Itoa(prof.GREQuant) + " vs required " + strconv.Itoa(co.GREQuant), r})
		} else if prof.GREQuant == 0 && co.GREQuant > 0 {
			unknownNotes = append(unknownNotes, "GRE quant not provided")
		}
		// GRE verbal
		if prof.GREVerbal > 0 && co.GREVerbal > 0 {
			diff := prof.GREVerbal - co.GREVerbal
			r := dimMet
			if diff < 0 {
				if diff >= -2 {
					r = dimBorderline
				} else {
					r = dimBelow
				}
			}
			checks = append(checks, dimCheck{"GRE verbal", strconv.Itoa(prof.GREVerbal) + " vs required " + strconv.Itoa(co.GREVerbal), r})
		} else if prof.GREVerbal == 0 && co.GREVerbal > 0 {
			unknownNotes = append(unknownNotes, "GRE verbal not provided")
		}
		// GPA (only when scales are comparable; never guess across scales)
		if prof.GPA > 0 && co.GPA > 0 {
			if prof.GPAScale > 0 && co.GPAScale > 0 && math.Abs(prof.GPAScale-co.GPAScale) > 1e-9 {
				unknownNotes = append(unknownNotes, "GPA scales differ (yours /"+formatScore(prof.GPAScale)+" vs required /"+formatScore(co.GPAScale)+")")
			} else if (prof.GPAScale > 0 && co.GPAScale == 0) || (prof.GPAScale == 0 && co.GPAScale > 0) {
				unknownNotes = append(unknownNotes, "the GPA scale for the requirement or your profile isn't specified")
			} else {
				scale := prof.GPAScale
				if scale == 0 {
					scale = co.GPAScale
				}
				tol := 0.3
				if scale > 0 && scale <= 5 {
					tol = 0.15
				}
				diff := prof.GPA - co.GPA
				r := dimMet
				if diff < 0 {
					if diff >= -tol {
						r = dimBorderline
					} else {
						r = dimBelow
					}
				}
				label := "GPA"
				if scale > 0 {
					label = "GPA (/" + formatScore(scale) + ")"
				}
				checks = append(checks, dimCheck{label, formatScore(prof.GPA) + " vs required " + formatScore(co.GPA), r})
			}
		} else if prof.GPA == 0 && co.GPA > 0 {
			unknownNotes = append(unknownNotes, "GPA not provided")
		}

		if len(checks) == 0 {
			row.Status = EligibilityUnknown
			note := "Your profile doesn't include the scores this university asks for"
			if len(unknownNotes) > 0 {
				note += " (" + strings.Join(unknownNotes, "; ") + ")"
			}
			row.Note = note + "; check the official admissions page. " + eligibilityQSDisclaimer
			rows = append(rows, row)
			continue
		}

		meets := make([]string, 0, len(checks))
		borders := make([]string, 0, len(checks))
		belows := make([]string, 0, len(checks))
		for _, ch := range checks {
			switch ch.result {
			case dimMet:
				meets = append(meets, ch.label+": "+ch.detail)
			case dimBorderline:
				borders = append(borders, ch.label+": "+ch.detail)
			case dimBelow:
				belows = append(belows, ch.label+": "+ch.detail)
			}
		}
		switch {
		case len(belows) > 0:
			row.Status = EligibilityBelow
			row.Note = "Below the requirement — " + strings.Join(belows, "; ") + "."
			if len(meets) > 0 {
				row.Note += " Meets: " + strings.Join(meets, "; ") + "."
			}
			row.Note += " " + eligibilityQSDisclaimer
		case len(borders) > 0:
			row.Status = EligibilityBorderline
			row.Note = "Close to the requirement — " + strings.Join(borders, "; ") + "."
			if len(meets) > 0 {
				row.Note += " Meets: " + strings.Join(meets, "; ") + "."
			}
			row.Note += " " + eligibilityQSDisclaimer
		default:
			row.Status = EligibilityEligible
			row.Note = "Meets the requirement — " + strings.Join(meets, "; ") + "."
			if len(unknownNotes) > 0 {
				row.Note += " Not provided: " + strings.Join(unknownNotes, "; ") + "."
			}
			row.Note += " Other criteria may apply — check the official admissions page. " + eligibilityQSDisclaimer
		}
		if co.IELTSAmbiguous {
			row.Note += " Some programmes have different English requirements."
		}
		rows = append(rows, row)
	}
	return rows
}

func formatScore(v float64) string {
	if math.Abs(v-math.Round(v)) < 1e-9 {
		return strconv.FormatInt(int64(math.Round(v)), 10)
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}
