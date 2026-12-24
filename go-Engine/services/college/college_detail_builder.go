package collegesvc

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"go.mongodb.org/mongo-driver/bson"
)

// countryOverrides maps folder-style names to display names.
var countryOverrides = map[string]string{
	"United_Kingdom": "United Kingdom", "United_States": "United States",
	"USA": "United States", "South_Korea": "South Korea", "New_Zealand": "New Zealand",
	"Czech_Republic": "Czech Republic", "Czechia": "Czech Republic",
	"Hong_Kong": "Hong Kong", "South_Africa": "South Africa",
	"United_Arab_Emirates": "United Arab Emirates", "Saudi_Arabia": "Saudi Arabia",
	"Sri_Lanka": "Sri Lanka", "Bosnia_and_Herzegovina": "Bosnia and Herzegovina",
	"Dominican_Republic": "Dominican Republic", "North_Macedonia": "North Macedonia",
	"Northern_Cyprus": "Northern Cyprus", "Trinidad_and_Tobago": "Trinidad and Tobago",
}

// BuildCollegeDetail turns the 12 scraped section documents into the public
// college_details projection. Identity/approval fields are set by the caller.
func BuildCollegeDetail(files map[string]interface{}, name, country string) bson.M {
	overview := nested(files, "overview.json", "overview")
	rankings := nested(files, "rankings.json", "rankings")
	if rankings == nil {
		rankings = nested(files, "ranking.json", "rankings")
	}
	placements := detailSectionBody(files, "placements.json", "placements")
	if placements == nil {
		placements = nested(files, "placements_statistics.json", "placements")
	}
	fees := nested(files, "fees.json", "fees")
	campus := nested(files, "campus.json", "campus")
	if campus == nil {
		campus = nested(files, "infrastructure_accommodations.json", "campus")
	}
	_ = name
	_ = country

	doc := bson.M{}
	if overview != nil {
		doc["location"] = str(overview["location"])
		doc["about"] = firstNonEmpty(str(overview["about"]), str(overview["summary"]))
		doc["summary"] = firstNonEmpty(str(overview["summary"]), str(overview["about"]))
		doc["established"] = toInt(overview["established"])
		doc["institution_type"] = str(overview["institution_type"])
		doc["website"] = str(overview["website"])
		doc["campus_area"] = str(overview["campus_area"])
		doc["recognition"] = toText(overview["recognition"])
		doc["accreditations"] = sanitizeAccreditations(overview["accreditations"])
		doc["affiliations"] = toStringList(overview["affiliations"])
		doc["contact_info"] = sanitizeContact(overview["contact_info"])
		doc["faculty_staff_detail"] = sanitizeFaculty(overview["faculty_staff_detail"])
		doc["infrastructure"] = sanitizeInfra(firstNonNil(overview["infrastructure"], mapGet(campus, "academic_and_labs")))
		doc["hostel_details"] = firstNonNil(overview["hostel_details"], mapGet(campus, "hostels_and_accommodation"))
		doc["library_details"] = firstNonNil(overview["library_details"], mapGet(campus, "digital_library"))
		doc["transport_details"] = firstNonNil(overview["transport_details"], mapGet(campus, "transport_and_connectivity"))
	}
	doc["campus"] = campus

	if rankings != nil {
		rk := bson.M{}
		for k, v := range rankings {
			rk[k] = v
		}
		qs := firstNonNil(rankings["qs_world_rank"], rankings["qs_world"])
		the := firstNonNil(rankings["the_world_rank"], rankings["the_world"])
		nirf := firstNonNil(rankings["nirf_rank_or_band"], rankings["nirf_rank"], rankings["nirf_2025"])
		rk["qs_world"] = qs
		rk["qs_world_rank"] = qs
		rk["the_world"] = the
		rk["the_world_rank"] = the
		rk["qs_asia"] = firstNonNil(rankings["qs_asia_rank"], rankings["qs_asia"])
		rk["qs_asia_rank"] = rk["qs_asia"]
		rk["nirf_2025"] = nirf
		rk["nirf_rank"] = firstNonNil(rankings["nirf_rank"], nirf)
		rk["nirf_rank_or_band"] = nirf
		// Prefer the newest edition in five_year_ranking_path over stale
		// top-level rank fields.
		path := asList(rankings["five_year_ranking_path"])
		pathYear := 0
		for _, row := range path {
			if m, ok := row.(map[string]interface{}); ok {
				if y := toInt(m["year"]); y > pathYear {
					pathYear = y
				}
			}
		}
		if pathYear > 0 && pathYear >= toInt(rankings["latest_year"]) {
			if v := latestRankByBody(path, "qs"); v != nil {
				rk["qs_world_rank"] = v
				rk["qs_world"] = v
			}
			if v := latestRankByBody(path, "times higher", "the"); v != nil {
				rk["the_world_rank"] = v
				rk["the_world"] = v
			}
			if v := latestRankByBody(path, "us news", "u.s. news"); v != nil {
				rk["us_news_global"] = v
			}
			// NIRF lives only in the path for many colleges (top-level fields
			// are null); without this the frontend headline falls back to the
			// newest path entry overall — a THE band mislabeled as NIRF.
			if v := latestRankByBody(path, "nirf"); v != nil {
				rk["nirf_rank_or_band"] = v
				rk["nirf_rank"] = v
			}
			rk["latest_year"] = pathYear
		}
		rk["ranking_summary"] = str(rankings["ranking_summary"])
		doc["rankings"] = rk
		doc["rankings_history"] = sanitizeRankingHistory(rankings["five_year_ranking_path"])
		// The admin pending card and several list views read the compact
		// global_ranking object; populate it from the same section so a scraped
		// college never shows "N/A" next to its real QS/The rank.
		doc["global_ranking"] = bson.M{
			"qs_world":       firstNonNil(rk["qs_world_rank"], rankings["qs_world_rank"], rankings["qs_world"]),
			"the_world":      firstNonNil(rk["the_world_rank"], rankings["the_world_rank"], rankings["the_world"]),
			"us_news_global": firstNonNil(rk["us_news_global"], rankings["us_news_global"], rankings["us_news"]),
			"arwu":           rankings["arwu"],
			"webometrics":    rankings["webometrics"],
		}
	}

	if placements != nil {
		placements = enrichPlacements(placements)
		for _, key := range []string{
			"placement_statistics_3year", "employment_statistics_3year",
			"salary_comparison", "multi_year_history", "gender_based_placements",
			"sector_breakdown", "career_destinations", "branch_or_program_breakdown",
		} {
			if rows := asList(placements[key]); len(rows) > 1 {
				placements[key] = sortRowsByYearDesc(rows)
			}
		}
		doc["placements"] = placements
		doc["placement_comparison_last_3_years"] = firstNonNil(placements["salary_comparison"], placements["placement_comparison_last_3_years"], []interface{}{})
		doc["gender_based_placement_last_3_years"] = firstNonNil(placements["gender_based_placements"], []interface{}{})
		doc["sector_wise_placement_last_3_years"] = firstNonNil(placements["sector_breakdown"], []interface{}{})
		doc["top_recruiters"] = toStringList(firstNonNil(placements["top_recruiters"], placements["top_employers"]))
		doc["placement_highlights"] = firstNonNil(placements["highlights_summary"], "")
	}

	if fees != nil {
		doc["fees"] = sanitizeFees(fees)
		doc["fees_by_year"] = sanitizeFeesByYear(fileValue(files, "fees.json", "fees_by_year"))
		doc["hostel_per_year"] = toText(firstNonNil(fileValue(files, "fees.json", "hostel_per_year"), fees["hostel_per_year"]))
	}

	if st := nestedFile(files, "student_statistics.json", "student_statistics"); st != nil {
		doc["student_statistics_detail"] = sanitizeStudentStats(st)
		doc["student_statistics"] = st
	}

	doc["departments"] = departmentNames(files)
	doc["scholarships_detail"] = sanitizeScholarships(files)
	doc["ug_programs"] = courseNames(files, "ug.json", "courses")
	doc["pg_programs"] = courseNames(files, "pg.json", "courses")
	doc["phd_programs"] = phdNames(files)
	doc["ug_courses_detail"] = courses(files, "ug.json", "courses")
	doc["pg_courses_detail"] = courses(files, "pg.json", "courses")
	doc["phd_courses_detail"] = courses(files, "phd.json", "programs")
	doc["admissions"] = detailSectionBody(files, "admissions.json", "admissions")
	doc["departments_detail"] = fileValue(files, "departments.json", "organization")
	doc["scholarships_all"] = fileValue(files, "scholarships.json", "scholarships")
	doc["government_scholarships"] = fileValue(files, "scholarships.json", "government_scholarships")

	return doc
}

func nested(files map[string]interface{}, file, key string) map[string]interface{} {
	return nestedFile(files, file, key)
}

func nestedFile(files map[string]interface{}, file, key string) map[string]interface{} {
	m, ok := files[file].(map[string]interface{})
	if !ok {
		return nil
	}
	if v, ok := m[key].(map[string]interface{}); ok {
		return v
	}
	return m
}

// importRootMetaKeys are document-level fields that must not be folded into a
// section body.
var importRootMetaKeys = map[string]bool{
	"college_name": true, "country": true, "university": true, "updated_for_year": true,
	"verification_date": true, "data_sources": true, "sources": true, "total": true,
	"total_courses": true, "total_programs": true, "total_scholarships": true,
	"data_as_of": true, "conflicts": true, "notes": true, "schema": true, "focus": true,
	"iso_alpha_2": true, "iso_alpha_3": true, "short_name": true, "fees_note": true,
}

// sectionBody returns a section's body whether the export uses a canonical
// envelope, is completely flat, or is a partial envelope with flat siblings
// left at the document root. Nothing is discarded.
func detailSectionBody(files map[string]interface{}, file, envelope string) map[string]interface{} {
	m, ok := files[file].(map[string]interface{})
	if !ok {
		return nil
	}
	out := map[string]interface{}{}
	if inner, ok := m[envelope].(map[string]interface{}); ok {
		for k, v := range inner {
			out[k] = v
		}
	}
	for k, v := range m {
		if k == envelope || importRootMetaKeys[k] {
			continue
		}
		if _, exists := out[k]; !exists {
			out[k] = v
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func fileValue(files map[string]interface{}, file, key string) interface{} {
	m, ok := files[file].(map[string]interface{})
	if !ok {
		return nil
	}
	return m[key]
}

func fileStr(files map[string]interface{}, file, key string) string {
	return str(fileValue(files, file, key))
}

func mapGet(m map[string]interface{}, key string) interface{} {
	if m == nil {
		return nil
	}
	return m[key]
}

func str(v interface{}) string {
	if s, ok := v.(string); ok {
		return strings.TrimSpace(s)
	}
	return ""
}

func firstString(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func firstNonNil(vals ...interface{}) interface{} {
	for _, v := range vals {
		if v != nil {
			if s, ok := v.(string); ok && strings.TrimSpace(s) == "" {
				continue
			}
			return v
		}
	}
	return nil
}

func prettyName(folder string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(folder, "_", " ")), " ")
}

var slugRe = regexp.MustCompile(`-+`)

func slugify(s string) string {
	s = norm.NFD.String(strings.ToLower(strings.TrimSpace(s)))
	var b strings.Builder
	for _, r := range s {
		switch {
		case unicode.Is(unicode.Mn, r):
			continue
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	return strings.Trim(slugRe.ReplaceAllString(b.String(), "-"), "-")
}

// uniqueImportSlug suffixes base with -2, -3, ... until it is free.
func courseNames(files map[string]interface{}, file, key string) []string {
	list := asList(fileValue(files, file, key))
	out := make([]string, 0, len(list))
	for _, c := range list {
		if name := courseName(c); name != "" {
			out = append(out, name)
		}
	}
	return out
}

func phdNames(files map[string]interface{}) []string {
	return courseNames(files, "phd.json", "programs")
}

func courseName(c interface{}) string {
	switch v := c.(type) {
	case string:
		return strings.TrimSpace(v)
	case []interface{}:
		if len(v) > 0 {
			return str(v[0])
		}
	case map[string]interface{}:
		return firstString(str(v["course_name"]), str(v["title"]), str(v["name"]))
	}
	return ""
}

func courses(files map[string]interface{}, file, key string) []interface{} {
	return asList(fileValue(files, file, key))
}

func departmentNames(files map[string]interface{}) []string {
	out := []string{}
	if list := asList(fileValue(files, "departments.json", "departments")); len(list) > 0 {
		for _, d := range list {
			if m, ok := d.(map[string]interface{}); ok {
				if n := str(m["name"]); n != "" {
					out = append(out, n)
				}
			} else if s := str(d); s != "" {
				out = append(out, s)
			}
		}
		return out
	}
	for _, row := range asList(fileValue(files, "departments.json", "organization")) {
		arr, ok := row.([]interface{})
		if !ok || len(arr) == 0 {
			continue
		}
		if n := str(arr[0]); n != "" {
			out = append(out, n)
		}
	}
	return out
}

func asList(v interface{}) []interface{} {
	if v == nil {
		return nil
	}
	if l, ok := v.([]interface{}); ok {
		return l
	}
	return nil
}

// ---------------------------------------------------------------------------
// Sanitizers: the data folders use a richer extraction format than the typed
// models.CollegeStats struct. These helpers keep the typed projection
// decodable while the untouched source stays in files[...].
// ---------------------------------------------------------------------------

func toText(v interface{}) string {
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x)
	case []interface{}:
		parts := make([]string, 0, len(x))
		for _, p := range x {
			if s, ok := p.(string); ok && strings.TrimSpace(s) != "" {
				parts = append(parts, strings.TrimSpace(s))
			}
		}
		return strings.Join(parts, "; ")
	case map[string]interface{}:
		if s := str(x["name"]); s != "" {
			return s
		}
		b, _ := json.Marshal(x)
		return string(b)
	default:
		return ""
	}
}

func toInt(v interface{}) int {
	switch x := v.(type) {
	case int:
		return x
	case int32:
		return int(x)
	case int64:
		return int(x)
	case float64:
		return int(x)
	case string:
		var n int
		_, _ = fmt.Sscanf(strings.TrimSpace(x), "%d", &n)
		return n
	default:
		return 0
	}
}

func toFloat(v interface{}) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case int:
		return float64(x)
	case int32:
		return float64(x)
	case int64:
		return float64(x)
	case string:
		var n float64
		_, _ = fmt.Sscanf(strings.TrimSpace(x), "%f", &n)
		return n
	default:
		return 0
	}
}

func toStringList(v interface{}) []string {
	out := []string{}
	for _, item := range asList(v) {
		if s := toText(item); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func sanitizeAccreditations(v interface{}) []interface{} {
	out := []interface{}{}
	for _, item := range asList(v) {
		m, ok := item.(map[string]interface{})
		if !ok {
			if s := toText(item); s != "" {
				out = append(out, bson.M{"body": s, "grade": "", "year": 0})
			}
			continue
		}
		out = append(out, bson.M{
			"body":  toText(firstNonNil(m["body"], m["name"], m["authority"])),
			"grade": toText(firstNonNil(m["grade"], m["status"])),
			"year":  toInt(m["year"]),
		})
	}
	return out
}

func sanitizeContact(v interface{}) bson.M {
	m, _ := v.(map[string]interface{})
	out := bson.M{"address": "", "email": "", "phone": "", "website": ""}
	if m == nil {
		return out
	}
	for _, k := range []string{"address", "email", "phone", "website"} {
		out[k] = toText(m[k])
	}
	return out
}

func sanitizeFaculty(v interface{}) bson.M {
	m, _ := v.(map[string]interface{})
	out := bson.M{"total_faculty": 0, "student_faculty_ratio": float64(0), "phd_faculty_percent": float64(0)}
	if m == nil {
		return out
	}
	out["total_faculty"] = toInt(firstNonNil(m["total_faculty"], m["faculty_count"]))
	out["student_faculty_ratio"] = toFloat(m["student_faculty_ratio"])
	out["phd_faculty_percent"] = toFloat(m["phd_faculty_percent"])
	return out
}

func sanitizeInfra(v interface{}) []interface{} {
	out := []interface{}{}
	for _, item := range asList(v) {
		switch x := item.(type) {
		case string:
			out = append(out, bson.M{"facility": x, "details": ""})
		case map[string]interface{}:
			details := toText(firstNonNil(x["details"], x["equipment"], x["description"]))
			out = append(out, bson.M{"facility": toText(firstNonNil(x["name"], x["facility"], x["department"])), "details": details})
		}
	}
	return out
}

func sanitizeFees(fees map[string]interface{}) bson.M {
	out := bson.M{}
	for _, level := range []string{"UG", "PG", "PhD"} {
		g, _ := fees[level].(map[string]interface{})
		out[level] = sanitizeFeeGroup(g)
	}
	out["hostel_per_year"] = toText(fees["hostel_per_year"])
	out["ug_yearly_min"] = toInt(fees["ug_yearly_min"])
	out["ug_yearly_max"] = toInt(fees["ug_yearly_max"])
	out["pg_yearly_min"] = toInt(fees["pg_yearly_min"])
	out["pg_yearly_max"] = toInt(fees["pg_yearly_max"])
	out["phd_yearly_min"] = toInt(fees["phd_yearly_min"])
	out["phd_yearly_max"] = toInt(fees["phd_yearly_max"])
	return out
}

func sanitizeFeeGroup(g map[string]interface{}) bson.M {
	out := bson.M{"per_year": "", "total_course": "", "currency": "", "breakdown": []interface{}{}}
	if g == nil {
		return out
	}
	out["per_year"] = toText(firstNonNil(g["per_year"], g["per_year_local"]))
	out["domestic_per_year"] = toText(firstNonNil(g["domestic_per_year"], g["per_year_local"]))
	out["international_per_year"] = toText(g["international_per_year"])
	out["total_course"] = toText(g["total_course"])
	out["currency"] = toText(g["currency"])
	out["breakdown"] = firstNonNil(g["breakdown"], []interface{}{})
	return out
}

func sanitizeFeesByYear(v interface{}) []interface{} {
	out := []interface{}{}
	for _, item := range asList(v) {
		m, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		row := bson.M{}
		for k, val := range m {
			if k == "year" {
				if sv, ok := val.(string); ok && strings.TrimSpace(sv) != "" {
					row["year"] = strings.TrimSpace(sv)
				} else if n := toInt(val); n > 0 {
					row["year"] = fmt.Sprintf("%d", n)
				}
				continue
			}
			row[k] = val
		}
		out = append(out, row)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return toInt(out[i].(bson.M)["year"]) > toInt(out[j].(bson.M)["year"])
	})
	return out
}

func sanitizeStudentStats(v interface{}) bson.M {
	section, _ := v.(map[string]interface{})
	data, _ := section["data"].(map[string]interface{})
	demo, _ := data["student_demographics"].(map[string]interface{})
	if demo == nil {
		demo, _ = section["student_demographics"].(map[string]interface{})
	}
	if demo == nil {
		demo = section
	}
	out := bson.M{
		"total_enrollment": 0, "ug_students": 0, "pg_students": 0, "phd_students": 0,
		"annual_intake": 0, "male_percent": float64(0), "female_percent": float64(0),
		"total_ug_courses": 0, "total_pg_courses": 0, "total_phd_courses": 0,
	}
	if demo == nil {
		return out
	}

	currentYear := toInt(firstNonNil(data["data_year"], data["latest_year"], section["data_year"], section["latest_year"], demo["year"]))
	if latest := latestYearRow(demo["demographics_history_3yr"]); latest != nil {
		latestYear := toInt(firstNonNil(latest["year"], latest["academic_year"]))
		if currentYear == 0 || latestYear > currentYear {
			merged := make(map[string]interface{}, len(demo)+len(latest))
			for k, val := range demo {
				merged[k] = val
			}
			for k, val := range latest {
				if val != nil {
					merged[k] = val
				}
			}
			demo = merged
			currentYear = latestYear
		}
	}

	out["total_enrollment"] = toInt(firstNonNil(demo["total_students"], demo["total_enrollment"]))
	out["ug_students"] = toInt(demo["undergraduate_students"])
	out["pg_students"] = toInt(demo["postgraduate_students"])
	out["phd_students"] = toInt(firstNonNil(demo["phd_researchers"], demo["phd_students"]))
	if gr, ok := demo["gender_ratio"].(map[string]interface{}); ok {
		out["male_percent"] = toFloat(gr["male_percent"])
		out["female_percent"] = toFloat(gr["female_percent"])
	}
	if currentYear > 0 {
		out["data_year"] = currentYear
	}
	return out
}

// latestRankByBody returns the newest rank in five_year_ranking_path whose
// ranking_body matches one of the lower-case substrings.
func latestRankByBody(path []interface{}, bodies ...string) interface{} {
	var best interface{}
	bestYear := -1
	for _, row := range path {
		m, ok := row.(map[string]interface{})
		if !ok {
			continue
		}
		body := strings.ToLower(str(m["ranking_body"]))
		match := false
		for _, b := range bodies {
			if strings.Contains(body, strings.ToLower(b)) {
				match = true
				break
			}
		}
		if !match {
			continue
		}
		y := toInt(m["year"])
		if best == nil || y > bestYear {
			best = firstNonNil(m["rank_or_band"], m["rank"])
			bestYear = y
		}
	}
	return best
}

// sortRowsByYearDesc orders history rows newest first so every consumer sees
// the latest available year before older ones.
func sortRowsByYearDesc(rows []interface{}) []interface{} {
	out := append([]interface{}(nil), rows...)
	sort.SliceStable(out, func(i, j int) bool {
		yi, yj := 0, 0
		if m, ok := out[i].(map[string]interface{}); ok {
			yi = toInt(firstNonNil(m["year"], m["academic_year"]))
		}
		if m, ok := out[j].(map[string]interface{}); ok {
			yj = toInt(firstNonNil(m["year"], m["academic_year"]))
		}
		return yi > yj
	})
	return out
}

// latestYearRow picks the row with the highest year/academic_year. The
// course-search merge preserves history, but arrays are not guaranteed sorted.
func latestYearRow(v interface{}) map[string]interface{} {
	var best map[string]interface{}
	bestYear := 0
	for _, item := range asList(v) {
		m, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		y := toInt(firstNonNil(m["year"], m["academic_year"]))
		if best == nil || y >= bestYear {
			best = m
			bestYear = y
		}
	}
	return best
}

func sanitizeScholarships(files map[string]interface{}) []interface{} {
	out := []interface{}{}
	for _, item := range asList(fileValue(files, "scholarships.json", "scholarships")) {
		switch x := item.(type) {
		case []interface{}:
			name := ""
			if len(x) > 0 {
				name = toText(x[0])
			}
			amount := interface{}("")
			if len(x) > 3 {
				amount = toText(x[3])
			}
			eligibility := ""
			if len(x) > 4 {
				eligibility = toText(x[4])
			}
			provider := ""
			if len(x) > 6 {
				provider = toText(x[6])
			}
			if name != "" {
				out = append(out, bson.M{"name": name, "amount": amount, "eligibility": eligibility, "provider": provider})
			}
		case map[string]interface{}:
			name := toText(firstNonNil(x["name"], x["title"], x["scholarship_name"]))
			if name == "" {
				continue
			}
			out = append(out, bson.M{
				"name": name, "amount": firstNonNil(x["amount"], ""),
				"eligibility": toText(x["eligibility"]), "provider": toText(firstNonNil(x["provider"], x["type"])),
			})
		case string:
			if strings.TrimSpace(x) != "" {
				out = append(out, bson.M{"name": x, "amount": "", "eligibility": "", "provider": ""})
			}
		}
	}
	return out
}

func sanitizeRankingHistory(v interface{}) []interface{} {
	out := []interface{}{}
	for _, item := range asList(v) {
		m, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		out = append(out, bson.M{
			"year":         toInt(m["year"]),
			"ranking_body": toText(m["ranking_body"]),
			"category":     toText(m["category"]),
			"rank":         firstNonNil(m["rank_or_band"], m["rank"]),
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		return toInt(out[i].(bson.M)["year"]) > toInt(out[j].(bson.M)["year"])
	})
	return out
}

// enrichPlacements copies the headline KPI fields the college page reads from
// the top level (placement rate, median/average salary) out of the 3-year
// rows, which is where the extraction format stores them.
func enrichPlacements(p map[string]interface{}) map[string]interface{} {
	out := map[string]interface{}{}
	for k, v := range p {
		out[k] = v
	}
	latestRow := func(keys ...string) map[string]interface{} {
		var best map[string]interface{}
		bestYear := -1
		for _, k := range keys {
			for _, item := range asList(p[k]) {
				m, ok := item.(map[string]interface{})
				if !ok {
					continue
				}
				y := toInt(firstNonNil(m["year"], m["academic_year"]))
				if best == nil || y > bestYear {
					best = m
					bestYear = y
				}
			}
		}
		return best
	}
	stat := latestRow("placement_statistics_3year", "employment_statistics_3year")
	if stat != nil {
		if _, ok := out["placement_rate_percent"]; !ok || out["placement_rate_percent"] == nil {
			out["placement_rate_percent"] = firstNonNil(stat["employment_rate_percent"], stat["placement_rate_percent"])
		}
		if _, ok := out["latest_year"]; !ok || out["latest_year"] == nil {
			out["latest_year"] = stat["year"]
		}
	}
	sal := latestRow("salary_comparison", "placement_comparison_last_3_years")
	if sal != nil {
		for _, k := range []string{"median_package", "average_package", "highest_package"} {
			if v, ok := out[k]; !ok || v == nil || v == "" {
				if sv, exists := sal[k]; exists && sv != nil {
					out[k] = sv
				}
			}
		}
		if _, ok := out["package_currency"]; !ok || out["package_currency"] == "" {
			out["package_currency"] = toText(firstNonNil(sal["package_currency"], p["salary_currency"]))
		}
	}
	if _, ok := out["package_currency"]; !ok || out["package_currency"] == "" {
		out["package_currency"] = toText(p["salary_currency"])
	}
	if _, ok := out["total_students_placed"]; !ok || out["total_students_placed"] == nil {
		out["total_students_placed"] = firstNonNil(p["total_students_placed"], p["students_placed"])
	}
	if _, ok := out["total_companies_visited"]; !ok || out["total_companies_visited"] == nil {
		out["total_companies_visited"] = firstNonNil(p["total_companies_visited"], p["companies_visited"])
	}
	return out
}
