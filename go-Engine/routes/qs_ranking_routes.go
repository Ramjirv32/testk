package routes

import (
	qsrankingcontroller "gobackend/controllers/qsranking"
	"gobackend/middleware"

	"github.com/gorilla/mux"
)

func setupQSRankingRoutes(r *mux.Router) {
	// On-demand QS Go-scraper engine endpoints (admin only).
	qsEngine := r.PathPrefix("/api/qs-engine").Subrouter()
	qsEngine.Use(middleware.AuthMiddleware)
	qsEngine.Use(middleware.AdminMiddleware)
	qsEngine.HandleFunc("/run", qsrankingcontroller.EngineRun).Methods("POST", "OPTIONS")
	qsEngine.HandleFunc("/status", qsrankingcontroller.EngineStatus).Methods("GET", "OPTIONS")
	qsEngine.HandleFunc("/abort", qsrankingcontroller.EngineAbort).Methods("POST", "OPTIONS")
	qsEngine.HandleFunc("/result", qsrankingcontroller.EngineResult).Methods("GET", "OPTIONS")
	qsEngine.HandleFunc("/result-meta", qsrankingcontroller.EngineResultMeta).Methods("GET", "OPTIONS")
	qsEngine.HandleFunc("/logs", qsrankingcontroller.EngineLogs).Methods("GET", "OPTIONS")

	r.HandleFunc("/api/qs-rankings", qsrankingcontroller.List).Methods("GET", "OPTIONS")
	r.HandleFunc("/api/qs-rankings/config", qsrankingcontroller.GetConfig).Methods("GET", "OPTIONS")
	r.HandleFunc("/api/qs-rankings/schedule", qsrankingcontroller.Schedule).Methods("GET", "OPTIONS")
	r.HandleFunc("/api/all-universities", qsrankingcontroller.DirectoryList).Methods("GET", "OPTIONS")
	r.HandleFunc("/api/all-universities/schedule", qsrankingcontroller.DirectorySchedule).Methods("GET", "OPTIONS")

	// Mutation endpoints (scraper settings writes and data imports) are
	// admin-only: they were previously mounted without any middleware, so any
	// unauthenticated client could overwrite ranking data or scraper config.
	qsAdmin := r.PathPrefix("/api").Subrouter()
	qsAdmin.Use(middleware.AuthMiddleware)
	qsAdmin.Use(middleware.AdminMiddleware)
	qsAdmin.HandleFunc("/qs-rankings/config", qsrankingcontroller.UpdateConfig).Methods("PUT", "OPTIONS")
	qsAdmin.HandleFunc("/qs-rankings/import", qsrankingcontroller.Import).Methods("POST", "OPTIONS")
	// Admin data table: full documents, full JSON import, edit/delete.
	qsAdmin.HandleFunc("/admin/qs-rankings/schedule-settings", qsrankingcontroller.AdminScheduleSettings).Methods("GET", "PUT", "OPTIONS")
	qsAdmin.HandleFunc("/admin/qs-rankings/years", qsrankingcontroller.AdminRankingYears).Methods("GET", "OPTIONS")
	qsAdmin.HandleFunc("/admin/qs-rankings/data", qsrankingcontroller.AdminRankingList).Methods("GET", "OPTIONS")
	qsAdmin.HandleFunc("/admin/qs-rankings/data", qsrankingcontroller.AdminRankingCreate).Methods("POST", "OPTIONS")
	qsAdmin.HandleFunc("/admin/qs-rankings/data/import", qsrankingcontroller.AdminRankingImport).Methods("POST", "OPTIONS")
	qsAdmin.HandleFunc("/admin/qs-rankings/data/{id}", qsrankingcontroller.AdminRankingUpdate).Methods("PUT", "OPTIONS")
	qsAdmin.HandleFunc("/admin/qs-rankings/data/{id}", qsrankingcontroller.AdminRankingDelete).Methods("DELETE", "OPTIONS")

	qsAdmin.HandleFunc("/all-universities/config", qsrankingcontroller.DirectoryConfig).Methods("PUT", "OPTIONS")
	qsAdmin.HandleFunc("/all-universities/import", qsrankingcontroller.DirectoryImport).Methods("POST", "OPTIONS")
	// DirectoryConfig's read half stays public for the admin UI bootstrap; writes
	// go through the authenticated subrouter above.
	r.HandleFunc("/api/all-universities/config", qsrankingcontroller.DirectoryConfig).Methods("GET", "OPTIONS")
}
