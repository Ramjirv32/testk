package adminroutes

import (
	"gobackend/controllers/admin"

	"github.com/gorilla/mux"
)

func RegisterCollegeRoutes(adminRouter *mux.Router) {
	registerSuperAdminRoute(adminRouter, "/pending-colleges", admin.GetPendingColleges, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/approve/{name}", admin.ApproveCollege, "POST", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/reject/{name}", admin.RejectCollege, "POST", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/delete/{name}", admin.DeleteCollege, "DELETE", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/update-college", admin.UpdateCollege, "PUT", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/college-pipeline/force", admin.ForceCollegePipeline, "POST", "OPTIONS")
}
