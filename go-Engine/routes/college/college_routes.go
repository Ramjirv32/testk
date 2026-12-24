package college

import (
	"net/http"
	"time"

	"gobackend/controllers/college"
	"gobackend/middleware"

	"github.com/gorilla/mux"
)

func RegisterCollegeRoutes(r *mux.Router) {
	// Base Stats & Info
	r.HandleFunc("/api/college-statistics", college.GetCollegeStatistics).Methods("GET", "OPTIONS")
	// Rich per-section files for the public college-details page, served
	// natively from college_details (the old scraper proxy chain 404'd).
	r.HandleFunc("/api/find-college", college.FindCollege).Methods("GET", "OPTIONS")
	r.HandleFunc("/api/file", college.GetCollegeFile).Methods("GET", "OPTIONS")
	r.HandleFunc("/api/countries", college.GetCountries).Methods("GET", "OPTIONS")
	r.HandleFunc("/api/colleges-by-country", college.GetCollegesByCountry).Methods("GET", "OPTIONS")
	// Public country → ISO currency map for the survey budget picker.
	r.HandleFunc("/api/country-currencies", college.GetCountryCurrencies).Methods("GET", "OPTIONS")

	// DeepSeek extraction schema ingestion (7 sections). The ingest route is a
	// machine-to-machine call authenticated by INTERNAL_API_KEY inside the
	// handler (no user session), so it must stay outside AuthMiddleware.
	r.HandleFunc("/api/ingest/deepseek", college.IngestDeepSeek).Methods("POST", "OPTIONS")
	r.Handle("/api/college/deepseek-sections", middleware.AuthMiddleware(http.HandlerFunc(college.GetDeepSeekSections))).Methods("GET", "OPTIONS")

	// DeepSeek extraction service proxy (single origin for the frontend).
	// /api/extract/{section} runs real LLM extraction upstream, so both proxy
	// routes are rate limited per IP — orchestrate's own limit must not be
	// trivially bypassed through them.
	extractLimiter := middleware.RateLimit(15, time.Hour)
	// These proxies run real upstream LLM extraction. Require a signed-in
	// session in addition to the per-IP cap; an anonymous visitor should never
	// be able to spend extraction credits.
	extractHandler := func(h http.Handler) http.Handler {
		return extractLimiter(middleware.AuthMiddleware(h))
	}
	r.Handle("/api/college", extractHandler(http.HandlerFunc(college.DeepSeekCollegeProxy))).Methods("GET", "POST", "OPTIONS")
	r.Handle("/api/extract/{section}", extractHandler(http.HandlerFunc(college.DeepSeekCollegeProxy))).Methods("GET", "POST", "OPTIONS")

	// College Validation
	r.HandleFunc("/api/college/validate", college.ValidateCollegeName).Methods("POST", "OPTIONS")
	r.HandleFunc("/api/college/search-flow", college.CollegeSearchFlowHandler).Methods("GET", "POST", "OPTIONS")
	r.HandleFunc("/api/college/section-status", college.GetCollegeSectionStatusHandler).Methods("GET", "OPTIONS")
	r.HandleFunc("/api/college/section-history", college.GetCollegeSectionHistory).Methods("GET", "OPTIONS")

	// Don't Settle institute directory (/filter_university). Served natively —
	// these used to be proxied to a scraper that never implemented them, so the
	// page was permanently broken.
	r.HandleFunc("/api/dontsettle/data", college.DontSettleData).Methods("GET", "POST", "OPTIONS")
	// The Next.js /api/dontsettle route forwards to /api/dontsettle/data, but
	// a bare /api/dontsettle hit should behave the same instead of 404ing.
	r.HandleFunc("/api/dontsettle", college.DontSettleData).Methods("GET", "POST", "OPTIONS")
	r.HandleFunc("/api/dontsettle/countries", college.DontSettleCountries).Methods("GET", "OPTIONS")
	r.HandleFunc("/api/dontsettle/locations", college.DontSettleLocations).Methods("GET", "OPTIONS")
	r.HandleFunc("/api/dontsettle/disciplines", college.DontSettleDisciplines).Methods("GET", "OPTIONS")

	// Public currency list for the multi-currency selector (rates auto-update
	// daily; admin edits through masters CRUD are locked against overwrites).
	r.HandleFunc("/api/currencies", college.GetCurrencies).Methods("GET", "OPTIONS")

	// Search
	r.HandleFunc("/api/all-colleges", college.GetAllColleges).Methods("GET", "OPTIONS")
	r.HandleFunc("/api/colleges/search", college.SearchColleges).Methods("GET", "OPTIONS")
	r.HandleFunc("/api/compare", college.CompareColleges).Methods("GET", "OPTIONS")
	r.HandleFunc("/api/attendances", college.ListAttendances).Methods("GET", "OPTIONS")

	// Academic Orchestrator — triggers paid LLM extraction. It is rate limited
	// per IP AND requires a signed-in session; a public GET let anonymous bots
	// burn provider credits.
	r.Handle("/api/college/orchestrate",
		middleware.RateLimit(15, time.Hour)(
			middleware.AuthMiddleware(http.HandlerFunc(college.OrchestrateCollege)))).Methods("GET", "OPTIONS")

	// Analytics
	r.HandleFunc("/api/most-searched", college.GetMostSearchedColleges).Methods("GET", "OPTIONS")

	// System health
	r.HandleFunc("/api/health", college.HealthCheck).Methods("GET", "OPTIONS")
}
