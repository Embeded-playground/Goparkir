package tests

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Embeded-playground/Goparkir/internal/handler"
	"github.com/Embeded-playground/Goparkir/internal/middleware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/goleak"
)

func TestStandardResponseEnvelopeSuccess(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	w := httptest.NewRecorder()

	handlerFunc := middleware.RequestID(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		type sampleData struct {
			Count int `json:"count"`
		}
		data := &sampleData{Count: 42}
		handler.WriteSuccess(rw, r, http.StatusOK, "Data retrieved", data, nil)
	}))

	handlerFunc.ServeHTTP(w, req)

	resp := w.Result()
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.NotEmpty(t, resp.Header.Get("X-Request-ID"))
	assert.Equal(t, "application/json", resp.Header.Get("Content-Type"))

	var env handler.ResponseEnvelope[map[string]any]
	err := json.NewDecoder(resp.Body).Decode(&env)
	require.NoError(t, err)

	assert.Equal(t, http.StatusOK, env.StatusCode)
	assert.Equal(t, "success", env.Status)
	assert.Equal(t, "Data retrieved", env.Message)
	assert.Nil(t, env.Error)
	assert.NotEmpty(t, env.RequestID)
	assert.NotEmpty(t, env.Meta.Timestamp)
}

func TestStandardResponseEnvelopeError(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/error", nil)
	w := httptest.NewRecorder()

	handlerFunc := middleware.RequestID(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		valErrors := []handler.ValidationError{
			{Field: "email", Rule: "required", Message: "Email is required"},
		}
		handler.WriteError(rw, r, http.StatusUnprocessableEntity, "Validation failed", "VALIDATION_FAILED", "Invalid payload", valErrors)
	}))

	handlerFunc.ServeHTTP(w, req)

	resp := w.Result()
	assert.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)

	var env handler.ResponseEnvelope[any]
	err := json.NewDecoder(resp.Body).Decode(&env)
	require.NoError(t, err)

	assert.Equal(t, "error", env.Status)
	assert.Equal(t, "Validation failed", env.Message)
	assert.Nil(t, env.Data)
	require.NotNil(t, env.Error)
	assert.Equal(t, "VALIDATION_FAILED", env.Error.Code)
	assert.Len(t, env.Error.ValidationErrors, 1)
}

func TestCORSMiddleware(t *testing.T) {
	cors := middleware.CORS("http://localhost:4321,http://localhost:3000")
	dummyHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	wrapped := cors(dummyHandler)

	// Preflight OPTIONS
	reqOpt := httptest.NewRequest(http.MethodOptions, "/test", nil)
	reqOpt.Header.Set("Origin", "http://localhost:4321")
	wOpt := httptest.NewRecorder()
	wrapped.ServeHTTP(wOpt, reqOpt)

	assert.Equal(t, http.StatusNoContent, wOpt.Code)
	assert.Equal(t, "http://localhost:4321", wOpt.Header().Get("Access-Control-Allow-Origin"))
	assert.Contains(t, wOpt.Header().Get("Access-Control-Allow-Methods"), "GET")
	assert.Contains(t, wOpt.Header().Get("Access-Control-Allow-Headers"), "X-Request-ID")

	// Standard GET
	reqGet := httptest.NewRequest(http.MethodGet, "/test", nil)
	reqGet.Header.Set("Origin", "http://localhost:4321")
	wGet := httptest.NewRecorder()
	wrapped.ServeHTTP(wGet, reqGet)

	assert.Equal(t, http.StatusOK, wGet.Code)
	assert.Equal(t, "http://localhost:4321", wGet.Header().Get("Access-Control-Allow-Origin"))
	assert.Equal(t, "DENY", wGet.Header().Get("X-Frame-Options"))
}

func TestRecovererMiddleware(t *testing.T) {
	recoverer := middleware.Recoverer(func(w http.ResponseWriter, r *http.Request, statusCode int, message, errCode, details string) {
		handler.WriteError(w, r, statusCode, message, errCode, details, nil)
	})

	panickyHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("unexpected runtime panic simulation")
	})

	req := httptest.NewRequest(http.MethodGet, "/panic", nil)
	w := httptest.NewRecorder()

	assert.NotPanics(t, func() {
		recoverer(panickyHandler).ServeHTTP(w, req)
	})

	assert.Equal(t, http.StatusInternalServerError, w.Code)
	var env handler.ResponseEnvelope[any]
	err := json.NewDecoder(w.Body).Decode(&env)
	require.NoError(t, err)
	assert.Equal(t, "error", env.Status)
	assert.Equal(t, "INTERNAL_PANIC_ERROR", env.Error.Code)
}

func TestRateLimiterAndGoleak(t *testing.T) {
	defer goleak.VerifyNone(t)

	limiter := middleware.NewIPRateLimiter(10.0, 3.0) // 3 burst capacity
	defer limiter.Close()

	rateLimitMiddleware := middleware.RateLimit(limiter, func(w http.ResponseWriter, r *http.Request) {
		handler.WriteError(w, r, http.StatusTooManyRequests, "Rate limit exceeded", "RATE_LIMIT_EXCEEDED", "Too many requests", nil)
	})

	testHandler := rateLimitMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// First 3 requests should pass
	for i := 0; i < 3; i++ {
		req := httptest.NewRequest(http.MethodGet, "/public/slots", nil)
		req.RemoteAddr = "192.168.1.50:12345"
		w := httptest.NewRecorder()
		testHandler.ServeHTTP(w, req)
		assert.Equal(t, http.StatusOK, w.Code, "request %d should pass", i+1)
	}

	// 4th request must be rejected with 429
	req := httptest.NewRequest(http.MethodGet, "/public/slots", nil)
	req.RemoteAddr = "192.168.1.50:12345"
	w := httptest.NewRecorder()
	testHandler.ServeHTTP(w, req)
	assert.Equal(t, http.StatusTooManyRequests, w.Code)
}
