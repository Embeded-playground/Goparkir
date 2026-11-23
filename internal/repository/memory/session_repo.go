package memory

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/Embeded-playground/Goparkir/internal/domain"
)

var (
	ErrSessionNotFound = errors.New("parking session not found")
)

// MemorySessionRepository provides an in-memory thread-safe implementation of SessionRepository.
type MemorySessionRepository struct {
	mu       sync.RWMutex
	sessions map[int64]*domain.ParkingSession
	nextID   int64
}

// NewMemorySessionRepository creates a new in-memory session repository.
func NewMemorySessionRepository() *MemorySessionRepository {
	return &MemorySessionRepository{
		sessions: make(map[int64]*domain.ParkingSession),
		nextID:   1,
	}
}

func (r *MemorySessionRepository) Create(_ context.Context, session *domain.ParkingSession) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	session.ID = r.nextID
	r.nextID++

	copy := *session
	r.sessions[session.ID] = &copy
	return nil
}

func (r *MemorySessionRepository) GetActiveSessionBySlot(_ context.Context, slotID string) (*domain.ParkingSession, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	for _, s := range r.sessions {
		if s.SlotID == slotID && s.ExitedAt == nil {
			copy := *s
			return &copy, nil
		}
	}
	return nil, ErrSessionNotFound
}

func (r *MemorySessionRepository) CloseSession(_ context.Context, sessionID int64, exitedAt time.Time, durationMinutes int) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	s, ok := r.sessions[sessionID]
	if !ok {
		return ErrSessionNotFound
	}

	s.ExitedAt = &exitedAt
	s.DurationMinutes = durationMinutes
	s.Status = domain.SessionStatusDeparted
	return nil
}

func (r *MemorySessionRepository) ListRecent(_ context.Context, limit int) ([]*domain.ParkingSession, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	result := make([]*domain.ParkingSession, 0, len(r.sessions))
	for _, s := range r.sessions {
		copy := *s
		result = append(result, &copy)
	}

	if limit > 0 && len(result) > limit {
		result = result[len(result)-limit:]
	}
	return result, nil
}
