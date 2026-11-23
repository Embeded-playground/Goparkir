package handler

import (
	"encoding/json"
	"net/http"

	"github.com/Embeded-playground/Goparkir/internal/domain"
	"github.com/Embeded-playground/Goparkir/internal/middleware"
	"github.com/Embeded-playground/Goparkir/internal/service"
	"github.com/go-chi/chi/v5"
)

// SettingsHandler manages endpoints for microservice integration parameters.
type SettingsHandler struct {
	settingsService *service.SettingsService
	authService     *service.AuthService
}

// NewSettingsHandler creates a new SettingsHandler instance.
func NewSettingsHandler(settingsService *service.SettingsService, authService *service.AuthService) *SettingsHandler {
	return &SettingsHandler{
		settingsService: settingsService,
		authService:     authService,
	}
}

// RegisterRoutes registers microservice configuration routes onto the router.
func (h *SettingsHandler) RegisterRoutes(r chi.Router) {
	r.Route("/settings", func(r chi.Router) {
		r.Use(middleware.JWTAuth(h.authService, WriteSimpleError))
		r.Use(middleware.RequireRole(WriteSimpleError, domain.RoleSuperAdmin))

		r.Get("/microservices", h.GetMicroserviceSettings)
		r.Put("/microservices", h.UpdateMicroserviceSettings)
	})
}

// GetMicroserviceSettings retrieves active microservice parameters.
func (h *SettingsHandler) GetMicroserviceSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := h.settingsService.GetMicroserviceSettings(r.Context())
	if err != nil {
		WriteSimpleError(w, r, http.StatusInternalServerError, "Failed to load microservice settings", "SETTINGS_LOAD_ERROR", err.Error())
		return
	}

	WriteSuccess(w, r, http.StatusOK, "Microservice configuration loaded", settings, nil)
}

// UpdateMicroserviceSettings updates microservice parameters.
func (h *SettingsHandler) UpdateMicroserviceSettings(w http.ResponseWriter, r *http.Request) {
	var req domain.UpdateMicroserviceSettingsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteSimpleError(w, r, http.StatusBadRequest, "Invalid request payload", "INVALID_REQUEST_PAYLOAD", err.Error())
		return
	}

	updated, err := h.settingsService.UpdateMicroserviceSettings(r.Context(), &req)
	if err != nil {
		WriteSimpleError(w, r, http.StatusInternalServerError, "Failed to update microservice settings", "SETTINGS_UPDATE_ERROR", err.Error())
		return
	}

	WriteSuccess(w, r, http.StatusOK, "Microservice configuration updated", updated, nil)
}
