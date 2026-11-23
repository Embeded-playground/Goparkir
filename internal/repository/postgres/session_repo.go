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
	ErrSessionNotFound = errors.New("parking session not found")
)

// PostgresSessionRepository implements SessionRepository for PostgreSQL.
type PostgresSessionRepository struct {
	db *gorm.DB
}

// NewPostgresSessionRepository creates a new PostgreSQL session repository.
func NewPostgresSessionRepository(db *gorm.DB) *PostgresSessionRepository {
	return &PostgresSessionRepository{db: db}
}

func (r *PostgresSessionRepository) Create(ctx context.Context, session *domain.ParkingSession) error {
	if err := r.db.WithContext(ctx).Create(session).Error; err != nil {
		return fmt.Errorf("failed to create parking session: %w", err)
	}
	return nil
}

func (r *PostgresSessionRepository) GetActiveSessionBySlot(ctx context.Context, slotID string) (*domain.ParkingSession, error) {
	var session domain.ParkingSession
	err := r.db.WithContext(ctx).
		Where("slot_id = ? AND exited_at IS NULL", slotID).
		Order("entered_at DESC").
		First(&session).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrSessionNotFound
		}
		return nil, fmt.Errorf("failed to find active session: %w", err)
	}
	return &session, nil
}

func (r *PostgresSessionRepository) CloseSession(ctx context.Context, sessionID int64, exitedAt time.Time, durationMinutes int) error {
	res := r.db.WithContext(ctx).Model(&domain.ParkingSession{}).
		Where("id = ?", sessionID).
		Updates(map[string]any{
			"exited_at":        exitedAt,
			"duration_minutes": durationMinutes,
			"status":           domain.SessionStatusDeparted,
		})
	if res.Error != nil {
		return fmt.Errorf("failed to close session: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return ErrSessionNotFound
	}
	return nil
}

func (r *PostgresSessionRepository) ListRecent(ctx context.Context, limit int) ([]*domain.ParkingSession, error) {
	var sessions []*domain.ParkingSession
	q := r.db.WithContext(ctx).Order("entered_at DESC")
	if limit > 0 {
		q = q.Limit(limit)
	}
	if err := q.Find(&sessions).Error; err != nil {
		return nil, fmt.Errorf("failed to list sessions: %w", err)
	}
	return sessions, nil
}

func (r *PostgresSessionRepository) GetSessionsInRange(ctx context.Context, start, end time.Time) ([]*domain.ParkingSession, error) {
	var sessions []*domain.ParkingSession
	err := r.db.WithContext(ctx).
		Where("entered_at >= ? AND entered_at <= ?", start, end).
		Order("entered_at ASC").
		Find(&sessions).Error
	if err != nil {
		return nil, fmt.Errorf("failed to query sessions in range: %w", err)
	}
	return sessions, nil
}

func (r *PostgresSessionRepository) GetCompletedSessions(ctx context.Context) ([]*domain.ParkingSession, error) {
	var sessions []*domain.ParkingSession
	err := r.db.WithContext(ctx).
		Where("exited_at IS NOT NULL AND duration_minutes > 0").
		Order("exited_at DESC").
		Find(&sessions).Error
	if err != nil {
		return nil, fmt.Errorf("failed to query completed sessions: %w", err)
	}
	return sessions, nil
}
