package collegesvc

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"gobackend/models"
)

// DeepSeekBaseURL returns the base URL of the deepseek-api FastAPI service.
// This is the only extraction backend used by the college pipeline.
func DeepSeekBaseURL() string {
	if u := os.Getenv("DEEPSEEK_API_URL"); strings.TrimSpace(u) != "" {
		return strings.TrimSuffix(strings.TrimSpace(u), "/")
	}
	return "http://localhost:8010"
}

// ErrDeepSeekDisabled means DEEPSEEK_API_URL is not configured. Callers should
// answer "not in our database" instead of pretending an extraction started.
var ErrDeepSeekDisabled = errors.New("deepseek extraction service is not configured")

// DeepSeekEnabled reports whether an extraction service URL is configured.
func DeepSeekEnabled() bool {
	return strings.TrimSpace(os.Getenv("DEEPSEEK_API_URL")) != ""
}

// TriggerDeepSeekExtraction asks the deepseek-api service to extract the
// sections for a college. The service pushes each finished section back to
// POST /api/ingest/deepseek, so this call only needs to start the work.
//
//	POST {DEEPSEEK_API_URL}/api/college?college=<name>&country=<country>
//	     &location=<city>&force=false&parallel=true&async=true
//
// async=true makes the service return 202 immediately and run the extraction
// in a background thread; each finished section is pushed back to
// POST /api/ingest/deepseek.
func TriggerDeepSeekExtraction(collegeName, country, location string, force bool) error {
	if !DeepSeekEnabled() {
		return ErrDeepSeekDisabled
	}
	base := DeepSeekBaseURL()
	endpoint := fmt.Sprintf(
		"%s/api/college?college=%s&country=%s&location=%s&force=%t&parallel=true&async=true",
		base,
		urlQueryEscape(collegeName),
		urlQueryEscape(country),
		urlQueryEscape(location),
		force,
	)

	client := &http.Client{Timeout: 15 * time.Second}
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewBufferString("{}"))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("deepseek-api unreachable (%s): %w", base, err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	log.Printf(" [DeepSeek] extraction triggered for %s (%s) -> %d", collegeName, country, resp.StatusCode)

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("deepseek-api returned %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}

// ResolveDeepSeekCollege asks the extraction service (via the lightweight
// /api/resolve endpoint — it never triggers extraction) for the canonical
// college entry DeepSeek writes to, plus which section files already exist on
// disk. Falls back to the given name when the service is unreachable.
func ResolveDeepSeekCollege(collegeName, country string) (string, []string) {
	if !DeepSeekEnabled() {
		return collegeName, nil
	}
	base := DeepSeekBaseURL()
	endpoint := fmt.Sprintf(
		"%s/api/resolve?college=%s&country=%s",
		base,
		urlQueryEscape(collegeName),
		urlQueryEscape(country),
	)

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get(endpoint)
	if err != nil {
		log.Printf(" [DeepSeek] resolve failed for %s: %v", collegeName, err)
		return collegeName, DeepSeekSections
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return collegeName, DeepSeekSections
	}

	var out struct {
		College         string   `json:"college"`
		Country         string   `json:"country"`
		Location        string   `json:"location"`
		MissingSections []string `json:"missing_sections"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out); err != nil || out.College == "" {
		return collegeName, DeepSeekSections
	}
	if out.College != collegeName {
		log.Printf(" [DeepSeek] resolved %q -> %q", collegeName, out.College)
	}
	missing := out.MissingSections
	if len(missing) == 0 {
		missing = DeepSeekSections
	}
	return out.College, missing
}

// DeepSeekSectionStatus reports which of the seven sections are already stored
// for a college.
func DeepSeekSectionStatus(collegeName string) (present []string, missing []string, err error) {
	stats, cacheErr := GetCollegeFromCache(collegeName)
	if cacheErr != nil || stats == nil {
		return nil, DeepSeekSections, cacheErr
	}
	present, missing = deepSeekSectionStatusFromStats(stats)
	return present, missing, nil
}

func deepSeekSectionStatusFromStats(stats *models.CollegeStats) (present []string, missing []string) {
	if stats == nil {
		return nil, DeepSeekSections
	}
	for _, section := range DeepSeekSections {
		if payload, ok := stats.DeepSeek[section]; ok && payload != nil {
			present = append(present, section)
			continue
		}
		// The 12-section course-search pipeline stores canonical payloads in
		// files/*.json rather than stats.DeepSeek. Treat those as present too,
		// otherwise the admin orchestrator re-triggers a completed scrape.
		if payload, ok := stats.Files[section+".json"]; ok && payload != nil {
			present = append(present, section)
			continue
		}
		missing = append(missing, section)
	}
	return present, missing
}

func urlQueryEscape(value string) string {
	return url.QueryEscape(value)
}
