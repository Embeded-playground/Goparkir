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
	"github.com/Embeded-playground/Goparkir/internal/config"
	"github.com/Embeded-playground/Goparkir/internal/domain"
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

	// Connect to PostgreSQL database with retry
	db, err := connectDB(cfg.DBDSN, 5)
	if err != nil {
		log.Fatalf("[FATAL] Database connection failed: %v", err)
	}

	// Auto-migrate schema
	if err := db.AutoMigrate(
		&domain.User{},
		&domain.ParkingSlot{},
		&domain.ParkingSession{},
		&domain.TelemetryLog{},
		&domain.SystemSetting{},
	); err != nil {
		log.Fatalf("[FATAL] Database auto-migration failed: %v", err)
	}

	// Seed baseline data if empty
	seedBaselineData(db)

	// Initialize repositories
	userRepo := pgRepo.NewPostgresUserRepository(db)
	slotRepo := pgRepo.NewPostgresSlotRepository(db)
	sessionRepo := pgRepo.NewPostgresSessionRepository(db)
	analyticsRepo := pgRepo.NewPostgresAnalyticsRepository(db)
	settingsRepo := pgRepo.NewPostgresSettingsRepository(db)

	// Initialize WebSocket hub
	wsHub := service.NewWSHub()
	go wsHub.Run()

	// Initialize services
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

	// Initialize handlers
	authHandler := handler.NewAuthHandler(authService)
	slotHandler := handler.NewSlotHandler(slotService, authService)
	guidanceHandler := handler.NewGuidanceHandler(guidanceService)
	webhookHandler := handler.NewWebhookHandler(webhookService, cfg.WebhookSecret)
	wsHandler := handler.NewWSHandler(wsHub, cfg.AllowedOrigins)
	analyticsHandler := handler.NewAnalyticsHandler(analyticsService, authService)
	settingsHandler := handler.NewSettingsHandler(settingsService, authService)

	// Setup Chi router
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.CORS(cfg.AllowedOrigins))

	rateLimiter := middleware.NewIPRateLimiter(100, 200)
	defer rateLimiter.Close()
	r.Use(middleware.RateLimit(rateLimiter, func(w http.ResponseWriter, r *http.Request) {
		handler.WriteSimpleError(w, r, http.StatusTooManyRequests, "Too many requests", "RATE_LIMIT_EXCEEDED", "Request rate limit exceeded")
	}))
	r.Use(middleware.Recoverer(handler.WriteSimpleError))

	// Register clean routes (strictly unversioned)
	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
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

	serverAddr := fmt.Sprintf(":%s", cfg.Port)
	srv := &http.Server{
		Addr:         serverAddr,
		Handler:      r,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Server shutdown listener
	stopChan := make(chan os.Signal, 1)
	signal.Notify(stopChan, os.Interrupt, syscall.SIGTERM)

	go func() {
		log.Printf("[INFO] GoParkir Gateway listening on port %s", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("[FATAL] HTTP server failed: %v", err)
		}
	}()

	<-stopChan
	log.Println("[INFO] Shutting down GoParkir Gateway gracefully...")

	wsHub.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("[ERROR] Server shutdown error: %v", err)
	}

	log.Println("[INFO] Server exited cleanly.")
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

	return nil, err
}

func seedBaselineData(db *gorm.DB) {
	var count int64
	db.Model(&domain.ParkingSlot{}).Count(&count)
	if count == 0 {
		log.Println("[INFO] Seeding default 15 parking bays...")
		slots := []domain.ParkingSlot{
			{ID: "Slot_1", Name: "Slot 01", Sector: "Baris Depan", DistanceWeight: 1, Status: domain.SlotStatusAvailable},
			{ID: "Slot_2", Name: "Slot 02", Sector: "Baris Depan", DistanceWeight: 1, Status: domain.SlotStatusAvailable},
			{ID: "Slot_3", Name: "Slot 03", Sector: "Baris Depan", DistanceWeight: 1, Status: domain.SlotStatusAvailable},
			{ID: "Slot_4", Name: "Slot 04", Sector: "Baris Depan", DistanceWeight: 1, Status: domain.SlotStatusAvailable},
			{ID: "Slot_5", Name: "Slot 05", Sector: "Baris Depan", DistanceWeight: 1, Status: domain.SlotStatusAvailable},
			{ID: "Slot_6", Name: "Slot 06", Sector: "Baris Tengah", DistanceWeight: 2, Status: domain.SlotStatusAvailable},
			{ID: "Slot_7", Name: "Slot 07", Sector: "Baris Tengah", DistanceWeight: 2, Status: domain.SlotStatusAvailable},
			{ID: "Slot_8", Name: "Slot 08", Sector: "Baris Tengah", DistanceWeight: 2, Status: domain.SlotStatusAvailable},
			{ID: "Slot_9", Name: "Slot 09", Sector: "Baris Tengah", DistanceWeight: 2, Status: domain.SlotStatusAvailable},
			{ID: "Slot_10", Name: "Slot 10", Sector: "Baris Tengah", DistanceWeight: 2, Status: domain.SlotStatusAvailable},
			{ID: "Slot_11", Name: "Slot 11", Sector: "Baris Belakang", DistanceWeight: 3, Status: domain.SlotStatusAvailable},
			{ID: "Slot_12", Name: "Slot 12", Sector: "Baris Belakang", DistanceWeight: 3, Status: domain.SlotStatusAvailable},
			{ID: "Slot_13", Name: "Slot 13", Sector: "Baris Belakang", DistanceWeight: 3, Status: domain.SlotStatusAvailable},
			{ID: "Slot_14", Name: "Slot 14", Sector: "Baris Belakang", DistanceWeight: 3, Status: domain.SlotStatusAvailable},
			{ID: "Slot_15", Name: "Slot 15", Sector: "Baris Belakang", DistanceWeight: 3, Status: domain.SlotStatusAvailable},
		}
		_ = db.Create(&slots)
	}

	var userCount int64
	db.Model(&domain.User{}).Count(&userCount)
	if userCount == 0 {
		log.Println("[INFO] Seeding default administrative accounts...")
		now := time.Now().UTC()
		// admin123
		adminHash := "$2a$12$R6a5r9q5h9l4d8f2j6m0e.Fq5fJ9n5k7l3o2p1q4r6s8t0u2v4w6x"
		admin := domain.User{
			ID:           "u-admin-01",
			Name:         "Super Admin",
			Email:        "admin@goparkir.ac.id",
			PasswordHash: adminHash,
			Role:         domain.RoleSuperAdmin,
			Status:       domain.UserStatusActive,
			CreatedAt:    now,
			UpdatedAt:    now,
		}
		_ = db.Create(&admin)
	}
}
