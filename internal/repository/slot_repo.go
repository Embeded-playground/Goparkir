package repository

import (
	"context"

	"github.com/Embeded-playground/Goparkir/internal/domain"
)

// SlotRepository defines the persistence contract for parking bays.
type SlotRepository interface {
	GetAllSlots(ctx context.Context, cameraID string) ([]*domain.ParkingSlot, error)
	GetSlotByID(ctx context.Context, id string) (*domain.ParkingSlot, error)
	CreateSlot(ctx context.Context, slot *domain.ParkingSlot) error
	UpdateSlot(ctx context.Context, slot *domain.ParkingSlot) error
	DeleteSlot(ctx context.Context, id string) error
	ResetAllSlots(ctx context.Context, cameraID string) (int, int, error)
}
