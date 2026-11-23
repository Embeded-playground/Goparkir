package tests

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMigrationFilesIntegrity(t *testing.T) {
	migrationsDir := "../migrations"
	files, err := os.ReadDir(migrationsDir)
	require.NoError(t, err)

	upFiles := make(map[string]bool)
	downFiles := make(map[string]bool)

	for _, f := range files {
		name := f.Name()
		if f.IsDir() || strings.HasPrefix(name, ".") {
			continue
		}
		if strings.HasSuffix(name, ".up.sql") {
			prefix := strings.TrimSuffix(name, ".up.sql")
			upFiles[prefix] = true
		} else if strings.HasSuffix(name, ".down.sql") {
			prefix := strings.TrimSuffix(name, ".down.sql")
			downFiles[prefix] = true
		}
	}

	assert.NotEmpty(t, upFiles, "at least one .up.sql migration must exist")
	assert.NotEmpty(t, downFiles, "at least one .down.sql migration must exist")

	// Verify Rule D: Every migration must have both an up and a down script
	for prefix := range upFiles {
		assert.Truef(t, downFiles[prefix], "missing corresponding .down.sql for migration %s", prefix)

		content, err := os.ReadFile(filepath.Join(migrationsDir, prefix+".up.sql"))
		require.NoError(t, err)
		assert.NotEmpty(t, strings.TrimSpace(string(content)), "migration up script %s must not be empty", prefix)
	}

	for prefix := range downFiles {
		assert.Truef(t, upFiles[prefix], "missing corresponding .up.sql for migration %s", prefix)

		content, err := os.ReadFile(filepath.Join(migrationsDir, prefix+".down.sql"))
		require.NoError(t, err)
		assert.NotEmpty(t, strings.TrimSpace(string(content)), "migration down script %s must not be empty", prefix)
	}
}
