package memory

import (
	"context"
	"errors"
	"sort"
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

	copied := *session
	r.sessions[session.ID] = &copied
	return nil
}

func (r *MemorySessionRepository) GetActiveSessionBySlot(_ context.Context, slotID string) (*domain.ParkingSession, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	for _, s := range r.sessions {
		if s.SlotID != nil && *s.SlotID == slotID && s.ExitedAt == nil {
			copied := *s
			return &copied, nil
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
		copied := *s
		result = append(result, &copied)
	}

	sort.Slice(result, func(i, j int) bool {
		return result[i].EnteredAt.After(result[j].EnteredAt)
	})

	if limit > 0 && len(result) > limit {
		result = result[:limit]
	}
	return result, nil
}

func (r *MemorySessionRepository) GetSessionsInRange(_ context.Context, start, end time.Time) ([]*domain.ParkingSession, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var result []*domain.ParkingSession
	for _, s := range r.sessions {
		if (s.EnteredAt.Equal(start) || s.EnteredAt.After(start)) && (s.EnteredAt.Equal(end) || s.EnteredAt.Before(end)) {
			copied := *s
			result = append(result, &copied)
		}
	}
	return result, nil
}

func (r *MemorySessionRepository) GetCompletedSessions(_ context.Context) ([]*domain.ParkingSession, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var result []*domain.ParkingSession
	for _, s := range r.sessions {
		if s.ExitedAt != nil && s.DurationMinutes > 0 {
			copied := *s
			result = append(result, &copied)
		}
	}
	return result, nil
}
