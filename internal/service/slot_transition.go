package service

import (
	"context"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/Embeded-playground/Goparkir/internal/domain"
	"github.com/Embeded-playground/Goparkir/internal/repository"
)

// slotTransitionKey scopes hysteresis state to one slot of one camera.
type slotTransitionKey struct {
	cameraID string
	slotID   string
}

type slotCandidate struct {
	status domain.SlotStatus
	since  time.Time
	count  int
}

// SlotTransitionTracker requires a status to stay stable for N observations and
// at least minHold before it is committed to DB / parking sessions.
type SlotTransitionTracker struct {
	mu             sync.Mutex
	candidates     map[slotTransitionKey]*slotCandidate
	requiredFrames int
	minHold        time.Duration
}

func NewSlotTransitionTracker(requiredFrames int, minHold time.Duration) *SlotTransitionTracker {
	if requiredFrames < 1 {
		requiredFrames = 1
	}
	if minHold < 0 {
		minHold = 0
	}
	return &SlotTransitionTracker{
		candidates:     make(map[slotTransitionKey]*slotCandidate),
		requiredFrames: requiredFrames,
		minHold:        minHold,
	}
}

// Observe records one raw observation. It returns true only when the new status
// is confirmed. A flip resets the candidate so flapping never commits.
func (t *SlotTransitionTracker) Observe(cameraID, slotID string, status domain.SlotStatus, now time.Time) bool {
	if t == nil {
		return true
	}
	key := slotTransitionKey{cameraID: cameraID, slotID: slotID}
	t.mu.Lock()
	defer t.mu.Unlock()

	cand := t.candidates[key]
	if cand == nil || cand.status != status {
		t.candidates[key] = &slotCandidate{status: status, since: now, count: 1}
		return false
	}
	cand.count++
	if cand.count >= t.requiredFrames && now.Sub(cand.since) >= t.minHold {
		delete(t.candidates, key)
		return true
	}
	return false
}

// Reset clears a pending candidate (locked slot, override, or committed status).
func (t *SlotTransitionTracker) Reset(cameraID, slotID string) {
	if t == nil {
		return
	}
	t.mu.Lock()
	delete(t.candidates, slotTransitionKey{cameraID: cameraID, slotID: slotID})
	t.mu.Unlock()
}

// startParkingSession creates a session only for an existing, non-empty slot
// and never duplicates an open session.
func startParkingSession(ctx context.Context, slotService *SlotService, sessionRepo repository.SessionRepository, slotID, sector string, now time.Time) {
	if sessionRepo == nil || slotService == nil {
		return
	}
	id := strings.TrimSpace(slotID)
	if id == "" {
		log.Printf("[session] skip create: empty slot_id")
		return
	}
	slot, err := slotService.GetSlotByID(ctx, id)
	if err != nil || slot == nil || strings.TrimSpace(slot.ID) == "" {
		log.Printf("[session] skip create: slot=%q not found", id)
		return
	}
	active, err := sessionRepo.GetActiveSessionBySlot(ctx, slot.ID)
	if err == nil && active != nil {
		return // already open: no duplicate INSERT
	}
	realID := slot.ID
	if sector == "" {
		sector = slot.Sector
	}
	if err := sessionRepo.Create(ctx, &domain.ParkingSession{
		SlotID:    &realID,
		Sector:    sector,
		EnteredAt: now,
		Status:    domain.SessionStatusEntered,
	}); err != nil {
		log.Printf("[session] create slot=%s failed: %v", realID, err)
	}
}

// closeParkingSession closes the single open session for a valid slot.
func closeParkingSession(ctx context.Context, sessionRepo repository.SessionRepository, slotID string, now time.Time) {
	if sessionRepo == nil {
		return
	}
	id := strings.TrimSpace(slotID)
	if id == "" {
		return
	}
	active, err := sessionRepo.GetActiveSessionBySlot(ctx, id)
	if err != nil || active == nil {
		return // not found is the normal case for a repo without open session
	}
	duration := int(now.Sub(active.EnteredAt).Minutes())
	if duration < 1 {
		duration = 1
	}
	if err := sessionRepo.CloseSession(ctx, active.ID, now, duration); err != nil {
		log.Printf("[session] close slot=%s failed: %v", id, err)
	}
}
