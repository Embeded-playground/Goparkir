package config

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

// Config holds runtime configuration values loaded strictly from environment or .env file.
type Config struct {
	Port           string
	DBDSN          string
	JWTSecret      string
	WebhookSecret  string
	CarVisionURL   string
	AllowedOrigins string
}

// Load reads configuration from the environment and optional .env file.
// Returns an error if any required variable is missing to ensure zero hardcoded values.
func Load() (*Config, error) {
	loadDotEnv(".env")

	cfg := &Config{
		Port:           getEnv("PORT"),
		DBDSN:          getEnv("DB_DSN"),
		JWTSecret:      getEnv("JWT_SECRET"),
		WebhookSecret:  getEnv("WEBHOOK_SECRET"),
		CarVisionURL:   getEnv("CARVISION_URL"),
		AllowedOrigins: getEnv("ALLOWED_ORIGINS"),
	}

	if cfg.Port == "" {
		return nil, fmt.Errorf("missing required environment variable: PORT")
	}
	if cfg.DBDSN == "" {
		return nil, fmt.Errorf("missing required environment variable: DB_DSN")
	}
	if cfg.JWTSecret == "" {
		return nil, fmt.Errorf("missing required environment variable: JWT_SECRET")
	}
	if cfg.WebhookSecret == "" {
		return nil, fmt.Errorf("missing required environment variable: WEBHOOK_SECRET")
	}
	if cfg.CarVisionURL == "" {
		return nil, fmt.Errorf("missing required environment variable: CARVISION_URL")
	}
	if cfg.AllowedOrigins == "" {
		return nil, fmt.Errorf("missing required environment variable: ALLOWED_ORIGINS")
	}

	return cfg, nil
}

func getEnv(key string) string {
	if val, ok := os.LookupEnv(key); ok {
		return strings.TrimSpace(val)
	}
	return ""
}

// loadDotEnv parses key=value pairs from a file into process environment if not already set.
func loadDotEnv(filepath string) {
	file, err := os.Open(filepath)
	if err != nil {
		return
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.TrimSpace(parts[0])
		val := strings.TrimSpace(parts[1])
		val = strings.Trim(val, `"'`)

		if _, exists := os.LookupEnv(key); !exists {
			os.Setenv(key, val)
		}
	}
}
