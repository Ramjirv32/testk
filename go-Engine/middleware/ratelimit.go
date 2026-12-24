package middleware

import (
	"bytes"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"gobackend/utils"
)

// Simple in-memory sliding-window rate limiters (one per IP, one per email).
// Good enough for a single-instance dev/demo backend.
type rateBucket struct {
	timestamps []time.Time
}

type limiterState struct {
	mu      sync.Mutex
	buckets map[string]*rateBucket
}

var (
	ipLimiter    = limiterState{buckets: map[string]*rateBucket{}}
	emailLimiter = limiterState{buckets: map[string]*rateBucket{}}
)

func clientIP(r *http.Request) string {
	// Honor X-Forwarded-For only when the direct peer is loopback (the local
	// reverse proxy). Otherwise the header is client-controlled and any IP
	// rotation trivially bypasses the limit.
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		if fwd := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); fwd != "" {
			if fwdIP := strings.TrimSpace(strings.Split(fwd, ",")[0]); fwdIP != "" {
				return fwdIP
			}
		}
	}
	return host
}

// sweepLocked drops buckets whose newest timestamp is older than the window,
// so the map cannot grow without bound under key churn.
func (l *limiterState) sweepLocked(window time.Duration, now time.Time) {
	if len(l.buckets) < 10000 {
		return
	}
	cutoff := now.Add(-window)
	for key, bucket := range l.buckets {
		if len(bucket.timestamps) == 0 || bucket.timestamps[len(bucket.timestamps)-1].Before(cutoff) {
			delete(l.buckets, key)
		}
	}
}

// allow consumes one request slot for key and reports whether it was allowed,
// plus how long the client should wait before retrying when it was not.
func (l *limiterState) allow(key string, maxRequests int, window time.Duration) (bool, int) {
	now := time.Now()

	l.mu.Lock()
	defer l.mu.Unlock()

	l.sweepLocked(window, now)
	bucket, ok := l.buckets[key]
	if !ok {
		bucket = &rateBucket{}
		l.buckets[key] = bucket
	}
	// drop timestamps outside the window
	cutoff := now.Add(-window)
	kept := bucket.timestamps[:0]
	for _, t := range bucket.timestamps {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	bucket.timestamps = kept

	if len(bucket.timestamps) >= maxRequests {
		retryAfter := int(window.Seconds())
		if len(bucket.timestamps) > 0 {
			oldest := bucket.timestamps[0]
			remaining := int(oldest.Add(window).Sub(now).Seconds()) + 1
			if remaining > 0 {
				retryAfter = remaining
			}
		}
		return false, retryAfter
	}
	bucket.timestamps = append(bucket.timestamps, now)
	return true, 0
}

func rejectRateLimited(w http.ResponseWriter, retryAfter int, message string) {
	w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
	utils.RespondError(w, http.StatusTooManyRequests, utils.CodeRateLimited, message)
}

// RateLimit returns a middleware that allows at most maxRequests per window per client IP.
func RateLimit(maxRequests int, window time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := r.URL.Path + "|" + clientIP(r)
			allowed, retryAfter := ipLimiter.allow(key, maxRequests, window)
			if !allowed {
				rejectRateLimited(w, retryAfter, "Too many attempts. Please wait a moment and try again.")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RateLimitByEmail limits requests using the "email" field of a JSON body.
// It is used by the password-reset request endpoint so a single mailbox cannot
// be flooded with reset links, even when requests come from different IPs.
// Requests without a usable email are left to the handler to validate.
func RateLimitByEmail(maxRequests int, window time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			email := ""
			if r.Body != nil {
				body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
				if err == nil {
					// Restore the body so the handler can decode it as usual.
					r.Body = io.NopCloser(bytes.NewReader(body))
					var payload struct {
						Email string `json:"email"`
					}
					if json.Unmarshal(body, &payload) == nil {
						email = strings.ToLower(strings.TrimSpace(payload.Email))
					}
				}
			}
			if email == "" || !utils.IsValidEmailAddress(email) {
				next.ServeHTTP(w, r)
				return
			}

			key := r.URL.Path + "|email|" + email
			allowed, retryAfter := emailLimiter.allow(key, maxRequests, window)
			if !allowed {
				rejectRateLimited(w, retryAfter, "Too many password reset requests for this email. Please wait a few minutes and try again.")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

var mutationLimiter = limiterState{buckets: map[string]*rateBucket{}}

// RateLimitMutations caps state-changing requests per authenticated admin
// (falling back to client IP). Read-only methods are untouched.
func RateLimitMutations(maxRequests int, window time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.Method {
			case http.MethodGet, http.MethodHead, http.MethodOptions:
				next.ServeHTTP(w, r)
				return
			}
			key := ""
			if uid, ok := r.Context().Value(UserIDKey).(string); ok && uid != "" {
				key = "u:" + uid
			} else {
				key = "ip:" + clientIP(r)
			}
			if ok, retry := mutationLimiter.allow(key, maxRequests, window); !ok {
				rejectRateLimited(w, retry, "Too many changes in a short time. Please wait a moment.")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
