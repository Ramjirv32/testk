// Command importcolleges loads the 2027 section folders (one folder per
// college, each with overview/rankings/ug/pg/phd/admissions/departments/fees/
// placements/scholarships/campus/student_statistics JSON files) into the
// college_details collection in the shape the Next.js college pages expect.
//
// Usage:
//
//	go run ./cmd/importcolleges -dir /path/to/data/2027 -flush
//	go run ./cmd/importcolleges -dir /path/to/data/2027 -limit 10 -dry
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode"

	"gobackend/config"

	"github.com/joho/godotenv"
	"golang.org/x/text/unicode/norm"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type folder struct {
	country string
	name    string
	path    string
}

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

func main() {
	dir := flag.String("dir", "", "root folder containing <Country>/<College>/*.json")
	flush := flag.Bool("flush", false, "delete every existing college_details document first")
	limit := flag.Int("limit", 0, "import at most N colleges (0 = all)")
	dry := flag.Bool("dry", false, "parse and report without writing")
	completeOnly := flag.Bool("complete-only", false, "only import folders containing all 12 section JSON files")
	flag.Parse()

	if *dir == "" {
		log.Fatal("-dir is required")
	}
	_ = godotenv.Load()
	if err := config.ConnectDatabase(); err != nil {
		log.Fatal(err)
	}
	defer config.DisconnectDatabase()

	folders, err := discover(*dir, *completeOnly)
	if err != nil {
		log.Fatal(err)
	}
	if *limit > 0 && len(folders) > *limit {
		folders = folders[:*limit]
	}
	log.Printf("discovered %d college folders", len(folders))

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()

	if *flush && !*dry {
		res, err := config.CollegeCollection.DeleteMany(ctx, bson.M{})
		if err != nil {
			log.Fatalf("flush: %v", err)
		}
		log.Printf("flushed %d existing college_details documents", res.DeletedCount)
	}

	_, _ = config.CollegeCollection.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{Key: "college_name", Value: 1}, {Key: "country", Value: 1}},
		Options: options.Index().
			SetUnique(true).
			SetName("uniq_college_name_country").
			SetCollation(&options.Collation{Locale: "en", Strength: 2}),
	})
	_, _ = config.CollegeCollection.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "approval_status", Value: 1}, {Key: "country", Value: 1}},
		Options: options.Index().SetName("college_status_country"),
	})
	_, _ = config.CollegeCollection.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "slug", Value: 1}},
		Options: options.Index().SetUnique(true).SetName("uniq_college_slug"),
	})

	written, skipped := 0, 0
	for i, f := range folders {
		doc, err := buildDoc(f)
		if err != nil {
			skipped++
			log.Printf("skip %s: %v", f.path, err)
			continue
		}
		if *dry {
			written++
			continue
		}
		filter := bson.M{"college_name": doc["college_name"], "country": doc["country"]}
		var existing struct {
			Slug string `bson:"slug"`
		}
		findErr := config.CollegeCollection.FindOne(ctx, filter,
			options.FindOne().
				SetProjection(bson.M{"slug": 1}).
				SetCollation(&options.Collation{Locale: "en", Strength: 2})).Decode(&existing)
		if findErr == nil {
			// Re-import: keep the slug already published (may carry a -2 suffix).
			delete(doc, "slug")
		} else {
			slug, slugErr := uniqueImportSlug(ctx, str(doc["slug"]))
			if slugErr != nil {
				skipped++
				log.Printf("slug %s: %v", f.name, slugErr)
				continue
			}
			doc["slug"] = slug
		}
		_, err = config.CollegeCollection.UpdateOne(ctx,
			filter,
			bson.M{"$set": doc},
			options.Update().
				SetUpsert(true).
				SetCollation(&options.Collation{Locale: "en", Strength: 2}))
		if err != nil {
			skipped++
			log.Printf("write %s: %v", f.name, err)
			continue
		}
		written++
		if (i+1)%100 == 0 {
			log.Printf("progress %d/%d (written %d)", i+1, len(folders), written)
		}
	}
	log.Printf("done: written=%d skipped=%d", written, skipped)
}

func discover(root string, completeOnly bool) ([]folder, error) {
	var out []folder
	countries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	for _, c := range countries {
		if !c.IsDir() {
			continue
		}
		cpath := filepath.Join(root, c.Name())
		colleges, err := os.ReadDir(cpath)
		if err != nil {
			continue
		}
		for _, col := range colleges {
			if !col.IsDir() || strings.Contains(strings.ToLower(col.Name()), ".bak") {
				continue
			}
			p := filepath.Join(cpath, col.Name())
			if completeOnly {
				if !hasAll12Sections(p) {
					continue
				}
			} else if _, err := os.Stat(filepath.Join(p, "overview.json")); err != nil {
				// Some folders only carry courses; still import if any known file exists.
				if !hasAnySection(p) {
					continue
				}
			}
			out = append(out, folder{country: c.Name(), name: col.Name(), path: p})
		}
	}
	return out, nil
}

var required12Sections = []string{
	"overview.json", "rankings.json", "ug.json", "pg.json", "phd.json",
	"admissions.json", "departments.json", "fees.json", "placements.json",
	"scholarships.json", "campus.json", "student_statistics.json",
}

func hasAll12Sections(p string) bool {
	for _, f := range required12Sections {
		if _, err := os.Stat(filepath.Join(p, f)); err != nil {
			return false
		}
	}
	return true
}

func hasAnySection(p string) bool {
	entries, err := os.ReadDir(p)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".json") {
			return true
		}
	}
	return false
}

func readJSON(path string) (map[string]interface{}, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var m map[string]interface{}
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	return m, nil
}

func buildDoc(f folder) (bson.M, error) {
	files := map[string]interface{}{}
	entries, err := os.ReadDir(f.path)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		m, err := readJSON(filepath.Join(f.path, e.Name()))
		if err != nil {
			continue // truncated source files exist; skip just that section
		}
		files[e.Name()] = m
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("no readable JSON sections")
	}

	overview := nested(files, "overview.json", "overview")
	rankings := nested(files, "rankings.json", "rankings")
	if rankings == nil {
		rankings = nested(files, "ranking.json", "rankings")
	}
	placements := sectionBody(files, "placements.json", "placements")
	if placements == nil {
		placements = nested(files, "placements_statistics.json", "placements")
	}
	fees := nested(files, "fees.json", "fees")
	campus := nested(files, "campus.json", "campus")
	if campus == nil {
		campus = nested(files, "infrastructure_accommodations.json", "campus")
	}

	name := firstString(
		fileStr(files, "student_statistics.json", "canonical_name"),
		fileStr(files, "ug.json", "institution_name"),
		fileStr(files, "departments.json", "university"),
		fileStr(files, "overview.json", "college_name"),
		prettyName(f.name),
	)

	country := countryOverrides[f.country]
	if country == "" {
		country = strings.ReplaceAll(f.country, "_", " ")
	}
	if country == "" {
		country = "Global"
	}

	doc := bson.M{
		"college_name":    name,
		"slug":            slugify(name),
		"country":         country,
		"approval_status": "approved",
		"files":           files,
		"created_at":      time.Now().UTC(),
		"updated_at":      time.Now().UTC(),
	}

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
		rk["ranking_summary"] = str(rankings["ranking_summary"])
		doc["rankings"] = rk
		doc["rankings_history"] = sanitizeRankingHistory(rankings["five_year_ranking_path"])
	}

	if placements != nil {
		placements = enrichPlacements(placements)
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
		if data, ok := st["data"].(map[string]interface{}); ok {
			doc["student_statistics_detail"] = sanitizeStudentStats(data["student_demographics"])
		}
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
	doc["admissions"] = sectionBody(files, "admissions.json", "admissions")
	doc["departments_detail"] = fileValue(files, "departments.json", "organization")
	doc["scholarships_all"] = fileValue(files, "scholarships.json", "scholarships")
	doc["government_scholarships"] = fileValue(files, "scholarships.json", "government_scholarships")

	return doc, nil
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
func sectionBody(files map[string]interface{}, file, envelope string) map[string]interface{} {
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

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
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
func uniqueImportSlug(ctx context.Context, base string) (string, error) {
	if strings.TrimSpace(base) == "" {
		base = "university"
	}
	candidate := base
	for i := 2; i < 1000; i++ {
		n, err := config.CollegeCollection.CountDocuments(ctx, bson.M{"slug": candidate})
		if err != nil {
			return "", err
		}
		if n == 0 {
			return candidate, nil
		}
		candidate = fmt.Sprintf("%s-%d", base, i)
	}
	return fmt.Sprintf("%s-%d", base, time.Now().Unix()), nil
}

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
				row["year"] = toText(val)
				continue
			}
			row[k] = val
		}
		out = append(out, row)
	}
	return out
}

func sanitizeStudentStats(v interface{}) bson.M {
	m, _ := v.(map[string]interface{})
	out := bson.M{
		"total_enrollment": 0, "ug_students": 0, "pg_students": 0, "phd_students": 0,
		"annual_intake": 0, "male_percent": float64(0), "female_percent": float64(0),
		"total_ug_courses": 0, "total_pg_courses": 0, "total_phd_courses": 0,
	}
	if m == nil {
		return out
	}
	out["total_enrollment"] = toInt(firstNonNil(m["total_students"], m["total_enrollment"]))
	out["ug_students"] = toInt(m["undergraduate_students"])
	out["pg_students"] = toInt(m["postgraduate_students"])
	out["phd_students"] = toInt(firstNonNil(m["phd_researchers"], m["phd_students"]))
	if gr, ok := m["gender_ratio"].(map[string]interface{}); ok {
		out["male_percent"] = toFloat(gr["male_percent"])
		out["female_percent"] = toFloat(gr["female_percent"])
	}
	return out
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
	firstRow := func(keys ...string) map[string]interface{} {
		for _, k := range keys {
			if rows := asList(p[k]); len(rows) > 0 {
				if m, ok := rows[0].(map[string]interface{}); ok {
					return m
				}
			}
		}
		return nil
	}
	stat := firstRow("placement_statistics_3year", "employment_statistics_3year")
	if stat != nil {
		if _, ok := out["placement_rate_percent"]; !ok || out["placement_rate_percent"] == nil {
			out["placement_rate_percent"] = firstNonNil(stat["employment_rate_percent"], stat["placement_rate_percent"])
		}
		if _, ok := out["latest_year"]; !ok || out["latest_year"] == nil {
			out["latest_year"] = stat["year"]
		}
	}
	sal := firstRow("salary_comparison", "placement_comparison_last_3_years")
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
