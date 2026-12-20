package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Embeded-playground/Goparkir/docs"
	"github.com/Embeded-playground/Goparkir/internal/database"
	"github.com/Embeded-playground/Goparkir/internal/config"
	"github.com/Embeded-playground/Goparkir/internal/handler"
	"github.com/Embeded-playground/Goparkir/internal/middleware"
	pgRepo "github.com/Embeded-playground/Goparkir/internal/repository/postgres"
	"github.com/Embeded-playground/Goparkir/internal/service"
	"github.com/go-chi/chi/v5"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("[FATAL] Configuration load failed: %v", err)
	}

	db, err := connectDB(cfg.DBDSN, 5)
	if err != nil {
		log.Fatalf("[FATAL] Database connection failed: %v", err)
	}

	// Schema migration + idempotent master seeder (single source of truth)
	if err := database.SeedAll(db); err != nil {
		log.Fatalf("[FATAL] Database bootstrap failed: %v", err)
	}

	userRepo := pgRepo.NewPostgresUserRepository(db)
	slotRepo := pgRepo.NewPostgresSlotRepository(db)
	sessionRepo := pgRepo.NewPostgresSessionRepository(db)
	analyticsRepo := pgRepo.NewPostgresAnalyticsRepository(db)
	settingsRepo := pgRepo.NewPostgresSettingsRepository(db)

	wsHub := service.NewWSHub()
	go wsHub.Run()

	authService := service.NewAuthService(userRepo, cfg.JWTSecret)
	slotService := service.NewSlotService(slotRepo)
	guidanceService := service.NewGuidanceService(slotRepo)
	webhookService := service.NewWebhookService(slotService, guidanceService, sessionRepo, wsHub.BroadcastSlotStateChanged)
	analyticsService := service.NewAnalyticsService(slotRepo, sessionRepo, analyticsRepo)
	settingsService := service.NewSettingsService(
		settingsRepo,
		cfg.CarVisionURL,
		"http://localhost:"+cfg.Port,
		cfg.WebhookSecret != "",
	)

	authHandler := handler.NewAuthHandler(authService)
	slotHandler := handler.NewSlotHandler(slotService, authService, guidanceService, wsHub.Broadcast)
	guidanceHandler := handler.NewGuidanceHandler(guidanceService)
	webhookHandler := handler.NewWebhookHandler(webhookService, cfg.WebhookSecret)
	wsHandler := handler.NewWSHandler(wsHub, cfg.AllowedOrigins)
	analyticsHandler := handler.NewAnalyticsHandler(analyticsService, authService)
	settingsHandler := handler.NewSettingsHandler(settingsService, authService)

	// Video stream (ffmpeg -> MJPEG frames) + inference worker (Mode B)
	camDefs := make([]struct{ ID, Label, Source string }, 0, len(cfg.Cameras))
	camIDs := make([]string, 0, len(cfg.Cameras))
	for _, c := range cfg.Cameras { camDefs = append(camDefs, struct{ ID, Label, Source string }{c.ID, c.Label, c.Source}); camIDs = append(camIDs, c.ID) }
	videoStream := service.NewMultiVideoStreamService(camDefs, cfg.VideoMode)
	streamHandler := handler.NewStreamHandler(videoStream)

	workerCtx, workerCancel := context.WithCancel(context.Background())
	if cfg.EnableVideoWorker && len(cfg.Cameras) > 0 {
		go videoStream.Run(workerCtx)
		worker := service.NewMultiFrameWorkerService(
			videoStream,
			slotService,
			sessionRepo,
			wsHub.Broadcast,
			cfg.CarVisionURL,
			cfg.CarVisionAPIKey,
			time.Duration(cfg.InferenceIntervalMs)*time.Millisecond,
			cfg.WorkerApplyResult,
			camIDs,
		)
		go worker.Run(workerCtx)
		log.Printf("[INFO] Video worker enabled (mode=%s, cameras=%d, interval=%dms, apply_result=%v)", cfg.VideoMode, len(cfg.Cameras), cfg.InferenceIntervalMs, cfg.WorkerApplyResult)
	} else {
		log.Println("[INFO] Video worker/stream disabled (ENABLE_VIDEO_WORKER=false or no camera source)")
	}

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.CORS(cfg.AllowedOrigins))

	rateLimiter := middleware.NewIPRateLimiter(100, 200)
	defer rateLimiter.Close()
	r.Use(middleware.RateLimit(rateLimiter, func(w http.ResponseWriter, r *http.Request) {
		handler.WriteSimpleError(w, r, http.StatusTooManyRequests, "Too many requests", "RATE_LIMIT_EXCEEDED", "Request rate limit exceeded")
	}))
	r.Use(middleware.Recoverer(handler.WriteSimpleError))

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprintf(w, `{"status":"ok","video_mode":%q,"video_worker_enabled":%t,"cameras":%d}`, cfg.VideoMode, cfg.EnableVideoWorker && len(cfg.Cameras) > 0, len(cfg.Cameras))
	})

	r.Get("/openapi.yaml", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(docs.OpenAPISpec)
	})

	r.Get("/docs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`<!doctype html>
<html>
<head>
  <title>GoParkir API Reference</title>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <link rel="stylesheet" href="https://cdn.jsdelivr.net/npm/@scalar/api-reference@latest/style.css" />
</head>
<body>
  <script id="api-reference" data-url="/openapi.yaml"></script>
  <script src="https://cdn.jsdelivr.net/npm/@scalar/api-reference@latest/standalone.js"></script>
</body>
</html>`))
	})

	authHandler.RegisterRoutes(r)
	slotHandler.RegisterRoutes(r)
	guidanceHandler.RegisterRoutes(r)
	webhookHandler.RegisterRoutes(r)
	wsHandler.RegisterRoutes(r)
	analyticsHandler.RegisterRoutes(r)
	settingsHandler.RegisterRoutes(r)
	streamHandler.RegisterRoutes(r)

	serverAddr := fmt.Sprintf(":%s", cfg.Port)
	srv := &http.Server{
		Addr:         serverAddr,
		Handler:      r,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	stopChan := make(chan os.Signal, 1)
	signal.Notify(stopChan, os.Interrupt, syscall.SIGTERM)

	go func() {
		log.Printf("Gateway listening on :%s", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("[FATAL] HTTP server failed: %v", err)
		}
	}()

	<-stopChan
	log.Println("[INFO] Shutting down GoParkir Gateway gracefully...")
	workerCancel()
	wsHub.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("[ERROR] Server forced to shutdown: %v", err)
	}

	log.Println("[INFO] Server exited properly.")
}

func connectDB(dsn string, retries int) (*gorm.DB, error) {
	var db *gorm.DB
	var err error
	for i := 1; i <= retries; i++ {
		db, err = gorm.Open(postgres.Open(dsn), &gorm.Config{})
		if err == nil {
			sqlDB, err := db.DB()
			if err == nil {
				sqlDB.SetMaxOpenConns(25)
				sqlDB.SetMaxIdleConns(10)
				sqlDB.SetConnMaxLifetime(5 * time.Minute)
				return db, nil
			}
		}
		log.Printf("[WARN] Attempt %d/%d to connect database failed: %v. Retrying in 2s...", i, retries, err)
		time.Sleep(2 * time.Second)
	}
	return nil, fmt.Errorf("connect db after retries: %w", err)
}
