package memory

import (
	"context"
	"sort"
	"sync"

	"github.com/Embeded-playground/Goparkir/internal/domain"
)

// MemoryAnalyticsRepository provides an in-memory thread-safe implementation of AnalyticsRepository.
type MemoryAnalyticsRepository struct {
	mu     sync.RWMutex
	logs   []*domain.TelemetryLog
	nextID int64
}

// NewMemoryAnalyticsRepository creates a new in-memory analytics repository.
func NewMemoryAnalyticsRepository() *MemoryAnalyticsRepository {
	return &MemoryAnalyticsRepository{
		logs:   make([]*domain.TelemetryLog, 0),
		nextID: 1,
	}
}

func (r *MemoryAnalyticsRepository) CreateTelemetryLog(_ context.Context, log *domain.TelemetryLog) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	log.ID = r.nextID
	r.nextID++

	copied := *log
	r.logs = append(r.logs, &copied)
	return nil
}

func (r *MemoryAnalyticsRepository) GetTelemetryLogs(_ context.Context, offset, limit int) ([]*domain.TelemetryLog, int, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	total := len(r.logs)
	if total == 0 {
		return []*domain.TelemetryLog{}, 0, nil
	}

	// Create a copy and sort descending by recorded_at or ID
	all := make([]*domain.TelemetryLog, total)
	copy(all, r.logs)
	sort.Slice(all, func(i, j int) bool {
		return all[i].RecordedAt.After(all[j].RecordedAt)
	})

	if offset >= total {
		return []*domain.TelemetryLog{}, total, nil
	}

	end := offset + limit
	if end > total {
		end = total
	}

	result := make([]*domain.TelemetryLog, end-offset)
	for i, item := range all[offset:end] {
		copied := *item
		result[i] = &copied
	}

	return result, total, nil
}
