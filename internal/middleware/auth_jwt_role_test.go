package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Embeded-playground/Goparkir/internal/domain"
	"github.com/Embeded-playground/Goparkir/internal/service"
	"github.com/stretchr/testify/assert"
)

func TestRequireRoleSuperAdminBypassCaseInsensitive(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	h := RequireRole(nil, domain.RoleOperator)(next)

	req := httptest.NewRequest(http.MethodDelete, "/slots/Slot_1", nil)
	req = req.WithContext(context.WithValue(req.Context(), UserClaimsKey, &service.JWTClaims{Role: domain.Role("super administrator")}))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	assert.Equal(t, http.StatusOK, w.Code)
}
