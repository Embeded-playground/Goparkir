package memory

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/Embeded-playground/Goparkir/internal/domain"
)

var (
	ErrSettingNotFound = errors.New("setting not found")
)

// MemorySettingsRepository provides an in-memory thread-safe implementation of SettingsRepository.
type MemorySettingsRepository struct {
	mu       sync.RWMutex
	settings map[string]*domain.SystemSetting
}

// NewMemorySettingsRepository creates a new in-memory settings repository.
func NewMemorySettingsRepository() *MemorySettingsRepository {
	return &MemorySettingsRepository{
		settings: make(map[string]*domain.SystemSetting),
	}
}

func (r *MemorySettingsRepository) GetSetting(_ context.Context, key string) (string, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	s, ok := r.settings[key]
	if !ok {
		return "", ErrSettingNotFound
	}
	return s.Value, nil
}

func (r *MemorySettingsRepository) SetSetting(_ context.Context, key string, value string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.settings[key] = &domain.SystemSetting{
		Key:       key,
		Value:     value,
		UpdatedAt: time.Now().UTC(),
	}
	return nil
}

func (r *MemorySettingsRepository) GetAllSettings(_ context.Context) (map[string]string, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	result := make(map[string]string, len(r.settings))
	for k, v := range r.settings {
		result[k] = v.Value
	}
	return result, nil
}
