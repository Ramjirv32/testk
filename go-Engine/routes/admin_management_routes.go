package routes

import (
	adminmanagement "gobackend/controllers/admin_management"
	"gobackend/middleware"

	"github.com/gorilla/mux"
)

func registerAdminManagementRoutes(r *mux.Router) {
	router := r.PathPrefix("/api/admin-management").Subrouter()
	router.Use(middleware.AuthMiddleware)
	router.Use(middleware.ActiveSuperAdminMiddleware)

	router.HandleFunc("/admins", adminmanagement.ListAdmins).Methods("GET", "OPTIONS")
	router.HandleFunc("/admins", adminmanagement.CreateAdmin).Methods("POST", "OPTIONS")
	router.HandleFunc("/admins/{id}", adminmanagement.GetAdmin).Methods("GET", "OPTIONS")
	router.HandleFunc("/admins/{id}", adminmanagement.PatchAdmin).Methods("PATCH", "PUT", "OPTIONS")
	router.HandleFunc("/admins/{id}/status", adminmanagement.PatchAdminStatus).Methods("PATCH", "OPTIONS")
	router.HandleFunc("/admins/{id}", adminmanagement.DeleteAdmin).Methods("DELETE", "OPTIONS")
	router.HandleFunc("/admins/{id}/resend-invite", adminmanagement.ResendAdminInvite).Methods("POST", "OPTIONS")
}
