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

func (r *PostgresSlotRepository) GetAllSlots(ctx context.Context, cameraID string) ([]*domain.ParkingSlot, error) {
	var slots []*domain.ParkingSlot
	q := r.db.WithContext(ctx)
	if cameraID != "" && cameraID != "all" {
		q = q.Where("camera_id = ?", cameraID)
	}
	// Natural numeric order: Slot_1, Slot_2, ..., Slot_15 (not Slot_1, Slot_10, Slot_11)
	if err := q.Order("COALESCE(NULLIF(regexp_replace(id, '[^0-9]', '', 'g'), ''), '0')::int ASC").
		Order("id ASC").
		Find(&slots).Error; err != nil {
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

func (r *PostgresSlotRepository) CreateSlot(ctx context.Context, slot *domain.ParkingSlot) error {
	if err := r.db.WithContext(ctx).Create(slot).Error; err != nil {
		return fmt.Errorf("failed to create slot: %w", err)
	}
	return nil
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

func (r *PostgresSlotRepository) DeleteSlot(ctx context.Context, id string) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// detach sessions to satisfy FK parking_sessions_slot_id_fkey
		if err := tx.Exec("UPDATE parking_sessions SET slot_id = NULL WHERE slot_id = ?", id).Error; err != nil {
			return fmt.Errorf("failed to detach sessions for slot %s: %w", id, err)
		}
		res := tx.Delete(&domain.ParkingSlot{}, "id = ?", id)
		if res.Error != nil {
			return fmt.Errorf("failed to delete slot: %w", res.Error)
		}
		if res.RowsAffected == 0 {
			return ErrSlotNotFound
		}
		return nil
	})
}

func (r *PostgresSlotRepository) ResetAllSlots(ctx context.Context, cameraID string) (int, int, error) {
	q := r.db.WithContext(ctx).Model(&domain.ParkingSlot{})
	if cameraID != "" && cameraID != "all" {
		q = q.Where("camera_id = ?", cameraID)
	} else {
		q = q.Where("1 = 1")
	}
	var lockedCount int64
	_ = q.Session(&gorm.Session{}).Where("state_locked = ?", true).Count(&lockedCount)

	now := time.Now().UTC()
	res := q.Updates(map[string]any{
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
