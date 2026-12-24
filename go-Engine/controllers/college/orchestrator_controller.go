package college

import (
	"log"
	"net/http"
	"strings"

	collegesvc "gobackend/services/college"
	"gobackend/utils"
)

// OrchestrateCollege handles the request to check and automatically start the
// DeepSeek extraction pipeline — the only extraction backend. DeepThink is
// always disabled (fast mode with server-side web search).
func OrchestrateCollege(w http.ResponseWriter, r *http.Request) {
	collegeName := r.URL.Query().Get("college_name")
	if collegeName == "" {
		collegeName = r.URL.Query().Get("college")
	}
	if collegeName == "" {
		collegeName = r.URL.Query().Get("q")
	}

	if collegeName == "" {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "college_name query parameter required"})
		return
	}

	country := strings.TrimSpace(r.URL.Query().Get("country"))
	if country == "" {
		country = "India"
	}
	location := strings.TrimSpace(r.URL.Query().Get("location"))

	log.Printf(" [Orchestrator] Request received for: %s (Country: %s)", collegeName, country)

	// 1. Already stored? Report what is present / missing instead of re-running.
	if stats, err := collegesvc.GetCollegeFromCache(collegeName); err == nil && stats != nil {
		present, missing, _ := collegesvc.DeepSeekSectionStatus(stats.CollegeName)
		if len(missing) == 0 {
			utils.RespondJSON(w, http.StatusOK, map[string]interface{}{
				"status":       "already_completed",
				"pipeline":     "deepseek",
				"college_name": stats.CollegeName,
				"country":      stats.Country,
				"sections":     present,
			})
			return
		}
		log.Printf(" [Orchestrator] DeepSeek sections missing for %s: %v", collegeName, missing)
	}

	// 2. Resolve the canonical folder name DeepSeek writes to, then trigger
	//    extraction. The service runs in the background (async=true) and pushes
	//    each finished section back to POST /api/ingest/deepseek.
	resolvedName, missingOnDisk := collegesvc.ResolveDeepSeekCollege(collegeName, country)
	if err := collegesvc.TriggerDeepSeekExtraction(resolvedName, country, location, false); err != nil {
		log.Printf(" [Orchestrator] DeepSeek trigger failed: %v", err)
		utils.RespondJSON(w, http.StatusBadGateway, map[string]string{
			"error":    "The data extraction service is temporarily unavailable. Please try again in a few minutes.",
			"code":     "service_unavailable",
			"pipeline": "deepseek",
		})
		return
	}

	utils.RespondJSON(w, http.StatusAccepted, map[string]interface{}{
		"status":       "scraping_started",
		"pipeline":     "deepseek",
		"college_name": resolvedName,
		"country":      country,
		"mode":         "fast",
		"deepthink":    false,
		"sections":     collegesvc.DeepSeekSections,
		"missing":      missingOnDisk,
	})
}
