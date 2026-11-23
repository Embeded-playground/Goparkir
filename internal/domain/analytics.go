package domain

import (
	"time"
)

// TelemetryLog captures historical parking area occupancy snapshots.
type TelemetryLog struct {
	ID             int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	RecordedAt     time.Time `json:"recorded_at" gorm:"type:timestamptz;index;not null;default:CURRENT_TIMESTAMP"`
	Location       string    `json:"location" gorm:"type:varchar(128);not null"`
	OccupancyLabel string    `json:"occupancy_label" gorm:"type:varchar(32);not null"`
	Status         string    `json:"status" gorm:"type:varchar(32);not null"`
	Recommendation string    `json:"recommendation" gorm:"type:text;not null"`
	CreatedAt      time.Time `json:"created_at" gorm:"type:timestamptz;not null;default:CURRENT_TIMESTAMP"`
}

// AnalyticsSummary represents high-level metrics for dashboard KPI cards.
type AnalyticsSummary struct {
	Period                   string  `json:"period"`
	TotalVehiclesServed      int     `json:"total_vehicles_served"`
	PeakOccupancyRatePercent float64 `json:"peak_occupancy_rate_percent"`
	PeakHour                 string  `json:"peak_hour"`
	AverageDurationMinutes   int     `json:"average_duration_minutes"`
	TurnoverRatio            float64 `json:"turnover_ratio"`
	CurrentOccupancyPercent  float64 `json:"current_occupancy_percent"`
}

// HourlyTrafficRecord aggregates vehicle inflows, outflows, and peak status per hour.
type HourlyTrafficRecord struct {
	Hour            string `json:"hour"`
	CapacityPercent int    `json:"capacity_percent"`
	VehiclesCount   int    `json:"vehicles_count"`
	Inflow          int    `json:"inflow"`
	Outflow         int    `json:"outflow"`
	NetFlow         int    `json:"net_flow"`
	IsPeak          bool   `json:"is_peak"`
}

// DurationBucket represents a parking duration histogram interval.
type DurationBucket struct {
	Label      string  `json:"label"`
	Percentage float64 `json:"percentage"`
	Count      int     `json:"count"`
}

// DurationDistribution aggregates parking session length distribution.
type DurationDistribution struct {
	Buckets                []DurationBucket `json:"buckets"`
	AverageWaitTimeSeconds float64          `json:"average_wait_time_seconds"`
}

// TelemetryLogResponse formats a telemetry log entry for the API response.
type TelemetryLogResponse struct {
	ID             int64  `json:"id"`
	Time           string `json:"time"`
	Location       string `json:"location"`
	OccupancyRate  string `json:"occupancy_rate"`
	Status         string `json:"status"`
	Recommendation string `json:"recommendation"`
	RecordedAt     string `json:"recorded_at"`
}
