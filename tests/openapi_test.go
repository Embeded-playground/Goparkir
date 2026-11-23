package tests

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Embeded-playground/Goparkir/docs"
	"github.com/stretchr/testify/assert"
)

func TestOpenAPISpecIntegrity(t *testing.T) {
	assert.NotEmpty(t, docs.OpenAPISpec, "OpenAPI embedded spec must not be empty")

	content := string(docs.OpenAPISpec)
	assert.True(t, strings.HasPrefix(content, "openapi: 3.1.0"), "OpenAPI spec must start with version 3.1.0")
	assert.Contains(t, content, "/auth/login")
	assert.Contains(t, content, "/slots")
	assert.Contains(t, content, "/public/guidance")
	assert.Contains(t, content, "/webhooks/carvision")
	assert.Contains(t, content, "/ws/live-slots")
	assert.Contains(t, content, "/analytics/summary")
	assert.Contains(t, content, "/settings/microservices")
	assert.Contains(t, content, "ResponseEnvelopeBase")
}

func TestOpenAPIRouteServing(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(docs.OpenAPISpec)
	})

	req := httptest.NewRequest(http.MethodGet, "/openapi.yaml", nil)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
	assert.Equal(t, "application/yaml; charset=utf-8", rr.Header().Get("Content-Type"))
	assert.Contains(t, rr.Body.String(), "openapi: 3.1.0")
}
