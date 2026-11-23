package tests

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/Embeded-playground/Goparkir/internal/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDomainUserJSON(t *testing.T) {
	now := time.Now().UTC()
	u := domain.User{
		ID:             "u-01",
		Name:           "pavelc4",
		Email:          "admin@goparkir.ac.id",
		PasswordHash:   "hashed-bcrypt-value",
		Role:           domain.RoleSuperAdmin,
		Status:         domain.UserStatusActive,
		AvatarInitials: "p4",
		CreatedAt:      now,
		UpdatedAt:      now,
	}

	data, err := json.Marshal(u)
	require.NoError(t, err)

	// PasswordHash must never be exposed in JSON
	assert.NotContains(t, string(data), "hashed-bcrypt-value")
	assert.NotContains(t, string(data), "password_hash")
	assert.Contains(t, string(data), "admin@goparkir.ac.id")
	assert.Contains(t, string(data), "Super Administrator")
}

func TestDomainPolygonSerialization(t *testing.T) {
	poly := domain.Polygon{
		{100, 200},
		{300, 200},
		{300, 400},
		{100, 400},
	}

	val, err := poly.Value()
	require.NoError(t, err)

	var restored domain.Polygon
	err = restored.Scan(val)
	require.NoError(t, err)
	assert.Equal(t, poly, restored)
}

func TestDomainSlotJSON(t *testing.T) {
	slot := domain.ParkingSlot{
		ID:             "Slot_1",
		Name:           "Slot 01",
		Sector:         "Baris Depan",
		Status:         domain.SlotStatusAvailable,
		IsOccupied:     false,
		Confidence:     0.95,
		GroundPoint:    "[642, 810]",
		Polygon:        domain.Polygon{{10, 20}, {30, 40}},
		StateLocked:    false,
		Notes:          "Prime bay",
		DistanceWeight: 1,
		UpdatedAt:      time.Now().UTC(),
	}

	data, err := json.Marshal(slot)
	require.NoError(t, err)

	var unmarshaled domain.ParkingSlot
	err = json.Unmarshal(data, &unmarshaled)
	require.NoError(t, err)

	assert.Equal(t, slot.ID, unmarshaled.ID)
	assert.Equal(t, slot.Sector, unmarshaled.Sector)
	assert.Equal(t, slot.Confidence, unmarshaled.Confidence)
	assert.Equal(t, slot.Polygon, unmarshaled.Polygon)
}
