package routes

import (
	"net/http"
	"time"

	aichatctrl "gobackend/controllers/aichat"
	"gobackend/middleware"

	"github.com/gorilla/mux"
)

// setupAIChatRoutes wires the public TRU AI chat endpoint (rate limited per
// IP + guest daily quota), the authenticated user chat history endpoints,
// and the admin-only semantic reindex for the chat index.
func setupAIChatRoutes(r *mux.Router) {
	r.Handle("/api/ai-chat",
		middleware.RateLimit(200, time.Minute)(http.HandlerFunc(aichatctrl.Chat))).
		Methods("POST", "OPTIONS")

	r.Handle("/api/ai-chat/stream",
		middleware.RateLimit(200, time.Minute)(http.HandlerFunc(aichatctrl.StreamV2))).
		Methods("POST", "OPTIONS")

	r.Handle("/api/ai-chat/countries",
		middleware.RateLimit(60, time.Minute)(http.HandlerFunc(aichatctrl.Countries))).
		Methods("GET", "OPTIONS")

	r.Handle("/api/ai-chat/onboarding",
		middleware.RateLimit(60, time.Minute)(http.HandlerFunc(aichatctrl.OnboardingTop))).
		Methods("GET", "OPTIONS")

	sessions := r.PathPrefix("/api/ai-chat/sessions").Subrouter()
	sessions.Use(middleware.AuthMiddleware)
	sessions.HandleFunc("", aichatctrl.ListSessions).Methods("GET", "OPTIONS")
	sessions.HandleFunc("", aichatctrl.SaveSession).Methods("POST", "OPTIONS")
	sessions.HandleFunc("/{id}", aichatctrl.GetSession).Methods("GET", "OPTIONS")
	sessions.HandleFunc("/{id}", aichatctrl.DeleteSession).Methods("DELETE", "OPTIONS")

	admin := r.PathPrefix("/api/admin/ai-chat").Subrouter()
	admin.Use(middleware.AuthMiddleware)
	admin.Use(middleware.AdminMiddleware)
	admin.HandleFunc("/reindex", aichatctrl.AdminReindex).Methods("POST", "OPTIONS")
}
