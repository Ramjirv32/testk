package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"gobackend/config"
	"gobackend/routes"
	ai "gobackend/services/ai"
	authsvc "gobackend/services/auth"
	billingsvc "gobackend/services/billing"
	certificatesvc "gobackend/services/certificate"
	collegesvc "gobackend/services/college"
	findfitsvc "gobackend/services/findfit"
	"gobackend/services/messaging"
	qsrankingsvc "gobackend/services/qsranking"
	"gobackend/services/ragv2"
	"gobackend/services/storage"
	studentsvc "gobackend/services/student"
	"gobackend/utils"
	"path/filepath"
	"time"

	"github.com/joho/godotenv"
)

func main() {
	_ = godotenv.Load()
	_ = godotenv.Load(filepath.Join(utils.GetProjectRoot(), ".env"))

	ai.InitializeCache()
	log.Println(" Cache initialized (1 hour TTL)")

	port := os.Getenv("PORT")
	if port == "" {
		port = "7000"
	}

	env := os.Getenv("ENVIRONMENT")
	if env == "" {
		env = "development"
	}

	// A missing or well-known signing secret makes every session forgeable.
	// Refuse to boot instead of serving traffic with a guessable key.
	jwtSecret := strings.TrimSpace(os.Getenv("JWT_SECRET"))
	switch {
	case jwtSecret == "":
		log.Fatal("JWT_SECRET is not set. Set it in the environment (Render dashboard / .env) before starting.")
	case jwtSecret == "changeme" || jwtSecret == "secret" || jwtSecret == "test-secret" || jwtSecret == "development":
		log.Fatal("JWT_SECRET is set to a known default. Use a random 32+ character secret.")
	case len(jwtSecret) < 16:
		log.Fatal("JWT_SECRET is too short. Use at least 16 characters.")
	}

	log.Println(" DEPLOY CHECK: VERSION = 2025-12-20-TEST-1")

	log.Printf(" Environment: %s\n", env)
	log.Printf(" Port: %s\n", port)

	deepseekURL := collegesvc.DeepSeekBaseURL()
	log.Printf(" DeepSeek extraction API: %s (fast mode, thinking disabled)\n", deepseekURL)

	// Log CORS security configuration
	log.Println(" CORS Security Configuration:")
	log.Println("   Local Development:")
	log.Println("    http://localhost:3000")
	log.Println("    http://localhost:3001")
	log.Println("    http://localhost:7000")
	log.Println("    http://localhost:7500")
	log.Println("    http://localhost:9000")
	log.Println("    http://localhost:8501")
	log.Println("    http://127.0.0.1:3000")
	log.Println("    http://127.0.0.1:3001")
	log.Println("    http://127.0.0.1:7000")
	log.Println("    http://127.0.0.1:7500")
	log.Println("    http://127.0.0.1:9000")
	log.Println("    http://127.0.0.1:8501")
	log.Println("   Production:")
	log.Println("    https://ai.cloudlab.works")
	log.Println("    https://tru.cloudlab.works")
	log.Println("    https://api.cloudlab.works")

	if err := config.ConnectDatabase(); err != nil {
		log.Fatal(" MongoDB connection failed:", err)
	}
	defer config.DisconnectDatabase()

	// Object storage (MinIO/S3). When it is not configured the API falls back
	// to the local disk, which is fine for development but not for a container.
	storageCtx, storageCancel := context.WithTimeout(context.Background(), 20*time.Second)
	if err := storage.Init(storageCtx); err != nil {
		log.Printf(" Object storage unavailable: %v", err)
		log.Println("   → uploads and QS artifacts will use the local filesystem")
	}
	storageCancel()

	attendanceCtx, attendanceCancel := context.WithTimeout(context.Background(), 10*time.Second)
	if err := studentsvc.EnsureAttendanceMaster(attendanceCtx); err != nil {
		log.Printf(" Attendance master seed skipped: %v", err)
	} else {
		log.Println(" Attendance master ready")
	}
	// The fee tables are published in many currencies; the site can only
	// convert codes that exist in the currencies master. Insert any missing
	// supported code (rates are filled by the daily refresh).
	if err := collegesvc.EnsureCurrencyMaster(attendanceCtx); err != nil {
		log.Printf(" Currency master seed skipped: %v", err)
	} else {
		log.Println(" Currency master ready")
	}
	if err := collegesvc.EnsureCountryCurrencies(attendanceCtx); err != nil {
		log.Printf(" Country-currency map seed skipped: %v", err)
	} else {
		log.Println(" Country-currency map ready")
	}
	attendanceCancel()

	billingsvc.InitBilling()
	certificatesvc.InitCertificates()

	// Billing housekeeping: expire lapsed plans and send renewal reminders.
	go func() {
		ticker := time.NewTicker(6 * time.Hour)
		defer ticker.Stop()
		for {
			_, _ = studentsvc.ExpireLapsedSubscriptions()
			studentsvc.NotifyExpiringSubscriptions()
			studentsvc.NotifyExpiredSubscriptions()
			<-ticker.C
		}
	}()

	blogCtx, blogCancel := context.WithTimeout(context.Background(), 10*time.Second)
	if err := studentsvc.EnsureBlogSeed(blogCtx); err != nil {
		log.Printf(" Blog category seed skipped: %v", err)
	} else {
		log.Println(" Blog categories ready")
	}
	blogCancel()

	if err := config.ConnectRedis(); err != nil {
		log.Println(" Redis connection failed, continuing without Redis cache")
	} else {
		defer config.DisconnectRedis()
	}
	if err := collegesvc.InitDurableCollegePipeline(context.Background()); err != nil {
		log.Printf(" Durable college pipeline initialization failed: %v", err)
	} else {
		log.Println(" Durable college pipeline dispatcher and monitor started")
	}

	qsConfigCtx, qsConfigCancel := context.WithTimeout(context.Background(), 10*time.Second)
	if _, err := qsrankingsvc.EnsureSettings(qsConfigCtx); err != nil {
		log.Printf(" Failed to initialize QS scraper settings: %v", err)
	} else {
		log.Println(" QS scraper settings loaded from MongoDB")
	}
	qsConfigCancel()
	directoryConfigCtx, directoryConfigCancel := context.WithTimeout(context.Background(), 10*time.Second)
	if _, err := qsrankingsvc.EnsureDirectorySettings(directoryConfigCtx); err != nil {
		log.Printf(" Failed to initialize QS university directory settings: %v", err)
	} else {
		log.Println(" QS university directory settings loaded from MongoDB")
	}
	directoryConfigCancel()
	qsrankingsvc.StartAnnualScheduler(context.Background())
	collegesvc.StartMyCollegeWorkers(context.Background())

	// The Find Your Fit catalog is a full snapshot of my_colleges + the latest
	// QS edition. Rebuild it at startup only when the registry count or QS year
	// changed, then keep watching on an interval. The build is fast (no
	// embeddings); Qdrant is rebuilt separately below.
	if stats, rebuilt, err := findfitsvc.BuildIfStale(context.Background()); err != nil {
		log.Printf(" findfit catalog check failed: %v", err)
	} else if rebuilt {
		log.Printf(" findfit catalog rebuilt: %d rows (%d ranked), QS %d", stats.Total, stats.Ranked, stats.QSYear)
	}
	go findfitsvc.StartWatcher(context.Background())

	// Keep the semantic college index in step with the Find Your Fit catalog.
	// The first build runs in the background so a slow embedding provider never
	// blocks startup; a failure only disables the AI tier, never the rule engine.
	// Background workers share one cancellable context so SIGINT/SIGTERM stops
	// them cleanly (rag = legacy v1 index, ragv2 = durable outbox + reconcile).
	workerCtx, workerCancel := context.WithCancel(context.Background())
	defer workerCancel()
	// Legacy rag.StartSyncWorker retired in favor of ragv2.StartWorker (avoids EMBED_BASE_URL protocol conflict).
	go ragv2.StartWorker(workerCtx)

	if err := messaging.InitRabbitMQ(); err != nil {
		log.Printf(" RabbitMQ connection failed: %v", err)
	} else {
		defer messaging.CloseRabbitMQ()
		if err := messaging.StartCacheConsumer(); err != nil {
			log.Printf(" Failed to start cache consumer: %v", err)
		}
	}

	if strings.EqualFold(strings.TrimSpace(os.Getenv("BOOTSTRAP_ADMIN_ON_STARTUP")), "true") {
		if err := authsvc.CreateAdminUser(); err != nil {
			log.Printf(" Admin user creation: %v", err)
		}
	}

	router := routes.SetupRoutes()

	log.Printf(" Go Server running on http://localhost:%s\n", port)
	log.Printf(" API Health Check: http://localhost:%s/api/health\n", port)
	log.Printf(" Admin Email: %s\n", os.Getenv("ADMIN_EMAIL"))

	if env == "production" {
		log.Printf(" Server started in production mode")
	} else {
		log.Printf(" Server started in development mode")
	}

	// Explicit timeouts so a slow or malicious client cannot hold a connection
	// (and its goroutine/memory) open indefinitely. WebSocket connections are
	// hijacked before these apply, so long-lived realtime sessions still work.
	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       45 * time.Second,
		WriteTimeout:      120 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf(" HTTP server error: %v", err)
		}
	}()

	// Graceful shutdown: stop accepting new requests, let in-flight ones finish,
	// then let the deferred Mongo/Redis/RabbitMQ closers run.
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	<-quit

	log.Println(" Shutting down HTTP server…")
	workerCancel()
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer shutdownCancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf(" Graceful shutdown timed out: %v", err)
	}
	log.Println(" Server stopped")
}
