package college

import (
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"gobackend/models"
	"gobackend/services/ai"
	"gobackend/services/cache"
	collegesvc "gobackend/services/college"
	"gobackend/services/realtime"
	"gobackend/utils"
)

// DeepSeekIngestRequest is the payload posted by the deepseek-api pipeline.
//
//	{
//	  "college_name": "Kumaraguru College of Technology",
//	  "country": "India",
//	  "location": "Coimbatore",
//	  "sections": {
//	    "overview": { ...overview.json... },
//	    "placements": { ...placements.json... }
//	  }
//	}
//
// A single section can also be sent as {"section": "fees", "data": {...}}.
type DeepSeekIngestRequest struct {
	CollegeName string                            `json:"college_name"`
	Country     string                            `json:"country"`
	Location    string                            `json:"location"`
	Sections    map[string]map[string]interface{} `json:"sections"`
	Files       map[string]map[string]interface{} `json:"files"`
	Section     string                            `json:"section"`
	Data        map[string]interface{}            `json:"data"`
}

// IngestDeepSeek stores the seven DeepSeek extraction sections for a college,
// mapping them onto the existing CollegeStats contract while preserving data
// that comes from other pipelines (UG/PG/PhD courses, departments, approvals).
// POST /api/ingest/deepseek
func IngestDeepSeek(w http.ResponseWriter, r *http.Request) {
	// No default key: a hardcoded fallback visible in source control is not a
	// secret. When INTERNAL_API_KEY is unset the endpoint stays closed (503)
	// rather than accepting a publicly known credential.
	expectedApiKey := os.Getenv("INTERNAL_API_KEY")
	if expectedApiKey == "" || expectedApiKey == "default-internal-key" {
		log.Printf(" DeepSeek ingestion unavailable: INTERNAL_API_KEY missing or insecure default")
		utils.RespondJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Ingestion not configured"})
		return
	}
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Internal-API-Key")), []byte(expectedApiKey)) != 1 {
		log.Printf(" Unauthorized DeepSeek ingestion attempt from IP: %s", r.RemoteAddr)
		utils.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}

	if r.Method != http.MethodPost {
		utils.RespondJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
		return
	}

	var req DeepSeekIngestRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid JSON payload"})
		return
	}

	sections := normalizeDeepSeekSections(req)
	if len(sections) == 0 {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{
			"error": "no DeepSeek sections found; send 'sections', 'files', or 'section'+'data'",
		})
		return
	}

	collegeName := strings.TrimSpace(req.CollegeName)
	if collegeName == "" {
		collegeName = deepSeekCollegeName(sections)
	}
	if collegeName == "" {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "college_name is required"})
		return
	}

	country := strings.TrimSpace(req.Country)
	if country == "" {
		country = deepSeekCountry(sections)
	}
	location := strings.TrimSpace(req.Location)

	incoming := collegesvc.BuildDeepSeekStats(collegeName, country, location, sections)

	var existing *models.CollegeStats
	if cached, err := collegesvc.GetCollegeFromCache(collegeName); err == nil {
		existing = cached
	}
	stats := collegesvc.MergeDeepSeekStats(existing, incoming)
	if stats.Country == "" {
		stats.Country = country
	}
	if stats.Location == "" {
		stats.Location = location
	}
	stats.UpdatedAt = time.Now()
	if stats.CreatedAt.IsZero() {
		stats.CreatedAt = time.Now()
	}

	if err := collegesvc.SaveCollegeToCache(stats); err != nil {
		log.Printf(" Failed to save DeepSeek sections for %s: %v", stats.CollegeName, err)
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to save to MongoDB"})
		return
	}

	rs := cache.NewRedisService()
	if err := rs.SaveCollegeToRedis(stats); err != nil {
		log.Printf(" Redis save failed for %s: %v", stats.CollegeName, err)
	}
	ai.SaveToCache(stats.CollegeName, stats)
	realtime.BroadcastCollegeScrapingUpdate(stats.CollegeName, "deepseek_sections_updated", stats)

	ingested := make([]string, 0, len(sections))
	for name := range sections {
		ingested = append(ingested, name)
	}

	if _, missing, _ := collegesvc.DeepSeekSectionStatus(stats.CollegeName); len(missing) == 0 {
		ClearDeepSeekPipeline(stats.CollegeName)
	}

	log.Printf(" DeepSeek sections ingested for %s: %v", stats.CollegeName, ingested)
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{
		"success":      true,
		"college_name": stats.CollegeName,
		"country":      stats.Country,
		"sections":     ingested,
	})
}

// GetDeepSeekSections returns the raw DeepSeek schema payloads stored for a college.
// GET /api/college/deepseek-sections?college_name=...
func GetDeepSeekSections(w http.ResponseWriter, r *http.Request) {
	collegeName := strings.TrimSpace(r.URL.Query().Get("college_name"))
	if collegeName == "" {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "college_name required"})
		return
	}

	stats, err := collegesvc.GetCollegeFromCache(collegeName)
	if err != nil || stats == nil {
		utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": "College not found"})
		return
	}

	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{
		"college_name": stats.CollegeName,
		"country":      stats.Country,
		"sections":     stats.DeepSeek,
	})
}

// DeepSeekCollegeProxy forwards GET /api/college and /api/extract/{section} to
// the deepseek-api service so the frontend can hit a single origin.
// All requests are enforced to FAST MODE ONLY (deepthink=false, mode=fast).
// GET  /api/college?college=...&country=...&force=...
// POST /api/extract/{section}?college=...&country=...
func DeepSeekCollegeProxy(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()

	upstream := fmt.Sprintf("%s%s", collegesvc.DeepSeekBaseURL(), r.URL.Path)
	if encoded := q.Encode(); encoded != "" {
		upstream += "?" + encoded
	}

	method := r.Method
	if method != http.MethodPost {
		method = http.MethodGet
	}

	req, err := http.NewRequestWithContext(r.Context(), method, upstream, nil)
	if err != nil {
		utils.RespondInternalError(w, "DeepSeek proxy build request", err)
		return
	}

	client := &http.Client{Timeout: 15 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		log.Printf(" [DeepSeek] proxy %s failed: %v", upstream, err)
		utils.RespondJSON(w, http.StatusBadGateway, map[string]string{
			"error":    "The data extraction service is temporarily unavailable. Please try again in a few minutes.",
			"code":     "service_unavailable",
			"pipeline": "deepseek",
		})
		return
	}
	defer resp.Body.Close()

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

// normalizeDeepSeekSections accepts the three supported payload shapes and
// returns a map of section name -> full schema document.
func normalizeDeepSeekSections(req DeepSeekIngestRequest) map[string]map[string]interface{} {
	out := make(map[string]map[string]interface{})

	for name, doc := range req.Sections {
		key := canonicalDeepSeekSection(name)
		if key != "" && doc != nil {
			out[key] = doc
		}
	}

	for name, doc := range req.Files {
		key := canonicalDeepSeekSection(strings.TrimSuffix(name, ".json"))
		if key != "" && doc != nil {
			out[key] = doc
		}
	}

	if req.Section != "" && req.Data != nil {
		if key := canonicalDeepSeekSection(req.Section); key != "" {
			out[key] = req.Data
		}
	}

	return out
}

func canonicalDeepSeekSection(name string) string {
	clean := strings.ToLower(strings.TrimSpace(strings.TrimSuffix(name, ".json")))
	clean = strings.ReplaceAll(clean, "-", "_")
	switch clean {
	case "studentstats", "student_stats", "stats", "student_statistics":
		return "student_statistics"
	case "rankings", "ranking":
		return "rankings"
	case "overview", "admissions", "campus", "fees", "scholarships", "placements":
		return clean
	}
	return ""
}

func deepSeekCollegeName(sections map[string]map[string]interface{}) string {
	if doc := sections["overview"]; doc != nil {
		if v, ok := doc["college_name"].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	if doc := sections["placements"]; doc != nil {
		if v, ok := doc["institution_name"].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	if doc := sections["rankings"]; doc != nil {
		if v, ok := doc["institution_name"].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
		if v, ok := doc["college_name"].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	for _, doc := range sections {
		if v, ok := doc["college_name"].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func deepSeekCountry(sections map[string]map[string]interface{}) string {
	for _, name := range []string{"overview", "placements", "student_statistics", "fees", "rankings"} {
		if doc := sections[name]; doc != nil {
			if v, ok := doc["country"].(string); ok && strings.TrimSpace(v) != "" {
				return strings.TrimSpace(v)
			}
		}
	}
	return ""
}
