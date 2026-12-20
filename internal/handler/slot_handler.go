package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"

	"github.com/Embeded-playground/Goparkir/internal/domain"
	"github.com/Embeded-playground/Goparkir/internal/middleware"
	"github.com/Embeded-playground/Goparkir/internal/service"
	"github.com/go-chi/chi/v5"
)

// SlotHandler handles parking slot inspection, overrides, and baseline resets.
type SlotHandler struct {
	slotService     *service.SlotService
	authService     *service.AuthService
	guidanceService *service.GuidanceService
	broadcast       func(event string, data any, slotID string) int
}

// NewSlotHandler creates a new SlotHandler instance.
func NewSlotHandler(slotService *service.SlotService, authService *service.AuthService, guidanceService *service.GuidanceService, broadcast func(event string, data any, slotID string) int) *SlotHandler {
	return &SlotHandler{
		slotService:     slotService,
		authService:     authService,
		guidanceService: guidanceService,
		broadcast:       broadcast,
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
		sr.Post("/slots", h.UpsertSlot)
		sr.Put("/slots/{id}", h.UpsertSlot)
		sr.Patch("/slots/{id}/override", h.OverrideSlot)
		sr.Delete("/slots/{id}", h.DeleteSlot)
	})

	// Protected reset route for super admin only
	r.Group(func(ar chi.Router) {
		ar.Use(middleware.JWTAuth(h.authService, WriteSimpleError))
		ar.Use(middleware.RequireRole(WriteSimpleError, domain.RoleSuperAdmin))
		ar.Post("/slots/reset", h.ResetSlots)
		ar.Post("/slots/reset-all", h.ResetSlots)
	})
}

func (h *SlotHandler) GetAllSlots(w http.ResponseWriter, r *http.Request) {
	cameraID := strings.TrimSpace(r.URL.Query().Get("camera_id"))
	if cameraID == "" { cameraID = "cam01" }
	slots, err := h.slotService.GetAllSlots(r.Context(), cameraID)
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

	// Broadcast manual override so Astro UI updates in real time.
	if h.broadcast != nil && h.guidanceService != nil {
		if slot, err := h.slotService.GetSlotByID(r.Context(), id); err == nil {
			if allSlots, err := h.slotService.GetAllSlots(r.Context(), slot.CameraID); err == nil {
				guidance := h.guidanceService.CalculateGuidance(allSlots)
				gRec := any(nil)
				if guidance.Recommendation != nil {
					gRec = guidance.Recommendation.SlotID
				}
				summary := map[string]any{"total_slots": guidance.Capacity.TotalSlots, "occupied_slots": guidance.Capacity.OccupiedSlots, "empty_slots": guidance.Capacity.AvailableSlots, "reserved_slots": guidance.Capacity.ReservedSlots, "maintenance_slots": guidance.Capacity.MaintenanceSlots}
				h.broadcast("SLOT_STATE_CHANGED", map[string]any{
					"slot":     slot,
					"guidance": map[string]any{"recommendation": gRec, "gate_status": guidance.GateDisplay.Status, "summary": summary},
					"summary":  summary,
					"slots":    allSlots,
				}, slot.ID)
			}
		}
	}

	WriteSuccess(w, r, http.StatusOK, "Parking slot status updated and locked against AI detection", data, nil)
}

func (h *SlotHandler) DeleteSlot(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if strings.TrimSpace(id) == "" {
		WriteError(w, r, http.StatusBadRequest, "Slot ID required", "INVALID_REQUEST", "Missing slot id parameter", nil)
		return
	}
	slot, _ := h.slotService.GetSlotByID(r.Context(), id)
	cameraID := "cam01"
	if slot != nil && slot.CameraID != "" { cameraID = slot.CameraID }
	if err := h.slotService.DeleteSlot(r.Context(), id); err != nil {
		if errors.Is(err, service.ErrSlotNotFound) {
			WriteError(w, r, http.StatusNotFound, "Parking slot not found", "SLOT_NOT_FOUND", err.Error(), nil)
			return
		}
		WriteError(w, r, http.StatusInternalServerError, "Failed to delete parking slot", "INTERNAL_SERVER_ERROR", err.Error(), nil)
		return
	}
	if h.broadcast != nil && h.guidanceService != nil {
		if slots, err := h.slotService.GetAllSlots(r.Context(), cameraID); err == nil {
			guidance := h.guidanceService.CalculateGuidance(slots)
			summary := map[string]any{"total_slots": guidance.Capacity.TotalSlots, "occupied_slots": guidance.Capacity.OccupiedSlots, "empty_slots": guidance.Capacity.AvailableSlots, "reserved_slots": guidance.Capacity.ReservedSlots, "maintenance_slots": guidance.Capacity.MaintenanceSlots}
			h.broadcast("SLOT_DELETED", map[string]any{"camera_id": cameraID, "slot_id": id, "slots": slots, "summary": summary, "guidance": map[string]any{"gate_status": guidance.GateDisplay.Status, "summary": summary}}, id)
		}
	}
	type deleteData struct {
		ID      string `json:"id"`
		Deleted bool   `json:"deleted"`
	}
	WriteSuccess(w, r, http.StatusOK, "Parking slot deleted", &deleteData{ID: id, Deleted: true}, nil)
}

func (h *SlotHandler) ResetSlots(w http.ResponseWriter, r *http.Request) {
	cameraID := strings.TrimSpace(r.URL.Query().Get("camera_id"))
	if cameraID == "" { cameraID = "cam01" }
	resetData, err := h.slotService.ResetAllSlots(r.Context(), cameraID)
	if err != nil {
		WriteError(w, r, http.StatusInternalServerError, "Failed to reset parking slots", "INTERNAL_SERVER_ERROR", err.Error(), nil)
		return
	}
	if h.broadcast != nil && h.guidanceService != nil {
		if slots, err := h.slotService.GetAllSlots(r.Context(), cameraID); err == nil {
			guidance := h.guidanceService.CalculateGuidance(slots)
			summary := map[string]any{"total_slots": guidance.Capacity.TotalSlots, "occupied_slots": guidance.Capacity.OccupiedSlots, "empty_slots": guidance.Capacity.AvailableSlots}
			h.broadcast("SLOTS_RESET", map[string]any{"camera_id": cameraID, "slots": slots, "summary": summary}, "")
		}
	}
	WriteSuccess(w, r, http.StatusOK, "All parking slots reset to default campus baseline", resetData, nil)
}

type UpsertSlotRequest struct {
	ID          string            `json:"id"`
	CameraID    string            `json:"camera_id"`
	Name        string            `json:"name"`
	Sector      string            `json:"sector"`
	Polygon     domain.Polygon    `json:"polygon"`
	GroundPoint string            `json:"ground_point"`
	Status      domain.SlotStatus `json:"status"`
	StateLocked *bool             `json:"state_locked"`
	Notes       string            `json:"notes"`
}

func (h *SlotHandler) UpsertSlot(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req UpsertSlotRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, r, http.StatusBadRequest, "Invalid JSON body", "INVALID_BODY", err.Error(), nil)
		return
	}
	if id == "" {
		id = req.ID
	} else {
		req.ID = id
	}
	if id == "" {
		WriteError(w, r, http.StatusBadRequest, "Slot id is required", "INVALID_SLOT_ID", "id kosong", nil)
		return
	}
	if len(req.Polygon) != 4 {
		WriteError(w, r, http.StatusBadRequest, "Polygon must have 4 points", "INVALID_POLYGON", "polygon harus 4 titik", nil)
		return
	}
	req.Polygon = normalizePolygon(req.Polygon)
	if req.GroundPoint == "" {
		req.GroundPoint = computeGroundPoint(req.Polygon)
	}
	stateLocked := false
	if req.StateLocked != nil { stateLocked = *req.StateLocked }
	cameraID := strings.TrimSpace(req.CameraID)
	if cameraID == "" { cameraID = strings.TrimSpace(r.URL.Query().Get("camera_id")) }
	if cameraID == "" { cameraID = "cam01" }
	slot := &domain.ParkingSlot{ID: id, CameraID: cameraID, Name: req.Name, Sector: req.Sector, Polygon: req.Polygon, GroundPoint: req.GroundPoint, Status: req.Status, StateLocked: stateLocked, Notes: req.Notes}
	if slot.Name == "" { slot.Name = id }
	if slot.Sector == "" {
		slot.Sector = guessSector(id)
	}
	if slot.Status == "" {
		slot.Status = domain.SlotStatusAvailable
	}
	create := r.Method == http.MethodPost
	if _, err := h.slotService.GetSlotByID(r.Context(), id); err != nil {
		if !errors.Is(err, service.ErrSlotNotFound) {
			WriteError(w, r, http.StatusInternalServerError, "Failed to check parking slot", "INTERNAL_SERVER_ERROR", err.Error(), nil)
			return
		}
		create = true // upsert: PUT juga boleh membuat slot yang belum ada
	}
	saved, err := h.slotService.UpsertSlotGeometry(r.Context(), slot, create)
	if err != nil {
		WriteError(w, r, http.StatusBadRequest, "Failed to save slot", "SLOT_SAVE_FAILED", err.Error(), nil)
		return
	}
	if h.broadcast != nil {
		if slots, err := h.slotService.GetAllSlots(r.Context(), saved.CameraID); err == nil {
			guidance := h.guidanceService.CalculateGuidance(slots)
			h.broadcast("SLOT_GEOMETRY_UPDATED", map[string]any{"camera_id": saved.CameraID, "slot": saved, "guidance": guidance, "slots": slots}, saved.ID)
		}
	}
	msg := "Slot updated"
	if create {
		msg = "Slot created"
	}
	WriteSuccess(w, r, http.StatusOK, msg, saved, nil)
}

func computeGroundPoint(poly domain.Polygon) string {
	if len(poly) == 0 {
		return "[0,0]"
	}
	sx, sy, maxY := 0, 0, poly[0][1]
	for _, p := range poly {
		sx += p[0]
		sy += p[1]
		if p[1] > maxY {
			maxY = p[1]
		}
	}
	cx := sx / len(poly)
	return fmt.Sprintf("[%d,%d]", cx, maxY)
}

func normalizePolygon(poly domain.Polygon) domain.Polygon {
	if len(poly) != 4 {
		return poly
	}
	type pt struct {
		x, y float64
		p    [2]int
	}
	cx, cy := 0.0, 0.0
	pts := make([]pt, 0, 4)
	for _, p := range poly {
		cx += float64(p[0])
		cy += float64(p[1])
		pts = append(pts, pt{float64(p[0]), float64(p[1]), p})
	}
	cx /= 4
	cy /= 4
	for i := 0; i < 4; i++ {
		for j := i + 1; j < 4; j++ {
			ai := math.Atan2(pts[i].y-cy, pts[i].x-cx)
			aj := math.Atan2(pts[j].y-cy, pts[j].x-cx)
			if ai > aj {
				pts[i], pts[j] = pts[j], pts[i]
			}
		}
	}
	out := domain.Polygon{pts[0].p, pts[1].p, pts[2].p, pts[3].p}
	area := 0
	for i := 0; i < 4; i++ {
		j := (i + 1) % 4
		area += out[i][0]*out[j][1] - out[j][0]*out[i][1]
	}
	if area < 0 {
		out = domain.Polygon{out[0], out[3], out[2], out[1]}
	}
	return out
}

func guessSector(id string) string {
	n := 0
	for i := 0; i < len(id); i++ {
		c := id[i]
		if c >= '0' && c <= '9' {
			n = n*10 + int(c-'0')
		}
	}
	switch {
	case n >= 1 && n <= 5:
		return "Baris Depan"
	case n >= 6 && n <= 10:
		return "Baris Tengah"
	case n >= 11:
		return "Baris Belakang"
	default:
		return "Unassigned"
	}
}
