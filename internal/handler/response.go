package handler

import (
	"encoding/json"
	"math"
	"net/http"
	"time"

	"github.com/Embeded-playground/Goparkir/internal/middleware"
)

// ResponseEnvelope defines the unified JSON contract across all GoParkir HTTP endpoints.
type ResponseEnvelope[T any] struct {
	RequestID  string       `json:"request_id"`
	StatusCode int          `json:"status_code"`
	Status     string       `json:"status"`
	Message    string       `json:"message"`
	Data       *T           `json:"data"`
	Error      *ErrorDetail `json:"error"`
	Meta       ResponseMeta `json:"meta"`
}

// ErrorDetail contains structured domain failure information.
type ErrorDetail struct {
	Code             string            `json:"code"`
	Details          string            `json:"details"`
	ValidationErrors []ValidationError `json:"validation_errors,omitempty"`
}

// ValidationError represents an individual input field constraint violation.
type ValidationError struct {
	Field   string `json:"field"`
	Rule    string `json:"rule"`
	Message string `json:"message"`
}

// ResponseMeta contains operational request metadata.
type ResponseMeta struct {
	Timestamp  string      `json:"timestamp"`
	LatencyMs  float64     `json:"latency_ms"`
	Pagination *Pagination `json:"pagination,omitempty"`
}

// Pagination captures pagination metadata for collection endpoints.
type Pagination struct {
	CurrentPage int `json:"current_page"`
	PerPage     int `json:"per_page"`
	TotalItems  int `json:"total_items"`
	TotalPages  int `json:"total_pages"`
}

// WriteSuccess writes a standardized 2xx or 3xx JSON response envelope.
func WriteSuccess[T any](w http.ResponseWriter, r *http.Request, statusCode int, message string, data *T, pagination *Pagination) {
	reqID := middleware.GetRequestID(r.Context())
	startTime := middleware.GetStartTime(r.Context())
	latency := computeLatencyMs(startTime)

	w.Header().Set("Content-Type", "application/json")
	if reqID != "" {
		w.Header().Set("X-Request-ID", reqID)
	}
	w.WriteHeader(statusCode)

	envelope := ResponseEnvelope[T]{
		RequestID:  reqID,
		StatusCode: statusCode,
		Status:     "success",
		Message:    message,
		Data:       data,
		Error:      nil,
		Meta: ResponseMeta{
			Timestamp:  time.Now().UTC().Format(time.RFC3339),
			LatencyMs:  latency,
			Pagination: pagination,
		},
	}

	_ = json.NewEncoder(w).Encode(envelope)
}

// WriteError writes a standardized 4xx or 5xx JSON error response envelope.
func WriteError(w http.ResponseWriter, r *http.Request, statusCode int, message string, errCode string, details string, validationErrors []ValidationError) {
	reqID := middleware.GetRequestID(r.Context())
	startTime := middleware.GetStartTime(r.Context())
	latency := computeLatencyMs(startTime)

	w.Header().Set("Content-Type", "application/json")
	if reqID != "" {
		w.Header().Set("X-Request-ID", reqID)
	}
	w.WriteHeader(statusCode)

	envelope := ResponseEnvelope[any]{
		RequestID:  reqID,
		StatusCode: statusCode,
		Status:     "error",
		Message:    message,
		Data:       nil,
		Error: &ErrorDetail{
			Code:             errCode,
			Details:          details,
			ValidationErrors: validationErrors,
		},
		Meta: ResponseMeta{
			Timestamp: time.Now().UTC().Format(time.RFC3339),
			LatencyMs: latency,
		},
	}

	_ = json.NewEncoder(w).Encode(envelope)
}

// WriteSimpleError is a convenience wrapper around WriteError with nil validation errors.
func WriteSimpleError(w http.ResponseWriter, r *http.Request, statusCode int, message, errCode, details string) {
	WriteError(w, r, statusCode, message, errCode, details, nil)
}

func computeLatencyMs(startTime time.Time) float64 {
	if startTime.IsZero() {
		return 0.00
	}
	ms := float64(time.Since(startTime).Microseconds()) / 1000.0
	return math.Round(ms*100) / 100
}
