package postgres

import (
	"context"
	"fmt"

	"github.com/Embeded-playground/Goparkir/internal/domain"
	"gorm.io/gorm"
)

// PostgresAnalyticsRepository implements AnalyticsRepository for PostgreSQL.
type PostgresAnalyticsRepository struct {
	db *gorm.DB
}

// NewPostgresAnalyticsRepository creates a new PostgreSQL analytics repository.
func NewPostgresAnalyticsRepository(db *gorm.DB) *PostgresAnalyticsRepository {
	return &PostgresAnalyticsRepository{db: db}
}

func (r *PostgresAnalyticsRepository) CreateTelemetryLog(ctx context.Context, log *domain.TelemetryLog) error {
	if err := r.db.WithContext(ctx).Create(log).Error; err != nil {
		return fmt.Errorf("failed to insert telemetry log: %w", err)
	}
	return nil
}

func (r *PostgresAnalyticsRepository) GetTelemetryLogs(ctx context.Context, offset, limit int) ([]*domain.TelemetryLog, int, error) {
	var total int64
	if err := r.db.WithContext(ctx).Model(&domain.TelemetryLog{}).Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("failed to count telemetry logs: %w", err)
	}

	var logs []*domain.TelemetryLog
	err := r.db.WithContext(ctx).
		Order("recorded_at DESC").
		Offset(offset).
		Limit(limit).
		Find(&logs).Error
	if err != nil {
		return nil, 0, fmt.Errorf("failed to query telemetry logs: %w", err)
	}

	return logs, int(total), nil
}
