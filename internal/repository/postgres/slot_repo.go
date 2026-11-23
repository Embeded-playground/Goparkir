package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Embeded-playground/Goparkir/internal/domain"
	"gorm.io/gorm"
)

var (
	ErrSlotNotFound = errors.New("parking slot not found")
)

// PostgresSlotRepository implements SlotRepository with PostgreSQL.
type PostgresSlotRepository struct {
	db *gorm.DB
}

// NewPostgresSlotRepository creates a new PostgreSQL slot repository.
func NewPostgresSlotRepository(db *gorm.DB) *PostgresSlotRepository {
	return &PostgresSlotRepository{db: db}
}

func (r *PostgresSlotRepository) GetAllSlots(ctx context.Context) ([]*domain.ParkingSlot, error) {
	var slots []*domain.ParkingSlot
	if err := r.db.WithContext(ctx).Order("id ASC").Find(&slots).Error; err != nil {
		return nil, fmt.Errorf("failed to get all slots: %w", err)
	}
	return slots, nil
}

func (r *PostgresSlotRepository) GetSlotByID(ctx context.Context, id string) (*domain.ParkingSlot, error) {
	var slot domain.ParkingSlot
	if err := r.db.WithContext(ctx).First(&slot, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrSlotNotFound
		}
		return nil, fmt.Errorf("failed to get slot by id: %w", err)
	}
	return &slot, nil
}

func (r *PostgresSlotRepository) UpdateSlot(ctx context.Context, slot *domain.ParkingSlot) error {
	res := r.db.WithContext(ctx).Save(slot)
	if res.Error != nil {
		return fmt.Errorf("failed to update slot: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return ErrSlotNotFound
	}
	return nil
}

func (r *PostgresSlotRepository) ResetAllSlots(ctx context.Context) (int, int, error) {
	var lockedCount int64
	_ = r.db.WithContext(ctx).Model(&domain.ParkingSlot{}).Where("state_locked = ?", true).Count(&lockedCount)

	now := time.Now().UTC()
	res := r.db.WithContext(ctx).Model(&domain.ParkingSlot{}).
		Where("1 = 1").
		Updates(map[string]any{
			"status":       domain.SlotStatusAvailable,
			"is_occupied":  false,
			"confidence":   0.00,
			"state_locked": false,
			"notes":        "",
			"updated_at":   now,
		})

	if res.Error != nil {
		return 0, 0, fmt.Errorf("failed to reset slots: %w", res.Error)
	}

	return int(res.RowsAffected), int(lockedCount), nil
}
