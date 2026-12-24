package adminroutes

import (
	"net/http"

	admin "gobackend/controllers/admin"

	"gobackend/controllers/assessment/behavioral"
	"gobackend/controllers/assessment/cognitive"
	"gobackend/controllers/assessment/mbti"
	"gobackend/controllers/assessment/pescio"
	"gobackend/controllers/assessment/psychometric"
	testctrl "gobackend/controllers/assessment/test"
	"gobackend/middleware"

	"github.com/gorilla/mux"
)

func RegisterAssessmentRoutes(adminRouter *mux.Router) {
	registerSuperAdminRoute(adminRouter, "/test-results", testctrl.GetAllTestResults, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/test-result/{id}", testctrl.GetTestResultByID, "GET", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/test-results/{slug}/{id}", admin.AdminDeleteTestResult, "DELETE", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/test-registrations/{slug}/{id}/revoke", admin.AdminRevokeRegistration, "POST", "OPTIONS")
	registerSuperAdminRoute(adminRouter, "/test-registrations/{slug}/{id}/extend", admin.AdminExtendRegistration, "POST", "OPTIONS")

	registerTestTrainingRoute(adminRouter, "/psychometric/registrations", psychometric.GetAllPsychometricRegistrations, "GET", "OPTIONS")
	registerTestTrainingRoute(adminRouter, "/psychometric/approve/{id}", psychometric.ApprovePsychometricRegistration, "POST", "OPTIONS")
	registerTestTrainingRoute(adminRouter, "/psychometric/reject/{id}", psychometric.RejectPsychometricRegistration, "POST", "OPTIONS")
	registerTestTrainingRoute(adminRouter, "/psychometric/results", psychometric.GetAllPsychometricResults, "GET", "OPTIONS")
	registerTestTrainingRoute(adminRouter, "/psychometric/result/{id}", psychometric.GetPsychometricResultDetail, "GET", "OPTIONS")

	registerTestTrainingRoute(adminRouter, "/mbti/registrations", mbti.GetAllMBTIRegistrations, "GET", "OPTIONS")
	registerTestTrainingRoute(adminRouter, "/mbti/approve/{id}", mbti.ApproveMBTIRegistration, "POST", "OPTIONS")
	registerTestTrainingRoute(adminRouter, "/mbti/reject/{id}", mbti.RejectMBTIRegistration, "POST", "OPTIONS")
	registerTestTrainingRoute(adminRouter, "/mbti/results", mbti.GetAllMBTIResults, "GET", "OPTIONS")
	registerTestTrainingRoute(adminRouter, "/mbti/result/{id}", mbti.GetMBTIResultByID, "GET", "OPTIONS")

	registerTestTrainingRoute(adminRouter, "/cognitive/registrations", cognitive.GetAllCognitiveRegistrations, "GET", "OPTIONS")
	registerTestTrainingRoute(adminRouter, "/cognitive/approve/{id}", cognitive.ApproveCognitiveRegistration, "POST", "OPTIONS")
	registerTestTrainingRoute(adminRouter, "/cognitive/reject/{id}", cognitive.RejectCognitiveRegistration, "POST", "OPTIONS")
	registerTestTrainingRoute(adminRouter, "/cognitive/results", cognitive.GetAllCognitiveResults, "GET", "OPTIONS")
	registerTestTrainingRoute(adminRouter, "/cognitive/result/{id}", cognitive.GetCognitiveResultDetail, "GET", "OPTIONS")

	registerTestTrainingRoute(adminRouter, "/pescio/registrations", pescio.GetAllPESCIORegistrations, "GET", "OPTIONS")
	registerTestTrainingRoute(adminRouter, "/pescio/approve/{id}", pescio.ApprovePESCIORegistration, "POST", "OPTIONS")
	registerTestTrainingRoute(adminRouter, "/pescio/reject/{id}", pescio.RejectPESCIORegistration, "POST", "OPTIONS")
	registerTestTrainingRoute(adminRouter, "/pescio/results", pescio.GetAllPESCIOResults, "GET", "OPTIONS")
	registerTestTrainingRoute(adminRouter, "/pescio/result/{id}", pescio.GetPESCIOResultByID, "GET", "OPTIONS")

	registerTestTrainingRoute(adminRouter, "/behavioral/registrations", behavioral.GetAllBehavioralRegistrations, "GET", "OPTIONS")
	registerTestTrainingRoute(adminRouter, "/behavioral/approve/{id}", behavioral.ApproveBehavioralRegistration, "POST", "OPTIONS")
	registerTestTrainingRoute(adminRouter, "/behavioral/reject/{id}", behavioral.RejectBehavioralRegistration, "POST", "OPTIONS")
	registerTestTrainingRoute(adminRouter, "/behavioral/results", behavioral.GetAllBehavioralResults, "GET", "OPTIONS")
	registerTestTrainingRoute(adminRouter, "/behavioral/result/{id}", behavioral.GetBehavioralResultDetail, "GET", "OPTIONS")
}

func registerSuperAdminRoute(router *mux.Router, path string, handler http.HandlerFunc, methods ...string) {
	router.Handle(path, middleware.SuperAdminMiddleware(handler)).Methods(methods...)
}

func registerTestTrainingRoute(router *mux.Router, path string, handler http.HandlerFunc, methods ...string) {
	router.Handle(path, middleware.TestTrainingMiddleware(handler)).Methods(methods...)
}
