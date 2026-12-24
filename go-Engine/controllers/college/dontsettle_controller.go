package college

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"gobackend/config"
	"gobackend/utils"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// DontSettle powers /filter_university — the institute directory with
// discipline/country/degree/type/format filters. The old Laravel app exposed
// this as /api/dontsettle/data with Laravel-style pagination; the shape below
// mirrors it exactly so the existing frontend keeps working unchanged.
//
// Data source: college_details (approved colleges only). Fields that the
// schema does not always carry (university_type, logo, masters_degree) are
// derived or left absent — the UI renders "N/A" for missing values.

const dontSettlePerPage = 12

type dontSettleFilters struct {
	Search          string   `json:"search"`
	Program         string   `json:"program"`
	Disciplines     []string `json:"disciplines"`
	Countries       []string `json:"countries"`
	Formats         []string `json:"formats"`
	Degrees         []string `json:"degrees"`
	UniversityType  []string `json:"universityType"`
	SpecialPrograms []string `json:"specialPrograms"`
	Attendances     []string `json:"attendances"`

	// attendanceCollegeNames is resolved from college_attendances before the
	// match is built; it is not part of the JSON contract.
	attendanceCollegeNames []string
}

// substringRegex builds an case-insensitive substring regex with all input
// metacharacters escaped, so user filter values can never inject regex.
func substringRegex(values []string) string {
	quoted := make([]string, 0, len(values))
	for _, v := range values {
		v = strings.TrimSpace(v)
		if v != "" {
			quoted = append(quoted, regexp.QuoteMeta(v))
		}
	}
	return strings.Join(quoted, "|")
}

func dontSettleMatch(f dontSettleFilters) bson.M {
	match := bson.M{"approval_status": "approved"}
	and := make([]bson.M, 0, 6)

	if f.Search != "" {
		rx := bson.M{"$regex": regexp.QuoteMeta(strings.TrimSpace(f.Search)), "$options": "i"}
		and = append(and, bson.M{"$or": []bson.M{
			{"college_name": rx}, {"location": rx}, {"country": rx},
		}})
	}
	if f.Program != "" {
		rx := bson.M{"$regex": regexp.QuoteMeta(strings.TrimSpace(f.Program)), "$options": "i"}
		and = append(and, bson.M{"$or": []bson.M{
			{"ug_programs": rx}, {"pg_programs": rx}, {"phd_programs": rx},
		}})
	}
	if rx := substringRegex(f.Disciplines); rx != "" {
		pattern := bson.M{"$regex": rx, "$options": "i"}
		and = append(and, bson.M{"$or": []bson.M{
			{"ug_programs": pattern}, {"pg_programs": pattern}, {"phd_programs": pattern},
		}})
	}
	if rx := substringRegex(f.Countries); rx != "" {
		// The "Location" filter in the UI lists countries.
		match["country"] = bson.M{"$regex": "^(?:" + rx + ")$", "$options": "i"}
	}
	if len(f.Degrees) > 0 {
		or := make([]bson.M, 0, len(f.Degrees))
		for _, d := range f.Degrees {
			// "field.0 exists" is the correct non-empty-array test: `$ne: []`
			// also matches documents where the array is missing entirely, and
			// `$size` cannot be negated directly.
			switch strings.ToLower(strings.TrimSpace(d)) {
			case "undergraduate":
				or = append(or, bson.M{"ug_programs.0": bson.M{"$exists": true}})
			case "postgraduate":
				or = append(or, bson.M{"pg_programs.0": bson.M{"$exists": true}})
			case "phd", "doctorate/phd", "doctorate":
				or = append(or, bson.M{"phd_programs.0": bson.M{"$exists": true}})
			}
		}
		if len(or) > 0 {
			and = append(and, bson.M{"$or": or})
		}
	}
	if rx := substringRegex(f.UniversityType); rx != "" {
		// institution_type values in the wild look like "Private University" —
		// substring matching keeps "Private"/"Public" checkboxes meaningful.
		match["institution_type"] = bson.M{"$regex": rx, "$options": "i"}
	}
	if rx := substringRegex(f.Formats); rx != "" {
		pattern := bson.M{"$regex": rx, "$options": "i"}
		and = append(and, bson.M{"$or": []bson.M{
			{"institution_type": pattern}, {"about": pattern}, {"summary": pattern},
		}})
	}
	if f.attendanceCollegeNames != nil {
		if len(f.attendanceCollegeNames) == 0 {
			// A selected attendance type with no mapped colleges must match
			// nothing, not everything.
			and = append(and, bson.M{"college_name": bson.M{"$in": []string{}}})
		} else {
			and = append(and, bson.M{"college_name": bson.M{"$in": f.attendanceCollegeNames}})
		}
	}
	if rx := substringRegex(f.SpecialPrograms); rx != "" {
		pattern := bson.M{"$regex": rx, "$options": "i"}
		and = append(and, bson.M{"$or": []bson.M{
			{"ug_programs": pattern}, {"pg_programs": pattern}, {"phd_programs": pattern}, {"about": pattern},
		}})
	}
	if len(and) > 0 {
		match["$and"] = and
	}
	return match
}

// DontSettleData — GET/POST /api/dontsettle/data?page=N
func DontSettleData(w http.ResponseWriter, r *http.Request) {
	filters := dontSettleFilters{}
	if r.Method == http.MethodPost {
		// Unknown/extra keys are ignored silently — the filter set evolves
		// with the UI and old clients must keep working.
		_ = json.NewDecoder(r.Body).Decode(&filters)
	} else {
		if s := r.URL.Query().Get("search"); s != "" {
			filters.Search = s
		}
		if p := r.URL.Query().Get("program"); p != "" {
			filters.Program = p
		}
	}

	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}

	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()

	if len(filters.Attendances) > 0 {
		filters.attendanceCollegeNames = resolveAttendanceColleges(ctx, filters.Attendances)
	}
	match := dontSettleMatch(filters)
	total, err := config.CollegeCollection.CountDocuments(ctx, match)
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not load universities"})
		return
	}

	lastPage := int((total + dontSettlePerPage - 1) / dontSettlePerPage)
	if lastPage < 1 {
		lastPage = 1
	}
	if page > lastPage {
		page = lastPage
	}

	projection := bson.M{
		"college_name": 1, "country": 1, "location": 1, "institution_type": 1,
		"ug_programs": 1, "pg_programs": 1, "phd_programs": 1,
		"scholarships_detail": 1, "rankings": 1, "about": 1, "summary": 1,
		"global_ranking": 1, "global_ranking_legacy": 1,
	}
	findOpts := options.Find().
		SetSort(bson.D{{Key: "college_name", Value: 1}}).
		SetSkip(int64((page - 1) * dontSettlePerPage)).
		SetLimit(dontSettlePerPage).
		SetProjection(projection)

	cursor, err := config.CollegeCollection.Find(ctx, match, findOpts)
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not load universities"})
		return
	}
	defer cursor.Close(ctx)

	rows := make([]bson.M, 0, dontSettlePerPage)
	if err := cursor.All(ctx, &rows); err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not load universities"})
		return
	}

	items := make([]map[string]interface{}, 0, len(rows))
	for _, row := range rows {
		items = append(items, dontSettleItem(row))
	}

	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{
		"universities": map[string]interface{}{
			"data":         items,
			"current_page": page,
			"last_page":    lastPage,
			"per_page":     dontSettlePerPage,
			"total":        total,
		},
	})
}

// shortRank turns a stored ranking value into the compact form the cards show:
// "=530 (QS World University Rankings 2027)" -> "530", "1401+" -> "1401+",
// "1601-1800th (THE ...)" -> "1601-1800". Empty/unknown values stay "".
func shortRank(v interface{}) string {
	var text string
	switch t := v.(type) {
	case string:
		text = t
	case int32:
		return strconv.Itoa(int(t))
	case int64:
		return strconv.FormatInt(t, 10)
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case bson.M:
		for _, key := range []string{"rank", "world_rank", "qs_world_rank", "value"} {
			if rank := shortRank(t[key]); rank != "" {
				return rank
			}
		}
		return ""
	default:
		return ""
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	if i := strings.Index(text, " ("); i > 0 {
		text = text[:i]
	}
	text = strings.TrimSpace(strings.TrimPrefix(text, "="))
	text = strings.TrimSuffix(text, "th")
	if text == "" {
		return ""
	}
	// Keep only a plausible rank token ("530", "1401+", "1601-1800").
	if !regexp.MustCompile(`^[0-9]+(?:[-+][0-9]*)?$`).MatchString(text) {
		return ""
	}
	return text
}

func dontSettleItem(doc bson.M) map[string]interface{} {
	item := map[string]interface{}{
		"college_name": doc["college_name"],
		"country":      doc["country"],
		"location":     doc["location"],
		"logo":         nil,
	}

	if t, ok := doc["institution_type"].(string); ok && t != "" {
		// "Private University" -> "Private" for the compact card display.
		item["university_type"] = strings.TrimSpace(strings.SplitN(t, " ", 2)[0])
	}

	// The catalogue stores rankings as descriptive strings, e.g.
	// "=530 (QS World University Rankings 2027)". The card only has room for
	// the rank itself, so the leading token is extracted. Keys are checked in
	// order of usefulness; a ranking that does not exist stays absent (N/A).
	if rankings, ok := doc["rankings"].(bson.M); ok {
		for _, key := range []string{
			"qs_world_rank", "qs_world_ranking", "qs_world", "qs_ranking",
			"the_world_rank", "world_ranking", "us_news_global_rank", "global_ranking",
		} {
			if rank := shortRank(rankings[key]); rank != "" {
				item["global_ranking"] = rank
				break
			}
		}
	}
	if item["global_ranking"] == nil {
		item["global_ranking"] = shortRank(doc["global_ranking"])
	}
	if item["global_ranking"] == nil {
		item["global_ranking"] = shortRank(doc["global_ranking_legacy"])
	}

	if pg, ok := doc["pg_programs"].(bson.A); ok && len(pg) > 0 {
		item["masters_degree"] = "Available"
	}

	var scholarships []string
	if sd, ok := doc["scholarships_detail"]; ok {
		switch v := sd.(type) {
		case bson.A:
			for _, s := range v {
				switch sv := s.(type) {
				case string:
					scholarships = append(scholarships, sv)
				case bson.M:
					for _, nameKey := range []string{"name", "title", "scholarship"} {
						if n, ok := sv[nameKey].(string); ok && n != "" {
							scholarships = append(scholarships, n)
							break
						}
					}
				}
			}
		case string:
			if v != "" {
				scholarships = []string{v}
			}
		}
	}
	if len(scholarships) > 3 {
		scholarships = scholarships[:3]
	}
	item["scholarships"] = scholarships

	return item
}

// DontSettleCountries — GET /api/dontsettle/countries
func DontSettleCountries(w http.ResponseWriter, r *http.Request) {
	dontSettleDistinctStrings(w, r, "country")
}

// DontSettleLocations — GET /api/dontsettle/locations
func DontSettleLocations(w http.ResponseWriter, r *http.Request) {
	dontSettleDistinctStrings(w, r, "location")
}

func dontSettleDistinctStrings(w http.ResponseWriter, r *http.Request, field string) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	values, err := config.CollegeCollection.Distinct(ctx, field, bson.M{"approval_status": "approved"})
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not load filter options"})
		return
	}
	out := make([]string, 0, len(values))
	for _, v := range values {
		if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
			out = append(out, strings.TrimSpace(s))
		}
	}
	// Distinct has no ordering — sort for a stable UI.
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i]) < strings.ToLower(out[j]) })
	utils.RespondJSON(w, http.StatusOK, out)
}

var errNilCollection = errors.New("disciplines collection unavailable")

// DontSettleDisciplines — GET /api/dontsettle/disciplines
func DontSettleDisciplines(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()

	out := make([]string, 0, 64)
	if config.DisciplinesCollection == nil {
		utils.RespondServiceUnavailable(w, "DontSettleDisciplines", errNilCollection)
		return
	}
	cursor, err := config.DisciplinesCollection.Find(ctx, bson.M{},
		options.Find().SetProjection(bson.M{"discipline_name": 1, "name": 1}).SetSort(bson.D{{Key: "discipline_name", Value: 1}}))
	if err != nil {
		// An empty 200 here is indistinguishable from "no disciplines exist" —
		// the filter UI would silently offer nothing.
		utils.RespondServiceUnavailable(w, "DontSettleDisciplines query", err)
		return
	}
	defer cursor.Close(ctx)
	for cursor.Next(ctx) {
		var row bson.M
		if cursor.Decode(&row) != nil {
			continue
		}
		name, _ := row["discipline_name"].(string)
		if name == "" {
			name, _ = row["name"].(string)
		}
		if name != "" {
			out = append(out, name)
		}
	}
	utils.RespondJSON(w, http.StatusOK, out)
}

// resolveAttendanceColleges maps selected attendance ids to the colleges that
// offer them. Returns an empty (non-nil) slice when nothing is mapped.
func resolveAttendanceColleges(ctx context.Context, attendanceIDs []string) []string {
	names := make([]string, 0)
	cur, err := config.CollegeAttendancesCollection.Find(ctx,
		bson.M{"attendance_ids": bson.M{"$in": attendanceIDs}})
	if err != nil {
		return names
	}
	defer cur.Close(ctx)
	for cur.Next(ctx) {
		var row struct {
			CollegeName string `bson:"college_name"`
		}
		if cur.Decode(&row) == nil && row.CollegeName != "" {
			names = append(names, row.CollegeName)
		}
	}
	return names
}

// ListAttendances — GET /api/attendances (public filter options)
func ListAttendances(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	cur, err := config.AttendancesCollection.Find(ctx, bson.M{"status": "active"},
		options.Find().SetSort(bson.D{{Key: "name", Value: 1}}))
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not load attendance options"})
		return
	}
	defer cur.Close(ctx)
	out := make([]map[string]string, 0)
	for cur.Next(ctx) {
		var row struct {
			ID   string `bson:"_id"`
			Name string `bson:"name"`
		}
		if cur.Decode(&row) == nil {
			out = append(out, map[string]string{"id": row.ID, "name": row.Name})
		}
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"attendances": out})
}
