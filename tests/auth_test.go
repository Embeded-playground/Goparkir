package tests

import (
	"bytes"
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

func setupAuthRouter() (*chi.Mux, *service.AuthService, *memory.MemoryUserRepository) {
	repo := memory.NewMemoryUserRepository()
	authService := service.NewAuthService(repo, "test-jwt-secret-minimum-256-bits-super-secure-key")
	authHandler := handler.NewAuthHandler(authService)

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	authHandler.RegisterRoutes(r)

	// Seed default super admin
	hash, _ := authService.HashPassword("admin123")
	now := time.Now().UTC()
	_ = repo.Create(context.Background(), &domain.User{
		ID:             "u-admin-01",
		Name:           "Super Admin",
		Email:          "admin@goparkir.ac.id",
		PasswordHash:   hash,
		Role:           domain.RoleSuperAdmin,
		Status:         domain.UserStatusActive,
		AvatarInitials: "SA",
		CreatedAt:      now,
		UpdatedAt:      now,
	})

	return r, authService, repo
}

func TestAuthLoginSuccess(t *testing.T) {
	router, _, _ := setupAuthRouter()

	body := []byte(`{"email":"admin@goparkir.ac.id","password":"admin123"}`)
	req := httptest.NewRequest(http.MethodPost, "/auth/login", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	var env handler.ResponseEnvelope[service.LoginData]
	err := json.NewDecoder(w.Body).Decode(&env)
	require.NoError(t, err)

	assert.Equal(t, "success", env.Status)
	require.NotNil(t, env.Data)
	assert.NotEmpty(t, env.Data.Token)
	assert.Equal(t, "admin@goparkir.ac.id", env.Data.User.Email)
	assert.Equal(t, domain.RoleSuperAdmin, env.Data.User.Role)
}

func TestAuthLoginInvalidCredentials(t *testing.T) {
	router, _, _ := setupAuthRouter()

	body := []byte(`{"email":"admin@goparkir.ac.id","password":"wrongpassword"}`)
	req := httptest.NewRequest(http.MethodPost, "/auth/login", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusUnauthorized, w.Code)
	var env handler.ResponseEnvelope[any]
	err := json.NewDecoder(w.Body).Decode(&env)
	require.NoError(t, err)

	assert.Equal(t, "error", env.Status)
	require.NotNil(t, env.Error)
	assert.Equal(t, "AUTH_INVALID_CREDENTIALS", env.Error.Code)
}

func TestAuthLoginValidation(t *testing.T) {
	router, _, _ := setupAuthRouter()

	body := []byte(`{"email":"","password":""}`)
	req := httptest.NewRequest(http.MethodPost, "/auth/login", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusUnprocessableEntity, w.Code)
	var env handler.ResponseEnvelope[any]
	err := json.NewDecoder(w.Body).Decode(&env)
	require.NoError(t, err)

	assert.Equal(t, "VALIDATION_FAILED", env.Error.Code)
	assert.Len(t, env.Error.ValidationErrors, 2)
}

func TestAuthMeAndRBAC(t *testing.T) {
	router, authService, repo := setupAuthRouter()

	// Seed Operator account
	opHash, _ := authService.HashPassword("operator123")
	now := time.Now().UTC()
	opUser := &domain.User{
		ID:             "u-op-01",
		Name:           "Operator Budi",
		Email:          "budi@goparkir.ac.id",
		PasswordHash:   opHash,
		Role:           domain.RoleOperator,
		Status:         domain.UserStatusActive,
		AvatarInitials: "OB",
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	_ = repo.Create(context.Background(), opUser)

	// Admin Token
	adminUser, _ := repo.GetByEmail(context.Background(), "admin@goparkir.ac.id")
	adminToken, _, _ := authService.GenerateToken(adminUser)

	// Operator Token
	opToken, _, _ := authService.GenerateToken(opUser)

	// 1. GET /auth/me with Admin Token -> 200
	reqMe := httptest.NewRequest(http.MethodGet, "/auth/me", nil)
	reqMe.Header.Set("Authorization", "Bearer "+adminToken)
	wMe := httptest.NewRecorder()
	router.ServeHTTP(wMe, reqMe)
	assert.Equal(t, http.StatusOK, wMe.Code)

	// 2. GET /auth/me without Token -> 401
	reqMeNoAuth := httptest.NewRequest(http.MethodGet, "/auth/me", nil)
	wMeNoAuth := httptest.NewRecorder()
	router.ServeHTTP(wMeNoAuth, reqMeNoAuth)
	assert.Equal(t, http.StatusUnauthorized, wMeNoAuth.Code)

	// 3. GET /admin/users with Operator Token -> 403 Forbidden
	reqAdminOp := httptest.NewRequest(http.MethodGet, "/admin/users", nil)
	reqAdminOp.Header.Set("Authorization", "Bearer "+opToken)
	wAdminOp := httptest.NewRecorder()
	router.ServeHTTP(wAdminOp, reqAdminOp)
	assert.Equal(t, http.StatusForbidden, wAdminOp.Code)

	// 4. GET /admin/users with Admin Token -> 200 OK
	reqAdminAdmin := httptest.NewRequest(http.MethodGet, "/admin/users", nil)
	reqAdminAdmin.Header.Set("Authorization", "Bearer "+adminToken)
	wAdminAdmin := httptest.NewRecorder()
	router.ServeHTTP(wAdminAdmin, reqAdminAdmin)
	assert.Equal(t, http.StatusOK, wAdminAdmin.Code)

	// 5. POST /admin/users duplicate email -> 409 Conflict
	dupBody := []byte(`{"name":"Duplicate Admin","email":"admin@goparkir.ac.id","password":"pass","role":"Super Administrator"}`)
	reqDup := httptest.NewRequest(http.MethodPost, "/admin/users", bytes.NewReader(dupBody))
	reqDup.Header.Set("Authorization", "Bearer "+adminToken)
	wDup := httptest.NewRecorder()
	router.ServeHTTP(wDup, reqDup)
	assert.Equal(t, http.StatusConflict, wDup.Code)

	// 6. DELETE /admin/users/u-op-01 with Admin Token -> 200 OK
	reqDel := httptest.NewRequest(http.MethodDelete, "/admin/users/u-op-01", nil)
	reqDel.Header.Set("Authorization", "Bearer "+adminToken)
	wDel := httptest.NewRecorder()
	router.ServeHTTP(wDel, reqDel)
	assert.Equal(t, http.StatusOK, wDel.Code)
}
