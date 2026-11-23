package repository

import (
	"context"

	"github.com/Embeded-playground/Goparkir/internal/domain"
)

// AnalyticsRepository defines persistence methods for operational logs and audit telemetries.
type AnalyticsRepository interface {
	CreateTelemetryLog(ctx context.Context, log *domain.TelemetryLog) error
	GetTelemetryLogs(ctx context.Context, offset, limit int) ([]*domain.TelemetryLog, int, error)
}
