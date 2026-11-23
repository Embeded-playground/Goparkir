package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/Embeded-playground/Goparkir/internal/domain"
	"github.com/Embeded-playground/Goparkir/internal/middleware"
	"github.com/Embeded-playground/Goparkir/internal/service"
	"github.com/go-chi/chi/v5"
)

// SlotHandler handles parking slot inspection, overrides, and baseline resets.
type SlotHandler struct {
	slotService *service.SlotService
	authService *service.AuthService
}

// NewSlotHandler creates a new SlotHandler instance.
func NewSlotHandler(slotService *service.SlotService, authService *service.AuthService) *SlotHandler {
	return &SlotHandler{
		slotService: slotService,
		authService: authService,
	}
}

// RegisterRoutes registers clean unversioned slot routes onto the router.
func (h *SlotHandler) RegisterRoutes(r chi.Router) {
	// Query slots
	r.Get("/slots", h.GetAllSlots)

	// Protected routes for operational staff
	r.Group(func(sr chi.Router) {
		sr.Use(middleware.JWTAuth(h.authService, WriteSimpleError))
		sr.Use(middleware.RequireRole(WriteSimpleError, domain.RoleOperator, domain.RoleSuperAdmin))
		sr.Patch("/slots/{id}/override", h.OverrideSlot)
	})

	// Protected reset route for super admin only
	r.Group(func(ar chi.Router) {
		ar.Use(middleware.JWTAuth(h.authService, WriteSimpleError))
		ar.Use(middleware.RequireRole(WriteSimpleError, domain.RoleSuperAdmin))
		ar.Post("/slots/reset", h.ResetSlots)
	})
}

func (h *SlotHandler) GetAllSlots(w http.ResponseWriter, r *http.Request) {
	slots, err := h.slotService.GetAllSlots(r.Context())
	if err != nil {
		WriteError(w, r, http.StatusInternalServerError, "Failed to retrieve parking slots", "INTERNAL_SERVER_ERROR", err.Error(), nil)
		return
	}

	pagination := &Pagination{
		CurrentPage: 1,
		PerPage:     len(slots),
		TotalItems:  len(slots),
		TotalPages:  1,
	}

	WriteSuccess(w, r, http.StatusOK, "Parking slot data successfully retrieved", &slots, pagination)
}

type overrideRequest struct {
	Status      domain.SlotStatus `json:"status"`
	Notes       string            `json:"notes"`
	StateLocked bool              `json:"state_locked"`
}

func (h *SlotHandler) OverrideSlot(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if strings.TrimSpace(id) == "" {
		WriteError(w, r, http.StatusBadRequest, "Slot ID required", "INVALID_REQUEST", "Missing slot id parameter", nil)
		return
	}

	var req overrideRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, r, http.StatusBadRequest, "Invalid request payload", "INVALID_REQUEST_BODY", err.Error(), nil)
		return
	}

	claims := middleware.GetUserClaims(r.Context())
	updatedBy := "system"
	if claims != nil {
		updatedBy = claims.UserID
	}

	data, err := h.slotService.OverrideSlotStatus(r.Context(), id, req.Status, req.Notes, req.StateLocked, updatedBy)
	if err != nil {
		if errors.Is(err, service.ErrSlotNotFound) {
			WriteError(w, r, http.StatusNotFound, "Parking slot not found", "SLOT_NOT_FOUND", err.Error(), nil)
			return
		}
		WriteError(w, r, http.StatusInternalServerError, "Failed to override slot status", "INTERNAL_SERVER_ERROR", err.Error(), nil)
		return
	}

	WriteSuccess(w, r, http.StatusOK, "Parking slot status updated and locked against AI detection", data, nil)
}

func (h *SlotHandler) ResetSlots(w http.ResponseWriter, r *http.Request) {
	resetData, err := h.slotService.ResetAllSlots(r.Context())
	if err != nil {
		WriteError(w, r, http.StatusInternalServerError, "Failed to reset parking slots", "INTERNAL_SERVER_ERROR", err.Error(), nil)
		return
	}

	WriteSuccess(w, r, http.StatusOK, "All parking slots reset to default campus baseline", resetData, nil)
}
