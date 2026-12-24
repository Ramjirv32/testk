package routes

import (
	"gobackend/controllers/assessment/behavioral"
	"gobackend/controllers/assessment/cognitive"
	"gobackend/controllers/assessment/mbti"
	"gobackend/controllers/assessment/pescio"
	"gobackend/controllers/assessment/psychometric"
	testctrl "gobackend/controllers/assessment/test"
	"gobackend/middleware"
	"net/http"
	"time"

	"github.com/gorilla/mux"
)

// limited wraps a handler with per-IP rate limiting for abuse-sensitive endpoints.
func limited(h func(http.ResponseWriter, *http.Request), maxReq int, window time.Duration) http.Handler {
	return middleware.RateLimit(maxReq, window)(http.HandlerFunc(h))
}

func setupAssessmentRoutes(r *mux.Router) {
	// Public metadata: the student test page needs the counts before it can
	// create an attempt, so this cannot sit behind AuthMiddleware.
	r.HandleFunc("/api/tests/config", testctrl.GetTestConfig).Methods("GET", "OPTIONS")

	testRouter := r.PathPrefix("/api/test").Subrouter()
	testRouter.Use(middleware.AuthMiddleware)
	// NOTE: the legacy /questions and /submit endpoints are intentionally NOT
	// registered. They bypassed registration, approval, timing, tab-lock and
	// answer validation entirely — a full integrity backdoor. The read-only
	// status/results endpoints remain because the student hub reads them.
	testRouter.HandleFunc("/status", testctrl.GetUserTestStatus).Methods("GET", "OPTIONS")
	testRouter.HandleFunc("/user-results", testctrl.GetUserTestResults).Methods("GET", "OPTIONS")

	psychoRouter := r.PathPrefix("/api/psychometric").Subrouter()
	psychoRouter.Use(middleware.AuthMiddleware)
	psychoRouter.Handle("/register", limited(psychometric.RegisterForPsychometricTest, 10, time.Minute)).Methods("POST", "OPTIONS")
	psychoRouter.HandleFunc("/registration", psychometric.GetPsychometricRegistrations).Methods("GET", "OPTIONS")
	psychoRouter.HandleFunc("/registrations", psychometric.GetPsychometricRegistrations).Methods("GET", "OPTIONS")
	psychoRouter.HandleFunc("/results", psychometric.GetPsychometricResults).Methods("GET", "OPTIONS")
	psychoRouter.HandleFunc("/history", psychometric.GetPsychometricHistory).Methods("GET", "OPTIONS")
	psychoRouter.HandleFunc("/questions", psychometric.GetPsychometricQuestions).Methods("GET", "OPTIONS")
	psychoRouter.Handle("/save-progress", limited(testctrl.SaveAttemptProgressHandler("psychometric"), 90, time.Minute)).Methods("POST", "OPTIONS")
	psychoRouter.Handle("/violation", limited(testctrl.LogViolationHandler("psychometric"), 20, time.Minute)).Methods("POST", "OPTIONS")
	psychoRouter.Handle("/tab-acquire", limited(testctrl.TabAcquireHandler("psychometric"), 30, time.Minute)).Methods("POST", "OPTIONS")
	psychoRouter.HandleFunc("/tab-release", testctrl.TabReleaseHandler("psychometric")).Methods("POST", "OPTIONS")
	psychoRouter.Handle("/submit", limited(psychometric.SubmitPsychometricTest, 10, time.Minute)).Methods("POST", "OPTIONS")
	psychoRouter.HandleFunc("/result", psychometric.GetPsychometricResult).Methods("GET", "OPTIONS")

	mbtiRouter := r.PathPrefix("/api/mbti").Subrouter()
	mbtiRouter.Use(middleware.AuthMiddleware)
	mbtiRouter.Handle("/register", limited(mbti.RegisterForMBTITest, 10, time.Minute)).Methods("POST", "OPTIONS")
	mbtiRouter.HandleFunc("/registration", mbti.GetMBTIRegistrations).Methods("GET", "OPTIONS")
	mbtiRouter.HandleFunc("/registrations", mbti.GetMBTIRegistrations).Methods("GET", "OPTIONS")
	mbtiRouter.HandleFunc("/results", mbti.GetMBTIResults).Methods("GET", "OPTIONS")
	mbtiRouter.HandleFunc("/history", mbti.GetMBTIHistory).Methods("GET", "OPTIONS")
	mbtiRouter.HandleFunc("/questions", mbti.GetMBTIQuestions).Methods("GET", "OPTIONS")
	mbtiRouter.Handle("/save-progress", limited(testctrl.SaveAttemptProgressHandler("mbti"), 90, time.Minute)).Methods("POST", "OPTIONS")
	mbtiRouter.Handle("/violation", limited(testctrl.LogViolationHandler("mbti"), 20, time.Minute)).Methods("POST", "OPTIONS")
	mbtiRouter.Handle("/tab-acquire", limited(testctrl.TabAcquireHandler("mbti"), 30, time.Minute)).Methods("POST", "OPTIONS")
	mbtiRouter.HandleFunc("/tab-release", testctrl.TabReleaseHandler("mbti")).Methods("POST", "OPTIONS")
	mbtiRouter.Handle("/submit", limited(mbti.SubmitMBTITest, 10, time.Minute)).Methods("POST", "OPTIONS")
	mbtiRouter.HandleFunc("/result", mbti.GetMBTIResult).Methods("GET", "OPTIONS")

	cognitiveRouter := r.PathPrefix("/api/cognitive").Subrouter()
	cognitiveRouter.Use(middleware.AuthMiddleware)
	cognitiveRouter.Handle("/register", limited(cognitive.RegisterForCognitiveTest, 10, time.Minute)).Methods("POST", "OPTIONS")
	cognitiveRouter.HandleFunc("/registration", cognitive.GetCognitiveRegistrations).Methods("GET", "OPTIONS")
	cognitiveRouter.HandleFunc("/registrations", cognitive.GetCognitiveRegistrations).Methods("GET", "OPTIONS")
	cognitiveRouter.HandleFunc("/results", cognitive.GetCognitiveResults).Methods("GET", "OPTIONS")
	cognitiveRouter.HandleFunc("/history", cognitive.GetCognitiveHistory).Methods("GET", "OPTIONS")
	cognitiveRouter.HandleFunc("/questions", cognitive.GetCognitiveQuestions).Methods("GET", "OPTIONS")
	cognitiveRouter.Handle("/save-progress", limited(testctrl.SaveAttemptProgressHandler("cognitive"), 90, time.Minute)).Methods("POST", "OPTIONS")
	cognitiveRouter.Handle("/violation", limited(testctrl.LogViolationHandler("cognitive"), 20, time.Minute)).Methods("POST", "OPTIONS")
	cognitiveRouter.Handle("/tab-acquire", limited(testctrl.TabAcquireHandler("cognitive"), 30, time.Minute)).Methods("POST", "OPTIONS")
	cognitiveRouter.HandleFunc("/tab-release", testctrl.TabReleaseHandler("cognitive")).Methods("POST", "OPTIONS")
	cognitiveRouter.Handle("/submit", limited(cognitive.SubmitCognitiveTest, 10, time.Minute)).Methods("POST", "OPTIONS")
	cognitiveRouter.HandleFunc("/result", cognitive.GetCognitiveResult).Methods("GET", "OPTIONS")

	pescioRouter := r.PathPrefix("/api/pescio").Subrouter()
	pescioRouter.Use(middleware.AuthMiddleware)
	pescioRouter.Handle("/register", limited(pescio.RegisterForPESCIOTest, 10, time.Minute)).Methods("POST", "OPTIONS")
	pescioRouter.HandleFunc("/registration", pescio.GetPESCIORegistrations).Methods("GET", "OPTIONS")
	pescioRouter.HandleFunc("/registrations", pescio.GetPESCIORegistrations).Methods("GET", "OPTIONS")
	pescioRouter.HandleFunc("/results", pescio.GetPESCIOResults).Methods("GET", "OPTIONS")
	pescioRouter.HandleFunc("/history", pescio.GetPESCIOHistory).Methods("GET", "OPTIONS")
	pescioRouter.HandleFunc("/questions", pescio.GetPESCIOQuestions).Methods("GET", "OPTIONS")
	pescioRouter.Handle("/save-progress", limited(testctrl.SaveAttemptProgressHandler("pescio"), 90, time.Minute)).Methods("POST", "OPTIONS")
	pescioRouter.Handle("/violation", limited(testctrl.LogViolationHandler("pescio"), 20, time.Minute)).Methods("POST", "OPTIONS")
	pescioRouter.Handle("/tab-acquire", limited(testctrl.TabAcquireHandler("pescio"), 30, time.Minute)).Methods("POST", "OPTIONS")
	pescioRouter.HandleFunc("/tab-release", testctrl.TabReleaseHandler("pescio")).Methods("POST", "OPTIONS")
	pescioRouter.Handle("/submit", limited(pescio.SubmitPESCIOTest, 10, time.Minute)).Methods("POST", "OPTIONS")
	pescioRouter.HandleFunc("/result", pescio.GetPESCIOResult).Methods("GET", "OPTIONS")

	behavioralRouter := r.PathPrefix("/api/behavioral").Subrouter()
	behavioralRouter.Use(middleware.AuthMiddleware)
	behavioralRouter.Handle("/register", limited(behavioral.RegisterForBehavioralTest, 10, time.Minute)).Methods("POST", "OPTIONS")
	behavioralRouter.HandleFunc("/registration", behavioral.GetBehavioralRegistrations).Methods("GET", "OPTIONS")
	behavioralRouter.HandleFunc("/registrations", behavioral.GetBehavioralRegistrations).Methods("GET", "OPTIONS")
	behavioralRouter.HandleFunc("/results", behavioral.GetBehavioralResults).Methods("GET", "OPTIONS")
	behavioralRouter.HandleFunc("/history", behavioral.GetBehavioralHistory).Methods("GET", "OPTIONS")
	behavioralRouter.HandleFunc("/questions", behavioral.GetBehavioralQuestions).Methods("GET", "OPTIONS")
	behavioralRouter.Handle("/save-progress", limited(testctrl.SaveAttemptProgressHandler("behavioral"), 90, time.Minute)).Methods("POST", "OPTIONS")
	behavioralRouter.Handle("/violation", limited(testctrl.LogViolationHandler("behavioral"), 20, time.Minute)).Methods("POST", "OPTIONS")
	behavioralRouter.Handle("/tab-acquire", limited(testctrl.TabAcquireHandler("behavioral"), 30, time.Minute)).Methods("POST", "OPTIONS")
	behavioralRouter.HandleFunc("/tab-release", testctrl.TabReleaseHandler("behavioral")).Methods("POST", "OPTIONS")
	behavioralRouter.Handle("/submit", limited(behavioral.SubmitBehavioralTest, 10, time.Minute)).Methods("POST", "OPTIONS")
	behavioralRouter.HandleFunc("/result", behavioral.GetBehavioralResult).Methods("GET", "OPTIONS")
}
