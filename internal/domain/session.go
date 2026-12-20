package domain

import (
	"time"
)

// SessionStatus represents the progression of a vehicle's parking stay.
type SessionStatus string

const (
	SessionStatusEntered  SessionStatus = "Entered"
	SessionStatusParked   SessionStatus = "Parked"
	SessionStatusDeparted SessionStatus = "Departed"
)

// ParkingSession represents an individual parking duration record.
type ParkingSession struct {
	ID              int64         `json:"id" gorm:"primaryKey;autoIncrement"`
	SlotID          *string       `json:"slot_id,omitempty" gorm:"type:varchar(32);index"`
	VehiclePlate    string        `json:"vehicle_plate" gorm:"type:varchar(32);default:''"`
	Sector          string        `json:"sector" gorm:"type:varchar(64);not null"`
	EnteredAt       time.Time     `json:"entered_at" gorm:"type:timestamptz;not null;default:CURRENT_TIMESTAMP"`
	ExitedAt        *time.Time    `json:"exited_at" gorm:"type:timestamptz"`
	DurationMinutes int           `json:"duration_minutes" gorm:"default:0"`
	Status          SessionStatus `json:"status" gorm:"type:varchar(32);not null;default:'Entered'"`
}
