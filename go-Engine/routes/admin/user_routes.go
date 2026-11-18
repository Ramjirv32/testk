package adminroutes

import (
	"gobackend/controllers/admin"

	"github.com/gorilla/mux"
)

func RegisterUserRoutes(adminRouter *mux.Router) {
	registerSuperAdminRoute(adminRouter, "/users", admin.GetAllUsers, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/users/{email}", admin.DeleteUser, "DELETE", "OPTIONS")
}
