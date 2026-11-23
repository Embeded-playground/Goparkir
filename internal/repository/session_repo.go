package repository

import (
	"context"
	"time"

	"github.com/Embeded-playground/Goparkir/internal/domain"
)

// SessionRepository defines the persistence contract for vehicle parking sessions.
type SessionRepository interface {
	Create(ctx context.Context, session *domain.ParkingSession) error
	GetActiveSessionBySlot(ctx context.Context, slotID string) (*domain.ParkingSession, error)
	CloseSession(ctx context.Context, sessionID int64, exitedAt time.Time, durationMinutes int) error
	ListRecent(ctx context.Context, limit int) ([]*domain.ParkingSession, error)
	GetSessionsInRange(ctx context.Context, start, end time.Time) ([]*domain.ParkingSession, error)
	GetCompletedSessions(ctx context.Context) ([]*domain.ParkingSession, error)
}
