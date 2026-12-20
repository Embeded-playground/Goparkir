package tests

import (
	"testing"

	"github.com/Embeded-playground/Goparkir/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConfigLoadSuccess(t *testing.T) {
	t.Setenv("PORT", "9090")
	t.Setenv("DB_DSN", "postgres://custom:pass@db:5432/custom_db?sslmode=disable")
	t.Setenv("JWT_SECRET", "custom-jwt-secret-at-least-256-bits-long-key")
	t.Setenv("WEBHOOK_SECRET", "custom-webhook-secret-key-signature")
	t.Setenv("CARVISION_URL", "http://vision:8000")
	t.Setenv("ALLOWED_ORIGINS", "http://localhost:3000")

	cfg, err := config.Load()
	require.NoError(t, err)

	assert.Equal(t, "9090", cfg.Port)
	assert.Equal(t, "postgres://custom:pass@db:5432/custom_db?sslmode=disable", cfg.DBDSN)
	assert.Equal(t, "custom-jwt-secret-at-least-256-bits-long-key", cfg.JWTSecret)
	assert.Equal(t, "custom-webhook-secret-key-signature", cfg.WebhookSecret)
	assert.Equal(t, "http://vision:8000", cfg.CarVisionURL)
	assert.Equal(t, "http://localhost:3000", cfg.AllowedOrigins)
	assert.Equal(t, "custom-webhook-secret-key-signature", cfg.CarVisionAPIKey)
	assert.False(t, cfg.EnableVideoWorker)
	assert.Equal(t, 333, cfg.FrameIntervalMs)
}

func TestConfigMissingRequiredVariable(t *testing.T) {
	requiredKeys := []string{"PORT", "DB_DSN", "JWT_SECRET", "WEBHOOK_SECRET", "CARVISION_URL", "ALLOWED_ORIGINS"}

	for _, missingKey := range requiredKeys {
		t.Run("missing_"+missingKey, func(t *testing.T) {
			// Set all variables first
			for _, k := range requiredKeys {
				t.Setenv(k, "dummy-val")
			}
			// Unset the target variable
			t.Setenv(missingKey, "")

			cfg, err := config.Load()
			assert.Error(t, err)
			assert.Nil(t, cfg)
			assert.Contains(t, err.Error(), missingKey)
		})
	}
}
