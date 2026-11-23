package handler

import (
	"net/http"

	"github.com/Embeded-playground/Goparkir/internal/service"
	"github.com/go-chi/chi/v5"
)

// GuidanceHandler serves unauthenticated public guidance and landing page slot summaries.
type GuidanceHandler struct {
	guidanceService *service.GuidanceService
}

// NewGuidanceHandler creates a new GuidanceHandler instance.
func NewGuidanceHandler(guidanceService *service.GuidanceService) *GuidanceHandler {
	return &GuidanceHandler{guidanceService: guidanceService}
}

// RegisterRoutes registers public driver guidance endpoints onto the router.
func (h *GuidanceHandler) RegisterRoutes(r chi.Router) {
	r.Get("/public/guidance", h.GetGuidance)
	r.Get("/public/slots", h.GetPublicSlots)
}

func (h *GuidanceHandler) GetGuidance(w http.ResponseWriter, r *http.Request) {
	result, err := h.guidanceService.GetPublicGuidance(r.Context())
	if err != nil {
		WriteError(w, r, http.StatusInternalServerError, "Failed to calculate driver guidance", "GUIDANCE_ERROR", err.Error(), nil)
		return
	}

	WriteSuccess(w, r, http.StatusOK, "Driver guidance recommendation calculated", result, nil)
}

func (h *GuidanceHandler) GetPublicSlots(w http.ResponseWriter, r *http.Request) {
	cards, err := h.guidanceService.GetPublicSlotCards(r.Context())
	if err != nil {
		WriteError(w, r, http.StatusInternalServerError, "Failed to load interactive slot cards", "SLOTS_ERROR", err.Error(), nil)
		return
	}

	WriteSuccess(w, r, http.StatusOK, "Homepage interactive slot cards loaded", &cards, nil)
}
