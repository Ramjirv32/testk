package routes

import (
	"net/http/httptest"
	"testing"

	"github.com/gorilla/mux"
)

func TestPasswordRecoveryRoutesArePublicPOSTEndpoints(t *testing.T) {
	router := mux.NewRouter()
	setupAuthRoutes(router)
	for _, path := range []string{"/api/auth/forgot-password", "/api/auth/reset-password", "/api/auth/activate"} {
		req := httptest.NewRequest("POST", path, nil)
		var match mux.RouteMatch
		if !router.Match(req, &match) {
			t.Errorf("public POST route did not match %s", path)
		}
	}
}
