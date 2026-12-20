package service

import (
	"context"
	"testing"
	"time"

	"github.com/Embeded-playground/Goparkir/internal/domain"
	"github.com/Embeded-playground/Goparkir/internal/repository/memory"
)

func TestSlotTransitionTrackerRequiresStableFramesAndHold(t *testing.T) {
	tracker := NewSlotTransitionTracker(3, 3*time.Second)
	base := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	slot := "Slot_1"

	if tracker.Observe("cam01", slot, domain.SlotStatusOccupied, base) {
		t.Fatal("first occupied frame must not commit")
	}
	if tracker.Observe("cam01", slot, domain.SlotStatusOccupied, base.Add(time.Second)) {
		t.Fatal("second occupied frame must not commit")
	}
	// 3 frames reached, but only 1s elapsed: still too fresh.
	if tracker.Observe("cam01", slot, domain.SlotStatusOccupied, base.Add(1500*time.Millisecond)) {
		t.Fatal("three frames under the hold window must not commit")
	}
	if !tracker.Observe("cam01", slot, domain.SlotStatusOccupied, base.Add(3*time.Second)) {
		t.Fatal("stable occupied status should commit")
	}

	// Flapping resets the counter.
	if tracker.Observe("cam01", slot, domain.SlotStatusAvailable, base.Add(3*time.Second)) {
		t.Fatal("first available frame must not commit")
	}
	if tracker.Observe("cam01", slot, domain.SlotStatusOccupied, base.Add(4*time.Second)) {
		t.Fatal("flip back must not commit")
	}
	if tracker.Observe("cam01", slot, domain.SlotStatusOccupied, base.Add(6*time.Second)) {
		t.Fatal("flapping counter must restart from one")
	}
	if !tracker.Observe("cam01", slot, domain.SlotStatusOccupied, base.Add(7*time.Second)) {
		t.Fatal("third stable frame after flapping should commit")
	}
}

func TestStartParkingSessionSkipsInvalidAndDuplicate(t *testing.T) {
	ctx := context.Background()
	slotService := NewSlotService(memory.NewMemorySlotRepository())
	sessionRepo := memory.NewMemorySessionRepository()
	now := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)

	startParkingSession(ctx, slotService, sessionRepo, "   ", "Baris Depan", now)
	startParkingSession(ctx, slotService, sessionRepo, "Slot_999", "Baris Depan", now)
	sessions, err := sessionRepo.ListRecent(ctx, 10)
	if err != nil || len(sessions) != 0 {
		t.Fatalf("invalid slot must not create session: n=%d err=%v", len(sessions), err)
	}

	startParkingSession(ctx, slotService, sessionRepo, "Slot_1", "Baris Depan", now)
	startParkingSession(ctx, slotService, sessionRepo, "Slot_1", "Baris Depan", now)
	sessions, err = sessionRepo.ListRecent(ctx, 10)
	if err != nil || len(sessions) != 1 {
		t.Fatalf("duplicate open session must be skipped: n=%d err=%v", len(sessions), err)
	}
	if sessions[0].SlotID == nil || *sessions[0].SlotID != "Slot_1" {
		t.Fatalf("unexpected slot_id: %+v", sessions[0].SlotID)
	}

	closeParkingSession(ctx, sessionRepo, "Slot_1", now.Add(time.Minute))
	startParkingSession(ctx, slotService, sessionRepo, "Slot_1", "Baris Depan", now.Add(2*time.Minute))
	sessions, err = sessionRepo.ListRecent(ctx, 10)
	if err != nil || len(sessions) != 2 {
		t.Fatalf("new session after close should be created once: n=%d err=%v", len(sessions), err)
	}
}
