package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Embeded-playground/Goparkir/internal/domain"
	"github.com/Embeded-playground/Goparkir/internal/handler"
	"github.com/Embeded-playground/Goparkir/internal/middleware"
	"github.com/Embeded-playground/Goparkir/internal/repository/memory"
	"github.com/Embeded-playground/Goparkir/internal/service"
	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupSettingsRouter() (*chi.Mux, *service.AuthService, *service.SettingsService) {
	userRepo := memory.NewMemoryUserRepository()
	authService := service.NewAuthService(userRepo, "test-jwt-secret-minimum-256-bits-super-secure-key")

	settingsRepo := memory.NewMemorySettingsRepository()
	settingsService := service.NewSettingsService(
		settingsRepo,
		"http://localhost:8000",
		"http://localhost:8080",
		true,
	)
	settingsHandler := handler.NewSettingsHandler(settingsService, authService)

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	settingsHandler.RegisterRoutes(r)

	return r, authService, settingsService
}

func TestSettingsEndpoints(t *testing.T) {
	r, authService, _ := setupSettingsRouter()
	ctx := context.Background()

	// Seed super admin
	admin, err := authService.CreateUser(ctx, "Super Admin", "admin@goparkir.ac.id", "Password123!", domain.RoleSuperAdmin)
	require.NoError(t, err)
	_ = admin

	loginResp, err := authService.Login(ctx, "admin@goparkir.ac.id", "Password123!")
	require.NoError(t, err)
	adminToken := loginResp.Token

	// Seed operator
	_, err = authService.CreateUser(ctx, "Operator Budi", "budi@goparkir.ac.id", "Password123!", domain.RoleOperator)
	require.NoError(t, err)
	opLogin, err := authService.Login(ctx, "budi@goparkir.ac.id", "Password123!")
	require.NoError(t, err)
	opToken := opLogin.Token

	t.Run("GET /settings/microservices default values", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/settings/microservices", nil)
		req.Header.Set("Authorization", "Bearer "+adminToken)
		rec := httptest.NewRecorder()

		r.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusOK, rec.Code)

		var resp handler.ResponseEnvelope[domain.MicroserviceSettings]
		err := json.Unmarshal(rec.Body.Bytes(), &resp)
		require.NoError(t, err)
		assert.Equal(t, "success", resp.Status)
		require.NotNil(t, resp.Data)
		assert.Equal(t, "http://localhost:8000", resp.Data.CarVisionBaseURL)
		assert.Equal(t, "http://localhost:8080", resp.Data.GoBackendBaseURL)
		assert.Equal(t, "yolo26m.pt", resp.Data.ModelWeights)
		assert.Equal(t, 15, resp.Data.TemporalBufferSize)
		assert.Equal(t, 0.50, resp.Data.DetectionConfidenceThreshold)
		assert.True(t, resp.Data.WebhookSecretSet)
	})

	t.Run("PUT /settings/microservices updates values", func(t *testing.T) {
		newBuffer := 20
		newConf := 0.55
		body := domain.UpdateMicroserviceSettingsRequest{
			CarVisionBaseURL:             "http://carvision.internal:8000",
			GoBackendBaseURL:             "http://backend.internal:8080",
			ModelWeights:                 "yolo26l.pt",
			TemporalBufferSize:           &newBuffer,
			DetectionConfidenceThreshold: &newConf,
		}
		raw, _ := json.Marshal(body)

		req := httptest.NewRequest(http.MethodPut, "/settings/microservices", bytes.NewReader(raw))
		req.Header.Set("Authorization", "Bearer "+adminToken)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()

		r.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusOK, rec.Code)

		var resp handler.ResponseEnvelope[domain.MicroserviceSettingsResponse]
		err := json.Unmarshal(rec.Body.Bytes(), &resp)
		require.NoError(t, err)
		assert.Equal(t, "success", resp.Status)
		require.NotNil(t, resp.Data)
		assert.Equal(t, "http://carvision.internal:8000", resp.Data.CarVisionBaseURL)
		assert.Equal(t, "http://backend.internal:8080", resp.Data.GoBackendBaseURL)
		assert.Equal(t, "yolo26l.pt", resp.Data.ModelWeights)
		assert.Equal(t, 20, resp.Data.TemporalBufferSize)
		assert.Equal(t, 0.55, resp.Data.DetectionConfidenceThreshold)
	})

	t.Run("RBAC: Operator is forbidden from accessing /settings/microservices", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/settings/microservices", nil)
		req.Header.Set("Authorization", "Bearer "+opToken)
		rec := httptest.NewRecorder()

		r.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusForbidden, rec.Code)
	})

	t.Run("Authentication: Missing token returns 401 Unauthorized", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/settings/microservices", nil)
		rec := httptest.NewRecorder()

		r.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
	})
}
