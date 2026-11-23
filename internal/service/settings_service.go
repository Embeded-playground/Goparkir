package service

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/Embeded-playground/Goparkir/internal/domain"
	"github.com/Embeded-playground/Goparkir/internal/repository"
)

// SettingsService manages system integration parameters with fallback defaults.
type SettingsService struct {
	repo              repository.SettingsRepository
	defaultCarVision  string
	defaultBackendURL string
	hasWebhookSecret  bool
}

// NewSettingsService initializes a new SettingsService instance.
func NewSettingsService(
	repo repository.SettingsRepository,
	defaultCarVision string,
	defaultBackendURL string,
	hasWebhookSecret bool,
) *SettingsService {
	return &SettingsService{
		repo:              repo,
		defaultCarVision:  defaultCarVision,
		defaultBackendURL: defaultBackendURL,
		hasWebhookSecret:  hasWebhookSecret,
	}
}

// GetMicroserviceSettings retrieves current configuration values.
func (s *SettingsService) GetMicroserviceSettings(ctx context.Context) (*domain.MicroserviceSettings, error) {
	stored, err := s.repo.GetAllSettings(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to retrieve microservice settings: %w", err)
	}

	carVision := s.defaultCarVision
	if val, ok := stored["carvision_base_url"]; ok && val != "" {
		carVision = val
	}

	backendURL := s.defaultBackendURL
	if val, ok := stored["go_backend_base_url"]; ok && val != "" {
		backendURL = val
	}

	weights := "yolo26m.pt"
	if val, ok := stored["model_weights"]; ok && val != "" {
		weights = val
	}

	bufferSize := 15
	if val, ok := stored["temporal_buffer_size"]; ok {
		if parsed, err := strconv.Atoi(val); err == nil && parsed > 0 {
			bufferSize = parsed
		}
	}

	confidence := 0.50
	if val, ok := stored["detection_confidence_threshold"]; ok {
		if parsed, err := strconv.ParseFloat(val, 64); err == nil && parsed > 0 {
			confidence = parsed
		}
	}

	return &domain.MicroserviceSettings{
		CarVisionBaseURL:             carVision,
		GoBackendBaseURL:             backendURL,
		ModelWeights:                 weights,
		TemporalBufferSize:           bufferSize,
		DetectionConfidenceThreshold: confidence,
		WebhookSecretSet:             s.hasWebhookSecret,
	}, nil
}

// UpdateMicroserviceSettings validates and saves modified settings parameters.
func (s *SettingsService) UpdateMicroserviceSettings(ctx context.Context, req *domain.UpdateMicroserviceSettingsRequest) (*domain.MicroserviceSettingsResponse, error) {
	if req.CarVisionBaseURL != "" {
		if err := s.repo.SetSetting(ctx, "carvision_base_url", req.CarVisionBaseURL); err != nil {
			return nil, err
		}
	}

	if req.GoBackendBaseURL != "" {
		if err := s.repo.SetSetting(ctx, "go_backend_base_url", req.GoBackendBaseURL); err != nil {
			return nil, err
		}
	}

	if req.ModelWeights != "" {
		if err := s.repo.SetSetting(ctx, "model_weights", req.ModelWeights); err != nil {
			return nil, err
		}
	}

	if req.TemporalBufferSize != nil && *req.TemporalBufferSize > 0 {
		if err := s.repo.SetSetting(ctx, "temporal_buffer_size", strconv.Itoa(*req.TemporalBufferSize)); err != nil {
			return nil, err
		}
	}

	if req.DetectionConfidenceThreshold != nil && *req.DetectionConfidenceThreshold >= 0.0 && *req.DetectionConfidenceThreshold <= 1.0 {
		strVal := fmt.Sprintf("%.2f", *req.DetectionConfidenceThreshold)
		if err := s.repo.SetSetting(ctx, "detection_confidence_threshold", strVal); err != nil {
			return nil, err
		}
	}

	current, err := s.GetMicroserviceSettings(ctx)
	if err != nil {
		return nil, err
	}

	return &domain.MicroserviceSettingsResponse{
		CarVisionBaseURL:             current.CarVisionBaseURL,
		GoBackendBaseURL:             current.GoBackendBaseURL,
		ModelWeights:                 current.ModelWeights,
		TemporalBufferSize:           current.TemporalBufferSize,
		DetectionConfidenceThreshold: current.DetectionConfidenceThreshold,
		UpdatedAt:                    time.Now().UTC(),
	}, nil
}
