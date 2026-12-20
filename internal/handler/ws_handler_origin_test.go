package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Embeded-playground/Goparkir/internal/service"
	"github.com/stretchr/testify/assert"
)

func TestWSCheckOriginEmptyOnlyAllowedInDev(t *testing.T) {
	prod := NewWSHandler(service.NewWSHub(), "https://goparkir.example")
	req := httptest.NewRequest(http.MethodGet, "/ws/live-slots", nil)
	assert.False(t, prod.upgrader.CheckOrigin(req))

	req.Header.Set("Origin", "https://goparkir.example")
	assert.True(t, prod.upgrader.CheckOrigin(req))

	dev := NewWSHandler(service.NewWSHub(), "http://localhost:4321")
	assert.True(t, dev.upgrader.CheckOrigin(httptest.NewRequest(http.MethodGet, "/ws/live-slots", nil)))
}
