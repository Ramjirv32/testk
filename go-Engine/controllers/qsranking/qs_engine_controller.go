package qsranking

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	qsrankingsvc "gobackend/services/qsranking"
	"gobackend/utils"
)

// EngineRun starts an on-demand run of the standalone qs Go module.
// Body: {"kind":"ranking|directory", "tier":0-3, "force":bool, "year":int,
//
//	"max_pages":int, "page_size":int, "workers":int}
func EngineRun(w http.ResponseWriter, r *http.Request) {
	var req qsrankingsvc.GoRunRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && r.ContentLength > 0 {
		utils.RespondError(w, http.StatusBadRequest, utils.CodeInvalidRequest, "The request body is not valid JSON. Check it and try again.")
		return
	}
	// Allow query params to override / supply values too.
	q := r.URL.Query()
	if v := q.Get("kind"); v != "" {
		req.Kind = v
	}
	if v, err := strconv.Atoi(q.Get("tier")); err == nil {
		req.Tier = v
	}
	if q.Get("tier1") == "true" {
		req.Tier = 1
	}
	if q.Get("tier2") == "true" {
		req.Tier = 2
	}
	if q.Get("tier3") == "true" {
		req.Tier = 3
	}
	if q.Get("force") == "true" {
		req.Force = true
	}
	if v, err := strconv.Atoi(q.Get("year")); err == nil {
		if v < 2000 || v > 2100 {
			utils.RespondError(w, http.StatusBadRequest, "year must be between 2000 and 2100", "invalid_year")
			return
		}
		req.Year = v
	}
	if v, err := strconv.Atoi(q.Get("max_pages")); err == nil {
		req.MaxPages = v
	}
	if v, err := strconv.Atoi(q.Get("workers")); err == nil {
		req.Workers = v
	}
	if req.Kind == "" {
		req.Kind = "ranking"
	}
	if req.Tier < 0 || req.Tier > 3 {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "tier must be 0, 1, 2 or 3"})
		return
	}

	status, err := qsrankingsvc.StartGoScraper(req)
	if errors.Is(err, qsrankingsvc.ErrGoScraperAlreadyRunning) {
		utils.RespondJSON(w, http.StatusConflict, status)
		return
	}
	if errors.Is(err, qsrankingsvc.ErrQSArtifactArchived) {
		utils.RespondJSON(w, http.StatusConflict, map[string]string{
			"error": err.Error(),
			"code":  "already_archived",
		})
		return
	}
	if err != nil {
		utils.RespondInternalError(w, "qsranking request", err)
		return
	}
	utils.RespondJSON(w, http.StatusAccepted, status)
}

func EngineStatus(w http.ResponseWriter, _ *http.Request) {
	utils.RespondJSON(w, http.StatusOK, qsrankingsvc.GetGoScraperStatus())
}

func EngineAbort(w http.ResponseWriter, _ *http.Request) {
	status, err := qsrankingsvc.AbortGoScraper()
	if err != nil {
		utils.RespondError(w, http.StatusBadRequest, utils.CodeValidationFailed, "The data sent could not be saved. Please review it and try again.")
		return
	}
	utils.RespondJSON(w, http.StatusAccepted, status)
}

// EngineResult returns the saved yearly artifact JSON for kind+year.
// If year is omitted it returns the most recent artifact.
func EngineResult(w http.ResponseWriter, r *http.Request) {
	kind := r.URL.Query().Get("kind")
	if kind == "" {
		kind = "ranking"
	}
	filename, err := qsEngineFilename(kind)
	if err != nil {
		utils.RespondError(w, http.StatusBadRequest, utils.CodeValidationFailed, "The data sent could not be saved. Please review it and try again.")
		return
	}
	moduleDir, err := qsrankingsvc.FindQSModuleDir()
	if err != nil {
		utils.RespondInternalError(w, "qsranking request", err)
		return
	}
	year := 0
	if v, err := strconv.Atoi(r.URL.Query().Get("year")); err == nil {
		year = v
	}
	var path string
	// Bounds-checked before joining into a filesystem path — a negative or
	// absurd year must never resolve to an arbitrary directory.
	if year >= 2000 && year <= 2100 {
		path = filepath.Join(moduleDir, strconv.Itoa(year), filename)
	} else {
		path = findLatestQSArtifact(moduleDir, filename)
	}
	if path == "" {
		// Fresh container: the artifact may only exist in object storage.
		if stored, _, serr := qsrankingsvc.LatestQSArtifactFromStorage(r.Context(), filename); serr == nil {
			path = stored
		}
	}
	if path == "" {
		utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": "no saved " + kind + " artifact found"})
		return
	}
	data, err := qsrankingsvc.ReadQSArtifact(r.Context(), moduleDir, path)
	if err != nil {
		utils.RespondInternalError(w, "qsranking request", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-QS-Artifact", path)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

// EngineResultMeta returns the .meta.json sidecar for the artifact.
func EngineResultMeta(w http.ResponseWriter, r *http.Request) {
	kind := r.URL.Query().Get("kind")
	if kind == "" {
		kind = "ranking"
	}
	filename, err := qsEngineFilename(kind)
	if err != nil {
		utils.RespondError(w, http.StatusBadRequest, utils.CodeValidationFailed, "The data sent could not be saved. Please review it and try again.")
		return
	}
	moduleDir, err := qsrankingsvc.FindQSModuleDir()
	if err != nil {
		utils.RespondInternalError(w, "qsranking request", err)
		return
	}
	year := 0
	if v, err := strconv.Atoi(r.URL.Query().Get("year")); err == nil {
		year = v
	}
	metaName := filename[:len(filename)-len(".json")] + ".meta.json"
	var path string
	if year > 0 {
		path = filepath.Join(moduleDir, strconv.Itoa(year), metaName)
	} else {
		path = findLatestQSArtifact(moduleDir, metaName)
	}
	if path == "" {
		if stored, _, serr := qsrankingsvc.LatestQSArtifactFromStorage(r.Context(), metaName); serr == nil {
			path = stored
		}
	}
	if path == "" {
		utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": "no meta artifact found"})
		return
	}
	data, err := qsrankingsvc.ReadQSArtifact(r.Context(), moduleDir, path)
	if err != nil {
		utils.RespondInternalError(w, "qsranking request", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

// EngineLogs tails the current run's log file.
func EngineLogs(w http.ResponseWriter, r *http.Request) {
	status := qsrankingsvc.GetGoScraperStatus()
	if status.LogPath == "" {
		utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": "no run has been started yet"})
		return
	}
	data, err := qsrankingsvc.ReadQSLog(r.Context(), status.LogPath)
	if err != nil {
		utils.RespondInternalError(w, "qsranking request", err)
		return
	}
	lines := 200
	if v, err := strconv.Atoi(r.URL.Query().Get("lines")); err == nil && v > 0 {
		lines = v
	}
	all := splitLines(string(data))
	if len(all) > lines {
		all = all[len(all)-lines:]
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{
		"running":    status.Running,
		"log_path":   status.LogPath,
		"lines":      all,
		"updated_at": time.Now().UTC().Format(time.RFC3339),
	})
}

func qsEngineFilename(kind string) (string, error) {
	switch kind {
	case "ranking":
		return "qs-qsranking.json", nil
	case "directory":
		return "qs-directory.json", nil
	default:
		return "", errors.New("invalid kind (expected ranking|directory)")
	}
}

func findLatestQSArtifact(moduleDir, filename string) string {
	entries, err := os.ReadDir(moduleDir)
	if err != nil {
		return ""
	}
	best := 0
	bestPath := ""
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		year, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		p := filepath.Join(moduleDir, e.Name(), filename)
		if _, err := os.Stat(p); err == nil && year > best {
			best = year
			bestPath = p
		}
	}
	return bestPath
}

func splitLines(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	if start < len(s) {
		out = append(out, s[start:])
	}
	return out
}
