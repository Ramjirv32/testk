package college

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"gobackend/config"
	"gobackend/middleware"
	"gobackend/models"
	collegesvc "gobackend/services/college"

	"github.com/gorilla/mux"
	"go.mongodb.org/mongo-driver/bson"
)

func orchestratorURL() string {
	if u := os.Getenv("BROWSEROS_ORCHESTRATOR_URL"); u != "" {
		return strings.TrimRight(u, "/")
	}
	return "http://localhost:4300"
}

func logAuditTrail(r *http.Request, action string, targetSlug string, details map[string]interface{}) {
	if config.TruDB == nil {
		return
	}
	userID, _ := r.Context().Value(middleware.UserIDKey).(string)
	userEmail, _ := r.Context().Value(middleware.UserEmailKey).(string)

	doc := bson.M{
		"admin_id":    userID,
		"admin_email": userEmail,
		"action":      action,
		"target_slug": targetSlug,
		"details":     details,
		"timestamp":   time.Now().UTC(),
	}

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = config.TruDB.Collection("colleges_audit_trail").InsertOne(ctx, doc)
	}()
}

func proxyToOrchestrator(w http.ResponseWriter, r *http.Request, orchestratorPath string) (int, []byte) {
	w.Header().Set("Content-Type", "application/json")

	targetURL := orchestratorURL() + orchestratorPath
	if r.URL.RawQuery != "" {
		targetURL += "?" + r.URL.RawQuery
	}

	var bodyReader io.Reader
	if r.Body != nil {
		bodyBytes, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "failed to read proxy request body", http.StatusBadRequest)
			return http.StatusBadRequest, nil
		}
		bodyReader = bytes.NewReader(bodyBytes)
		// Restore r.Body so callers can inspect if needed
		r.Body = io.NopCloser(bytes.NewReader(bodyBytes))
	}

	req, err := http.NewRequestWithContext(r.Context(), r.Method, targetURL, bodyReader)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "failed to create proxy request: " + err.Error()})
		return http.StatusInternalServerError, nil
	}
	for _, header := range []string{"Content-Type", "Accept", "Authorization", "X-Request-ID", "User-Agent"} {
		if value := r.Header.Get(header); value != "" {
			req.Header.Set(header, value)
		}
	}
	sec := os.Getenv("INTERNAL_SERVICE_SECRET")
	if sec == "" {
		sec = os.Getenv("INTERNAL_API_KEY")
	}
	if sec == "" {
		sec = "default-internal-key"
	}
	req.Header.Set("X-Internal-Secret", sec)
	req.Header.Set("X-Internal-API-Key", sec)
	if host, _, splitErr := net.SplitHostPort(r.RemoteAddr); splitErr == nil {
		forwardedFor := strings.TrimSpace(r.Header.Get("X-Forwarded-For"))
		if forwardedFor != "" {
			forwardedFor += ", "
		}
		req.Header.Set("X-Forwarded-For", forwardedFor+host)
	}

	timeout := 60 * time.Second
	if strings.Contains(orchestratorPath, "/bulk-run") || strings.Contains(orchestratorPath, "/run") || strings.Contains(orchestratorPath, "/stop") {
		timeout = 120 * time.Second
	}
	client := &http.Client{Timeout: timeout}
	resp, err := client.Do(req)
	if err != nil {
		w.WriteHeader(http.StatusBadGateway)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "failed to contact orchestrator: " + err.Error()})
		return http.StatusBadGateway, nil
	}
	defer resp.Body.Close()

	responseBody, readErr := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if readErr != nil {
		w.WriteHeader(http.StatusBadGateway)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "failed to read orchestrator response"})
		return http.StatusBadGateway, nil
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = w.Write(responseBody)
	return resp.StatusCode, responseBody
}

func auditRequestPayload(r *http.Request) map[string]interface{} {
	if r.Body == nil {
		return nil
	}
	body, err := io.ReadAll(r.Body)
	r.Body = io.NopCloser(bytes.NewReader(body))
	if err != nil || len(body) == 0 {
		return nil
	}
	var payload map[string]interface{}
	if json.Unmarshal(body, &payload) != nil {
		return map[string]interface{}{"payload_parse_error": true}
	}
	return payload
}

func auditSlug(payload map[string]interface{}) string {
	if payload == nil {
		return ""
	}
	if slug, ok := payload["college_slug"].(string); ok && slug != "" {
		return slug
	}
	if name, ok := payload["college_name"].(string); ok {
		return collegesvc.GenerateCollegeSlug(name)
	}
	if slugs, ok := payload["slugs"].([]interface{}); ok && len(slugs) > 0 {
		if slug, ok := slugs[0].(string); ok {
			return slug
		}
	}
	if selectedSlugs, ok := payload["selected_slugs"].([]interface{}); ok && len(selectedSlugs) > 0 {
		if slug, ok := selectedSlugs[0].(string); ok {
			return slug
		}
	}
	if stopAll, ok := payload["stop_all_active"].(bool); ok && stopAll {
		return "GLOBAL_STOP_ALL"
	}
	return ""
}

// ListCollegesRegistry handles GET /api/colleges-registry or GET /api/admin/scrapers/colleges.
func ListCollegesRegistry(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	query := r.URL.Query()

	page := 1
	if v, err := strconv.Atoi(query.Get("page")); err == nil && v > 0 {
		page = v
	}
	limit := 50
	if v, err := strconv.Atoi(query.Get("limit")); err == nil && v > 0 {
		limit = v
	}
	targetYear := 0
	if v, err := strconv.Atoi(query.Get("target_year")); err == nil && v > 0 {
		targetYear = v
	}

	params := models.RegistryFilterParams{
		Page:       page,
		Limit:      limit,
		Search:     query.Get("search"),
		Country:    query.Get("country"),
		Source:     query.Get("source"),
		TargetYear: targetYear,
	}

	res, err := collegesvc.GetCollegesRegistry(r.Context(), params)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}

	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(res)
}

// CreateCollegeRegistry handles POST /api/colleges-registry or POST /api/admin/scrapers/colleges.
func CreateCollegeRegistry(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	var req models.CreateCollegeRegistryRequest
	bodyBytes, err := io.ReadAll(r.Body)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "failed to read request body"})
		return
	}
	r.Body = io.NopCloser(bytes.NewReader(bodyBytes))

	if err := json.Unmarshal(bodyBytes, &req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid payload: " + err.Error()})
		return
	}

	item, err := collegesvc.CreateCollegeRegistryItem(r.Context(), req)
	if err != nil {
		// Map typed failures to the correct status instead of reporting every outcome
		// (bad payload, dead MongoDB) as 409 Conflict (R21).
		status := http.StatusServiceUnavailable
		switch {
		case errors.Is(err, collegesvc.ErrInvalidCollegeInput):
			status = http.StatusBadRequest
		case errors.Is(err, collegesvc.ErrDuplicateCollege):
			status = http.StatusConflict
		}
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}

	logAuditTrail(r, "create_college", item.CollegeSlug, map[string]interface{}{
		"name":    item.Name,
		"country": item.Country,
	})

	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(item)
}

// DeleteCollegeRegistry handles DELETE /api/colleges-registry/{slug} or DELETE /api/admin/scrapers/colleges/{slug}.
func DeleteCollegeRegistry(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	vars := mux.Vars(r)
	slug := vars["slug"]
	if slug == "" {
		slug = r.URL.Query().Get("slug")
	}

	if err := collegesvc.DeleteCollegeRegistryItem(r.Context(), slug); err != nil {
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}

	logAuditTrail(r, "delete_college", slug, nil)

	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "deleted_slug": slug})
}

// RunCollegeScraper handles POST /api/colleges-registry/run by delegating to Go Orchestrator.
func RunCollegeScraper(w http.ResponseWriter, r *http.Request) {
	payload := auditRequestPayload(r)
	target := auditSlug(payload)
	if target == "" {
		name := r.URL.Query().Get("college_name")
		if name == "" {
			name = r.URL.Query().Get("name")
		}
		target = collegesvc.GenerateCollegeSlug(name)
		payload = map[string]interface{}{"college_name": name, "country": r.URL.Query().Get("country")}
	}
	logAuditTrail(r, "run_scraper", target, map[string]interface{}{"request": payload})
	proxyToOrchestrator(w, r, "/api/admin/scrapers/colleges/run")
}

// BulkRunCollegeScraper handles POST /api/admin/scrapers/colleges/bulk-run.
func BulkRunCollegeScraper(w http.ResponseWriter, r *http.Request) {
	payload := auditRequestPayload(r)
	logAuditTrail(r, "bulk_run_scraper", auditSlug(payload), map[string]interface{}{"request": payload})
	proxyToOrchestrator(w, r, "/api/admin/scrapers/colleges/bulk-run")
}

// StopCollegeScraper handles POST /api/admin/scrapers/colleges/stop.
func StopCollegeScraper(w http.ResponseWriter, r *http.Request) {
	payload := auditRequestPayload(r)
	logAuditTrail(r, "stop_scraper", auditSlug(payload), map[string]interface{}{"request": payload})
	proxyToOrchestrator(w, r, "/api/admin/scrapers/colleges/stop")
}

// CollegeScraperSchedules handles GET/POST /api/admin/scrapers/colleges/schedules.
func CollegeScraperSchedules(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		payload := auditRequestPayload(r)
		status, response := proxyToOrchestrator(w, r, "/api/admin/scrapers/colleges/schedules")
		if status >= 200 && status < 300 {
			details := map[string]interface{}{"request": payload}
			var result map[string]interface{}
			if json.Unmarshal(response, &result) == nil {
				details["schedule_id"] = result["id"]
			}
			logAuditTrail(r, "create_schedule", auditSlug(payload), details)
		}
		return
	}
	proxyToOrchestrator(w, r, "/api/admin/scrapers/colleges/schedules")
}

// DeleteCollegeScraperSchedule handles DELETE /api/admin/scrapers/colleges/schedules/{id}.
func DeleteCollegeScraperSchedule(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	id := vars["id"]
	logAuditTrail(r, "delete_schedule", id, nil)
	proxyToOrchestrator(w, r, "/api/admin/scrapers/colleges/schedules/"+id)
}

// GetCollegeScraperStatus handles GET /api/admin/scrapers/colleges/status.
func GetCollegeScraperStatus(w http.ResponseWriter, r *http.Request) {
	proxyToOrchestrator(w, r, "/api/admin/scrapers/colleges/status")
}

// GetAdminWorkers handles GET /api/admin/workers.
func GetAdminWorkers(w http.ResponseWriter, r *http.Request) {
	proxyToOrchestrator(w, r, "/api/admin/workers")
}

// SaveAdminWorkers handles POST /api/admin/workers/save.
func SaveAdminWorkers(w http.ResponseWriter, r *http.Request) {
	payload := auditRequestPayload(r)
	logAuditTrail(r, "save_workers_config", "", map[string]interface{}{"request": payload})
	proxyToOrchestrator(w, r, "/api/admin/workers/save")
}

// DeleteAdminWorkers handles POST /api/admin/workers/delete or DELETE /api/admin/workers/delete.
func DeleteAdminWorkers(w http.ResponseWriter, r *http.Request) {
	payload := auditRequestPayload(r)
	logAuditTrail(r, "delete_workers_config", "", map[string]interface{}{"request": payload})
	proxyToOrchestrator(w, r, "/api/admin/workers/delete")
}

// GetAdminEnv handles GET /api/admin/env.
func GetAdminEnv(w http.ResponseWriter, r *http.Request) {
	proxyToOrchestrator(w, r, "/api/admin/env")
}

// SaveAdminEnv handles POST /api/admin/env/save.
func SaveAdminEnv(w http.ResponseWriter, r *http.Request) {
	payload := auditRequestPayload(r)
	logAuditTrail(r, "save_env_config", "", map[string]interface{}{"request": payload})
	proxyToOrchestrator(w, r, "/api/admin/env/save")
}

// DeleteAdminEnv handles POST /api/admin/env/delete or DELETE /api/admin/env/delete.
func DeleteAdminEnv(w http.ResponseWriter, r *http.Request) {
	payload := auditRequestPayload(r)
	logAuditTrail(r, "delete_env_config", "", map[string]interface{}{"request": payload})
	proxyToOrchestrator(w, r, "/api/admin/env/delete")
}

// GetAdminModels handles GET /api/admin/models.
func GetAdminModels(w http.ResponseWriter, r *http.Request) {
	proxyToOrchestrator(w, r, "/api/admin/models")
}

// SaveAdminModels handles POST /api/admin/models/save.
func SaveAdminModels(w http.ResponseWriter, r *http.Request) {
	payload := auditRequestPayload(r)
	logAuditTrail(r, "save_models_config", "", map[string]interface{}{"request": payload})
	proxyToOrchestrator(w, r, "/api/admin/models/save")
}

// FetchLiveAdminModels handles GET /api/admin/models/fetch-live.
func FetchLiveAdminModels(w http.ResponseWriter, r *http.Request) {
	proxyToOrchestrator(w, r, "/api/admin/models/fetch-live")
}

// GetCrawlerConfigs handles GET /api/crawler-configs.
func GetCrawlerConfigs(w http.ResponseWriter, r *http.Request) {
	proxyToOrchestrator(w, r, "/api/crawler-configs")
}

// SaveCrawlerConfigs handles POST /api/crawler-configs/save.
func SaveCrawlerConfigs(w http.ResponseWriter, r *http.Request) {
	payload := auditRequestPayload(r)
	logAuditTrail(r, "save_crawler_configs", "", map[string]interface{}{"request": payload})
	proxyToOrchestrator(w, r, "/api/crawler-configs/save")
}
