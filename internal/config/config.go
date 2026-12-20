package config

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type CameraConfig struct {
	ID     string
	Label  string
	Source string
}

// Config holds runtime configuration values loaded strictly from environment or .env file.
type Config struct {
	Port                string
	DBDSN               string
	JWTSecret           string
	WebhookSecret       string
	CarVisionURL        string
	CarVisionAPIKey     string
	AllowedOrigins      string
	EnableVideoWorker   bool
	VideoMode           string // "demo" (loop file) | "production" (real stream)
	VideoSourcePath     string
	FrameIntervalMs     int
	InferenceIntervalMs int
	WorkerApplyResult   bool
	Cameras             []CameraConfig
}

// Load reads configuration from the environment and optional .env file.
// Existing OS env vars take precedence (single source of truth: root .env via dev.sh).
// When run directly from services/gateway, falls back to ../../.env then ../.env.
func Load() (*Config, error) {
	loadDotEnv(".env")
	loadDotEnv(filepath.Join("..", "..", ".env"))
	loadDotEnv(filepath.Join("..", ".env"))

	cfg := &Config{
		Port:                getEnv("PORT"),
		DBDSN:               getEnv("DB_DSN"),
		JWTSecret:           getEnv("JWT_SECRET"),
		WebhookSecret:       getEnv("WEBHOOK_SECRET"),
		CarVisionURL:        getEnv("CARVISION_URL"),
		CarVisionAPIKey:     getEnv("CARVISION_API_KEY"),
		AllowedOrigins:      getEnv("ALLOWED_ORIGINS"),
		EnableVideoWorker:   getEnvBool("ENABLE_VIDEO_WORKER", false),
		VideoMode:           strings.ToLower(strings.TrimSpace(getEnv("VIDEO_MODE"))),
		VideoSourcePath:     getEnv("VIDEO_SOURCE_PATH"),
		FrameIntervalMs:     getEnvInt("FRAME_INTERVAL_MS", 333),
		InferenceIntervalMs: getEnvInt("INFERENCE_INTERVAL_MS", 0),
		WorkerApplyResult:   getEnvBool("WORKER_APPLY_RESULT", true),
	}
	// WORKER_INTERVAL_MS overrides inference interval (low-spec friendly; default 1000ms).
	if v := getEnvInt("WORKER_INTERVAL_MS", 0); v > 0 {
		cfg.InferenceIntervalMs = v
	}
	if cfg.CarVisionAPIKey == "" {
		cfg.CarVisionAPIKey = cfg.WebhookSecret
	}
	if cfg.FrameIntervalMs <= 0 {
		cfg.FrameIntervalMs = 333
	}
	if cfg.InferenceIntervalMs <= 0 {
		cfg.InferenceIntervalMs = cfg.FrameIntervalMs
	}
	if cfg.InferenceIntervalMs <= 0 {
		cfg.InferenceIntervalMs = 1000
	}
	// keep a small floor to avoid busy-loop misconfig
	if cfg.InferenceIntervalMs < 200 { cfg.InferenceIntervalMs = 200 }
	// keep a small floor to avoid busy-loop misconfig
	if cfg.InferenceIntervalMs < 200 { cfg.InferenceIntervalMs = 200 }
	switch cfg.VideoMode {
	case "demo", "production":
	default:
		cfg.VideoMode = "demo"
	}
	cfg.Cameras = resolveCameras(cfg.VideoMode, cfg.VideoSourcePath)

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



func resolveCameras(mode, fallback string) []CameraConfig {
	defs := []struct{ id, label, env, demo string }{
		{"cam01", "Cam 01", "CAM01_SOURCE", "./dummy_vid/vid1.mp4"},
		{"cam02", "Cam 02", "CAM02_SOURCE", "./dummy_vid/vid2.mp4"},
		{"cam03", "Cam 03", "CAM03_SOURCE", "./dummy_vid/vid3.mp4"},
	}
	out := make([]CameraConfig, 0, 3)
	for i, d := range defs {
		src := strings.TrimSpace(getEnv(d.env))
		if src == "" {
			if mode == "production" {
				// production: only configured cams; fallback single-cam uses legacy source
				if i == 0 { src = strings.TrimSpace(fallback) }
			} else {
				if i == 0 && strings.TrimSpace(fallback) != "" { src = strings.TrimSpace(fallback) } else { src = d.demo }
			}
		}
		// demo safety: if legacy/local path missing but default demo file exists, use demo file
		if mode != "production" && src != "" && !fileExists(src) && fileExists(d.demo) {
			src = d.demo
		}
		if src != "" {
			out = append(out, CameraConfig{ID: d.id, Label: d.label, Source: src})
		}
	}
	if len(out) == 0 && strings.TrimSpace(fallback) != "" {
		out = append(out, CameraConfig{ID:"cam01", Label:"Cam 01", Source: strings.TrimSpace(fallback)})
	}
	return out
}

func fileExists(path string) bool {
	if path == "" { return false }
	if _, err := os.Stat(path); err == nil { return true }
	// try common run dirs (services/gateway or repo root)
	for _, base := range []string{filepath.Join("..", ".."), filepath.Join(".."), "."} {
		if _, err := os.Stat(filepath.Clean(filepath.Join(base, path))); err == nil { return true }
	}
	return false
}
func getEnv(key string) string {
	if val, ok := os.LookupEnv(key); ok {
		return strings.TrimSpace(val)
	}
	return ""
}

func getEnvBool(key string, fallback bool) bool {
	val := strings.TrimSpace(strings.ToLower(getEnv(key)))
	if val == "" {
		return fallback
	}
	return val == "1" || val == "true" || val == "yes" || val == "on"
}

func getEnvInt(key string, fallback int) int {
	val := strings.TrimSpace(getEnv(key))
	if val == "" {
		return fallback
	}
	var n int
	_, err := fmt.Sscanf(val, "%d", &n)
	if err != nil {
		return fallback
	}
	return n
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
