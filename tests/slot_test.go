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

func setupSlotRouter() (*chi.Mux, *service.SlotService, *service.AuthService, *memory.MemorySlotRepository) {
	userRepo := memory.NewMemoryUserRepository()
	authService := service.NewAuthService(userRepo, "test-jwt-secret-minimum-256-bits-super-secure-key")

	slotRepo := memory.NewMemorySlotRepository()
	slotService := service.NewSlotService(slotRepo)
	guidanceService := service.NewGuidanceService(slotRepo)
	slotHandler := handler.NewSlotHandler(slotService, authService, guidanceService, nil)

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	slotHandler.RegisterRoutes(r)

	// Seed super admin
	adminHash, _ := authService.HashPassword("admin123")
	now := time.Now().UTC()
	_ = userRepo.Create(context.Background(), &domain.User{
		ID:           "u-admin-01",
		Name:         "Super Admin",
		Email:        "admin@goparkir.ac.id",
		PasswordHash: adminHash,
		Role:         domain.RoleSuperAdmin,
		Status:       domain.UserStatusActive,
		CreatedAt:    now,
		UpdatedAt:    now,
	})

	// Seed operator
	opHash, _ := authService.HashPassword("op123")
	_ = userRepo.Create(context.Background(), &domain.User{
		ID:           "u-op-01",
		Name:         "Operator Budi",
		Email:        "budi@goparkir.ac.id",
		PasswordHash: opHash,
		Role:         domain.RoleOperator,
		Status:       domain.UserStatusActive,
		CreatedAt:    now,
		UpdatedAt:    now,
	})

	// Seed auditor
	auditorHash, _ := authService.HashPassword("audit123")
	_ = userRepo.Create(context.Background(), &domain.User{
		ID:           "u-auditor-01",
		Name:         "Auditor Siti",
		Email:        "siti@goparkir.ac.id",
		PasswordHash: auditorHash,
		Role:         domain.RoleAuditor,
		Status:       domain.UserStatusActive,
		CreatedAt:    now,
		UpdatedAt:    now,
	})

	return r, slotService, authService, slotRepo
}

func TestGetAllSlots(t *testing.T) {
	router, _, _, _ := setupSlotRouter()

	req := httptest.NewRequest(http.MethodGet, "/slots", nil)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	var env handler.ResponseEnvelope[[]domain.ParkingSlot]
	err := json.NewDecoder(w.Body).Decode(&env)
	require.NoError(t, err)

	assert.Equal(t, "success", env.Status)
	require.NotNil(t, env.Data)
	assert.Len(t, *env.Data, 15, "campus should have 15 baseline slots")
}

func TestPutUpsertsMissingSlot(t *testing.T) {
	router, slotService, authService, slotRepo := setupSlotRouter()
	ctx := context.Background()
	require.NoError(t, slotRepo.DeleteSlot(ctx, "Slot_1"))

	login, err := authService.Login(ctx, "budi@goparkir.ac.id", "op123")
	require.NoError(t, err)

	body := []byte(`{"id":"Slot_1","name":"Slot_1","sector":"Baris Depan","polygon":[[10,10],[20,10],[20,20],[10,20]],"ground_point":"[15,20]","status":"available"}`)
	req := httptest.NewRequest(http.MethodPut, "/slots/Slot_1", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+login.Token)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())

	slot, err := slotService.GetSlotByID(ctx, "Slot_1")
	require.NoError(t, err)
	assert.Len(t, slot.Polygon, 4)
}

func TestOverrideSlotAndLock(t *testing.T) {
	router, slotService, authService, _ := setupSlotRouter()

	// Login operator
	loginData, err := authService.Login(context.Background(), "budi@goparkir.ac.id", "op123")
	require.NoError(t, err)

	overrideBody := []byte(`{"status":"reserved","notes":"Booth Dies Natalis","state_locked":true}`)
	req := httptest.NewRequest(http.MethodPatch, "/slots/Slot_3/override", bytes.NewReader(overrideBody))
	req.Header.Set("Authorization", "Bearer "+loginData.Token)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	var env handler.ResponseEnvelope[service.OverrideData]
	err = json.NewDecoder(w.Body).Decode(&env)
	require.NoError(t, err)

	assert.Equal(t, "reserved", string(env.Data.Status))
	assert.True(t, env.Data.StateLocked)
	assert.Equal(t, "u-op-01", env.Data.UpdatedBy)

	// Verify AI Camera Update is rejected when state_locked == true
	updated, err := slotService.UpdateCameraDetection(context.Background(), "Slot_3", true, 0.98, "[100, 200]")
	require.NoError(t, err)
	assert.False(t, updated, "camera AI detection must be ignored when slot is locked")

	slot, err := slotService.GetSlotByID(context.Background(), "Slot_3")
	require.NoError(t, err)
	assert.Equal(t, domain.SlotStatusReserved, slot.Status)
	assert.True(t, slot.StateLocked)

	// Unlock slot
	unlockBody := []byte(`{"status":"available","notes":"","state_locked":false}`)
	reqUnlock := httptest.NewRequest(http.MethodPatch, "/slots/Slot_3/override", bytes.NewReader(unlockBody))
	reqUnlock.Header.Set("Authorization", "Bearer "+loginData.Token)
	reqUnlock.Header.Set("Content-Type", "application/json")
	wUnlock := httptest.NewRecorder()
	router.ServeHTTP(wUnlock, reqUnlock)
	assert.Equal(t, http.StatusOK, wUnlock.Code)

	// Verify AI Camera Update is now accepted
	updated, err = slotService.UpdateCameraDetection(context.Background(), "Slot_3", true, 0.95, "[150, 250]")
	require.NoError(t, err)
	assert.True(t, updated, "camera AI detection should be applied when slot is unlocked")

	slot, err = slotService.GetSlotByID(context.Background(), "Slot_3")
	require.NoError(t, err)
	assert.Equal(t, domain.SlotStatusOccupied, slot.Status)
	assert.True(t, slot.IsOccupied)
}

func TestResetSlotsRBAC(t *testing.T) {
	router, _, authService, _ := setupSlotRouter()

	adminLogin, _ := authService.Login(context.Background(), "admin@goparkir.ac.id", "admin123")
	opLogin, _ := authService.Login(context.Background(), "budi@goparkir.ac.id", "op123")
	auditorLogin, _ := authService.Login(context.Background(), "siti@goparkir.ac.id", "audit123")

	// 1. Auditor attempting override -> 403 Forbidden
	reqAuditorOverride := httptest.NewRequest(http.MethodPatch, "/slots/Slot_1/override", bytes.NewReader([]byte(`{"status":"maintenance","state_locked":true}`)))
	reqAuditorOverride.Header.Set("Authorization", "Bearer "+auditorLogin.Token)
	wAuditorOverride := httptest.NewRecorder()
	router.ServeHTTP(wAuditorOverride, reqAuditorOverride)
	assert.Equal(t, http.StatusForbidden, wAuditorOverride.Code)

	// 2. Operator attempting reset -> 403 Forbidden (Super Admin only)
	reqOpReset := httptest.NewRequest(http.MethodPost, "/slots/reset", nil)
	reqOpReset.Header.Set("Authorization", "Bearer "+opLogin.Token)
	wOpReset := httptest.NewRecorder()
	router.ServeHTTP(wOpReset, reqOpReset)
	assert.Equal(t, http.StatusForbidden, wOpReset.Code)

	// 3. Super Admin reset -> 200 OK
	reqAdminReset := httptest.NewRequest(http.MethodPost, "/slots/reset", nil)
	reqAdminReset.Header.Set("Authorization", "Bearer "+adminLogin.Token)
	wAdminReset := httptest.NewRecorder()
	router.ServeHTTP(wAdminReset, reqAdminReset)
	assert.Equal(t, http.StatusOK, wAdminReset.Code)

	var env handler.ResponseEnvelope[service.ResetData]
	err := json.NewDecoder(wAdminReset.Body).Decode(&env)
	require.NoError(t, err)
	assert.Equal(t, 15, env.Data.ResetSlotsCount)
}
