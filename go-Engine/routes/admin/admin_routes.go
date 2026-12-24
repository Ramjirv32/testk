package adminroutes

import (
	"time"

	"github.com/gorilla/mux"
	admin "gobackend/controllers/admin"
	"gobackend/middleware"
)

func RegisterAdminRoutes(r *mux.Router) {
	adminRouter := r.PathPrefix("/api/admin").Subrouter()
	adminRouter.Use(middleware.AuthMiddleware)
	// 120 mutations per minute per admin; read-only requests are unaffected.
	adminRouter.Use(middleware.RateLimitMutations(120, time.Minute))
	adminRouter.Use(middleware.AdminMiddleware)
	adminRouter.Use(middleware.AuditMiddleware)

	RegisterUserRoutes(adminRouter)
	RegisterCollegeRoutes(adminRouter)
	RegisterRedisRoutes(adminRouter)
	RegisterAssessmentRoutes(adminRouter)
	RegisterPortalRoutes(adminRouter)
	adminRouter.HandleFunc("/dashboard-stats", admin.GetAdminDashboardStats).Methods("GET", "OPTIONS")
	// Backwards-compatible alias. It used to be Super-Admin only while the page
	// was open to every panel admin; both endpoints now share AdminMiddleware.
	adminRouter.HandleFunc("/stats", admin.GetAdminDashboardStats).Methods("GET", "OPTIONS")
}
