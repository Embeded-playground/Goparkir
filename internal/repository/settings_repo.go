package repository

import (
	"context"
)

// SettingsRepository defines storage operations for system configuration keys.
type SettingsRepository interface {
	GetSetting(ctx context.Context, key string) (string, error)
	SetSetting(ctx context.Context, key string, value string) error
	GetAllSettings(ctx context.Context) (map[string]string, error)
}
