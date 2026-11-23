package memory

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/Embeded-playground/Goparkir/internal/domain"
)

var (
	ErrSlotNotFound = errors.New("parking slot not found")
)

// MemorySlotRepository provides an in-memory thread-safe implementation of SlotRepository.
type MemorySlotRepository struct {
	mu    sync.RWMutex
	slots map[string]*domain.ParkingSlot
}

// NewMemorySlotRepository initializes an in-memory repository with the 15 default campus bays.
func NewMemorySlotRepository() *MemorySlotRepository {
	repo := &MemorySlotRepository{
		slots: make(map[string]*domain.ParkingSlot),
	}
	repo.seedBaseline()
	return repo
}

func (r *MemorySlotRepository) seedBaseline() {
	now := time.Now().UTC()
	// Baris Depan: 1 to 5 (Weight: 1)
	for i := 1; i <= 5; i++ {
		id := fmt.Sprintf("Slot_%d", i)
		name := fmt.Sprintf("Slot %02d", i)
		r.slots[id] = &domain.ParkingSlot{
			ID:             id,
			Name:           name,
			Sector:         "Baris Depan",
			Status:         domain.SlotStatusAvailable,
			IsOccupied:     false,
			Confidence:     0.00,
			GroundPoint:    "[0, 0]",
			Polygon:        domain.Polygon{{100 * i, 300}, {100*i + 100, 300}, {100*i + 100, 420}, {100 * i, 420}},
			StateLocked:    false,
			Notes:          "",
			DistanceWeight: 1,
			UpdatedAt:      now,
		}
	}
	// Baris Tengah: 6 to 10 (Weight: 2)
	for i := 6; i <= 10; i++ {
		id := fmt.Sprintf("Slot_%d", i)
		name := fmt.Sprintf("Slot %02d", i)
		r.slots[id] = &domain.ParkingSlot{
			ID:             id,
			Name:           name,
			Sector:         "Baris Tengah",
			Status:         domain.SlotStatusAvailable,
			IsOccupied:     false,
			Confidence:     0.00,
			GroundPoint:    "[0, 0]",
			Polygon:        domain.Polygon{{100 * (i - 5), 450}, {100*(i-5) + 100, 450}, {100*(i-5) + 100, 570}, {100 * (i - 5), 570}},
			StateLocked:    false,
			Notes:          "",
			DistanceWeight: 2,
			UpdatedAt:      now,
		}
	}
	// Baris Belakang: 11 to 15 (Weight: 3)
	for i := 11; i <= 15; i++ {
		id := fmt.Sprintf("Slot_%d", i)
		name := fmt.Sprintf("Slot %02d", i)
		r.slots[id] = &domain.ParkingSlot{
			ID:             id,
			Name:           name,
			Sector:         "Baris Belakang",
			Status:         domain.SlotStatusAvailable,
			IsOccupied:     false,
			Confidence:     0.00,
			GroundPoint:    "[0, 0]",
			Polygon:        domain.Polygon{{100 * (i - 10), 600}, {100*(i-10) + 100, 600}, {100*(i-10) + 100, 720}, {100 * (i - 10), 720}},
			StateLocked:    false,
			Notes:          "",
			DistanceWeight: 3,
			UpdatedAt:      now,
		}
	}
}

func (r *MemorySlotRepository) GetAllSlots(_ context.Context) ([]*domain.ParkingSlot, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	result := make([]*domain.ParkingSlot, 0, len(r.slots))
	for _, s := range r.slots {
		copy := *s
		result = append(result, &copy)
	}

	sort.Slice(result, func(i, j int) bool {
		return result[i].ID < result[j].ID
	})

	return result, nil
}

func (r *MemorySlotRepository) GetSlotByID(_ context.Context, id string) (*domain.ParkingSlot, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	slot, ok := r.slots[id]
	if !ok {
		return nil, ErrSlotNotFound
	}
	copy := *slot
	return &copy, nil
}

func (r *MemorySlotRepository) UpdateSlot(_ context.Context, slot *domain.ParkingSlot) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, ok := r.slots[slot.ID]; !ok {
		return ErrSlotNotFound
	}

	copy := *slot
	r.slots[slot.ID] = &copy
	return nil
}

func (r *MemorySlotRepository) ResetAllSlots(_ context.Context) (int, int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	resetCount := 0
	unlockedCount := 0
	now := time.Now().UTC()

	for _, s := range r.slots {
		resetCount++
		if s.StateLocked {
			unlockedCount++
		}
		s.Status = domain.SlotStatusAvailable
		s.IsOccupied = false
		s.Confidence = 0.00
		s.StateLocked = false
		s.Notes = ""
		s.UpdatedAt = now
	}

	return resetCount, unlockedCount, nil
}
