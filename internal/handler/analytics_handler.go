package handler

import (
	"net/http"
	"strconv"

	"github.com/Embeded-playground/Goparkir/internal/middleware"
	"github.com/Embeded-playground/Goparkir/internal/service"
	"github.com/go-chi/chi/v5"
)

// AnalyticsHandler handles HTTP endpoints under /analytics.
type AnalyticsHandler struct {
	analyticsService *service.AnalyticsService
	authService      *service.AuthService
}

// NewAnalyticsHandler creates a new AnalyticsHandler instance.
func NewAnalyticsHandler(analyticsService *service.AnalyticsService, authService *service.AuthService) *AnalyticsHandler {
	return &AnalyticsHandler{
		analyticsService: analyticsService,
		authService:      authService,
	}
}

// RegisterRoutes registers all analytics endpoints onto the router.
func (h *AnalyticsHandler) RegisterRoutes(r chi.Router) {
	r.Route("/analytics", func(r chi.Router) {
		r.Use(middleware.JWTAuth(h.authService, WriteSimpleError))

		r.Get("/summary", h.GetSummary)
		r.Get("/hourly-traffic", h.GetHourlyTraffic)
		r.Get("/duration-distribution", h.GetDurationDistribution)
		r.Get("/telemetry-logs", h.GetTelemetryLogs)
	})
}

// GetSummary returns high-level KPI cards for the requested period.
func (h *AnalyticsHandler) GetSummary(w http.ResponseWriter, r *http.Request) {
	period := r.URL.Query().Get("period")
	if period == "" {
		period = "today"
	}

	summary, err := h.analyticsService.GetSummary(r.Context(), period)
	if err != nil {
		WriteSimpleError(w, r, http.StatusInternalServerError, "Failed to calculate analytics summary", "ANALYTICS_SUMMARY_ERROR", err.Error())
		return
	}

	WriteSuccess(w, r, http.StatusOK, "Parking analytics summary metrics calculated", summary, nil)
}

// GetHourlyTraffic returns hourly inflow and outflow traffic buckets.
func (h *AnalyticsHandler) GetHourlyTraffic(w http.ResponseWriter, r *http.Request) {
	period := r.URL.Query().Get("period")
	if period == "" {
		period = "today"
	}

	records, err := h.analyticsService.GetHourlyTraffic(r.Context(), period)
	if err != nil {
		WriteSimpleError(w, r, http.StatusInternalServerError, "Failed to load hourly traffic", "HOURLY_TRAFFIC_ERROR", err.Error())
		return
	}

	WriteSuccess(w, r, http.StatusOK, "Hourly parking traffic series loaded", &records, nil)
}

// GetDurationDistribution returns histogram buckets for session durations.
func (h *AnalyticsHandler) GetDurationDistribution(w http.ResponseWriter, r *http.Request) {
	dist, err := h.analyticsService.GetDurationDistribution(r.Context())
	if err != nil {
		WriteSimpleError(w, r, http.StatusInternalServerError, "Failed to load duration distribution", "DURATION_DISTRIBUTION_ERROR", err.Error())
		return
	}

	WriteSuccess(w, r, http.StatusOK, "Parking duration histogram distribution loaded", dist, nil)
}

// GetTelemetryLogs returns paginated audit telemetry logs.
func (h *AnalyticsHandler) GetTelemetryLogs(w http.ResponseWriter, r *http.Request) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}

	perPage, _ := strconv.Atoi(r.URL.Query().Get("per_page"))
	if perPage < 1 {
		perPage = 10
	}

	logs, _, totalItems, totalPages, err := h.analyticsService.GetTelemetryLogs(r.Context(), page, perPage)
	if err != nil {
		WriteSimpleError(w, r, http.StatusInternalServerError, "Failed to load telemetry audit logs", "TELEMETRY_LOGS_ERROR", err.Error())
		return
	}

	pagination := &Pagination{
		CurrentPage: page,
		PerPage:     perPage,
		TotalItems:  totalItems,
		TotalPages:  totalPages,
	}

	WriteSuccess(w, r, http.StatusOK, "Telemetry audit logs loaded", &logs, pagination)
}
