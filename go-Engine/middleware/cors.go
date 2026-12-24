package middleware

import (
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
)

// Allowed origins for CORS
var AllowedOrigins = map[string]bool{
	// Local development
	"http://localhost:3000": true,
	"http://localhost:3001": true,
	"http://localhost:7000": true,
	"http://localhost:7500": true,
	"http://localhost:9000": true,
	"http://localhost:8501": true,
	"http://127.0.0.1:3000": true,
	"http://127.0.0.1:3001": true,
	"http://127.0.0.1:7000": true,
	"http://127.0.0.1:7500": true,
	"http://127.0.0.1:9000": true,
	"http://127.0.0.1:8501": true,
	// Production domains
	"https://ai.cloudlab.works":                 true,
	"https://tru.cloudlab.works":                true,
	"http://tru.cloudlab.works":                 true,
	"http://toprankinguniversity.com":           true,
	"http://www.toprankinguniversity.com":       true,
	"https://api.cloudlab.works":                true,
	"https://gre-f.cloudlab.works":              true,
	"https://gre-b.cloudlab.works":              true,
	"https://toprankinguniversity.com":          true,
	"https://www.toprankinguniversity.com":      true,
	"https://learning.toprankinguniversity.com": true,
}

// loadExtraOrigins merges deployment-specific origins from ALLOWED_ORIGINS
// (comma-separated) so a new host never requires a code change. The built-in
// list stays as the default for local development and the existing domains.
func loadExtraOrigins() {
	raw := strings.TrimSpace(os.Getenv("ALLOWED_ORIGINS"))
	if raw == "" {
		return
	}
	for _, origin := range strings.Split(raw, ",") {
		origin = strings.TrimRight(strings.TrimSpace(origin), "/")
		if origin == "" {
			continue
		}
		AllowedOrigins[origin] = true
	}
	log.Printf("CORS: %d deployment origin(s) added from ALLOWED_ORIGINS", len(strings.Split(raw, ",")))
}

// The .env file is loaded by main(), after package init, so the merge must be
// lazy: the first CORS check performs it exactly once.
var corsOnce sync.Once

func ensureExtraOrigins() { corsOnce.Do(loadExtraOrigins) }

// IsAllowedOrigin reports whether an Origin may receive credentialed
// responses. Only exact allowlist entries are accepted; empty origins (native
// clients, curl, server-to-server) are allowed because they carry no browser
// session. Wildcard subdomain matching is intentionally not supported.
func IsAllowedOrigin(origin string) bool {
	ensureExtraOrigins()
	if origin == "" {
		return true
	}
	return AllowedOrigins[origin]
}

func CorsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// WebSocket upgrade requests must NOT have response headers written before
		// gorilla/websocket calls Upgrade() — skip CORS injection for WS paths.
		isWebSocket := strings.EqualFold(r.Header.Get("Upgrade"), "websocket")
		if isWebSocket {
			next.ServeHTTP(w, r)
			return
		}

		origin := r.Header.Get("Origin")

		isAllowed := IsAllowedOrigin(origin)

		// Check if origin is in whitelist
		if isAllowed {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS, PATCH")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Requested-With")
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Access-Control-Max-Age", "3600")
		} else if origin != "" {
			// Log rejected requests for security audit
			log.Printf("  SECURITY: Rejected CORS request from unauthorized origin: %s | Path: %s | Method: %s", origin, r.URL.Path, r.Method)
		}

		// CSRF guard: credentialed cookies may be SameSite=None in the split
		// site/API deployment, so a cross-site POST would still carry the
		// session. Reject unsafe methods from an origin that is not allowlisted.
		// Requests without an Origin (curl, server-to-server) are unaffected.
		if origin != "" && !isAllowed {
			switch r.Method {
			case http.MethodGet, http.MethodHead, http.MethodOptions:
			default:
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write([]byte(`{"error":"This origin is not allowed to change data."}`))
				return
			}
		}

		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		next.ServeHTTP(w, r)
	})
}
