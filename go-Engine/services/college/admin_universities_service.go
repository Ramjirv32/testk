package collegesvc

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"

	"gobackend/config"

	"golang.org/x/text/unicode/norm"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

var (
	ErrUniversityNotFound = errors.New("university not found")
	ErrUniversityExists   = errors.New("a university with this name and country already exists")
	ErrUniversityName     = errors.New("university name and country are required")
	ErrUniversityStatus   = errors.New("status must be approved, pending or rejected")
)

var editableUniversityFields = []string{
	"college_name", "short_name", "slug", "country", "institution_type", "established",
	"website", "location", "campus_area", "about", "summary", "recognition",
	"accreditations", "affiliations", "contact_info", "rankings", "rankings_history",
	"fees", "fees_by_year", "placements", "placement_comparison_last_3_years",
	"gender_based_placement_last_3_years", "sector_wise_placement_last_3_years",
	"top_recruiters", "placement_highlights", "scholarships_detail", "scholarships_all",
	"government_scholarships", "departments", "departments_detail", "student_statistics_detail",
	"student_statistics", "ug_programs", "pg_programs", "phd_programs",
	"ug_courses_detail", "pg_courses_detail", "phd_courses_detail", "admissions",
	"infrastructure", "hostel_details", "library_details", "transport_details",
	// approval_status / rejection_reason are intentionally NOT editable here:
	// moderation state is owned by AdminSetUniversityStatus so approved_at /
	// approved_by stay consistent.
	"faculty_staff_detail", "logo", "logo_path",
}

// slugifyUniversity produces an ASCII slug and folds accents (Université ->
// universite) instead of dropping the accented letters.
func slugifyUniversity(s string) string {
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
	return strings.Trim(regexp.MustCompile(`-+`).ReplaceAllString(b.String(), "-"), "-")
}

// uniqueUniversitySlug returns base, base-2, base-3, ... skipping any slug that
// is already used by another document (excludeSlug is the document's own slug).
func uniqueUniversitySlug(ctx context.Context, base, excludeSlug string) (string, error) {
	if strings.TrimSpace(base) == "" {
		base = "university"
	}
	candidate := base
	for i := 2; i < 1000; i++ {
		filter := bson.M{"slug": candidate}
		if excludeSlug != "" {
			filter["slug"] = bson.M{"$in": []string{candidate}, "$ne": excludeSlug}
		}
		n, err := config.CollegeCollection.CountDocuments(ctx, filter)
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

func universityFilter(id string) bson.M {
	or := bson.A{bson.M{"slug": id}}
	if oid, err := primitive.ObjectIDFromHex(id); err == nil {
		or = append(or, bson.M{"_id": oid})
	}
	return bson.M{"$or": or}
}

// AdminListUniversities returns a light page of universities (no files[]).
func AdminListUniversities(query, status, country string, page, limit int) ([]bson.M, int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	filter := bson.M{}
	if status != "" && status != "all" {
		filter["approval_status"] = status
	}
	if country != "" {
		filter["country"] = bson.M{"$regex": "^" + regexp.QuoteMeta(country) + "$", "$options": "i"}
	}
	if term := strings.TrimSpace(query); term != "" {
		rx := bson.M{"$regex": regexp.QuoteMeta(term), "$options": "i"}
		filter["$or"] = []bson.M{
			{"college_name": rx}, {"country": rx}, {"slug": rx},
			{"location": rx}, {"approved_by": rx},
		}
	}
	total, err := config.CollegeCollection.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 20
	}
	// The table only renders these columns; Edit re-fetches the full document
	// by id. An inclusion projection keeps the list small (it used to ship
	// ~480 KB of fees/placements/programme detail for 20 rows).
	projection := bson.M{
		"_id": 1, "college_name": 1, "short_name": 1, "country": 1, "institution_type": 1,
		"established": 1, "approval_status": 1, "website": 1, "location": 1, "slug": 1,
		"logo": 1, "updated_at": 1, "created_at": 1, "approved_at": 1, "approved_by": 1,
	}
	cur, err := config.CollegeCollection.Find(ctx, filter,
		options.Find().SetSort(bson.D{{Key: "updated_at", Value: -1}, {Key: "college_name", Value: 1}}).
			SetSkip(int64((page-1)*limit)).SetLimit(int64(limit)).SetProjection(projection))
	if err != nil {
		return nil, 0, err
	}
	defer cur.Close(ctx)
	rows := make([]bson.M, 0)
	if err := cur.All(ctx, &rows); err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// AdminUniversityCountries returns the distinct countries present in the
// universities collection for the filter dropdown. status may be "" / "all".
func AdminUniversityCountries(status string) ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	filter := bson.M{}
	if status != "" && status != "all" {
		filter["approval_status"] = status
	}
	values, err := config.CollegeCollection.Distinct(ctx, "country", filter)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(values))
	seen := map[string]bool{}
	for _, v := range values {
		if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
			canon := canonicalCountry(s)
			if isUnknownCountry(canon) || seen[canon] {
				continue
			}
			seen[canon] = true
			out = append(out, canon)
		}
	}
	sort.Strings(out)
	return out, nil
}

func AdminGetUniversity(id string) (bson.M, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var doc bson.M
	if err := config.CollegeCollection.FindOne(ctx, universityFilter(id)).Decode(&doc); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, ErrUniversityNotFound
		}
		return nil, err
	}
	return doc, nil
}

func AdminCreateUniversity(payload map[string]interface{}) (bson.M, error) {
	name := strings.TrimSpace(asString(payload["college_name"]))
	country := strings.TrimSpace(asString(payload["country"]))
	if name == "" || country == "" {
		return nil, ErrUniversityName
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	n, err := config.CollegeCollection.CountDocuments(ctx, bson.M{
		"college_name": bson.M{"$regex": "^" + regexp.QuoteMeta(name) + "$", "$options": "i"},
		"country":      bson.M{"$regex": "^" + regexp.QuoteMeta(country) + "$", "$options": "i"},
	})
	if err != nil {
		return nil, err
	}
	if n > 0 {
		return nil, ErrUniversityExists
	}

	doc := bson.M{}
	for _, key := range editableUniversityFields {
		if v, ok := payload[key]; ok {
			doc[key] = v
		}
	}
	doc["college_name"] = name
	doc["country"] = country
	slug, err := uniqueUniversitySlug(ctx, slugifyUniversity(name), "")
	if err != nil {
		return nil, err
	}
	doc["slug"] = slug
	// Manually created records start pending, like every other new college;
	// approval goes through the dedicated status endpoint so the audit fields
	// (approved_at / approved_by) are always written together.
	doc["approval_status"] = "pending"
	doc["created_at"] = time.Now().UTC()
	doc["updated_at"] = time.Now().UTC()
	doc["files"] = bson.M{}

	res, err := config.CollegeCollection.InsertOne(ctx, doc)
	if err != nil {
		return nil, err
	}
	doc["_id"] = res.InsertedID
	return doc, nil
}

func AdminUpdateUniversity(id string, payload map[string]interface{}) (bson.M, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	set := bson.M{}
	for _, key := range editableUniversityFields {
		if v, ok := payload[key]; ok {
			set[key] = v
		}
	}
	if name, ok := set["college_name"]; ok {
		if strings.TrimSpace(asString(name)) == "" {
			delete(set, "college_name")
		} else if _, hasSlug := set["slug"]; !hasSlug {
			var current struct {
				Slug string `bson:"slug"`
			}
			_ = config.CollegeCollection.FindOne(ctx, universityFilter(id)).Decode(&current)
			slug, slugErr := uniqueUniversitySlug(ctx, slugifyUniversity(asString(name)), current.Slug)
			if slugErr != nil {
				return nil, slugErr
			}
			set["slug"] = slug
		}
	}
	set["updated_at"] = time.Now().UTC()

	res, err := config.CollegeCollection.UpdateOne(ctx, universityFilter(id), bson.M{"$set": set})
	if err != nil {
		return nil, err
	}
	if res.MatchedCount == 0 {
		return nil, ErrUniversityNotFound
	}
	return AdminGetUniversity(id)
}

func AdminDeleteUniversity(id string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	res, err := config.CollegeCollection.DeleteOne(ctx, universityFilter(id))
	if err != nil {
		return err
	}
	if res.DeletedCount == 0 {
		return ErrUniversityNotFound
	}
	return nil
}

func AdminSetUniversityStatus(id, status, reason, by string) error {
	switch status {
	case "approved", "pending", "rejected":
	default:
		return ErrUniversityStatus
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	set := bson.M{"approval_status": status, "updated_at": time.Now().UTC()}
	if status == "approved" {
		set["approved_at"] = time.Now().UTC()
		set["approved_by"] = by
	}
	if status == "rejected" {
		set["rejection_reason"] = reason
	}
	update := bson.M{"$set": set}
	// A record that is no longer approved must not keep a stale approval stamp.
	if status != "approved" {
		update["$unset"] = bson.M{"approved_at": "", "approved_by": ""}
	}
	res, err := config.CollegeCollection.UpdateOne(ctx, universityFilter(id), update)
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return ErrUniversityNotFound
	}
	return nil
}

func asString(v interface{}) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}
