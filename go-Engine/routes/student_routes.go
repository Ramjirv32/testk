package routes

import (
	"net/http"
	"time"

	studentctrl "gobackend/controllers/student"
	"gobackend/middleware"

	"github.com/gorilla/mux"
)

// setupStudentRoutes wires the student portal (find-your-fit survey, profile,
// dashboard, subscriptions, enquiries and the career-survey PDF).
func setupStudentRoutes(r *mux.Router) {
	// Public contact/career form — no account needed. Registered on the root
	// router BEFORE the authenticated subrouter so it matches first.
	r.Handle("/api/public/contact", middleware.RateLimit(5, time.Minute)(http.HandlerFunc(studentctrl.CreatePublicEnquiry))).
		Methods("POST", "OPTIONS")
	// Public verification is deliberately rate limited: certificate numbers are
	// sequential, so without a cap the endpoint can be harvested for names.
	r.Handle("/api/public/certificates/{no}",
		middleware.RateLimit(30, 10*time.Minute)(http.HandlerFunc(studentctrl.VerifyCertificate))).
		Methods("GET", "OPTIONS")
	r.Handle("/api/public/newsletter", middleware.RateLimit(5, time.Minute)(http.HandlerFunc(studentctrl.SubscribeNewsletter))).Methods("POST", "OPTIONS")

	// Admin controls for the semantic index.
	ragAdmin := r.PathPrefix("/api/admin/rag").Subrouter()
	ragAdmin.Use(middleware.AuthMiddleware)
	ragAdmin.Use(middleware.AdminMiddleware)
	ragAdmin.HandleFunc("/reindex", studentctrl.AdminRAGReindex).Methods("POST", "OPTIONS")
	ragAdmin.HandleFunc("/status", studentctrl.AdminRAGStatus).Methods("GET", "OPTIONS")
	ragAdmin.HandleFunc("/runs", studentctrl.AdminRecommendationRuns).Methods("GET", "OPTIONS")

	api := r.PathPrefix("/api").Subrouter()
	api.Use(middleware.AuthMiddleware)

	// Dashboard
	api.HandleFunc("/dashboard/summary", studentctrl.GetSummary).Methods("GET", "OPTIONS")

	// Profile
	api.HandleFunc("/profile", studentctrl.GetProfile).Methods("GET", "OPTIONS")
	api.HandleFunc("/profile", studentctrl.UpdateProfile).Methods("PUT", "POST", "OPTIONS")

	// Location lookups for the profile editor (country → state → city)
	api.HandleFunc("/geo/countries", studentctrl.GeoCountries).Methods("GET", "OPTIONS")
	api.HandleFunc("/geo/states", studentctrl.GeoStates).Methods("GET", "OPTIONS")
	api.HandleFunc("/geo/cities", studentctrl.GeoCities).Methods("GET", "OPTIONS")

	// Find Your Fit survey
	api.HandleFunc("/survey", studentctrl.SubmitSurvey).Methods("POST", "OPTIONS")
	api.HandleFunc("/survey/meta", studentctrl.GetSurveyMeta).Methods("GET", "OPTIONS")
	api.HandleFunc("/survey/latest", studentctrl.GetLatestSurvey).Methods("GET", "OPTIONS")
	api.HandleFunc("/survey/shortlist", studentctrl.GetShortlist).Methods("GET", "OPTIONS")
	api.HandleFunc("/survey/history", studentctrl.GetSurveyHistory).Methods("GET", "OPTIONS")
	api.HandleFunc("/survey/test-scores", studentctrl.GetSurveyTestScores).Methods("GET", "OPTIONS")

	// Semantic recommender. Authenticated students only, and rate limited because
	// each call costs an embedding + a model rerank.
	api.Handle("/recommend/rag",
		middleware.RateLimit(30, time.Hour)(http.HandlerFunc(studentctrl.PostRecommendRAG))).
		Methods("POST", "OPTIONS")
	api.HandleFunc("/survey/{id}", studentctrl.GetSurveyDetail).Methods("GET", "OPTIONS")
	api.HandleFunc("/survey/{id}/rating", studentctrl.RateSurvey).Methods("POST", "OPTIONS")

	// Subscription (plan summary, plan picker and billing history)
	api.HandleFunc("/subscription/current", studentctrl.GetCurrentSubscription).Methods("GET", "OPTIONS")
	api.HandleFunc("/subscription/plans", studentctrl.GetSubscriptionPlans).Methods("GET", "OPTIONS")
	api.Handle("/subscription/change", middleware.RateLimit(20, time.Minute)(http.HandlerFunc(studentctrl.ChangeSubscription))).
		Methods("POST", "OPTIONS")
	api.HandleFunc("/subscription/history", studentctrl.GetSubscriptionHistory).Methods("GET", "OPTIONS")
	api.HandleFunc("/subscription/checkout", studentctrl.CheckoutSubscription).Methods("POST", "OPTIONS")
	api.HandleFunc("/subscription/confirm", studentctrl.ConfirmSubscription).Methods("POST", "OPTIONS")
	api.HandleFunc("/subscription/orders", studentctrl.GetSubscriptionOrders).Methods("GET", "OPTIONS")
	api.HandleFunc("/subscription/orders/{id}", studentctrl.GetSubscriptionOrder).Methods("GET", "OPTIONS")
	api.HandleFunc("/subscription/orders/{id}/cancel", studentctrl.CancelSubscriptionOrder).Methods("POST", "OPTIONS")
	api.HandleFunc("/subscription/invoices", studentctrl.ListInvoices).Methods("GET", "OPTIONS")
	api.HandleFunc("/subscription/invoices/{id}/download", studentctrl.DownloadInvoice).Methods("GET", "OPTIONS")

	// Privacy: data export and account deletion
	api.HandleFunc("/account/export", studentctrl.ExportAccount).Methods("GET", "OPTIONS")

	// Certificates (issued server-side, one per completed result)
	api.HandleFunc("/certificates", studentctrl.ListCertificates).Methods("GET", "OPTIONS")
	api.HandleFunc("/certificates/{slug}/{resultID}", studentctrl.DownloadCertificate).Methods("GET", "OPTIONS")

	// Enquiries
	api.HandleFunc("/enquiries", studentctrl.ListEnquiries).Methods("GET", "OPTIONS")
	api.Handle("/enquiry", middleware.RateLimit(10, time.Minute)(http.HandlerFunc(studentctrl.CreateEnquiry))).
		Methods("POST", "OPTIONS")

	// Career interest survey
	api.HandleFunc("/career-survey/meta", studentctrl.GetCareerSurveyMeta).Methods("GET", "OPTIONS")
	api.HandleFunc("/career-survey", studentctrl.SubmitCareerSurvey).Methods("POST", "OPTIONS")
	api.HandleFunc("/career-survey/latest", studentctrl.GetLatestCareerSurvey).Methods("GET", "OPTIONS")
	api.HandleFunc("/career-survey/{id}", studentctrl.GetCareerSurveyByID).Methods("GET", "OPTIONS")

	// Career survey PDF
	api.HandleFunc("/career-survey/{id}/pdf", studentctrl.DownloadCareerSurveyPDF).Methods("GET", "OPTIONS")
}
