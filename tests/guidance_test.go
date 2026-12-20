package tests

import (
	"encoding/json"
	"fmt"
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

func createTestSlots(occupiedIDs map[string]bool, lockedIDs map[string]bool) []*domain.ParkingSlot {
	slots := make([]*domain.ParkingSlot, 15)
	now := time.Now().UTC()

	for i := 1; i <= 15; i++ {
		id := fmt.Sprintf("Slot_%d", i)
		name := fmt.Sprintf("Slot %02d", i)
		weight := 1
		sector := "Baris Depan"
		if i > 5 && i <= 10 {
			weight = 2
			sector = "Baris Tengah"
		} else if i > 10 {
			weight = 3
			sector = "Baris Belakang"
		}

		status := domain.SlotStatusAvailable
		isOcc := false
		if occupiedIDs[id] {
			status = domain.SlotStatusOccupied
			isOcc = true
		}

		isLocked := lockedIDs[id]
		if isLocked {
			status = domain.SlotStatusReserved
		}

		slots[i-1] = &domain.ParkingSlot{
			ID:             id,
			Name:           name,
			Sector:         sector,
			Status:         status,
			IsOccupied:     isOcc,
			StateLocked:    isLocked,
			DistanceWeight: weight,
			UpdatedAt:      now,
		}
	}
	return slots
}

func TestGuidanceEmptyLot(t *testing.T) {
	svc := service.NewGuidanceService(nil)
	slots := createTestSlots(nil, nil)

	res := svc.CalculateGuidance(slots)

	assert.Equal(t, "SILAKAN MASUK", res.GateDisplay.Status)
	assert.Equal(t, "green", res.GateDisplay.StatusColor)
	assert.False(t, res.GateDisplay.IsFull)
	require.NotNil(t, res.Recommendation)
	assert.Equal(t, "Slot_1", res.Recommendation.SlotID)
	assert.Equal(t, 1, res.Recommendation.DistanceWeight)
	assert.Equal(t, 15, res.Capacity.AvailableSlots)
}

func TestGuidanceFrontRowOccupiedFallback(t *testing.T) {
	svc := service.NewGuidanceService(nil)
	// Front row (1-5) occupied
	occ := map[string]bool{
		"Slot_1": true, "Slot_2": true, "Slot_3": true, "Slot_4": true, "Slot_5": true,
	}
	slots := createTestSlots(occ, nil)

	res := svc.CalculateGuidance(slots)

	assert.Equal(t, "SILAKAN MASUK", res.GateDisplay.Status)
	require.NotNil(t, res.Recommendation)
	assert.Equal(t, "Slot_6", res.Recommendation.SlotID, "should fallback to first slot in Baris Tengah")
	assert.Equal(t, 2, res.Recommendation.DistanceWeight)
	assert.Equal(t, 10, res.Capacity.AvailableSlots)
}

func TestGuidanceMiddleRowOccupiedFallback(t *testing.T) {
	svc := service.NewGuidanceService(nil)
	// Front & Middle rows (1-10) occupied
	occ := make(map[string]bool)
	for i := 1; i <= 10; i++ {
		occ[fmt.Sprintf("Slot_%d", i)] = true
	}
	slots := createTestSlots(occ, nil)

	res := svc.CalculateGuidance(slots)

	assert.Equal(t, "SILAKAN MASUK", res.GateDisplay.Status)
	require.NotNil(t, res.Recommendation)
	assert.Equal(t, "Slot_11", res.Recommendation.SlotID, "should fallback to first slot in Baris Belakang")
	assert.Equal(t, 3, res.Recommendation.DistanceWeight)
	assert.Equal(t, 5, res.Capacity.AvailableSlots)
}

func TestGuidanceFullLot(t *testing.T) {
	svc := service.NewGuidanceService(nil)
	// All 15 occupied
	occ := make(map[string]bool)
	for i := 1; i <= 15; i++ {
		occ[fmt.Sprintf("Slot_%d", i)] = true
	}
	slots := createTestSlots(occ, nil)

	res := svc.CalculateGuidance(slots)

	assert.Equal(t, "AREA PENUH (ANTRE)", res.GateDisplay.Status)
	assert.Equal(t, "red", res.GateDisplay.StatusColor)
	assert.True(t, res.GateDisplay.IsFull)
	assert.Nil(t, res.Recommendation)
	assert.Equal(t, 0, res.Capacity.AvailableSlots)
	assert.Equal(t, 100.0, res.Capacity.OccupancyRatePercent)
}

func TestGuidanceLockedSlotsNotRecommended(t *testing.T) {
	svc := service.NewGuidanceService(nil)
	// Slot 1 and Slot 2 locked
	locked := map[string]bool{"Slot_1": true, "Slot_2": true}
	slots := createTestSlots(nil, locked)

	res := svc.CalculateGuidance(slots)

	require.NotNil(t, res.Recommendation)
	assert.Equal(t, "Slot_3", res.Recommendation.SlotID, "should skip locked slots 1 and 2")
}

func TestPublicGuidanceEndpoints(t *testing.T) {
	repo := memory.NewMemorySlotRepository()
	guidanceService := service.NewGuidanceService(repo)
	guidanceHandler := handler.NewGuidanceHandler(guidanceService)

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	guidanceHandler.RegisterRoutes(r)

	// 1. GET /public/guidance
	req := httptest.NewRequest(http.MethodGet, "/public/guidance", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	var env handler.ResponseEnvelope[service.GuidanceResult]
	err := json.NewDecoder(w.Body).Decode(&env)
	require.NoError(t, err)
	assert.Equal(t, "SILAKAN MASUK", env.Data.GateDisplay.Status)

	// 2. GET /public/slots
	reqSlots := httptest.NewRequest(http.MethodGet, "/public/slots", nil)
	wSlots := httptest.NewRecorder()
	r.ServeHTTP(wSlots, reqSlots)

	assert.Equal(t, http.StatusOK, wSlots.Code)
	var envSlots handler.ResponseEnvelope[[]service.PublicSlotCard]
	err = json.NewDecoder(wSlots.Body).Decode(&envSlots)
	require.NoError(t, err)
	assert.Len(t, *envSlots.Data, 15, "public slots returns all slots for live public map")
}
