package domain

import (
	"time"
)

// SystemSetting represents a persistent key-value configuration pair.
type SystemSetting struct {
	Key       string    `json:"key" gorm:"primaryKey;type:varchar(128)"`
	Value     string    `json:"value" gorm:"type:text;not null"`
	UpdatedAt time.Time `json:"updated_at" gorm:"type:timestamptz;not null;default:CURRENT_TIMESTAMP"`
}

// MicroserviceSettings represents active integration settings with Python CarVision.
type MicroserviceSettings struct {
	CarVisionBaseURL             string  `json:"carvision_base_url"`
	GoBackendBaseURL             string  `json:"go_backend_base_url"`
	ModelWeights                 string  `json:"model_weights"`
	TemporalBufferSize           int     `json:"temporal_buffer_size"`
	DetectionConfidenceThreshold float64 `json:"detection_confidence_threshold"`
	WebhookSecretSet             bool    `json:"webhook_secret_set"`
}

// UpdateMicroserviceSettingsRequest encapsulates payload for updating integration parameters.
type UpdateMicroserviceSettingsRequest struct {
	CarVisionBaseURL             string   `json:"carvision_base_url"`
	GoBackendBaseURL             string   `json:"go_backend_base_url"`
	ModelWeights                 string   `json:"model_weights"`
	TemporalBufferSize           *int     `json:"temporal_buffer_size"`
	DetectionConfidenceThreshold *float64 `json:"detection_confidence_threshold"`
}

// MicroserviceSettingsResponse formats updated microservice configuration data.
type MicroserviceSettingsResponse struct {
	CarVisionBaseURL             string    `json:"carvision_base_url"`
	GoBackendBaseURL             string    `json:"go_backend_base_url"`
	ModelWeights                 string    `json:"model_weights"`
	TemporalBufferSize           int       `json:"temporal_buffer_size"`
	DetectionConfidenceThreshold float64   `json:"detection_confidence_threshold"`
	UpdatedAt                    time.Time `json:"updated_at"`
}
