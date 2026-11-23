package service

import (
	"context"
	"errors"
	"fmt"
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

// SlotService coordinates business logic around parking slot states, overrides, and locks.
type SlotService struct {
	repo repository.SlotRepository
}

// NewSlotService creates a new SlotService instance.
func NewSlotService(repo repository.SlotRepository) *SlotService {
	return &SlotService{repo: repo}
}

// GetAllSlots retrieves all 15 parking slots ordered by ID.
func (s *SlotService) GetAllSlots(ctx context.Context) ([]*domain.ParkingSlot, error) {
	return s.repo.GetAllSlots(ctx)
}

// GetSlotByID returns a single slot by its unique identifier.
func (s *SlotService) GetSlotByID(ctx context.Context, id string) (*domain.ParkingSlot, error) {
	slot, err := s.repo.GetSlotByID(ctx, id)
	if err != nil {
		return nil, ErrSlotNotFound
	}
	return slot, nil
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
	slot.GroundPoint = groundPoint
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

// ResetAllSlots restores all slots back to the default available campus state.
func (s *SlotService) ResetAllSlots(ctx context.Context) (*ResetData, error) {
	resetCount, unlockedCount, err := s.repo.ResetAllSlots(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to reset all slots: %w", err)
	}

	return &ResetData{
		ResetSlotsCount:    resetCount,
		UnlockedSlotsCount: unlockedCount,
		ResetAt:            time.Now().UTC(),
	}, nil
}
