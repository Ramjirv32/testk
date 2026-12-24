package routes

import (
	"net/http"

	"gobackend/controllers/auth"
	"gobackend/controllers/college"
	"gobackend/middleware"

	"github.com/gorilla/mux"
	"time"
)

func setupBaseRoutes(r *mux.Router) {
	r.HandleFunc("/api/health", college.HealthCheck).Methods("GET", "OPTIONS")
	r.HandleFunc("/check/automate", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"status":"automated","message":"System is automated and running"}`))
	}).Methods("GET", "OPTIONS")
}

func setupAuthRoutes(r *mux.Router) {
	// Brute-force / abuse protection for credential endpoints.
	loginLimit := middleware.RateLimit(10, 5*time.Minute)
	signupLimit := middleware.RateLimit(8, time.Hour)
	resetLimit := middleware.RateLimit(10, time.Hour)
	// A single mailbox may request at most 3 reset links per 5 minutes.
	forgotEmailLimit := middleware.RateLimitByEmail(3, 5*time.Minute)

	r.Handle("/api/auth/signup", signupLimit(http.HandlerFunc(auth.Signup))).Methods("POST", "OPTIONS")
	r.Handle("/api/auth/login", loginLimit(http.HandlerFunc(auth.Login))).Methods("POST", "OPTIONS")
	r.HandleFunc("/api/auth/verify-email", auth.VerifyEmail).Methods("GET", "OPTIONS")
	r.Handle("/api/auth/resend-verification", forgotEmailLimit(http.HandlerFunc(auth.ResendVerification))).Methods("POST", "OPTIONS")
	// Forgot-password is limited per email (3 per 5 minutes). A per-IP cap is
	// intentionally not applied here: many users share one NAT address and the
	// per-email limit already prevents flooding a single mailbox.
	r.Handle("/api/auth/forgot-password", forgotEmailLimit(http.HandlerFunc(auth.ForgotPassword))).Methods("POST", "OPTIONS")
	r.Handle("/api/auth/reset-password", resetLimit(http.HandlerFunc(auth.ResetPassword))).Methods("POST", "OPTIONS")
	r.HandleFunc("/api/auth/logout", auth.Logout).Methods("POST", "OPTIONS")

	authRouter := r.PathPrefix("/api/auth").Subrouter()
	authRouter.Use(middleware.AuthMiddleware)
	authRouter.HandleFunc("/me", auth.GetCurrentUser).Methods("GET", "OPTIONS")
	authRouter.HandleFunc("/change-password", auth.ChangePassword).Methods("POST", "OPTIONS")
}
