package adminroutes

import (
	"gobackend/controllers/admin"

	"github.com/gorilla/mux"
)

func RegisterRedisRoutes(adminRouter *mux.Router) {
	registerSuperAdminRoute(adminRouter, "/redis/populate", admin.PopulateRedis, "POST", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/redis/clear", admin.ClearRedis, "POST", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/redis/stats", admin.GetRedisStats, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/redis/sync/{name}", admin.SyncCollegeWithRedis, "POST", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/redis/colleges", admin.GetAllCachedColleges, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/redis/delete/{name}", admin.DeleteCachedCollege, "DELETE", "OPTIONS")
}
