package qsranking

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	collegesvc "gobackend/services/college"
	"gobackend/services/rag"
	"gobackend/services/storage"
)

var ErrGoScraperAlreadyRunning = errors.New("QS Go scraper is already running")

// ErrQSArtifactArchived means the requested edition already lives in object
// storage, so a non-force run must reuse it instead of scraping again.
var ErrQSArtifactArchived = errors.New("QS artifact is already archived in object storage")

// GoRunRequest describes an on-demand run of the standalone qs Go module.
type GoRunRequest struct {
	Kind     string `json:"kind"` // ranking | directory
	Tier     int    `json:"tier"` // 0=cascade, 1,2,3
	Force    bool   `json:"force"`
	Year     int    `json:"year"`
	MaxPages int    `json:"max_pages"`
	PageSize int    `json:"page_size"`
	Workers  int    `json:"workers"`
}

type GoRunStatus struct {
	Running    bool       `json:"running"`
	PID        int        `json:"pid,omitempty"`
	Kind       string     `json:"kind"`
	Tier       int        `json:"tier"`
	Force      bool       `json:"force"`
	Year       int        `json:"year,omitempty"`
	Args       []string   `json:"args"`
	ModuleDir  string     `json:"module_dir"`
	LogPath    string     `json:"log_path"`
	ResultPath string     `json:"result_path,omitempty"`
	StartedAt  *time.Time `json:"started_at,omitempty"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
	ExitCode   *int       `json:"exit_code,omitempty"`
	LastError  string     `json:"last_error,omitempty"`
}

var goRunnerState = struct {
	sync.Mutex
	status GoRunStatus
	cmd    *exec.Cmd
}{status: GoRunStatus{}}

func GetGoScraperStatus() GoRunStatus {
	goRunnerState.Lock()
	defer goRunnerState.Unlock()
	return goRunnerState.status
}

// FindQSModuleDir locates the standalone `qs` Go module (go.mod: module qs_scraper).
// Resolution order: QS_MODULE_DIR env → walk upward from cwd looking for a `qs`
// directory containing its own go.mod with `module qs_scraper`.
func FindQSModuleDir() (string, error) {
	if env := strings.TrimSpace(os.Getenv("QS_MODULE_DIR")); env != "" {
		if isQSModuleDir(env) {
			abs, _ := filepath.Abs(env)
			return abs, nil
		}
		return "", fmt.Errorf("QS_MODULE_DIR %q does not contain the qs_scraper Go module", env)
	}
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		candidate := filepath.Join(dir, "qs")
		if isQSModuleDir(candidate) {
			return candidate, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return "", errors.New("qs module directory not found (set QS_MODULE_DIR)")
}

func isQSModuleDir(dir string) bool {
	data, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "module qs_scraper") {
			return true
		}
	}
	return false
}

func goResultFilename(kind string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "ranking":
		return "qs-qsranking.json", nil
	case "directory":
		return "qs-directory.json", nil
	default:
		return "", fmt.Errorf("invalid kind %q (expected ranking|directory)", kind)
	}
}

func buildGoScraperArgs(req GoRunRequest) ([]string, error) {
	filename, err := goResultFilename(req.Kind)
	if err != nil {
		return nil, err
	}
	args := []string{"run", "."}
	if strings.EqualFold(req.Kind, "ranking") {
		args = append(args, "--ranking")
	} else {
		args = append(args, "--directory")
	}
	if req.Tier >= 1 && req.Tier <= 3 {
		args = append(args, "--tier", strconv.Itoa(req.Tier))
	}
	if req.Force {
		args = append(args, "--force")
	}
	if req.Year > 0 {
		args = append(args, "--year", strconv.Itoa(req.Year))
	}
	if req.MaxPages > 0 {
		args = append(args, "--max-pages", strconv.Itoa(req.MaxPages))
	}
	if req.PageSize > 0 {
		args = append(args, "--page-size", strconv.Itoa(req.PageSize))
	}
	if req.Workers > 0 {
		args = append(args, "--workers", strconv.Itoa(req.Workers))
	}
	_ = filename
	return args, nil
}

// StartGoScraper launches `go run . --ranking|--directory ...` inside the qs module.
// It runs asynchronously; poll GetGoScraperStatus for completion. The result JSON is
// imported into MongoDB automatically after a successful ranking/directory run.
func StartGoScraper(req GoRunRequest) (GoRunStatus, error) {
	goRunnerState.Lock()
	defer goRunnerState.Unlock()
	if goRunnerState.status.Running {
		return goRunnerState.status, ErrGoScraperAlreadyRunning
	}

	if req.Kind == "" {
		req.Kind = "ranking"
	}
	args, err := buildGoScraperArgs(req)
	if err != nil {
		return goRunnerState.status, err
	}
	moduleDir, err := FindQSModuleDir()
	if err != nil {
		return goRunnerState.status, err
	}

	// Object storage is the durable store. Before launching a potentially
	// long scrape, reuse an archived edition instead of re-scraping it.
	if !req.Force && storage.Enabled() {
		settings, _ := LoadScheduleSettings(context.Background())
		targetYear := settings.ScrapeYear(time.Now().UTC())
		if req.Year > 0 {
			targetYear = req.Year
		}
		if filename, ferr := goResultFilename(req.Kind); ferr == nil {
			statCtx, statCancel := context.WithTimeout(context.Background(), 5*time.Second)
			_, statErr := storage.Stat(statCtx, fmt.Sprintf("qs/%d/%s", targetYear, filename))
			statCancel()
			if statErr == nil {
				return goRunnerState.status, fmt.Errorf("%w: %s %d — enable Force re-scrape to run it again", ErrQSArtifactArchived, req.Kind, targetYear)
			}
		}
	}

	// Apply the admin schedule (year switch date) before the run starts.
	if settings, serr := LoadScheduleSettings(context.Background()); serr == nil {
		if werr := WriteUpdateMeta(moduleDir, settings); werr != nil {
			fmt.Fprintf(os.Stderr, "write update_meta.json: %v\n", werr)
		}
	}

	logDir := filepath.Join(moduleDir, "logs")
	if err := os.MkdirAll(logDir, 0755); err != nil {
		return goRunnerState.status, fmt.Errorf("create QS log directory: %w", err)
	}
	logPath := filepath.Join(logDir, fmt.Sprintf("qs_engine_%s.log", strings.ToLower(req.Kind)))
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return goRunnerState.status, fmt.Errorf("open QS log file: %w", err)
	}
	fmt.Fprintf(logFile, "\n[%s] go run . %s\n", time.Now().UTC().Format(time.RFC3339), strings.Join(args[2:], " "))

	// Prefer the prebuilt static scraper shipped in the image; fall back to
	// `go run .` for local development where only the source exists.
	cmd := exec.Command("go", args...)
	if bin := filepath.Join(moduleDir, "qs_scraper"); fileExists(bin) {
		cmd = exec.Command(bin, args[2:]...)
	}
	cmd.Dir = moduleDir
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.Env = append(os.Environ(), "QS_MANAGED_BY_GO_ENGINE=1")

	if err := cmd.Start(); err != nil {
		logFile.Close()
		return goRunnerState.status, fmt.Errorf("start qs scraper: %w", err)
	}

	now := time.Now().UTC()
	goRunnerState.status = GoRunStatus{
		Running:   true,
		PID:       cmd.Process.Pid,
		Kind:      strings.ToLower(req.Kind),
		Tier:      req.Tier,
		Force:     req.Force,
		Year:      req.Year,
		Args:      args[2:],
		ModuleDir: moduleDir,
		LogPath:   logPath,
		StartedAt: &now,
	}
	goRunnerState.cmd = cmd

	go waitForGoScraper(cmd, logFile, strings.ToLower(req.Kind), req.Year)
	return goRunnerState.status, nil
}

func waitForGoScraper(cmd *exec.Cmd, logFile *os.File, kind string, reqYear int) {
	err := cmd.Wait()
	finishedAt := time.Now().UTC()
	exitCode := cmd.ProcessState.ExitCode()

	moduleDir := ""
	goRunnerState.Lock()
	moduleDir = goRunnerState.status.ModuleDir
	goRunnerState.Unlock()

	resultPath := ""
	lastErr := ""
	if exitCode == 0 {
		if filename, ferr := goResultFilename(kind); ferr == nil {
			year := reqYear
			if year <= 0 {
				year = detectQSResultYear(moduleDir, filename)
			}
			if year > 0 {
				resultPath = filepath.Join(moduleDir, strconv.Itoa(year), filename)
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
				var ierr error
				switch kind {
				case "ranking":
					_, ierr = ImportRankingsFile(ctx, resultPath)
				case "directory":
					_, ierr = ImportDirectoryFile(ctx, resultPath)
				}
				cancel()
				if ierr != nil {
					lastErr = fmt.Sprintf("MongoDB import failed: %v", ierr)
					fmt.Fprintf(logFile, "MongoDB import failed: %s\n", lastErr)
				} else {
					fmt.Fprintf(logFile, "MongoDB import complete from %s\n", resultPath)
					// A new QS edition must reach My Colleges without a second
					// manual click. Without this the table stayed on the old
					// edition until someone pressed "Sync QS".
					if kind == "ranking" {
						if sres, serr := collegesvc.SyncQSColleges(); serr != nil {
							fmt.Fprintf(logFile, "My Colleges QS sync failed: %v\n", serr)
							log.Printf(" My Colleges QS sync after scrape failed: %v", serr)
						} else {
							fmt.Fprintf(logFile, "My Colleges QS sync: %d matched, %d added, %d merged, %d retired\n",
								sres.Matched, sres.Inserted, sres.Merged, sres.Stale)
						}
					}
					go func() {
						syncCtx, syncCancel := context.WithTimeout(context.Background(), 10*time.Minute)
						defer syncCancel()
						if _, rerr := rag.RunSyncNow(syncCtx); rerr != nil {
							log.Printf(" RAG sync after QS scrape failed: %v", rerr)
						}
					}()
				}
			}
		}
	}
	fmt.Fprintf(logFile, "[%s] qs scraper finished with exit code %d\n", finishedAt.Format(time.RFC3339), exitCode)
	_ = logFile.Close()

	// The container disk is ephemeral: copy the result JSON and logs to the
	// object store so downloads/imports survive a restart.
	MirrorQSArtifactsAsync(moduleDir)

	goRunnerState.Lock()
	defer goRunnerState.Unlock()
	goRunnerState.status.Running = false
	goRunnerState.status.FinishedAt = &finishedAt
	goRunnerState.status.ExitCode = &exitCode
	goRunnerState.status.ResultPath = resultPath
	goRunnerState.cmd = nil
	switch {
	case err != nil:
		goRunnerState.status.LastError = err.Error()
	case lastErr != "":
		goRunnerState.status.LastError = lastErr
	default:
		goRunnerState.status.LastError = ""
	}
}

// latestQSArtifactPath returns the most recent <qs>/<year>/<filename> path, or "".
func latestQSArtifactPath(moduleDir, filename string) string {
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

// detectQSResultYear picks the most recent <qs>/<year>/<filename> artifact.
func detectQSResultYear(moduleDir, filename string) int {
	entries, err := os.ReadDir(moduleDir)
	if err != nil {
		return 0
	}
	best := 0
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		year, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		if _, err := os.Stat(filepath.Join(moduleDir, e.Name(), filename)); err == nil && year > best {
			best = year
		}
	}
	return best
}

func AbortGoScraper() (GoRunStatus, error) {
	goRunnerState.Lock()
	defer goRunnerState.Unlock()
	if !goRunnerState.status.Running || goRunnerState.cmd == nil || goRunnerState.cmd.Process == nil {
		return goRunnerState.status, errors.New("no active QS scraper run")
	}
	if err := goRunnerState.cmd.Process.Kill(); err != nil {
		return goRunnerState.status, fmt.Errorf("abort qs scraper: %w", err)
	}
	return goRunnerState.status, nil
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
