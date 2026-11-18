package routes

import (
	"net/http/httptest"
	"testing"

	"github.com/gorilla/mux"
)

func TestAdminManagementUpdateAcceptsPatchAndUniversityPut(t *testing.T) {
	router := mux.NewRouter()
	registerAdminManagementRoutes(router)
	for _, method := range []string{"PATCH", "PUT"} {
		req := httptest.NewRequest(method, "/api/admin-management/admins/admin-id", nil)
		var match mux.RouteMatch
		if !router.Match(req, &match) {
			t.Errorf("route did not match %s update", method)
		}
	}
}
