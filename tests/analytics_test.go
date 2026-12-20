package tests

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Embeded-playground/Goparkir/internal/domain"
	"github.com/Embeded-playground/Goparkir/internal/handler"
	"github.com/Embeded-playground/Goparkir/internal/middleware"
	"github.com/Embeded-playground/Goparkir/internal/repository/memory"
	"github.com/Embeded-playground/Goparkir/internal/service"
	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupAnalyticsRouter(t *testing.T) (*chi.Mux, *service.AuthService, *memory.MemorySlotRepository, *memory.MemorySessionRepository, *memory.MemoryAnalyticsRepository) {
	userRepo := memory.NewMemoryUserRepository()
	authService := service.NewAuthService(userRepo, "test-jwt-secret-minimum-256-bits-super-secure-key")

	slotRepo := memory.NewMemorySlotRepository()
	sessionRepo := memory.NewMemorySessionRepository()
	analyticsRepo := memory.NewMemoryAnalyticsRepository()

	analyticsService := service.NewAnalyticsService(slotRepo, sessionRepo, analyticsRepo)
	analyticsHandler := handler.NewAnalyticsHandler(analyticsService, authService)

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	analyticsHandler.RegisterRoutes(r)

	return r, authService, slotRepo, sessionRepo, analyticsRepo
}

func TestAnalyticsEndpoints(t *testing.T) {
	r, authService, slotRepo, sessionRepo, analyticsRepo := setupAnalyticsRouter(t)

	ctx := context.Background()
	hash, err := authService.HashPassword("Password123!")
	require.NoError(t, err)

	now := time.Now().UTC()
	user := &domain.User{
		ID:           "u-auditor-01",
		Name:         "Auditor Sarpras",
		Email:        "auditor@goparkir.ac.id",
		PasswordHash: hash,
		Role:         domain.RoleAuditor,
		Status:       domain.UserStatusActive,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	_, err = authService.CreateUser(ctx, user.Name, user.Email, "Password123!", user.Role)
	require.NoError(t, err)

	loginResp, err := authService.Login(ctx, "auditor@goparkir.ac.id", "Password123!")
	require.NoError(t, err)
	token := loginResp.Token

	// Seed sessions: 1 completed session today
	entered := time.Date(now.Year(), now.Month(), now.Day(), 9, 15, 0, 0, time.UTC)
	exited := entered.Add(45 * time.Minute)

	slotID := "Slot_1"
	require.NoError(t, sessionRepo.Create(ctx, &domain.ParkingSession{
		SlotID:          &slotID,
		Sector:          "Baris Depan",
		EnteredAt:       entered,
		ExitedAt:        &exited,
		DurationMinutes: 45,
		Status:          domain.SessionStatusDeparted,
	}))

	// Seed telemetry logs
	for i := 1; i <= 15; i++ {
		require.NoError(t, analyticsRepo.CreateTelemetryLog(ctx, &domain.TelemetryLog{
			RecordedAt:     now.Add(-time.Duration(i) * time.Minute),
			Location:       "Main Hall (Baris Depan)",
			OccupancyLabel: "60% (9/15)",
			Status:         "Smooth",
			Recommendation: "Silakan Menuju ke Slot 2",
		}))
	}

	t.Run("GET /analytics/summary", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/analytics/summary?period=today", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()

		r.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusOK, rec.Code)

		var resp handler.ResponseEnvelope[domain.AnalyticsSummary]
		err := json.Unmarshal(rec.Body.Bytes(), &resp)
		require.NoError(t, err)
		assert.Equal(t, "success", resp.Status)
		require.NotNil(t, resp.Data)
		assert.Equal(t, "today", resp.Data.Period)
		assert.Equal(t, 1, resp.Data.TotalVehiclesServed)
		assert.Equal(t, 45, resp.Data.AverageDurationMinutes)
	})

	t.Run("GET /analytics/hourly-traffic", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/analytics/hourly-traffic", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()

		r.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusOK, rec.Code)

		var resp handler.ResponseEnvelope[[]domain.HourlyTrafficRecord]
		err := json.Unmarshal(rec.Body.Bytes(), &resp)
		require.NoError(t, err)
		assert.Equal(t, "success", resp.Status)
		require.NotNil(t, resp.Data)
		records := *resp.Data
		assert.Len(t, records, 11) // 07:00 to 17:00
		assert.Equal(t, "07:00", records[0].Hour)
		assert.Equal(t, "17:00", records[10].Hour)
	})

	t.Run("GET /analytics/duration-distribution", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/analytics/duration-distribution", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()

		r.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusOK, rec.Code)

		var resp handler.ResponseEnvelope[domain.DurationDistribution]
		err := json.Unmarshal(rec.Body.Bytes(), &resp)
		require.NoError(t, err)
		assert.Equal(t, "success", resp.Status)
		require.NotNil(t, resp.Data)
		assert.Len(t, resp.Data.Buckets, 4)
		assert.Equal(t, 18.5, resp.Data.AverageWaitTimeSeconds)
	})

	t.Run("GET /analytics/telemetry-logs pagination", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/analytics/telemetry-logs?page=1&per_page=10", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()

		r.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusOK, rec.Code)

		var resp handler.ResponseEnvelope[[]domain.TelemetryLogResponse]
		err := json.Unmarshal(rec.Body.Bytes(), &resp)
		require.NoError(t, err)
		assert.Equal(t, "success", resp.Status)
		require.NotNil(t, resp.Data)
		assert.Len(t, *resp.Data, 10)
		require.NotNil(t, resp.Meta.Pagination)
		assert.Equal(t, 1, resp.Meta.Pagination.CurrentPage)
		assert.Equal(t, 10, resp.Meta.Pagination.PerPage)
		assert.Equal(t, 15, resp.Meta.Pagination.TotalItems)
		assert.Equal(t, 2, resp.Meta.Pagination.TotalPages)
	})

	t.Run("GET /analytics/summary unauthorized", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/analytics/summary", nil)
		rec := httptest.NewRecorder()

		r.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
	})

	_ = slotRepo
}
