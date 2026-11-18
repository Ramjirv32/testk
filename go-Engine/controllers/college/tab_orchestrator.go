package college

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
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
)

var (
	runningTabTasks   = make(map[string]bool)
	runningTabTasksMu sync.Mutex
)

// All12Sections defines all 12 sections: 5 Academic Previews + 7 Detail Tabs.
var All12Sections = []string{
	"ug", "pg", "phd", "departments", "scholarships",
	"overview", "admissions", "fees", "campus", "rankings", "placements", "statistics",
}

// CheckCollegeSectionsStatus checks completion status of all 12 sections.
// Returns map of section -> isDone (bool), and whether student_statistics is done.
func CheckCollegeSectionsStatus(doc map[string]interface{}) (map[string]bool, bool) {
	status := map[string]bool{
		"ug":           false,
		"pg":           false,
		"phd":          false,
		"departments":  false,
		"scholarships": false,
		"overview":     false,
		"admissions":   false,
		"fees":         false,
		"campus":       false,
		"rankings":     false,
		"placements":   false,
		"statistics":   false,
	}

	if doc == nil {
		return status, false
	}

	// 1. Overview
	if ov, ok := doc["overview"].(map[string]interface{}); ok && len(ov) > 0 {
		if ab, ok := ov["about"].(string); ok && len(strings.TrimSpace(ab)) > 20 {
			status["overview"] = true
		}
	}
	if ab, ok := doc["about"].(string); ok && len(strings.TrimSpace(ab)) > 20 {
		status["overview"] = true
	}

	// 2. Admissions
	if adm, ok := doc["admissions"].(map[string]interface{}); ok && len(adm) > 0 {
		if dates, ok := adm["important_dates"].([]interface{}); ok && len(dates) > 0 {
			status["admissions"] = true
		}
		if exams, ok := adm["accepted_exams"].([]interface{}); ok && len(exams) > 0 {
			status["admissions"] = true
		}
		if portal, ok := adm["application_portal"].(string); ok && len(strings.TrimSpace(portal)) > 5 {
			status["admissions"] = true
		}
	}
	if admList, ok := doc["admissions"].([]interface{}); ok && len(admList) > 0 {
		status["admissions"] = true
	}

	// 3. Fees
	if fees, ok := doc["fees"].(map[string]interface{}); ok && len(fees) > 0 {
		feesObj := fees
		if sub, ok := fees["fees"].(map[string]interface{}); ok && len(sub) > 0 {
			feesObj = sub
		}
		if ug, ok := feesObj["UG"].(map[string]interface{}); ok && ug["per_year"] != nil {
			status["fees"] = true
		}
		if pg, ok := feesObj["PG"].(map[string]interface{}); ok && pg["per_year"] != nil {
			status["fees"] = true
		}
		if feesObj["hostel_per_year"] != nil {
			status["fees"] = true
		}
	}
	if fby, ok := doc["fees_by_year"].([]interface{}); ok && len(fby) > 0 {
		status["fees"] = true
	}

	// 4. Campus
	if camp, ok := doc["campus"].(map[string]interface{}); ok && len(camp) > 0 {
		campObj := camp
		if sub, ok := camp["campus"].(map[string]interface{}); ok && len(sub) > 0 {
			campObj = sub
		}
		if ov, ok := campObj["campus_overview"].(map[string]interface{}); ok {
			if ca, ok := ov["campus_area"].(string); ok && len(strings.TrimSpace(ca)) > 0 {
				status["campus"] = true
			}
		}
		if km, ok := campObj["key_metrics"].(map[string]interface{}); ok {
			if ta, ok := km["total_area"].(string); ok && len(strings.TrimSpace(ta)) > 0 {
				status["campus"] = true
			}
		}
	}
	if ca, ok := doc["campus_area"].(string); ok && len(strings.TrimSpace(ca)) > 0 {
		status["campus"] = true
	}

	// 5. Rankings
	if rk, ok := doc["rankings"].(map[string]interface{}); ok && len(rk) > 0 {
		rkObj := rk
		if sub, ok := rk["rankings"].(map[string]interface{}); ok && len(sub) > 0 {
			rkObj = sub
		}
		if rkObj["nirf_rank_or_band"] != nil || rkObj["qs_world_rank"] != nil || rkObj["the_world_rank"] != nil || rkObj["naac_grade"] != nil {
			status["rankings"] = true
		}
		if path, ok := rkObj["five_year_ranking_path"].([]interface{}); ok && len(path) > 0 {
			status["rankings"] = true
		}
	}

	// 6. Placements
	if pl, ok := doc["placements"].(map[string]interface{}); ok && len(pl) > 0 {
		plObj := pl
		if sub, ok := pl["placements"].(map[string]interface{}); ok && len(sub) > 0 {
			plObj = sub
		}
		if plObj["average_package"] != nil || plObj["highest_package"] != nil || plObj["median_package"] != nil {
			status["placements"] = true
		}
		if rec, ok := plObj["top_recruiters"].([]interface{}); ok && len(rec) > 0 {
			status["placements"] = true
		}
		if stats, ok := plObj["placement_statistics_3year"].([]interface{}); ok && len(stats) > 0 {
			status["placements"] = true
		}
	}

	// 7. Statistics / Student Statistics
	if st, ok := doc["student_statistics"].(map[string]interface{}); ok && len(st) > 0 {
		if data, ok := st["data"].(map[string]interface{}); ok {
			if dem, ok := data["student_demographics"].(map[string]interface{}); ok && (dem["total_students"] != nil || dem["total_enrolled"] != nil) {
				status["statistics"] = true
			}
		}
		if dem, ok := st["student_demographics"].(map[string]interface{}); ok && (dem["total_students"] != nil || dem["total_enrolled"] != nil) {
			status["statistics"] = true
		}
		if st["total_students"] != nil || st["undergraduate_students"] != nil || st["total_enrolled"] != nil || st["gender_ratio"] != nil {
			status["statistics"] = true
		}
	}
	if sd, ok := doc["student_statistics_detail"].(map[string]interface{}); ok && len(sd) > 0 {
		if sd["total_enrollment"] != nil || sd["ug_students"] != nil || sd["male_percent"] != nil || sd["female_percent"] != nil {
			status["statistics"] = true
		}
	}

	// 8. UG / Courses
	if ug, ok := doc["ug"].(map[string]interface{}); ok && len(ug) > 0 {
		if items, ok := ug["items"].([]interface{}); ok && len(items) > 0 {
			status["ug"] = true
		}
	}
	if ugList, ok := doc["ug"].([]interface{}); ok && len(ugList) > 0 {
		status["ug"] = true
	}
	if c, ok := doc["courses"].([]interface{}); ok && len(c) > 0 {
		status["ug"] = true
	}

	// 9. PG
	if pg, ok := doc["pg"].(map[string]interface{}); ok && len(pg) > 0 {
		if items, ok := pg["items"].([]interface{}); ok && len(items) > 0 {
			status["pg"] = true
		}
	}
	if pgList, ok := doc["pg"].([]interface{}); ok && len(pgList) > 0 {
		status["pg"] = true
	}

	// 10. PhD
	if phd, ok := doc["phd"].(map[string]interface{}); ok && len(phd) > 0 {
		if items, ok := phd["items"].([]interface{}); ok && len(items) > 0 {
			status["phd"] = true
		}
	}
	if phdList, ok := doc["phd"].([]interface{}); ok && len(phdList) > 0 {
		status["phd"] = true
	}

	// 11. Departments
	if dept, ok := doc["departments"].(map[string]interface{}); ok && len(dept) > 0 {
		if items, ok := dept["items"].([]interface{}); ok && len(items) > 0 {
			status["departments"] = true
		}
	}
	if deptList, ok := doc["departments"].([]interface{}); ok && len(deptList) > 0 {
		status["departments"] = true
	}

	// 12. Scholarships
	if sch, ok := doc["scholarships"].(map[string]interface{}); ok && len(sch) > 0 {
		if items, ok := sch["items"].([]interface{}); ok && len(items) > 0 {
			status["scholarships"] = true
		}
	}
	if schList, ok := doc["scholarships"].([]interface{}); ok && len(schList) > 0 {
		status["scholarships"] = true
	}

	// Check sections.<tab> wrapper if present
	if secMap, ok := doc["sections"].(map[string]interface{}); ok && len(secMap) > 0 {
		for _, s := range []string{"ug", "pg", "phd", "departments", "scholarships", "overview", "admissions", "fees", "campus", "rankings", "placements", "statistics"} {
			if !status[s] {
				if sm, ok := secMap[s].(map[string]interface{}); ok && len(sm) > 0 {
					if items, ok := sm["items"].([]interface{}); ok && len(items) > 0 {
						status[s] = true
					} else {
						status[s] = true
					}
				} else if smList, ok := secMap[s].([]interface{}); ok && len(smList) > 0 {
					status[s] = true
				}
			}
		}
	}

	studentStatsDone := status["statistics"]
	return status, studentStatsDone
}

// PipelineStatusResponse represents in-flight pipeline state from Forecast backend (port 4300)
type PipelineStatusResponse struct {
	InFlight          bool     `json:"in_flight"`
	Status            string   `json:"status"`
	College           string   `json:"college"`
	Country           string   `json:"country"`
	CompletedCount    int      `json:"completed_count"`
	TotalSections     int      `json:"total_sections"`
	CompletedSections []string `json:"completed_sections"`
	ActiveSections    []string `json:"active_sections"`
	DurationSec       float64  `json:"duration_sec"`
}

// CheckForecastPipelineStatus polls Forecast backend (port 4300) to see if college is actively processing
func CheckForecastPipelineStatus(collegeName string) (*PipelineStatusResponse, error) {
	forecastURL := os.Getenv("FORECAST_URL")
	if forecastURL == "" {
		forecastURL = "http://localhost:4300"
	}
	endpoint := fmt.Sprintf("%s/api/pipeline/status?college=%s",
		strings.TrimSuffix(forecastURL, "/"),
		url.QueryEscape(collegeName),
	)

	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get(endpoint)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var ps PipelineStatusResponse
	if err := json.NewDecoder(resp.Body).Decode(&ps); err != nil {
		return nil, err
	}
	return &ps, nil
}

// TriggerMissingTabsInForecastBackend triggers RabbitMQ-based staggered pipeline dispatch on Forecast backend (Port 4300)
func TriggerMissingTabsInForecastBackend(collegeName, country string, missingTabs []string) {
	if len(missingTabs) == 0 {
		return
	}

	forecastURL := os.Getenv("FORECAST_URL")
	if forecastURL == "" {
		forecastURL = "http://localhost:4300"
	}

	go func() {
		dispatchEndpoint := fmt.Sprintf("%s/api/pipeline/dispatch?college=%s&country=%s&sections=%s",
			strings.TrimSuffix(forecastURL, "/"),
			url.QueryEscape(collegeName),
			url.QueryEscape(country),
			url.QueryEscape(strings.Join(missingTabs, ",")),
		)

		log.Printf("🚀 [Go-Engine -> RabbitMQ Pipeline] Dispatching %d missing sections for '%s' to RabbitMQ: %v",
			len(missingTabs), collegeName, missingTabs)

		client := &http.Client{Timeout: 30 * time.Second}
		resp, err := client.Get(dispatchEndpoint)
		if err != nil {
			log.Printf("❌ [Go-Engine -> RabbitMQ Pipeline] Dispatch failed for '%s': %v", collegeName, err)
			return
		}
		defer resp.Body.Close()

		log.Printf("✅ [Go-Engine -> RabbitMQ Pipeline] Successfully dispatched task to RabbitMQ for '%s'", collegeName)
	}()
}

// TriggerMissingTabsInForecastBackendSync executes parallel scrape synchronously and returns the updated document
func TriggerMissingTabsInForecastBackendSync(collegeName, country string, missingTabs []string) map[string]interface{} {
	if len(missingTabs) == 0 {
		return nil
	}

	forecastURL := os.Getenv("FORECAST_URL")
	if forecastURL == "" {
		forecastURL = "http://localhost:4300"
	}

	parallelEndpoint := fmt.Sprintf("%s/api/tab/parallel-scrape?college=%s&country=%s&sections=%s",
		strings.TrimSuffix(forecastURL, "/"),
		url.QueryEscape(collegeName),
		url.QueryEscape(country),
		url.QueryEscape(strings.Join(missingTabs, ",")),
	)

	log.Printf("🚀 [Go-Engine -> ParallelScrape] Triggering synchronous parallel scrape for '%s': %v",
		collegeName, missingTabs)

	client := &http.Client{Timeout: 180 * time.Second}
	resp, err := client.Get(parallelEndpoint)
	if err != nil {
		log.Printf("❌ [Go-Engine -> ParallelScrape] Request failed for '%s': %v", collegeName, err)
		return nil
	}
	defer resp.Body.Close()

	var result struct {
		Status string                 `json:"status"`
		Data   map[string]interface{} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err == nil && result.Data != nil {
		return result.Data
	}
	return nil
}


// CollegeSearchFlowHandler handles the complete search, cache, DB sync, and missing tab dispatcher flow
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

	if r.Method == http.MethodPost && collegeName == "" {
		var body struct {
			CollegeName string `json:"college_name"`
			Country     string `json:"country"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err == nil {
			collegeName = strings.TrimSpace(body.CollegeName)
			if country == "" {
				country = strings.TrimSpace(body.Country)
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

	// 1. Check Redis Cache
	var collegeDoc map[string]interface{}
	foundInRedis := false

	if cachedCollege, err := redisSvc.GetCollegeFromRedis(collegeName); err == nil && cachedCollege != nil {
		foundInRedis = true
		b, _ := json.Marshal(cachedCollege)
		_ = json.Unmarshal(b, &collegeDoc)
		log.Printf(" [SearchFlow] Redis cache HIT for '%s'", collegeName)
	}

	// 2. If not in Redis, check MongoDB
	foundInMongo := false
	if !foundInRedis {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		var rawDoc bson.M
		regexPattern := "^" + regexp.QuoteMeta(collegeName) + "$"
		err := config.CollegeCollection.FindOne(ctx, bson.M{
			"$or": bson.A{
				bson.M{"college_name": bson.M{"$regex": regexPattern, "$options": "i"}},
				bson.M{"college_name": bson.M{"$regex": collegesvc.GetFlexibleNameRegex(collegeName), "$options": "i"}},
			},
		}).Decode(&rawDoc)

		if err == nil && rawDoc != nil {
			foundInMongo = true
			b, _ := json.Marshal(rawDoc)
			_ = json.Unmarshal(b, &collegeDoc)
			log.Printf(" [SearchFlow] MongoDB HIT for '%s', syncing to Redis", collegeName)

			// Put to Redis for future sub-second access
			var stats models.CollegeStats
			if err := json.Unmarshal(b, &stats); err == nil {
				go redisSvc.SaveCollegeToRedis(&stats)
			}
		}
	}

	// 3. Check section status across all 12 sections
	sectionsStatus, studentStatsDone := CheckCollegeSectionsStatus(collegeDoc)

	var missingSections []string
	for _, sec := range All12Sections {
		if !sectionsStatus[sec] {
			missingSections = append(missingSections, sec)
		}
	}

	// 4. In-Flight Single-Flight Deduplication Check:
	// If already in-flight in RabbitMQ pipeline, do NOT duplicate tasks. Return current progress!
	if pStatus, pErr := CheckForecastPipelineStatus(collegeName); pErr == nil && pStatus != nil && pStatus.InFlight && pStatus.Status == "processing" {
		log.Printf("⏳ [SearchFlow] '%s' is ALREADY in-flight in RabbitMQ pipeline (%d/%d done). Returning in-flight status.",
			collegeName, pStatus.CompletedCount, pStatus.TotalSections)
		response := map[string]interface{}{
			"success":            true,
			"college_name":       collegeName,
			"country":            country,
			"status":             "processing",
			"in_flight":          true,
			"found":              foundInRedis || foundInMongo,
			"cached_redis":       foundInRedis,
			"cached_mongo":       foundInMongo,
			"student_stats_done": studentStatsDone,
			"completed_count":    pStatus.CompletedCount,
			"total_sections":     pStatus.TotalSections,
			"completed_sections": pStatus.CompletedSections,
			"active_sections":    pStatus.ActiveSections,
			"duration_sec":       pStatus.DurationSec,
			"sections_status":    sectionsStatus,
			"missing_sections":   missingSections,
			"data":               collegeDoc,
		}
		utils.RespondJSON(w, http.StatusOK, response)
		return
	}

	// 5. Trigger missing sections in Forecast backend if any missing
	if len(missingSections) > 0 {
		syncRequested := r.URL.Query().Get("sync") == "true" || r.URL.Query().Get("wait") == "true" || r.URL.Query().Get("immediate") == "true"

		// FAST PATH 1: If student statistics is ALREADY done (and overview exists), DO NOT BLOCK!
		// Return available data immediately so PieChart renders instantly, and queue remaining missing sections to background!
		if studentStatsDone && (foundInRedis || foundInMongo) {
			log.Printf("🚀 [SearchFlow FastPath] '%s' already has student stats. Returning immediately & queueing %d missing sections in background: %v",
				collegeName, len(missingSections), missingSections)
			TriggerMissingTabsInForecastBackend(collegeName, country, missingSections)
		} else if syncRequested {
			// FAST PATH 2: Brand new college. Fast-sync priority tabs ("statistics", "overview") in 2-3s so modal/pie unblock immediately!
			var priorityTabs []string
			var backgroundTabs []string
			for _, sec := range missingSections {
				if sec == "statistics" || sec == "overview" {
					priorityTabs = append(priorityTabs, sec)
				} else {
					backgroundTabs = append(backgroundTabs, sec)
				}
			}

			if len(priorityTabs) > 0 {
				log.Printf("⚡ [SearchFlow] Fast-syncing priority tabs for '%s': %v", collegeName, priorityTabs)
				if updatedDoc := TriggerMissingTabsInForecastBackendSync(collegeName, country, priorityTabs); updatedDoc != nil {
					collegeDoc = updatedDoc
					foundInMongo = true
					foundInRedis = true
					sectionsStatus, studentStatsDone = CheckCollegeSectionsStatus(collegeDoc)
				}
			}

			// Queue remaining background tabs asynchronously
			if len(backgroundTabs) > 0 {
				log.Printf("⚡ [SearchFlow] Queueing remaining %d background tabs for '%s': %v", len(backgroundTabs), collegeName, backgroundTabs)
				TriggerMissingTabsInForecastBackend(collegeName, country, backgroundTabs)
			}
		} else {
			log.Printf("⚡ [SearchFlow] '%s' has %d missing sections: %v. Dispatching to RabbitMQ pipeline...",
				collegeName, len(missingSections), missingSections)
			TriggerMissingTabsInForecastBackend(collegeName, country, missingSections)
		}
	}

	// 6. Construct response
	response := map[string]interface{}{
		"success":            true,
		"college_name":       collegeName,
		"country":            country,
		"status":             "completed",
		"found":              foundInRedis || foundInMongo,
		"cached_redis":       foundInRedis,
		"cached_mongo":       foundInMongo,
		"student_stats_done": studentStatsDone,
		"sections_status":    sectionsStatus,
		"missing_sections":   missingSections,
		"data":               collegeDoc,
	}

	utils.RespondJSON(w, http.StatusOK, response)
}

// GetCollegeSectionStatusHandler returns live section statuses for granular component loading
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
		err = config.CollegeCollection.FindOne(ctx, bson.M{
			"college_name": bson.M{"$regex": collegesvc.GetFlexibleNameRegex(collegeName), "$options": "i"},
		}).Decode(&rawDoc)
	}

	var doc map[string]interface{}
	if rawDoc != nil {
		b, _ := json.Marshal(rawDoc)
		_ = json.Unmarshal(b, &doc)
	}

	sectionsStatus, studentStatsDone := CheckCollegeSectionsStatus(doc)

	pStatus, _ := CheckForecastPipelineStatus(collegeName)
	inFlight := false
	var completedCount, totalSections int
	var completedSecs, activeSecs []string
	if pStatus != nil && pStatus.InFlight {
		inFlight = true
		completedCount = pStatus.CompletedCount
		totalSections = pStatus.TotalSections
		completedSecs = pStatus.CompletedSections
		activeSecs = pStatus.ActiveSections
	}

	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{
		"success":            true,
		"college_name":       collegeName,
		"in_flight":          inFlight,
		"completed_count":    completedCount,
		"total_sections":     totalSections,
		"completed_sections": completedSecs,
		"active_sections":    activeSecs,
		"student_stats_done": studentStatsDone,
		"sections_status":    sectionsStatus,
		"data":               doc,
	})
}
