package adminroutes

import (
	"gobackend/controllers/admin"

	"github.com/gorilla/mux"
)

func RegisterUserRoutes(adminRouter *mux.Router) {
	registerSuperAdminRoute(adminRouter, "/users", admin.GetAllUsers, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/users/{email}", admin.GetUser, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/users/{email}", admin.UpdateUser, "PUT", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/users/{email}", admin.DeleteUser, "DELETE", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/users/{email}/verify", admin.SetUserVerified, "PATCH", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/users/{email}/status", admin.SetUserDisabled, "PATCH", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/users/{email}/reset-password", admin.ResetUserPassword, "POST", "OPTIONS")
}
