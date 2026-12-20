package service

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/Embeded-playground/Goparkir/internal/domain"
	"github.com/Embeded-playground/Goparkir/internal/repository"
)

var (
	ErrSlotNotFound = errors.New("parking slot not found")
)

// OverrideData describes the returned payload for manual slot state adjustments.
type OverrideData struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Sector      string            `json:"sector"`
	Status      domain.SlotStatus `json:"status"`
	StateLocked bool              `json:"state_locked"`
	Notes       string            `json:"notes"`
	UpdatedBy   string            `json:"updated_by"`
	UpdatedAt   time.Time         `json:"updated_at"`
}

// ResetData describes the payload returned after resetting campus slots.
type ResetData struct {
	ResetSlotsCount    int       `json:"reset_slots_count"`
	UnlockedSlotsCount int       `json:"unlocked_slots_count"`
	ResetAt            time.Time `json:"reset_at"`
}

type slotCacheEntry struct {
	slots     []*domain.ParkingSlot
	fetchedAt time.Time
}

// SlotService coordinates business logic around parking slot states, overrides, and locks.
type SlotService struct {
	repo     repository.SlotRepository
	cacheMu  sync.RWMutex
	cache    map[string]slotCacheEntry
	cacheTTL time.Duration
}

// NewSlotService creates a new SlotService instance.
func NewSlotService(repo repository.SlotRepository) *SlotService {
	return &SlotService{repo: repo, cache: make(map[string]slotCacheEntry), cacheTTL: 60 * time.Second}
}

func (s *SlotService) invalidateSlotCache(cameraID string) {
	s.cacheMu.Lock()
	defer s.cacheMu.Unlock()
	if cameraID == "" || cameraID == "all" {
		s.cache = make(map[string]slotCacheEntry)
		return
	}
	delete(s.cache, cameraID)
	delete(s.cache, "all")
}

func cloneSlots(slots []*domain.ParkingSlot) []*domain.ParkingSlot {
	out := make([]*domain.ParkingSlot, 0, len(slots))
	for _, sl := range slots {
		if sl == nil { continue }
		cp := *sl
		if sl.Polygon != nil { cp.Polygon = append(domain.Polygon(nil), sl.Polygon...) }
		out = append(out, &cp)
	}
	return out
}

// UpdateCachedSlotConfidence updates in-memory cache only (no DB) so broadcasts show fresh confidence.
func (s *SlotService) UpdateCachedSlotConfidence(cameraID, slotID string, confidence float64, isOccupied bool, status domain.SlotStatus) {
	if cameraID == "" { cameraID = "cam01" }
	s.cacheMu.Lock()
	defer s.cacheMu.Unlock()
	ent, ok := s.cache[cameraID]
	if !ok { return }
	for _, sl := range ent.slots {
		if sl != nil && sl.ID == slotID {
			sl.Confidence = confidence
			sl.IsOccupied = isOccupied
			sl.Status = status
			sl.UpdatedAt = time.Now().UTC()
			break
		}
	}
	s.cache[cameraID] = ent
}

// GetAllSlots retrieves parking slots ordered by ID, optionally scoped by camera.
// Cached in memory to avoid DB reads on every inference frame; invalidated on slot mutations.
func (s *SlotService) GetAllSlots(ctx context.Context, cameraID string) ([]*domain.ParkingSlot, error) {
	if cameraID == "" { cameraID = "cam01" }
	s.cacheMu.RLock()
	ent, ok := s.cache[cameraID]
	ttl := s.cacheTTL
	s.cacheMu.RUnlock()
	if ok && time.Since(ent.fetchedAt) < ttl {
		return cloneSlots(ent.slots), nil
	}
	slots, err := s.repo.GetAllSlots(ctx, cameraID)
	if err != nil { return nil, err }
	s.cacheMu.Lock()
	s.cache[cameraID] = slotCacheEntry{slots: cloneSlots(slots), fetchedAt: time.Now()}
	s.cacheMu.Unlock()
	return cloneSlots(slots), nil
}

// GetSlotByID returns a single slot by its unique identifier.
func (s *SlotService) GetSlotByID(ctx context.Context, id string) (*domain.ParkingSlot, error) {
	slot, err := s.repo.GetSlotByID(ctx, id)
	if err != nil {
		return nil, ErrSlotNotFound
	}
	return slot, nil
}

// UpsertSlotGeometry creates or updates a slot's geometry/config (calibration). Does not overwrite occupancy unless status provided.
func (s *SlotService) UpsertSlotGeometry(ctx context.Context, slot *domain.ParkingSlot, create bool) (*domain.ParkingSlot, error) {
	if slot.ID == "" { return nil, fmt.Errorf("slot id required") }
	if len(slot.Polygon) != 4 { return nil, fmt.Errorf("polygon must have 4 points") }
	if slot.CameraID == "" { slot.CameraID = "cam01" }
	slot.UpdatedAt = time.Now().UTC()
	if create {
		if slot.Name == "" { slot.Name = slot.ID }
		if slot.Sector == "" { slot.Sector = "Unassigned" }
		if slot.Status == "" { slot.Status = domain.SlotStatusAvailable }
		if err := s.repo.CreateSlot(ctx, slot); err != nil { return nil, err }
		s.invalidateSlotCache(slot.CameraID)
		return slot, nil
	}
	existing, err := s.repo.GetSlotByID(ctx, slot.ID)
	if err != nil { return nil, ErrSlotNotFound }
	existing.CameraID = orString(slot.CameraID, existing.CameraID)
	existing.Name = orString(slot.Name, existing.Name)
	existing.Sector = orString(slot.Sector, existing.Sector)
	existing.Polygon = slot.Polygon
	if slot.GroundPoint != "" { existing.GroundPoint = slot.GroundPoint }
	if slot.Status != "" { existing.Status = slot.Status; existing.IsOccupied = slot.Status == domain.SlotStatusOccupied }
	existing.Notes = slot.Notes
	existing.UpdatedAt = time.Now().UTC()
	if err := s.repo.UpdateSlot(ctx, existing); err != nil { return nil, err }
	s.invalidateSlotCache(existing.CameraID)
	return existing, nil
}

func orString(v, fb string) string {
	if v == "" {
		return fb
	}
	return v
}

// DeleteSlot removes a slot (and detaches sessions via repository).
func (s *SlotService) DeleteSlot(ctx context.Context, id string) error {
	slot, err := s.repo.GetSlotByID(ctx, id)
	if err != nil {
		return ErrSlotNotFound
	}
	if err := s.repo.DeleteSlot(ctx, id); err != nil { return err }
	s.invalidateSlotCache(slot.CameraID)
	return nil
}

// ApplyDetection updates slot from vision result (Mode B). Respects state_locked.
func (s *SlotService) ApplyDetection(ctx context.Context, slotID string, isOccupied bool, confidence float64, groundPoint string) (*domain.ParkingSlot, bool, domain.SlotStatus, error) {
	slot, err := s.repo.GetSlotByID(ctx, slotID)
	if err != nil {
		return nil, false, "", ErrSlotNotFound
	}
	if slot.StateLocked {
		return slot, false, slot.Status, nil
	}
	prev := slot.Status
	newStatus := domain.SlotStatusAvailable
	if isOccupied {
		newStatus = domain.SlotStatusOccupied
	}
	// no-op if nothing changed
	if prev == newStatus && slot.Confidence == confidence && (groundPoint == "" || groundPoint == slot.GroundPoint) {
		return slot, false, prev, nil
	}
	slot.IsOccupied = isOccupied
	slot.Status = newStatus
	slot.Confidence = confidence
	if groundPoint != "" && groundPoint != "[0, 0]" {
		slot.GroundPoint = groundPoint
	}
	slot.UpdatedAt = time.Now().UTC()
	if err := s.repo.UpdateSlot(ctx, slot); err != nil {
		return nil, false, prev, err
	}
	s.invalidateSlotCache(slot.CameraID)
	return slot, prev != newStatus, prev, nil
}

// UpdateSlot persists an already-loaded slot (used by worker after one bulk fetch).
func (s *SlotService) UpdateSlot(ctx context.Context, slot *domain.ParkingSlot) error {
	if err := s.repo.UpdateSlot(ctx, slot); err != nil { return err }
	cam := ""; if slot != nil { cam = slot.CameraID }
	s.invalidateSlotCache(cam)
	return nil
}

// OverrideSlotStatus applies an operator's manual status change and locking state.
func (s *SlotService) OverrideSlotStatus(ctx context.Context, slotID string, status domain.SlotStatus, notes string, stateLocked bool, updatedBy string) (*OverrideData, error) {
	slot, err := s.repo.GetSlotByID(ctx, slotID)
	if err != nil {
		return nil, ErrSlotNotFound
	}

	slot.Status = status
	slot.Notes = notes
	slot.StateLocked = stateLocked
	slot.UpdatedAt = time.Now().UTC()

	// If marked reserved or maintenance, sync real occupied flag
	if status == domain.SlotStatusOccupied {
		slot.IsOccupied = true
	} else if status == domain.SlotStatusAvailable {
		slot.IsOccupied = false
	}

	if err := s.repo.UpdateSlot(ctx, slot); err != nil {
		return nil, fmt.Errorf("failed to override slot state: %w", err)
	}
	s.invalidateSlotCache(slot.CameraID)

	return &OverrideData{
		ID:          slot.ID,
		Name:        slot.Name,
		Sector:      slot.Sector,
		Status:      slot.Status,
		StateLocked: slot.StateLocked,
		Notes:       slot.Notes,
		UpdatedBy:   updatedBy,
		UpdatedAt:   slot.UpdatedAt,
	}, nil
}

// UpdateCameraDetection updates occupancy telemetries from CarVision camera.
// If state_locked is true, updates are ignored to prevent AI overwrites of manual reserves.
func (s *SlotService) UpdateCameraDetection(ctx context.Context, slotID string, isOccupied bool, confidence float64, groundPoint string) (bool, error) {
	slot, err := s.repo.GetSlotByID(ctx, slotID)
	if err != nil {
		return false, ErrSlotNotFound
	}

	if slot.StateLocked {
		return false, nil // Ignored safely
	}

	slot.IsOccupied = isOccupied
	slot.Confidence = confidence
	if groundPoint != "" && groundPoint != "[0, 0]" {
		slot.GroundPoint = groundPoint
	}
	if isOccupied {
		slot.Status = domain.SlotStatusOccupied
	} else {
		slot.Status = domain.SlotStatusAvailable
	}
	slot.UpdatedAt = time.Now().UTC()

	if err := s.repo.UpdateSlot(ctx, slot); err != nil {
		return false, fmt.Errorf("failed to update slot detection: %w", err)
	}

	return true, nil
}

// ResetAllSlots restores slots back to the default available campus state.
func (s *SlotService) ResetAllSlots(ctx context.Context, cameraID string) (*ResetData, error) {
	resetCount, unlockedCount, err := s.repo.ResetAllSlots(ctx, cameraID)
	if err != nil {
		return nil, fmt.Errorf("failed to reset all slots: %w", err)
	}

	return &ResetData{
		ResetSlotsCount:    resetCount,
		UnlockedSlotsCount: unlockedCount,
		ResetAt:            time.Now().UTC(),
	}, nil
}
