package tests

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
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

const testWebhookSecret = "supersecretwebhooktestsignaturekey"

func signPayload(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func setupWebhookRouter() (*chi.Mux, *service.WebhookService, *service.SlotService, *memory.MemorySessionRepository, *memory.MemorySlotRepository) {
	slotRepo := memory.NewMemorySlotRepository()
	slotService := service.NewSlotService(slotRepo)
	guidanceService := service.NewGuidanceService(slotRepo)
	sessionRepo := memory.NewMemorySessionRepository()

	webhookService := service.NewWebhookService(slotService, guidanceService, sessionRepo, nil)
	webhookHandler := handler.NewWebhookHandler(webhookService, testWebhookSecret)

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	webhookHandler.RegisterRoutes(r)

	return r, webhookService, slotService, sessionRepo, slotRepo
}

func TestWebhookValidProcessing(t *testing.T) {
	router, _, slotService, sessionRepo, _ := setupWebhookRouter()

	now := time.Now().UTC()
	payload := service.CarVisionWebhookPayload{
		Timestamp: now,
		Summary: service.CarVisionSummary{
			TotalSlots:    15,
			OccupiedSlots: 1,
			EmptySlots:    14,
		},
		ChangedSlots: []service.ChangedSlotItem{
			{
				SlotID:             "Slot_1",
				PreviousIsOccupied: false,
				IsOccupied:         true,
				Confidence:         0.94,
				GroundPoint:        &[2]int{642, 810},
			},
		},
	}

	rawBody, _ := json.Marshal(payload)
	req := httptest.NewRequest(http.MethodPost, "/webhooks/carvision", bytes.NewReader(rawBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Webhook-Signature", signPayload(testWebhookSecret, rawBody))
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	var env handler.ResponseEnvelope[service.WebhookIngestResult]
	err := json.NewDecoder(w.Body).Decode(&env)
	require.NoError(t, err)

	assert.Equal(t, 1, env.Data.ProcessedSlotsCount)
	assert.Equal(t, 0, env.Data.IgnoredLockedSlotsCount)
	assert.Equal(t, "SILAKAN MASUK", env.Data.NewGateStatus)

	// Verify slot is now marked occupied
	slot, err := slotService.GetSlotByID(context.Background(), "Slot_1")
	require.NoError(t, err)
	assert.True(t, slot.IsOccupied)
	assert.Equal(t, domain.SlotStatusOccupied, slot.Status)

	// Verify new parking session was started
	session, err := sessionRepo.GetActiveSessionBySlot(context.Background(), "Slot_1")
	require.NoError(t, err)
	require.NotNil(t, session.SlotID)
	assert.Equal(t, "Slot_1", *session.SlotID)
	assert.Nil(t, session.ExitedAt)
}

func TestWebhookDepartureClosesSession(t *testing.T) {
	router, _, slotService, sessionRepo, _ := setupWebhookRouter()

	now := time.Now().UTC()

	// 1. Vehicle Arrives
	arrPayload := service.CarVisionWebhookPayload{
		Timestamp: now,
		ChangedSlots: []service.ChangedSlotItem{
			{SlotID: "Slot_2", PreviousIsOccupied: false, IsOccupied: true, Confidence: 0.95, GroundPoint: &[2]int{200, 300}},
		},
	}
	bodyArr, _ := json.Marshal(arrPayload)
	reqArr := httptest.NewRequest(http.MethodPost, "/webhooks/carvision", bytes.NewReader(bodyArr))
	reqArr.Header.Set("X-Webhook-Signature", signPayload(testWebhookSecret, bodyArr))
	wArr := httptest.NewRecorder()
	router.ServeHTTP(wArr, reqArr)
	assert.Equal(t, http.StatusOK, wArr.Code)

	// 2. Vehicle Departs
	depPayload := service.CarVisionWebhookPayload{
		Timestamp: now.Add(2 * time.Second),
		ChangedSlots: []service.ChangedSlotItem{
			{SlotID: "Slot_2", PreviousIsOccupied: true, IsOccupied: false, Confidence: 0.00, GroundPoint: &[2]int{0, 0}},
		},
	}
	bodyDep, _ := json.Marshal(depPayload)
	reqDep := httptest.NewRequest(http.MethodPost, "/webhooks/carvision", bytes.NewReader(bodyDep))
	reqDep.Header.Set("X-Webhook-Signature", signPayload(testWebhookSecret, bodyDep))
	wDep := httptest.NewRecorder()
	router.ServeHTTP(wDep, reqDep)
	assert.Equal(t, http.StatusOK, wDep.Code)

	// Verify slot is vacant again
	slot, _ := slotService.GetSlotByID(context.Background(), "Slot_2")
	assert.False(t, slot.IsOccupied)
	assert.Equal(t, domain.SlotStatusAvailable, slot.Status)

	// Verify active session is closed
	_, err := sessionRepo.GetActiveSessionBySlot(context.Background(), "Slot_2")
	assert.Error(t, err, "active session should now be departed")
}

func TestWebhookInvalidSignature(t *testing.T) {
	router, _, _, _, _ := setupWebhookRouter()

	body := []byte(`{"timestamp":"2026-11-23T18:50:45Z","changed_slots":[]}`)
	req := httptest.NewRequest(http.MethodPost, "/webhooks/carvision", bytes.NewReader(body))
	req.Header.Set("X-Webhook-Signature", "sha256=invalid-signature-hex-value")
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusUnauthorized, w.Code)
	var env handler.ResponseEnvelope[any]
	err := json.NewDecoder(w.Body).Decode(&env)
	require.NoError(t, err)
	assert.Equal(t, "WEBHOOK_INVALID_SIGNATURE", env.Error.Code)
}

func TestWebhookAntiReplayExpired(t *testing.T) {
	router, _, _, _, _ := setupWebhookRouter()

	// Timestamp older than 30s (e.g., 2 minutes ago)
	expiredTime := time.Now().UTC().Add(-2 * time.Minute)
	payload := service.CarVisionWebhookPayload{
		Timestamp:    expiredTime,
		ChangedSlots: []service.ChangedSlotItem{},
	}
	rawBody, _ := json.Marshal(payload)

	req := httptest.NewRequest(http.MethodPost, "/webhooks/carvision", bytes.NewReader(rawBody))
	req.Header.Set("X-Webhook-Signature", signPayload(testWebhookSecret, rawBody))
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	var env handler.ResponseEnvelope[any]
	err := json.NewDecoder(w.Body).Decode(&env)
	require.NoError(t, err)
	assert.Equal(t, "WEBHOOK_EXPIRED_TIMESTAMP", env.Error.Code)
}

func TestWebhookLockedSlotPreserved(t *testing.T) {
	router, _, slotService, _, _ := setupWebhookRouter()

	// Manually lock Slot_3 as reserved
	_, err := slotService.OverrideSlotStatus(context.Background(), "Slot_3", domain.SlotStatusReserved, "VIP Event", true, "u-admin-01")
	require.NoError(t, err)

	now := time.Now().UTC()
	payload := service.CarVisionWebhookPayload{
		Timestamp: now,
		ChangedSlots: []service.ChangedSlotItem{
			{
				SlotID:             "Slot_3",
				PreviousIsOccupied: false,
				IsOccupied:         true,
				Confidence:         0.99,
				GroundPoint:        &[2]int{100, 200},
			},
		},
	}
	rawBody, _ := json.Marshal(payload)
	req := httptest.NewRequest(http.MethodPost, "/webhooks/carvision", bytes.NewReader(rawBody))
	req.Header.Set("X-Webhook-Signature", signPayload(testWebhookSecret, rawBody))
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	var env handler.ResponseEnvelope[service.WebhookIngestResult]
	err = json.NewDecoder(w.Body).Decode(&env)
	require.NoError(t, err)

	assert.Equal(t, 0, env.Data.ProcessedSlotsCount)
	assert.Equal(t, 1, env.Data.IgnoredLockedSlotsCount, "must ignore AI detection on locked slot")

	slot, _ := slotService.GetSlotByID(context.Background(), "Slot_3")
	assert.Equal(t, domain.SlotStatusReserved, slot.Status)
	assert.True(t, slot.StateLocked)
}

func TestWebhookAcceptsAPIKeyAndDedupEventID(t *testing.T) {
	router, _, slotService, sessionRepo, _ := setupWebhookRouter()
	now := time.Now().UTC()
	payload := service.CarVisionWebhookPayload{
		EventID:   "evt-123",
		Timestamp: now,
		ChangedSlots: []service.ChangedSlotItem{
			{SlotID: "Slot_4", PreviousIsOccupied: false, IsOccupied: true, Confidence: 0.91, GroundPoint: &[2]int{300, 400}},
		},
	}
	rawBody, _ := json.Marshal(payload)

	req := httptest.NewRequest(http.MethodPost, "/webhooks/carvision", bytes.NewReader(rawBody))
	req.Header.Set("X-API-Key", testWebhookSecret)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	assert.Equal(t, http.StatusOK, w.Code)

	// retry same event_id should be deduped (no duplicate session)
	req2 := httptest.NewRequest(http.MethodPost, "/webhooks/carvision", bytes.NewReader(rawBody))
	req2.Header.Set("X-API-Key", testWebhookSecret)
	w2 := httptest.NewRecorder()
	router.ServeHTTP(w2, req2)
	assert.Equal(t, http.StatusOK, w2.Code)
	var env handler.ResponseEnvelope[service.WebhookIngestResult]
	_ = json.NewDecoder(w2.Body).Decode(&env)
	assert.True(t, env.Data.DuplicateEvent)

	slot, err := slotService.GetSlotByID(context.Background(), "Slot_4")
	require.NoError(t, err)
	assert.True(t, slot.IsOccupied)
	session, err := sessionRepo.GetActiveSessionBySlot(context.Background(), "Slot_4")
	require.NoError(t, err)
	require.NotNil(t, session.SlotID)
	assert.Equal(t, "Slot_4", *session.SlotID)
}
