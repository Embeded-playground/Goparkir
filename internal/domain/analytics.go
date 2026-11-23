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

// HourlyTrafficRecord aggregates vehicle inflows and outflows for a specific hour.
type HourlyTrafficRecord struct {
	Hour          string  `json:"hour"`
	Inflow        int     `json:"inflow"`
	Outflow       int     `json:"outflow"`
	OccupancyRate float64 `json:"occupancy_rate"`
}

// DurationDistributionBucket aggregates parking session durations into histogram buckets.
type DurationDistributionBucket struct {
	Bucket     string  `json:"bucket"`
	Count      int     `json:"count"`
	Percentage float64 `json:"percentage"`
}
