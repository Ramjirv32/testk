package collegesvc

import (
	"context"
	"errors"
	"log"
	"strings"
	"time"

	"gobackend/config"
	"gobackend/models"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func GetCollegeFromCache(collegeName string) (*models.CollegeStats, error) {
	var cachedResult models.CollegeStats
	regexPattern := getFlexibleNameRegex(collegeName)
	err := config.CollegeCollection.FindOne(context.TODO(), bson.M{
		"$or": bson.A{
			bson.M{"college_name": bson.M{"$regex": regexPattern, "$options": "i"}},
			bson.M{"search_aliases": bson.M{"$regex": regexPattern, "$options": "i"}},
		},
	}).Decode(&cachedResult)

	if err != nil {
		// Accent/slug variants (e.g. a frontend slug that dropped "Ó") miss
		// the regex above; fall back to slug equality + fuzzy matching.
		doc, rerr := ResolveCollegeDoc(context.TODO(), config.CollegeCollection, "college_name", collegeName, bson.M{})
		if rerr != nil {
			return nil, err
		}
		raw, merr := bson.Marshal(doc)
		if merr != nil {
			return nil, merr
		}
		var fuzzy models.CollegeStats
		if uerr := bson.Unmarshal(raw, &fuzzy); uerr != nil {
			return nil, uerr
		}
		log.Println(" Found in MongoDB cache (fuzzy)")
		return &fuzzy, nil
	}

	log.Println(" Found in MongoDB cache")
	return &cachedResult, nil
}

func GetApprovedCollegeByName(collegeName string) (*models.CollegeStats, error) {
	var college models.CollegeStats
	regexPattern := getFlexibleNameRegex(collegeName)
	err := config.CollegeCollection.FindOne(context.TODO(), bson.M{
		"college_name":    bson.M{"$regex": regexPattern, "$options": "i"},
		"approval_status": "approved",
	}).Decode(&college)

	if err != nil {
		return nil, err
	}

	log.Printf(" Found approved college: %s", collegeName)
	return &college, nil
}

func SaveCollegeToCache(stats *models.CollegeStats) error {
	now := time.Now()
	stats.UpdatedAt = now

	regexPattern := getFlexibleNameRegex(stats.CollegeName)
	filter := bson.M{"$or": bson.A{
		bson.M{"college_name": bson.M{"$regex": regexPattern, "$options": "i"}},
		bson.M{"search_aliases": bson.M{"$regex": regexPattern, "$options": "i"}},
	}}

	// Check if college already exists and get its approval status
	var existing models.CollegeStats
	err := config.CollegeCollection.FindOne(context.TODO(), filter).Decode(&existing)
	if err == nil {
		if existing.ApprovalStatus == "approved" {
			stats.ApprovalStatus = "approved"
		} else {
			stats.ApprovalStatus = "pending"
		}
	} else {
		stats.ApprovalStatus = "pending"
	}

	raw, marshalErr := bson.Marshal(stats)
	if marshalErr != nil {
		log.Printf(" [Phase1-DB] Marshal failed for %s: %v", stats.CollegeName, marshalErr)
		return marshalErr
	}
	var setDoc bson.M
	if unmarshalErr := bson.Unmarshal(raw, &setDoc); unmarshalErr != nil {
		log.Printf(" [Phase1-DB] Unmarshal failed for %s: %v", stats.CollegeName, unmarshalErr)
		return unmarshalErr
	}
	delete(setDoc, "created_at") // handled exclusively by $setOnInsert

	update := bson.M{
		"$set":         setDoc,
		"$setOnInsert": bson.M{"created_at": now},
	}
	opts := options.Update().SetUpsert(true)

	_, err = config.CollegeCollection.UpdateOne(context.TODO(), filter, update, opts)
	if err != nil {
		log.Printf(" [Phase1-DB] Upsert failed for %s: %v", stats.CollegeName, err)
		return err
	}

	log.Printf(" [Phase1-DB] Upserted to MongoDB — %s (status: %s)", stats.CollegeName, stats.ApprovalStatus)
	return nil
}

// ErrCollegeNotFound is returned when a name-keyed write matched no document —
// callers must turn it into a 404 instead of a fake success.
var ErrCollegeNotFound = errors.New("college not found")

func ApproveCollege(collegeName, approvedBy string) error {
	regexPattern := getFlexibleNameRegex(collegeName)
	res, err := config.CollegeCollection.UpdateOne(
		context.TODO(),
		bson.M{"college_name": bson.M{"$regex": regexPattern, "$options": "i"}},
		bson.M{
			"$set": bson.M{
				"approval_status": "approved",
				"approved_at":     time.Now(),
				"approved_by":     approvedBy,
				"updated_at":      time.Now(),
			},
		},
	)

	if err != nil {
		log.Printf("Failed to approve college: %v", err)
		return err
	}
	if res.MatchedCount == 0 {
		return ErrCollegeNotFound
	}

	log.Printf(" College approved: %s by %s", collegeName, approvedBy)
	return nil
}

func RejectCollege(collegeName string) error {
	regexPattern := getFlexibleNameRegex(collegeName)
	res, err := config.CollegeCollection.UpdateOne(
		context.TODO(),
		bson.M{"college_name": bson.M{"$regex": regexPattern, "$options": "i"}},
		bson.M{
			"$set": bson.M{
				"approval_status": "rejected",
				"updated_at":      time.Now(),
			},
		},
	)

	if err != nil {
		log.Printf(" Failed to reject college: %v", err)
		return err
	}
	if res.MatchedCount == 0 {
		return ErrCollegeNotFound
	}

	log.Printf(" College rejected: %s", collegeName)
	return nil
}

func GetPendingColleges() ([]models.CollegeStats, error) {
	cursor, err := config.CollegeCollection.Find(context.TODO(), bson.M{
		"approval_status": "pending",
	}, options.Find().SetProjection(bson.M{
		"college_name": 1, "short_name": 1, "country": 1, "location": 1, "about": 1, "summary": 1,
		"departments": 1, "approval_status": 1, "created_at": 1, "approved_at": 1, "approved_by": 1,
		"institution_type": 1, "established": 1, "website": 1, "international_students": 1,
		"faculty_staff": 1, "global_ranking_legacy": 1, "global_ranking": 1,
		"ug_programs": 1, "pg_programs": 1, "phd_programs": 1, "fees": 1,
		"student_gender_ratio": 1, "student_statistics": 1, "scholarships_detail": 1,
	}))
	if err != nil {
		return nil, err
	}
	defer cursor.Close(context.TODO())

	colleges := make([]models.CollegeStats, 0)
	if err := cursor.All(context.TODO(), &colleges); err != nil {
		return nil, err
	}

	return colleges, nil
}

// CountApprovedColleges is the cheap count used by dashboard/websocket stats.
func CountApprovedColleges() (int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return config.CollegeCollection.CountDocuments(ctx, bson.M{"approval_status": "approved"})
}

// GetAllColleges returns a light summary list (name/country/type + a fixed
// 12/12 section counters) for pickers and the recent-colleges grid. Returning
// the full documents would be hundreds of megabytes once the rich 2027
// sections are stored in files[].
func allCollegesPipeline(skip, limit int64) mongo.Pipeline {
	pipeline := mongo.Pipeline{
		{{Key: "$match", Value: bson.M{"approval_status": "approved"}}},
		{{Key: "$project", Value: bson.M{
			"college_name":     1,
			"country":          1,
			"institution_type": 1,
			"established":      1,
			"approval_status":  1,
			"short_name":       1,
			"total_files":      bson.M{"$literal": 12},
			"files_completed": bson.M{"$min": bson.A{
				12,
				bson.M{"$size": bson.M{"$objectToArray": bson.M{"$ifNull": bson.A{"$files", bson.M{}}}}},
			}},
		}}},
		{{Key: "$sort", Value: bson.M{"college_name": 1}}},
	}
	if skip > 0 {
		pipeline = append(pipeline, bson.D{{Key: "$skip", Value: skip}})
	}
	if limit > 0 {
		pipeline = append(pipeline, bson.D{{Key: "$limit", Value: limit}})
	}
	return pipeline
}

func GetAllColleges() ([]models.CollegeStats, error) {
	cursor, err := config.CollegeCollection.Aggregate(context.TODO(), allCollegesPipeline(0, 0))
	if err != nil {
		return nil, err
	}
	defer cursor.Close(context.TODO())
	var colleges []models.CollegeStats
	if err := cursor.All(context.TODO(), &colleges); err != nil {
		return nil, err
	}
	return colleges, nil
}

// GetAllCollegesPage returns one page plus the approved total. Callers opt in
// with page/limit; the unpaged GetAllColleges contract is kept for the sidebar
// counts and pickers that still request the full list.
func GetAllCollegesPage(page, limit int) ([]models.CollegeStats, int64, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 50
	}
	if limit > 500 {
		limit = 500
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	total, err := config.CollegeCollection.CountDocuments(ctx, bson.M{"approval_status": "approved"})
	if err != nil {
		return nil, 0, err
	}
	cursor, err := config.CollegeCollection.Aggregate(ctx, allCollegesPipeline(int64((page-1)*limit), int64(limit)))
	if err != nil {
		return nil, 0, err
	}
	defer cursor.Close(ctx)
	colleges := make([]models.CollegeStats, 0, limit)
	if err := cursor.All(ctx, &colleges); err != nil {
		return nil, 0, err
	}
	return colleges, total, nil
}

func GetDistinctCountries() ([]interface{}, error) {
	countries, err := config.CollegeCollection.Distinct(context.TODO(), "country", bson.M{
		"approval_status": "approved",
	})
	if err != nil {
		return nil, err
	}

	// Canonicalize so stored variants (INDIA/India, Hong Kong SAR/Hong Kong,
	// UAE/United Arab Emirates, United States of America, ...) collapse into
	// one dropdown entry, and placeholder values ("Unverified") never appear.
	seen := map[string]bool{}
	result := make([]interface{}, 0, len(countries))
	for _, c := range countries {
		s, ok := c.(string)
		if !ok {
			continue
		}
		canon := canonicalCountry(s)
		if isUnknownCountry(canon) || seen[canon] {
			continue
		}
		seen[canon] = true
		result = append(result, canon)
	}
	return result, nil
}

func GetCollegesByCountry(country string) ([]models.CollegeStats, error) {
	cursor, err := config.CollegeCollection.Find(context.TODO(), bson.M{
		"country":         bson.M{"$regex": countryMatchRegex(country), "$options": "i"},
		"approval_status": bson.M{"$in": []interface{}{"approved", "pending"}},
	})
	if err != nil {
		log.Printf(" Error fetching colleges for %s: %v", country, err)
		return nil, err
	}
	defer cursor.Close(context.TODO())

	var colleges []models.CollegeStats
	for cursor.Next(context.TODO()) {
		var college models.CollegeStats
		if err := cursor.Decode(&college); err == nil {
			colleges = append(colleges, college)
		}
	}

	log.Printf(" Found %d approved colleges in %s", len(colleges), country)
	return colleges, nil
}

func UpdateCollege(college *models.CollegeStats) error {
	updateDoc := bson.M{
		"updated_at": time.Now(),
	}
	if college.CollegeName != "" {
		updateDoc["college_name"] = college.CollegeName
	}
	if college.Country != "" {
		updateDoc["country"] = canonicalCountry(college.Country)
	}
	if college.Location != "" {
		updateDoc["location"] = college.Location
	}
	if college.About != "" {
		updateDoc["about"] = college.About
	}
	// approval_status is deliberately NOT writable through this path — it is
	// owned by the approve/reject endpoints. The admin edit form used to echo it
	// back and silently flip moderation state on any edit.
	if college.Summary != "" {
		updateDoc["summary"] = college.Summary
	}
	if college.InstitutionType != "" {
		updateDoc["institution_type"] = college.InstitutionType
	}
	if len(college.Files) > 0 {
		updateDoc["files"] = college.Files
	}
	if len(college.SerperSections) > 0 {
		updateDoc["serper_sections"] = college.SerperSections
	}
	if college.StudentStatistics != nil {
		updateDoc["student_statistics"] = college.StudentStatistics
	}
	if len(college.AdditionalDetails) > 0 {
		updateDoc["additional_details"] = college.AdditionalDetails
	}
	// Fields edited from the Pending Colleges inline editor. The zero checks
	// keep the college-details page (which sends a narrower payload) from
	// wiping these values.
	if len(college.UGPrograms) > 0 {
		updateDoc["ug_programs"] = college.UGPrograms
	}
	if len(college.PGPrograms) > 0 {
		updateDoc["pg_programs"] = college.PGPrograms
	}
	if len(college.PhDPrograms) > 0 {
		updateDoc["phd_programs"] = college.PhDPrograms
	}
	if len(college.Departments) > 0 {
		updateDoc["departments"] = college.Departments
	}
	if len(college.ScholarshipsDetail) > 0 {
		updateDoc["scholarships_detail"] = college.ScholarshipsDetail
	}
	if feesPresent(college.Fees) {
		updateDoc["fees"] = college.Fees
	}
	if globalRankingPresent(college.GlobalRankingObj) {
		updateDoc["global_ranking"] = college.GlobalRankingObj
	}
	if college.LegacyInternationalCount > 0 {
		updateDoc["international_students"] = college.LegacyInternationalCount
	}
	if college.LegacyFacultyCount > 0 {
		updateDoc["faculty_staff"] = college.LegacyFacultyCount
	}
	if college.LegacyGenderRatio.MalePercentage != 0 || college.LegacyGenderRatio.FemalePercentage != 0 {
		updateDoc["student_gender_ratio"] = college.LegacyGenderRatio
	}

	regexPattern := getFlexibleNameRegex(college.CollegeName)
	res, err := config.CollegeCollection.UpdateOne(
		context.TODO(),
		bson.M{"college_name": bson.M{"$regex": regexPattern, "$options": "i"}},
		bson.M{"$set": updateDoc},
	)

	if err != nil {
		log.Printf(" Failed to update college: %v", err)
		return err
	}
	if res.MatchedCount == 0 {
		return ErrCollegeNotFound
	}

	log.Printf(" College updated safely: %s", college.CollegeName)
	return nil
}

func feesPresent(f models.FeesInfo) bool {
	if f.UGYearlyMin != 0 || f.UGYearlyMax != 0 || f.PGYearlyMin != 0 || f.PGYearlyMax != 0 ||
		f.PhDYearlyMin != 0 || f.PhDYearlyMax != 0 || f.HostelPerYear != "" {
		return true
	}
	for _, g := range []models.FeeGroup{f.UG, f.PG, f.PhD} {
		if g.PerYear != nil || g.DomesticPerYear != nil || g.InternationalPerYear != nil ||
			g.TotalCourse != nil || g.Currency != "" || g.Breakdown != nil {
			return true
		}
	}
	return false
}

func globalRankingPresent(g models.GlobalRanking) bool {
	return g.Legacy != "" || g.QSWorld != nil || g.THEWorld != nil ||
		g.USNewsGlobal != nil || g.ARWU != nil || g.Webometrics != nil
}

func DeleteCollege(collegeName string) error {
	regexPattern := getFlexibleNameRegex(collegeName)
	res, err := config.CollegeCollection.DeleteOne(context.TODO(), bson.M{
		"college_name": bson.M{"$regex": regexPattern, "$options": "i"},
	})

	if err != nil {
		log.Printf(" Failed to delete college: %v", err)
		return err
	}
	if res.DeletedCount == 0 {
		return ErrCollegeNotFound
	}

	log.Printf(" College deleted: %s", collegeName)
	return nil
}

// ---------------------------------------------------------------------------
// Compact home-page pie statistics
// ---------------------------------------------------------------------------

// docMap normalises the different shapes the driver produces for embedded
// documents (bson.M / bson.D / map[string]interface{}) into a lookup map.
func docMap(v interface{}) bson.M {
	switch t := v.(type) {
	case bson.M:
		return t
	case map[string]interface{}:
		return bson.M(t)
	case bson.D:
		m := bson.M{}
		for _, e := range t {
			m[e.Key] = e.Value
		}
		return m
	}
	return bson.M{}
}

func asNumber(v interface{}) float64 {
	switch t := v.(type) {
	case int32:
		return float64(t)
	case int64:
		return float64(t)
	case float64:
		return t
	case int:
		return float64(t)
	}
	return 0
}

func firstPositive(values ...float64) float64 {
	for _, v := range values {
		if v > 0 {
			return v
		}
	}
	return 0
}

func mapNumber(m bson.M, keys ...string) float64 {
	for _, k := range keys {
		if n := asNumber(m[k]); n > 0 {
			return n
		}
	}
	return 0
}

// GetCollegePieStatsByCountry returns one compact record per college holding
// only the numbers the home page pie renders. The full documents are far too
// large (and contain bson.D payloads that do not marshal into usable JSON).
func GetCollegePieStatsByCountry(country string) ([]map[string]interface{}, error) {
	cursor, err := config.CollegeCollection.Find(context.TODO(), bson.M{
		"country": bson.M{"$regex": countryMatchRegex(country), "$options": "i"},
		// The home-page pie-chart dropdown only ever lists approved colleges.
		"approval_status": "approved",
	})
	if err != nil {
		log.Printf(" Error fetching colleges for %s: %v", country, err)
		return nil, err
	}
	defer cursor.Close(context.TODO())

	colleges := make([]map[string]interface{}, 0)
	for cursor.Next(context.TODO()) {
		var doc bson.M
		if err := cursor.Decode(&doc); err != nil {
			continue
		}

		name, _ := doc["college_name"].(string)
		if strings.TrimSpace(name) == "" {
			continue
		}

		sd := docMap(doc["student_statistics_detail"])
		fs := docMap(doc["faculty_staff_detail"])
		sh := docMap(doc["student_history"])
		ss := docMap(doc["student_statistics"])
		dem := docMap(docMap(ss["data"])["student_demographics"])

		total := firstPositive(mapNumber(sd, "total_enrollment"), mapNumber(dem, "total_students"))
		ug := firstPositive(mapNumber(sd, "ug_students"), mapNumber(dem, "undergraduate_students"))
		pg := firstPositive(mapNumber(sd, "pg_students"), mapNumber(dem, "postgraduate_students"))
		phd := firstPositive(mapNumber(sd, "phd_students"), mapNumber(dem, "phd_researchers"))
		faculty := mapNumber(fs, "total_faculty")

		// Only a real head-count is usable here: state_diversity.international
		// is sometimes a percentage (e.g. 21.6), which would render as "22
		// international students" and be plainly wrong.
		intl := mapNumber(docMap(sh["international_students"]), "total_count")

		femalePct := firstPositive(
			mapNumber(docMap(sh["student_gender_ratio"]), "female_percentage", "female_percent"),
			mapNumber(docMap(dem["gender_ratio"]), "female_percentage", "female_percent"),
			mapNumber(sd, "female_percent"),
		)
		female := firstPositive(
			mapNumber(docMap(sh["student_gender_ratio"]), "total_female", "female"),
			mapNumber(docMap(dem["gender_ratio"]), "total_female", "female"),
		)
		if female == 0 && femalePct > 0 && total > 0 {
			female = float64(int((femalePct/100)*total + 0.5))
		}

		scholarships := 0
		if arr, ok := doc["scholarships_detail"].(bson.A); ok {
			scholarships = len(arr)
		} else if arr, ok := doc["scholarships"].(bson.A); ok {
			scholarships = len(arr)
		}

		colleges = append(colleges, map[string]interface{}{
			"id":      name,
			"name":    name,
			"country": country,
			"stats": map[string]float64{
				"total_students":         total,
				"ug_students":            ug,
				"pg_students":            pg,
				"phd_students":           phd,
				"faculty":                faculty,
				"international_students": intl,
				"female_students":        female,
				"scholarships":           float64(scholarships),
			},
		})
	}

	log.Printf(" Found %d approved colleges in %s", len(colleges), country)
	return colleges, nil
}
