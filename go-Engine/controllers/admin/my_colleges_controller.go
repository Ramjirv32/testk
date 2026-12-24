package admin

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	collegesvc "gobackend/services/college"
	"gobackend/utils"

	"github.com/gorilla/mux"
)

func AdminListMyColleges(w http.ResponseWriter, r *http.Request) {
	p := utils.ParsePageParams(r, 25, 200)
	q := r.URL.Query()
	source := strings.TrimSpace(q.Get("source"))
	rows, total, err := collegesvc.ListMyColleges(p.Query, strings.TrimSpace(q.Get("country")), strings.TrimSpace(q.Get("status")), source, p.Page, p.Limit)
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not load My Colleges"})
		return
	}
	qsInfo := collegesvc.ResolveLatestQSYear(0)
	utils.RespondJSON(w, http.StatusOK, utils.WithPageMetadata(map[string]interface{}{
		"colleges": utils.JSONSafe(rows), "count": len(rows), "target_year": collegesvc.MyCollegeTargetYear(),
		"qs_year": collegesvc.LatestQSYear(), "qs_years": qsInfo.Years, "qs_fallback": qsInfo.Fallback,
	}, total, p))
}

func AdminImportMyColleges(w http.ResponseWriter, r *http.Request) {
	n, err := collegesvc.ImportMyColleges()
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"message": "My Colleges imported.", "count": n})
}

func AdminGetMyCollege(w http.ResponseWriter, r *http.Request) {
	doc, err := collegesvc.GetMyCollege(mux.Vars(r)["id"])
	if err != nil {
		utils.RespondJSON(w, http.StatusNotFound, map[string]string{"error": "My College not found"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"college": utils.JSONSafe(doc)})
}

func AdminRunMyCollege(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Force    bool     `json:"force"`
		Sections []string `json:"sections"`
		Year     int      `json:"year"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	job, err := collegesvc.RunMyCollege(mux.Vars(r)["id"], body.Force, body.Sections, body.Year)
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	message := "Scrape job created."
	if job["skipped"] == true {
		message = fmt.Sprintf("Skipped: already done for %v. Use Force to re-run.", job["year"])
	}
	if job["deduplicated"] == true {
		message = "A run for this college and year is already in progress."
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"message": message, "job": utils.JSONSafe(job)})
}

func AdminBulkRunMyColleges(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Slugs    []string `json:"slugs"`
		All      bool     `json:"all"`
		Force    bool     `json:"force"`
		Sections []string `json:"sections"`
		Year     int      `json:"year"`
		Q        string   `json:"q"`
		Country  string   `json:"country"`
		Status   string   `json:"status"`
		Source   string   `json:"source"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	if body.All {
		// Large selections go through the durable cursor runner instead of
		// flooding the worker queues.
		run, err := collegesvc.StartBulkRun(body.Force, body.Sections, body.Year, body.Q, body.Country, body.Status, body.Source)
		if err != nil {
			utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"message": "Bulk run started.", "bulk_run": run, "jobs": []interface{}{}})
		return
	}
	if len(body.Slugs) == 0 {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "slugs are required"})
		return
	}
	if len(body.Slugs) > 50 {
		body.Slugs = body.Slugs[:50]
	}
	jobs := make([]interface{}, 0, len(body.Slugs))
	errsOut := make([]string, 0)
	for _, slug := range body.Slugs {
		job, err := collegesvc.RunMyCollege(slug, body.Force, body.Sections, body.Year)
		if err != nil {
			errsOut = append(errsOut, slug+": "+err.Error())
			continue
		}
		jobs = append(jobs, job)
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"message": "Bulk run submitted.", "jobs": jobs, "errors": errsOut})
}
func AdminRunAllMyColleges(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Force    bool     `json:"force"`
		Sections []string `json:"sections"`
		Year     int      `json:"year"`
		Q        string   `json:"q"`
		Country  string   `json:"country"`
		Status   string   `json:"status"`
		Source   string   `json:"source"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	run, err := collegesvc.StartBulkRun(body.Force, body.Sections, body.Year, body.Q, body.Country, body.Status, body.Source)
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"message": "Run-all started in the background.", "run": run})
}
func AdminListBulkRuns(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	runs, err := collegesvc.ListBulkRuns(limit)
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"runs": runs})
}

func AdminCancelBulkRun(w http.ResponseWriter, r *http.Request) {
	if err := collegesvc.CancelBulkRun(mux.Vars(r)["id"]); err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]string{"message": "Bulk run cancelled."})
}

func AdminScheduleMyCollege(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Enabled  bool     `json:"enabled"`
		Force    bool     `json:"force"`
		NextRun  string   `json:"next_run_at"`
		Sections []string `json:"sections"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	t, err := time.Parse(time.RFC3339, body.NextRun)
	if err != nil {
		t = time.Now().Add(24 * time.Hour)
	}
	if err := collegesvc.SetMyCollegeSchedule(mux.Vars(r)["id"], body.Enabled, body.Force, t, body.Sections); err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]string{"message": "Schedule saved."})
}

func AdminSyncMyColleges(w http.ResponseWriter, r *http.Request) {
	collegesvc.SyncRunningJobs()
	utils.RespondJSON(w, http.StatusOK, map[string]string{"message": "Sync requested."})
}

func AdminMyCollegeCountries(w http.ResponseWriter, r *http.Request) {
	rows, err := collegesvc.ListMyCollegeCountries()
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not load countries"})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"countries": rows})
}

func AdminGetMyCollegeSchedule(w http.ResponseWriter, r *http.Request) {
	doc, err := collegesvc.GetMyCollegeSchedule(mux.Vars(r)["id"])
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if doc == nil {
		utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"schedule": nil})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"schedule": utils.JSONSafe(doc)})
}

func AdminBulkScheduleMyColleges(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Slugs    []string `json:"slugs"`
		All      bool     `json:"all"`
		Enabled  bool     `json:"enabled"`
		Force    bool     `json:"force"`
		NextRun  string   `json:"next_run_at"`
		Sections []string `json:"sections"`
		Q        string   `json:"q"`
		Country  string   `json:"country"`
		Status   string   `json:"status"`
		Source   string   `json:"source"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	t, err := time.Parse(time.RFC3339, body.NextRun)
	if err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "next_run_at must be RFC3339"})
		return
	}
	slugs := body.Slugs
	if body.All {
		slugs, err = collegesvc.ResolveMyCollegeSlugs(body.Q, body.Country, body.Status, body.Source, 5000)
		if err != nil {
			utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
	}
	if len(slugs) == 0 {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "no colleges selected"})
		return
	}
	ok, errs := collegesvc.BulkScheduleMyColleges(slugs, body.Enabled, body.Force, t, body.Sections)
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"message": "Schedules saved.", "scheduled": ok, "errors": errs})
}

func AdminMyCollegeYears(w http.ResponseWriter, r *http.Request) {
	doc, err := collegesvc.GetMyCollegeYears(mux.Vars(r)["id"])
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	utils.RespondJSON(w, http.StatusOK, utils.JSONSafe(doc).(map[string]interface{}))
}

func AdminGetMyCollegeSettings(w http.ResponseWriter, r *http.Request) {
	utils.RespondJSON(w, http.StatusOK, collegesvc.GetMyCollegeSettings())
}

func AdminSetMyCollegeSettings(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Cutoff string `json:"cutoff"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	if err := collegesvc.SetMyCollegeCutoff(body.Cutoff); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	utils.RespondJSON(w, http.StatusOK, collegesvc.GetMyCollegeSettings())
}

func AdminDownloadMyCollegeTemplate(w http.ResponseWriter, r *http.Request) {
	data, err := collegesvc.BuildMyCollegeImportTemplate()
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="my-colleges-template.xlsx"`)
	_, _ = w.Write(data)
}

func AdminUploadMyCollegeExcel(w http.ResponseWriter, r *http.Request) {
	const maxUpload = 20 << 20
	// Cap the whole request, not just the multipart memory buffer.
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload)
	if err := r.ParseMultipartForm(maxUpload); err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "file is too large or unreadable (max 20 MB)"})
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "file is required"})
		return
	}
	defer file.Close()
	name := strings.ToLower(header.Filename)
	if !strings.HasSuffix(name, ".xlsx") && !strings.HasSuffix(name, ".xlsm") && !strings.HasSuffix(name, ".csv") {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "only .xlsx, .xlsm or .csv files are accepted"})
		return
	}
	if header.Size <= 0 {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "the file is empty"})
		return
	}
	data, err := io.ReadAll(io.LimitReader(file, maxUpload))
	if err != nil || len(data) == 0 {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": "could not read the file"})
		return
	}
	result, err := collegesvc.ImportMyCollegesFile(data)
	if err != nil {
		utils.RespondJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{
		"message": fmt.Sprintf("Imported %s: %d added, %d updated, %d skipped", header.Filename, result.Inserted, result.Updated, result.Skipped),
		"result":  result,
	})
}

func AdminListScrapeJobs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit := 50
	if v := q.Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			limit = n
		}
	}
	rows, err := collegesvc.ListScrapeJobs(q.Get("college_slug"), q.Get("status"), limit)
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{"jobs": rows, "count": len(rows)})
}

func AdminMergeDuplicateMyColleges(w http.ResponseWriter, r *http.Request) {
	dry := true
	if v := r.URL.Query().Get("dry_run"); v == "false" || v == "0" {
		dry = false
	}
	res, err := collegesvc.MergeDuplicateMyColleges(dry)
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	utils.RespondJSON(w, http.StatusOK, res)
}

func AdminSyncQSColleges(w http.ResponseWriter, r *http.Request) {
	res, err := collegesvc.SyncQSColleges()
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{
		"message": fmt.Sprintf("QS %d synced: %d matched, %d added, %d updated, %d merged, %d retired, %d skipped",
			res.QSYear, res.Matched, res.Inserted, res.Updated, res.Merged, res.Stale, res.Skipped),
		"result": res,
	})
}

func AdminBackfillCollegeDetails(w http.ResponseWriter, r *http.Request) {
	// Publishing ~1,400 colleges takes minutes; the server's global 120s
	// WriteTimeout would kill the response mid-run (the work itself
	// continues, but the admin sees a network error). Extend this
	// request's write deadline instead of raising the global timeout.
	if rc := http.NewResponseController(w); rc != nil {
		_ = rc.SetWriteDeadline(time.Now().Add(20 * time.Minute))
	}
	rep, err := collegesvc.BackfillCollegeDetails()
	if err != nil {
		utils.RespondJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	utils.RespondJSON(w, http.StatusOK, map[string]interface{}{
		"message": fmt.Sprintf("Published %d new, refreshed %d, skipped %d, failed %d",
			rep.Inserted, rep.Refreshed, rep.Skipped, rep.Failed),
		"result": rep,
	})
}
