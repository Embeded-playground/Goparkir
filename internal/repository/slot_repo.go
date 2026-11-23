package repository

import (
	"context"

	"github.com/Embeded-playground/Goparkir/internal/domain"
)

// SlotRepository defines the persistence contract for parking bays.
type SlotRepository interface {
	GetAllSlots(ctx context.Context) ([]*domain.ParkingSlot, error)
	GetSlotByID(ctx context.Context, id string) (*domain.ParkingSlot, error)
	UpdateSlot(ctx context.Context, slot *domain.ParkingSlot) error
	ResetAllSlots(ctx context.Context) (int, int, error)
}
