package collegesvc

import (
	"context"
	"log"
	"regexp"
	"strings"
	"sync"
	"time"

	"gobackend/config"
	"gobackend/models"
	"gobackend/services/ai"
	"gobackend/services/cache"
	"gobackend/services/realtime"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

var (
	CollegeUpdateMutexes = make(map[string]*sync.Mutex)
	GlobalMutex          sync.Mutex
)

func getMutexForCollege(name string) *sync.Mutex {
	GlobalMutex.Lock()
	defer GlobalMutex.Unlock()
	if mu, ok := CollegeUpdateMutexes[name]; ok {
		return mu
	}
	mu := &sync.Mutex{}
	CollegeUpdateMutexes[name] = mu
	return mu
}

func GetFlexibleNameRegex(name string) string {
	// Strip punctuation
	reg := regexp.MustCompile(`[,\(\)\[\]\'\"&]`)
	cleaned := reg.ReplaceAllString(name, "")

	// Treat spaces, hyphens, underscores, and dots as word separators
	r := regexp.MustCompile(`[ \-_\.]+`)
	normalized := r.ReplaceAllString(strings.TrimSpace(cleaned), " ")

	var builder strings.Builder
	builder.WriteString("(?i)^")

	words := strings.Split(normalized, " ")
	for i, word := range words {
		if strings.TrimSpace(word) == "" {
			continue
		}
		if i > 0 {
			builder.WriteString(`[\s\-_.]+`)
		}
		builder.WriteString(regexp.QuoteMeta(word))
	}
	builder.WriteString("$")
	return builder.String()
}

func getFlexibleNameRegex(name string) string {
	return GetFlexibleNameRegex(name)
}

func UpdateSectionAndFileInCacheForPipeline(officialName string, searchQuery string, section string, filename string, pipelineID string, sectionData map[string]interface{}) {
	updateSectionAndFileInCache(officialName, searchQuery, section, filename, pipelineID, sectionData)
}

func updateSectionAndFileInCache(officialName string, searchQuery string, section string, filename string, pipelineID string, sectionData map[string]interface{}) {
	// Per-college mutex prevents two sections from writing simultaneously
	mu := getMutexForCollege(officialName)
	mu.Lock()
	defer mu.Unlock()

	log.Printf(" [Section %s] Persisting Section %s (%s) to MongoDB + Redis for: %s", section, section, filename, officialName)

	// Map raw section JSON → typed CollegeStats fields
	tempStats := ai.MapMapToCollegeStats(sectionData)

	// Build a targeted MongoDB $set — only touch this section's fields and files
	setFields := bson.M{
		"updated_at": time.Now(),
	}

	if section != "" {
		setFields["serper_sections."+section] = sectionData

		switch section {
		case "programs":
			if len(tempStats.UGPrograms) > 0 {
				setFields["ug_programs"] = tempStats.UGPrograms
			}
			if len(tempStats.PGPrograms) > 0 {
				setFields["pg_programs"] = tempStats.PGPrograms
			}
			if len(tempStats.PhDPrograms) > 0 {
				setFields["phd_programs"] = tempStats.PhDPrograms
			}
			if len(tempStats.Departments) > 0 {
				setFields["departments"] = tempStats.Departments
			}

		case "placements":
			setFields["placements"] = tempStats.Placements
			if len(tempStats.PlacementComparison) > 0 {
				setFields["placement_comparison_last_3_years"] = tempStats.PlacementComparison
			}
			if len(tempStats.GenderPlacement) > 0 {
				setFields["gender_based_placement_last_3_years"] = tempStats.GenderPlacement
			}
			if len(tempStats.SectorPlacement) > 0 {
				setFields["sector_wise_placement_last_3_years"] = tempStats.SectorPlacement
			}
			if len(tempStats.TopRecruiters) > 0 {
				setFields["top_recruiters"] = tempStats.TopRecruiters
			}
			if tempStats.PlacementHighlights != "" {
				setFields["placement_highlights"] = tempStats.PlacementHighlights
			}

		case "fees":
			setFields["fees"] = tempStats.Fees
			if len(tempStats.FeesByYear) > 0 {
				setFields["fees_by_year"] = tempStats.FeesByYear
			}
			if tempStats.FeesNote != "" {
				setFields["fees_note"] = tempStats.FeesNote
			}

		case "infrastructure":
			if len(tempStats.Infrastructure) > 0 {
				setFields["infrastructure"] = tempStats.Infrastructure
			}
			setFields["hostel_details"] = tempStats.HostelDetails
			setFields["library_details"] = tempStats.LibraryDetails
			setFields["transport_details"] = tempStats.TransportDetails

		case "scholarships":
			if len(tempStats.ScholarshipsDetail) > 0 {
				setFields["scholarships_detail"] = tempStats.ScholarshipsDetail
			}

		case "ranking":
			setFields["rankings"] = tempStats.Rankings
			if len(tempStats.RankingsHistory) > 0 {
				setFields["rankings_history"] = tempStats.RankingsHistory
			}
			setFields["global_ranking"] = tempStats.GlobalRankingObj

		case "basic_info":
			if tempStats.ShortName != "" {
				setFields["short_name"] = tempStats.ShortName
			}
			if tempStats.Established > 0 {
				setFields["established"] = tempStats.Established
			}
			if tempStats.InstitutionType != "" {
				setFields["institution_type"] = tempStats.InstitutionType
			}
			if tempStats.Country != "" {
				setFields["country"] = tempStats.Country
			}
			if tempStats.Location != "" {
				setFields["location"] = tempStats.Location
			}
			if tempStats.Website != "" {
				setFields["website"] = tempStats.Website
			}
			if tempStats.About != "" {
				setFields["about"] = tempStats.About
			}
			if tempStats.Summary != "" {
				setFields["summary"] = tempStats.Summary
			}
			if tempStats.StudentStatsDetail.TotalEnrollment > 0 || tempStats.StudentStatsDetail.UGStudents > 0 || tempStats.StudentStatsDetail.PGStudents > 0 || tempStats.StudentStatsDetail.PhDStudents > 0 {
				setFields["student_statistics_detail"] = tempStats.StudentStatsDetail
			}
			if tempStats.FacultyStaffDetail.TotalFaculty > 0 || tempStats.FacultyStaffDetail.StudentFacultyRatio > 0 {
				setFields["faculty_staff_detail"] = tempStats.FacultyStaffDetail
			}
			if tempStats.Rankings.QSWorld != nil || tempStats.Rankings.THEWorld != nil || tempStats.Rankings.NIRFRank != nil || tempStats.Rankings.NIRF2025 != nil || tempStats.Rankings.NIRF2024 != nil {
				setFields["rankings"] = tempStats.Rankings
			}
			if len(tempStats.StudentHistory.CountComparison) > 0 || tempStats.StudentHistory.GenderRatio.MalePercent > 0 || tempStats.StudentHistory.International.TotalCount > 0 {
				setFields["student_history"] = tempStats.StudentHistory
			}
			if tempStats.ContactInfo.Email != "" || tempStats.ContactInfo.Phone != "" || tempStats.ContactInfo.Address != "" {
				setFields["contact_info"] = tempStats.ContactInfo
			}
			if len(tempStats.Accreditations) > 0 {
				setFields["accreditations"] = tempStats.Accreditations
			}
			if len(tempStats.Affiliations) > 0 {
				setFields["affiliations"] = tempStats.Affiliations
			}
			if tempStats.Recognition != "" {
				setFields["recognition"] = tempStats.Recognition
			}
			if tempStats.CampusArea != "" {
				setFields["campus_area"] = tempStats.CampusArea
			}
		}
	}

	if filename != "" {
		setFields["files."+filename] = sectionData
	}

	//  MongoDB: targeted $set with Upsert
	regexPattern := getFlexibleNameRegex(officialName)
	filter := bson.M{"college_name": bson.M{"$regex": regexPattern, "$options": "i"}}

	update := bson.M{
		"$set": setFields,
		"$setOnInsert": bson.M{
			"college_name":    officialName,
			"approval_status": "pending",
			"created_at":      time.Now(),
		},
	}

	opts := options.Update().SetUpsert(true)
	res, err := config.CollegeCollection.UpdateOne(
		context.TODO(),
		filter,
		update,
		opts,
	)
	if err != nil {
		log.Printf(" [Section %s] MongoDB update failed for %s: %v", section, officialName, err)
	} else {
		log.Printf(" [Section %s] MongoDB updated (Upsert) — %s (matched:%d modified:%d upsertedID:%v)",
			section, officialName, res.MatchedCount, res.ModifiedCount, res.UpsertedID)
	}

	//  Redis Sync
	var updatedStats models.CollegeStats
	err = config.CollegeCollection.FindOne(context.TODO(), filter).Decode(&updatedStats)
	if err == nil {
		ai.SyncLegacyFields(&updatedStats)

		// Write legacy fields back to MongoDB
		legacySet := bson.M{
			"student_statistics":     updatedStats.StudentStatistics,
			"additional_details":     updatedStats.AdditionalDetailsItems,
			"student_gender_ratio":   updatedStats.LegacyGenderRatio,
			"international_students": updatedStats.LegacyInternationalCount,
			"faculty_staff":          updatedStats.LegacyFacultyCount,
		}
		if _, legErr := config.CollegeCollection.UpdateOne(
			context.TODO(), filter, bson.M{"$set": legacySet},
		); legErr != nil {
			log.Printf(" [Section %s] Legacy fields writeback failed: %v", section, legErr)
		}

		rs := cache.NewRedisService()
		rs.SaveCollegeToRedis(&updatedStats)
		if searchQuery != "" && searchQuery != officialName {
			rs.SaveCollegeToRedisWithKey(searchQuery, &updatedStats)
			ai.SaveToCache(searchQuery, &updatedStats)
		}
		ai.SaveToCache(officialName, &updatedStats)
		log.Printf(" [Section %s] Redis + Local Cache updated for — %s", section, officialName)
	} else {
		log.Printf(" [Section %s] Re-fetch after DB write failed: %v", section, err)
	}

	//  WebSocket broadcast
	broadcastData := map[string]interface{}{
		"section":     section,
		"filename":    filename,
		"pipeline_id": pipelineID,
		"data":        sectionData,
	}
	realtime.BroadcastCollegeScrapingUpdate(officialName, "section_complete", broadcastData)
	if searchQuery != "" && searchQuery != officialName {
		realtime.BroadcastCollegeScrapingUpdate(searchQuery, "section_complete", broadcastData)
	}
	log.Printf(" [Section %s] WebSocket broadcast sent for: %s", section, officialName)
}

// foldSquashName folds accents, lowercases, and keeps only letters/digits so
// accented and ASCII spellings compare equal ("Concepción" -> "concepcion").
func foldSquashName(s string) string {
	folded := strings.ToLower(foldDiacritics(s))
	var b strings.Builder
	for _, r := range folded {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func levenshtein(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur := make([]int, len(rb)+1)
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min3(cur[j-1]+1, prev[j]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(rb)]
}

func min3(a, b, c int) int {
	m := a
	if b < m {
		m = b
	}
	if c < m {
		m = c
	}
	return m
}

func firstFoldedWord(s string) string {
	parts := strings.Fields(foldSquashName(s))
	// foldSquashName removes separators, so re-derive the first word from the
	// folded (but not squashed) string instead.
	_ = parts
	folded := strings.ToLower(foldDiacritics(s))
	fields := strings.FieldsFunc(folded, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	})
	if len(fields) == 0 {
		return ""
	}
	return fields[0]
}

// ResolveCollegeDoc finds a college document by flexible name regex, then by
// folded slug equality, then by a fuzzy squashed-name match (edit distance
// <= 2). This makes legacy broken slugs such as "UNIVERSIDAD-DE-CONCEPCI-N"
// (accent letter dropped by an old frontend slugger) still resolve to
// "Universidad de Concepción". extra carries fixed filters (e.g. approved).
func ResolveCollegeDoc(ctx context.Context, coll *mongo.Collection, nameField, requested string, extra bson.M) (bson.M, error) {
	merge := func(cond bson.M) bson.M {
		out := bson.M{}
		for k, v := range extra {
			out[k] = v
		}
		for k, v := range cond {
			out[k] = v
		}
		return out
	}
	var doc bson.M
	pattern := GetFlexibleNameRegex(requested)
	if err := coll.FindOne(ctx, merge(bson.M{nameField: bson.M{"$regex": pattern, "$options": "i"}})).Decode(&doc); err == nil {
		return doc, nil
	}
	if nameField == "college_name" {
		if err := coll.FindOne(ctx, merge(bson.M{"slug": foldHistorySlug(requested)})).Decode(&doc); err == nil {
			return doc, nil
		}
	}
	squashed := foldSquashName(requested)
	if len(squashed) < 8 {
		return nil, mongo.ErrNoDocuments
	}
	// Narrow candidates with the first one/two folded words: a bare first
	// word like "universidad" matches hundreds of documents and a small
	// natural-order limit can cut off the intended college.
	words := foldedWords(requested)
	if len(words) == 0 || len(words[0]) < 3 {
		return nil, mongo.ErrNoDocuments
	}
	prefix := regexp.QuoteMeta(words[0])
	if len(words) > 1 && len(words[1]) >= 2 {
		prefix += `[\\s\\-_.]+` + regexp.QuoteMeta(words[1])
	}
	cur, err := coll.Find(ctx, merge(bson.M{nameField: bson.M{"$regex": "(?i)^" + prefix, "$options": "i"}}),
		options.Find().SetLimit(200).SetProjection(bson.M{nameField: 1, "slug": 1}))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	bestDist := 1 << 30
	var bestID interface{}
	for cur.Next(ctx) {
		var cand bson.M
		if err := cur.Decode(&cand); err != nil {
			continue
		}
		nameStr, _ := cand[nameField].(string)
		if nameStr == "" {
			continue
		}
		dist := levenshtein(squashed, foldSquashName(nameStr))
		if slugStr, ok := cand["slug"].(string); ok && slugStr != "" {
			if d2 := levenshtein(squashed, foldSquashName(slugStr)); d2 < dist {
				dist = d2
			}
		}
		if dist < bestDist {
			bestDist = dist
			bestID = cand["_id"]
		}
	}
	threshold := 2
	if len(squashed) < 12 {
		threshold = 1
	}
	if bestID != nil && bestDist <= threshold {
		var full bson.M
		if err := coll.FindOne(ctx, merge(bson.M{"_id": bestID})).Decode(&full); err == nil {
			return full, nil
		}
	}
	return nil, mongo.ErrNoDocuments
}

// foldedWords returns the accent-folded, lowercased alphanumeric words of s.
func foldedWords(s string) []string {
	folded := strings.ToLower(foldDiacritics(s))
	return strings.FieldsFunc(folded, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	})
}
