package adminroutes

import (
	"gobackend/controllers/admin"
	"gobackend/controllers/college"

	"github.com/gorilla/mux"
)

func RegisterCollegeRoutes(adminRouter *mux.Router) {
	registerSuperAdminRoute(adminRouter, "/pending-colleges", admin.GetPendingColleges, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/approved-colleges", admin.GetAllApprovedColleges, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/approve/{name}", admin.ApproveCollege, "POST", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/reject/{name}", admin.RejectCollege, "POST", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/delete/{name}", admin.DeleteCollege, "DELETE", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/update-college", admin.UpdateCollege, "PUT", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/stats", admin.GetAdminDashboardStats, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/college-pipeline/force", admin.ForceCollegePipeline, "POST", "OPTIONS")

	// Authenticated & Proxy Scraper Endpoints
	registerSuperAdminRoute(adminRouter, "/scrapers/colleges", college.ListCollegesRegistry, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/scrapers/colleges", college.CreateCollegeRegistry, "POST", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/scrapers/colleges/run", college.RunCollegeScraper, "POST", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/scrapers/colleges/bulk-run", college.BulkRunCollegeScraper, "POST", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/scrapers/colleges/stop", college.StopCollegeScraper, "POST", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/scrapers/colleges/schedules", college.CollegeScraperSchedules, "GET", "POST", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/scrapers/colleges/schedules/{id}", college.DeleteCollegeScraperSchedule, "DELETE", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/scrapers/colleges/status", college.GetCollegeScraperStatus, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/scrapers/colleges/{slug}", college.DeleteCollegeRegistry, "DELETE", "OPTIONS")

	// Workers Configuration Endpoints
	registerSuperAdminRoute(adminRouter, "/workers", college.GetAdminWorkers, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/workers/save", college.SaveAdminWorkers, "POST", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/workers/delete", college.DeleteAdminWorkers, "POST", "DELETE", "OPTIONS")

	// Config / Environment / Models routes proxied through Go Orchestrator
	registerSuperAdminRoute(adminRouter, "/env", college.GetAdminEnv, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/env/save", college.SaveAdminEnv, "POST", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/env/delete", college.DeleteAdminEnv, "POST", "DELETE", "OPTIONS")

	registerSuperAdminRoute(adminRouter, "/models", college.GetAdminModels, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/models/save", college.SaveAdminModels, "POST", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/models/fetch-live", college.FetchLiveAdminModels, "GET", "OPTIONS")

	registerSuperAdminRoute(adminRouter, "/crawler-configs", college.GetCrawlerConfigs, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/crawler-configs/save", college.SaveCrawlerConfigs, "POST", "OPTIONS")
}
