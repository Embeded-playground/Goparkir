package tests

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// SSOT: schema+seed live in internal/database/seeder.go (no SQL migration files).
func TestSeederSourceOfTruthExists(t *testing.T) {
	b, err := os.ReadFile("../internal/database/seeder.go")
	require.NoError(t, err)
	s := string(b)
	assert.Contains(t, s, "func SeedAll")
	assert.Contains(t, s, "func MigrateSchema")
	assert.Contains(t, s, "admin@goparkir.ac.id")
	assert.Contains(t, s, "Slot_15")
}
