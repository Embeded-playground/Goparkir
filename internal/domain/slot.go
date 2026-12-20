package domain

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"time"
)

// SlotStatus represents the operational state of a parking bay.
type SlotStatus string

const (
	SlotStatusAvailable   SlotStatus = "available"
	SlotStatusOccupied    SlotStatus = "occupied"
	SlotStatusReserved    SlotStatus = "reserved"
	SlotStatusMaintenance SlotStatus = "maintenance"
)

// Point represents a 2D coordinate [X, Y].
type Point [2]int

// Polygon represents 4-point quadrilateral coordinates in image space.
type Polygon [][2]int

// Value implements driver.Valuer for PostgreSQL jsonb / SQLite text.
func (p Polygon) Value() (driver.Value, error) {
	if len(p) == 0 {
		return "[]", nil
	}
	return json.Marshal(p)
}

// Scan implements sql.Scanner for PostgreSQL jsonb / SQLite text.
func (p *Polygon) Scan(value any) error {
	if value == nil {
		*p = Polygon{}
		return nil
	}
	var bytes []byte
	switch v := value.(type) {
	case []byte:
		bytes = v
	case string:
		bytes = []byte(v)
	default:
		return fmt.Errorf("unsupported type for Polygon: %T", value)
	}
	return json.Unmarshal(bytes, p)
}

// ParkingSlot represents one of the 15 campus parking spaces.
type ParkingSlot struct {
	ID             string     `json:"id" gorm:"primaryKey;type:varchar(32)"`
	CameraID       string     `json:"camera_id" gorm:"type:varchar(32);index;not null;default:'cam01'"`
	Name           string     `json:"name" gorm:"type:varchar(64);not null"`
	Sector         string     `json:"sector" gorm:"type:varchar(64);not null"`
	Status         SlotStatus `json:"status" gorm:"type:varchar(32);index;not null;default:'available'"`
	IsOccupied     bool       `json:"is_occupied" gorm:"not null;default:false"`
	Confidence     float64    `json:"confidence" gorm:"type:numeric(4,2);default:0.00"`
	GroundPoint    string     `json:"ground_point" gorm:"type:varchar(64);default:'[0, 0]'"`
	Polygon        Polygon    `json:"polygon" gorm:"type:jsonb"`
	StateLocked    bool       `json:"state_locked" gorm:"not null;default:false"`
	Notes          string     `json:"notes" gorm:"type:text;default:''"`
	DistanceWeight int        `json:"distance_weight" gorm:"not null;default:1"`
	UpdatedAt      time.Time  `json:"updated_at" gorm:"type:timestamptz;not null;default:CURRENT_TIMESTAMP"`
}
