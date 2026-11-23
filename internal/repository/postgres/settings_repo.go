package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Embeded-playground/Goparkir/internal/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrSettingNotFound = errors.New("setting not found")
)

// PostgresSettingsRepository implements SettingsRepository for PostgreSQL.
type PostgresSettingsRepository struct {
	db *gorm.DB
}

// NewPostgresSettingsRepository creates a new PostgreSQL settings repository.
func NewPostgresSettingsRepository(db *gorm.DB) *PostgresSettingsRepository {
	return &PostgresSettingsRepository{db: db}
}

func (r *PostgresSettingsRepository) GetSetting(ctx context.Context, key string) (string, error) {
	var s domain.SystemSetting
	err := r.db.WithContext(ctx).First(&s, "key = ?", key).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", ErrSettingNotFound
		}
		return "", fmt.Errorf("failed to get setting '%s': %w", key, err)
	}
	return s.Value, nil
}

func (r *PostgresSettingsRepository) SetSetting(ctx context.Context, key string, value string) error {
	now := time.Now().UTC()
	setting := domain.SystemSetting{
		Key:       key,
		Value:     value,
		UpdatedAt: now,
	}

	err := r.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "key"}},
		DoUpdates: clause.AssignmentColumns([]string{"value", "updated_at"}),
	}).Create(&setting).Error

	if err != nil {
		return fmt.Errorf("failed to upsert setting '%s': %w", key, err)
	}
	return nil
}

func (r *PostgresSettingsRepository) GetAllSettings(ctx context.Context) (map[string]string, error) {
	var settings []domain.SystemSetting
	err := r.db.WithContext(ctx).Find(&settings).Error
	if err != nil {
		return nil, fmt.Errorf("failed to load all settings: %w", err)
	}

	result := make(map[string]string, len(settings))
	for _, s := range settings {
		result[s.Key] = s.Value
	}
	return result, nil
}
