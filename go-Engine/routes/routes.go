package routes

import (
	"encoding/json"
	"gobackend/middleware"
	adminroutes "gobackend/routes/admin"
	collegeroutes "gobackend/routes/college"
	"gobackend/services/storage"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"strings"

	"github.com/gorilla/mux"
)

func SetupRoutes() *mux.Router {
	r := mux.NewRouter()
	// Order matters: recovery wraps everything, then headers and body limits.
	r.Use(middleware.RecoveryMiddleware)
	r.Use(middleware.SecurityHeadersMiddleware)
	r.Use(middleware.BodyLimitMiddleware)
	r.Use(middleware.CorsMiddleware)

	setupAssessmentRoutes(r)
	setupBaseRoutes(r)
	setupAuthRoutes(r)
	// Student portal: dashboard summary, profile, Find Your Fit survey,
	// subscription and enquiries. Registered before the proxies so the concrete
	// paths win over any prefix proxy.
	setupStudentRoutes(r)
	setupAIChatRoutes(r)
	setupPublicBlogRoutes(r)
	// QS rankings, the university directory and the on-demand profile endpoints
	// are consumed by the University app; without this call every route 404s.
	setupQSRankingRoutes(r)
	// Live progress sockets returned by search_controller (/ws/college-details/...).
	setupWebSocketRoutes(r)
	collegeroutes.RegisterCollegeRoutes(r)
	adminroutes.RegisterAdminRoutes(r)
	registerAdminManagementRoutes(r)
	setupGreProxy(r)
	setupScraperProxy(r)

	r.PathPrefix("/static/").Handler(http.StripPrefix("/static/",
		http.FileServer(http.Dir("../App/static"))))
	// Uploaded media (blog images). Served from object storage when
	// configured, with the local ./uploads folder as the development fallback.
	r.PathPrefix("/uploads/").Handler(http.StripPrefix("/uploads/", storage.Handler("uploads")))

	// Unknown /api/* paths used to fall through to net/http's plain-text 404
	// with no CORS headers, which makes the browser's fetch() reject instead of
	// resolving a Response. Route the fallback through CORS so the frontend can
	// read the status and degrade gracefully.
	r.NotFoundHandler = middleware.CorsMiddleware(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		// json.Marshal escapes quotes/control chars in the path — string
		// concatenation would let a crafted URL inject arbitrary JSON.
		body, _ := json.Marshal(map[string]string{"error": "Not found", "path": req.URL.Path})
		_, _ = w.Write(body)
	}))

	return r
}

func setupGreProxy(r *mux.Router) {
	greURLStr := os.Getenv("GRE_BACKEND_URL")
	if greURLStr == "" {
		greURLStr = "http://localhost:11000"
	}
	targetURL, err := url.Parse(greURLStr)
	if err != nil {
		return
	}

	proxy := httputil.NewSingleHostReverseProxy(targetURL)

	originalDirector := proxy.Director
	proxy.Director = func(req *http.Request) {
		originalDirector(req)
		req.Header.Set("X-Forwarded-Host", req.Header.Get("Host"))
		req.Host = targetURL.Host
	}

	// Strip backend CORS headers to prevent duplicate headers in response
	proxy.ModifyResponse = func(resp *http.Response) error {
		resp.Header.Del("Access-Control-Allow-Origin")
		resp.Header.Del("Access-Control-Allow-Credentials")
		resp.Header.Del("Access-Control-Allow-Headers")
		resp.Header.Del("Access-Control-Allow-Methods")
		return nil
	}

	proxyHandler := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		proxy.ServeHTTP(w, req)
	})

	// The GRE backend trusts X-User-ID / X-User-Role for identity. Forwarding
	// these paths without auth let anyone spoof those headers and read or
	// modify another student's GRE data. AuthMiddleware clears client-supplied
	// identity headers and sets them from the verified JWT; admin prefixes also
	// require an admin account.
	adminHandler := middleware.AuthMiddleware(middleware.AdminMiddleware(proxyHandler))
	userHandler := middleware.AuthMiddleware(proxyHandler)

	prefixes := []string{
		"/api/admin/tickets",
		"/api/tickets",
		"/api/admin/questions",
		"/api/questions",
		"/api/admin/gre",
		"/api/admin/audit-trail",
		"/api/admin/allocations",
		"/api/allocations",
		"/api/exam",
		"/api/results",
		"/api/gre",
		"/api/analytics",
	}

	for _, p := range prefixes {
		if strings.HasPrefix(p, "/api/admin") {
			r.PathPrefix(p).Handler(adminHandler)
		} else {
			r.PathPrefix(p).Handler(userHandler)
		}
	}
}

func setupScraperProxy(r *mux.Router) {
	scraperURLStr := os.Getenv("SCRAPER_URL")
	if scraperURLStr == "" {
		scraperURLStr = "http://localhost:5000"
	}
	targetURL, err := url.Parse(scraperURLStr)
	if err != nil {
		return
	}

	proxy := httputil.NewSingleHostReverseProxy(targetURL)

	originalDirector := proxy.Director
	proxy.Director = func(req *http.Request) {
		originalDirector(req)
		// The public prefix is /api/scrape; the upstream serves /api/... .
		// Without the strip a client call became /api/scrape/api/find-college.
		req.URL.Path = strings.TrimPrefix(req.URL.Path, "/api/scrape")
		if req.URL.RawPath != "" {
			req.URL.RawPath = strings.TrimPrefix(req.URL.RawPath, "/api/scrape")
		}
		req.Header.Set("X-Forwarded-Host", req.Header.Get("Host"))
		req.Host = targetURL.Host
	}

	proxyHandler := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		proxy.ServeHTTP(w, req)
	})

	// NOTE: /api/dontsettle is served natively by the college controller
	// (controllers/college/dontsettle_controller.go) — the scraper never
	// implemented it, and proxying it broke the filter_university page.
	prefixes := []string{
		"/api/scrape",
	}

	for _, p := range prefixes {
		// Scraping triggers real upstream work. Require a signed-in session so
		// anonymous bots cannot use the API as a free extraction service.
		r.PathPrefix(p).Handler(middleware.AuthMiddleware(proxyHandler))
	}
}
