package middleware

import (
	"net/http"
	"strings"

	"gobackend/services/audit"
)

type statusRecorder struct {
	http.ResponseWriter
	status int
}

// Unwrap lets http.ResponseController (e.g. per-request write deadlines on
// long-running admin endpoints) reach the real connection through this
// wrapper.
func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

// AuditMiddleware records every successful mutating admin request. Recording at
// the router level means no individual handler can forget to log, and the trail
// covers actions added later too.
func AuditMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			next.ServeHTTP(w, r)
			return
		}
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		if rec.status < 200 || rec.status >= 300 {
			return
		}
		actorID, _ := r.Context().Value(UserIDKey).(string)
		actorEmail, _ := r.Context().Value(UserEmailKey).(string)
		if actorEmail == "" {
			actorEmail = r.Header.Get("X-User-Email")
		}
		entity, entityID, action := describeAdminPath(r.URL.Path, r.Method)
		audit.Log(actorID, actorEmail, action, entity, entityID, auditClientIP(r), map[string]interface{}{
			"method": r.Method,
			"path":   r.URL.Path,
		})
	})
}

// describeAdminPath turns /api/admin/payments/abc/refund into
// entity=payments, id=abc, action=payments.refund.
func describeAdminPath(path, method string) (entity, id, action string) {
	p := strings.TrimPrefix(path, "/api/admin/")
	p = strings.Trim(p, "/")
	if p == "" {
		return "admin", "", strings.ToLower(method)
	}
	parts := strings.Split(p, "/")
	entity = parts[0]
	if len(parts) > 1 {
		second := parts[1]
		if !looksLikeID(second) && second != "" {
			action = entity + "." + second
		} else {
			id = second
		}
	}
	if len(parts) > 2 {
		if id == "" {
			id = parts[1]
		}
		action = entity + "." + parts[2]
	}
	if action == "" {
		action = entity + "." + strings.ToLower(method)
	}
	return entity, id, action
}

func looksLikeID(s string) bool {
	if len(s) == 24 || len(s) == 32 {
		return true
	}
	if len(s) > 12 && (strings.ContainsAny(s, "-") || len(s) >= 20) {
		return true
	}
	return false
}

func auditClientIP(r *http.Request) string {
	if fwd := r.Header.Get("X-Forwarded-For"); fwd != "" {
		return strings.TrimSpace(strings.Split(fwd, ",")[0])
	}
	host := r.RemoteAddr
	if i := strings.LastIndex(host, ":"); i > 0 {
		host = host[:i]
	}
	return host
}
