package college

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"gobackend/config"
	"gobackend/models"
	"gobackend/services/cache"
	collegesvc "gobackend/services/college"
	"gobackend/utils"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// deepSeekPipeline tracks a DeepSeek extraction started by a search so the
// frontend can poll progress and stop its loading state as soon as the first
// section (student_statistics → pie chart) lands.
type deepSeekPipeline struct {
	StartedAt time.Time
	College   string
	Country   string
	Location  string
}

var (
	deepSeekPipelines   = make(map[string]deepSeekPipeline)
	deepSeekPipelinesMu sync.Mutex
)

const deepSeekPipelineTTL = 20 * time.Minute

func markDeepSeekPipelineStarted(key, college, country, location string) {
	deepSeekPipelinesMu.Lock()
	defer deepSeekPipelinesMu.Unlock()
	deepSeekPipelines[key] = deepSeekPipeline{
		StartedAt: time.Now(),
		College:   college,
		Country:   country,
		Location:  location,
	}
}

func deepSeekPipelineStarted(key string) bool {
	deepSeekPipelinesMu.Lock()
	defer deepSeekPipelinesMu.Unlock()
	p, ok := deepSeekPipelines[key]
	if !ok {
		return false
	}
	if time.Since(p.StartedAt) > deepSeekPipelineTTL {
		delete(deepSeekPipelines, key)
		return false
	}
	return true
}

// ClearDeepSeekPipeline marks a tracked extraction as finished.
func ClearDeepSeekPipeline(collegeName string) {
	deepSeekPipelinesMu.Lock()
	defer deepSeekPipelinesMu.Unlock()
	delete(deepSeekPipelines, pipelineKey(collegeName))
}

func pipelineKey(collegeName string) string {
	return strings.ToLower(strings.TrimSpace(collegeName))
}

// collegeStatusKeys are the keys reported to the frontend, in display order.
var collegeStatusKeys = []string{
	"ug", "pg", "phd", "departments", "scholarships",
	"overview", "admissions", "fees", "campus", "rankings", "placements", "statistics",
}

// missingFromStatus lists the sections that are not done yet.
func missingFromStatus(status map[string]bool) []string {
	missing := make([]string, 0, len(collegeStatusKeys))
	for _, sec := range collegeStatusKeys {
		if !status[sec] {
			missing = append(missing, sec)
		}
	}
	return missing
}

// deepSeekMissingSections maps status keys onto the seven DeepSeek sections.
func deepSeekMissingSections(status map[string]bool) []string {
	missing := make([]string, 0, len(collegesvc.DeepSeekSections))
	for _, sec := range collegesvc.DeepSeekSections {
		statusKey := sec
		if sec == "student_statistics" {
			statusKey = "statistics"
		}
		if !status[statusKey] {
			missing = append(missing, sec)
		}
	}
	return missing
}

// CollegeSearchFlowHandler handles the complete search flow:
//
//	Redis HIT  -> return immediately
//	Redis MISS -> MongoDB HIT -> hydrate Redis -> return
//	Both MISS  -> trigger DeepSeek (fast mode, thinking disabled) -> 202
//
// Every finished DeepSeek section is pushed back by the extraction service to
// POST /api/ingest/deepseek, which writes MongoDB and Redis, so the next poll
// already sees the new data.
func CollegeSearchFlowHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost && r.Method != http.MethodOptions {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	collegeName := strings.TrimSpace(r.URL.Query().Get("college_name"))
	if collegeName == "" {
		collegeName = strings.TrimSpace(r.URL.Query().Get("college"))
	}
	country := strings.TrimSpace(r.URL.Query().Get("country"))
	location := strings.TrimSpace(r.URL.Query().Get("location"))

	if r.Method == http.MethodPost && collegeName == "" {
		var body struct {
			CollegeName string `json:"college_name"`
			Country     string `json:"country"`
			Location    string `json:"location"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err == nil {
			collegeName = strings.TrimSpace(body.CollegeName)
			if country == "" {
				country = strings.TrimSpace(body.Country)
			}
			if location == "" {
				location = strings.TrimSpace(body.Location)
			}
		}
	}

	if collegeName == "" {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]interface{}{
			"success": false,
			"error":   "college_name parameter is required",
		})
		return
	}

	if country == "" {
		country = "India"
	}

	redisSvc := cache.NewRedisService()

	// 1. Redis
	var collegeDoc map[string]interface{}
	foundInRedis := false
	if cachedCollege, err := redisSvc.GetCollegeFromRedis(collegeName); err == nil && cachedCollege != nil {
		if b, err := json.Marshal(cachedCollege); err == nil {
			if json.Unmarshal(b, &collegeDoc) == nil {
				foundInRedis = true
				log.Printf(" [SearchFlow] Redis HIT for '%s'", collegeName)
			}
		}
	}

	// 2. MongoDB -> hydrate Redis
	foundInMongo := false
	if !foundInRedis {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		var rawDoc bson.M
		err := config.CollegeCollection.FindOne(ctx, bson.M{
			"college_name": bson.M{"$regex": "^" + regexp.QuoteMeta(collegeName) + "$", "$options": "i"},
		}).Decode(&rawDoc)
		if err != nil {
			err = config.CollegeCollection.FindOne(ctx, bson.M{
				"college_name": bson.M{"$regex": collegesvc.GetFlexibleNameRegex(collegeName), "$options": "i"},
			}).Decode(&rawDoc)
		}

		if err == nil && rawDoc != nil {
			if b, err := json.Marshal(rawDoc); err == nil && json.Unmarshal(b, &collegeDoc) == nil {
				foundInMongo = true
				log.Printf(" [SearchFlow] MongoDB HIT for '%s', syncing to Redis", collegeName)

				var stats models.CollegeStats
				if json.Unmarshal(b, &stats) == nil {
					go redisSvc.SaveCollegeToRedis(&stats)
				}
			}
		}
	}

	// 3. Section status
	sectionsStatus, studentStatsDone := CheckCollegeSectionsStatus(collegeDoc)
	missingSections := missingFromStatus(sectionsStatus)
	deepSeekMissing := deepSeekMissingSections(sectionsStatus)

	resolvedName := collegeName
	if name, ok := collegeDoc["college_name"].(string); ok && strings.TrimSpace(name) != "" {
		resolvedName = strings.TrimSpace(name)
	}

	response := map[string]interface{}{
		"success":            true,
		"college_name":       resolvedName,
		"country":            country,
		"found":              foundInRedis || foundInMongo,
		"cached_redis":       foundInRedis,
		"cached_mongo":       foundInMongo,
		"pipeline":           "deepseek",
		"mode":               "fast",
		"deepthink":          false,
		"student_stats_done": studentStatsDone,
		"sections_status":    sectionsStatus,
		"missing_sections":   missingSections,
		"data":               collegeDoc,
	}

	// 4. Everything present — done.
	if foundInRedis || foundInMongo {
		if len(deepSeekMissing) == 0 {
			response["status"] = "completed"
			utils.RespondJSON(w, http.StatusOK, response)
			return
		}
	}

	// 5. Trigger DeepSeek for whatever is still missing. The trigger call is a
	//    fast async hand-off (the extraction service returns 202 immediately),
	//    so run it inline: a trigger failure must never be reported as
	//    in_flight, or the frontend would poll a pipeline that does not exist.
	triggerFailed := false
	if len(deepSeekMissing) > 0 && !deepSeekPipelineStarted(resolvedName) {
		markDeepSeekPipelineStarted(resolvedName, resolvedName, country, location)

		if err := collegesvc.TriggerDeepSeekExtraction(resolvedName, country, location, false); err != nil {
			log.Printf(" [SearchFlow] DeepSeek trigger failed for %s: %v", resolvedName, err)
			ClearDeepSeekPipeline(resolvedName)
			triggerFailed = true
		} else {
			log.Printf(" [SearchFlow] DeepSeek extraction started for %s (%s), missing: %v", resolvedName, country, deepSeekMissing)
		}
	}

	if triggerFailed {
		response["success"] = false
		response["status"] = "extraction_unavailable"
		response["in_flight"] = false
		response["error"] = "The data extraction service is temporarily unavailable. Please try again in a few minutes."
		response["code"] = "service_unavailable"
		utils.RespondJSON(w, http.StatusBadGateway, response)
		return
	}

	inFlight := deepSeekPipelineStarted(resolvedName)
	if inFlight {
		response["status"] = "processing"
		response["in_flight"] = true
		response["completed_count"] = len(collegeStatusKeys) - len(missingSections)
		response["total_sections"] = len(collegeStatusKeys)
		response["completed_sections"] = completedKeys(sectionsStatus)
		response["active_sections"] = deepSeekMissing
		response["deepthink"] = false
		utils.RespondJSON(w, http.StatusAccepted, response)
		return
	}

	if len(deepSeekMissing) > 0 {
		// Nothing is running and sections are missing — a previously triggered
		// pipeline died. Say so instead of pretending work is in flight.
		response["status"] = "incomplete"
		response["in_flight"] = false
		response["error"] = "Some sections could not be extracted. Please retry the search."
		response["code"] = "extraction_incomplete"
		utils.RespondJSON(w, http.StatusOK, response)
		return
	}

	response["status"] = "completed"
	utils.RespondJSON(w, http.StatusOK, response)
}

func completedKeys(status map[string]bool) []string {
	done := make([]string, 0, len(collegeStatusKeys))
	for _, sec := range collegeStatusKeys {
		if status[sec] {
			done = append(done, sec)
		}
	}
	return done
}

// GetCollegeSectionStatusHandler returns live section statuses for granular
// component loading, plus DeepSeek progress while an extraction is running.
func GetCollegeSectionStatusHandler(w http.ResponseWriter, r *http.Request) {
	collegeName := strings.TrimSpace(r.URL.Query().Get("college_name"))
	if collegeName == "" {
		collegeName = strings.TrimSpace(r.URL.Query().Get("college"))
	}
	if collegeName == "" {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "college_name required"})
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	var rawDoc bson.M
	err := config.CollegeCollection.FindOne(ctx, bson.M{
		"college_name": bson.M{"$regex": "^" + regexp.QuoteMeta(collegeName) + "$", "$options": "i"},
	}).Decode(&rawDoc)
	if err != nil {
		_ = config.CollegeCollection.FindOne(ctx, bson.M{
			"college_name": bson.M{"$regex": collegesvc.GetFlexibleNameRegex(collegeName), "$options": "i"},
		}).Decode(&rawDoc)
	}

	var doc map[string]interface{}
	resolvedName := collegeName
	if rawDoc != nil {
		b, _ := json.Marshal(rawDoc)
		_ = json.Unmarshal(b, &doc)
		if name, ok := doc["college_name"].(string); ok && strings.TrimSpace(name) != "" {
			resolvedName = strings.TrimSpace(name)
		}
	}

	sectionsStatus, studentStatsDone := CheckCollegeSectionsStatus(doc)
	// Overlay live scrape progress from the yearly state: the published
	// document only appears at the end, so without this the public page
	// poll shows all-false while sections are actually completing.
	if ydoc := latestYearDocForCollege(ctx, resolvedName); ydoc != nil {
		if secs, ok := ydoc["sections"].(map[string]interface{}); ok {
			for sec := range sectionsStatus {
				v := secs[sec]
				if sec == "statistics" {
					v = secs["student_statistics"]
				}
				if fmtSprint(v) == "done" {
					sectionsStatus[sec] = true
				}
			}
		}
	}
	missingSections := missingFromStatus(sectionsStatus)
	deepSeekMissing := deepSeekMissingSections(sectionsStatus)
	inFlight := deepSeekPipelineStarted(resolvedName) || len(deepSeekMissing) > 0

	if len(deepSeekMissing) == 0 {
		ClearDeepSeekPipeline(resolvedName)
	}

	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{
		"success":            true,
		"college_name":       resolvedName,
		"pipeline":           "deepseek",
		"mode":               "fast",
		"deepthink":          false,
		"in_flight":          inFlight,
		"completed_count":    len(collegeStatusKeys) - len(missingSections),
		"total_sections":     len(collegeStatusKeys),
		"completed_sections": completedKeys(sectionsStatus),
		"active_sections":    deepSeekMissing,
		"student_stats_done": studentStatsDone,
		"sections_status":    sectionsStatus,
		"missing_sections":   missingSections,
		"data":               doc,
	})
}

// latestYearDocForCollege returns the newest yearly scrape-state document
// for a college (by flexible name match), or nil when none exists.
func latestYearDocForCollege(ctx context.Context, name string) map[string]interface{} {
	pattern := collegesvc.GetFlexibleNameRegex(name)
	var doc bson.M
	err := config.MyCollegeYearsCollection.FindOne(ctx,
		bson.M{"college_name": bson.M{"$regex": pattern, "$options": "i"}},
		options.FindOne().SetSort(bson.D{{Key: "year", Value: -1}})).Decode(&doc)
	if err != nil {
		return nil
	}
	b, _ := json.Marshal(doc)
	var m map[string]interface{}
	if json.Unmarshal(b, &m) != nil {
		return nil
	}
	return m
}
