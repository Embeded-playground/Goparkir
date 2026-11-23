package handler

import (
	"encoding/json"
	"net/http"

	"github.com/Embeded-playground/Goparkir/internal/middleware"
	"github.com/Embeded-playground/Goparkir/internal/service"
	"github.com/go-chi/chi/v5"
)

// WebhookHandler receives and processes telemetries pushed by the CarVision microservice.
type WebhookHandler struct {
	webhookService *service.WebhookService
	webhookSecret  string
}

// NewWebhookHandler creates a new WebhookHandler instance.
func NewWebhookHandler(webhookService *service.WebhookService, webhookSecret string) *WebhookHandler {
	return &WebhookHandler{
		webhookService: webhookService,
		webhookSecret:  webhookSecret,
	}
}

// RegisterRoutes registers the webhook ingestion endpoint protected by HMAC-SHA256 validation.
func (h *WebhookHandler) RegisterRoutes(r chi.Router) {
	r.Group(func(wr chi.Router) {
		wr.Use(middleware.ValidateHMAC(h.webhookSecret, WriteSimpleError))
		wr.Post("/webhooks/carvision", h.HandleCarVisionWebhook)
	})
}

func (h *WebhookHandler) HandleCarVisionWebhook(w http.ResponseWriter, r *http.Request) {
	var payload service.CarVisionWebhookPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		WriteError(w, r, http.StatusBadRequest, "Invalid webhook payload JSON", "INVALID_JSON_PAYLOAD", err.Error(), nil)
		return
	}

	result, err := h.webhookService.IngestTelemetry(r.Context(), &payload)
	if err != nil {
		WriteError(w, r, http.StatusInternalServerError, "Failed to ingest telemetry event", "WEBHOOK_INGEST_ERROR", err.Error(), nil)
		return
	}

	WriteSuccess(w, r, http.StatusOK, "CarVision telemetry event processed and synchronized", result, nil)
}
