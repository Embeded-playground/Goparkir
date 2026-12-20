package middleware

import (
	"context"
	"net/http"
	"strings"

	"github.com/Embeded-playground/Goparkir/internal/domain"
	"github.com/Embeded-playground/Goparkir/internal/service"
)

type userContextKey string

const (
	UserClaimsKey userContextKey = "user_claims"
)

// JWTAuth verifies incoming Bearer tokens and injects claims into the request context.
func JWTAuth(authService *service.AuthService, errWriter func(w http.ResponseWriter, r *http.Request, statusCode int, message, errCode, details string)) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authHeader := r.Header.Get("Authorization")
			if authHeader == "" || !strings.HasPrefix(authHeader, "Bearer ") {
				if errWriter != nil {
					errWriter(w, r, http.StatusUnauthorized,
						"Authentication required",
						"AUTH_MISSING_TOKEN",
						"Authorization header with Bearer token is missing",
					)
				} else {
					http.Error(w, `{"status_code":401,"status":"error","message":"Unauthorized"}`, http.StatusUnauthorized)
				}
				return
			}

			tokenStr := strings.TrimPrefix(authHeader, "Bearer ")
			claims, err := authService.ValidateToken(tokenStr)
			if err != nil {
				if errWriter != nil {
					errWriter(w, r, http.StatusUnauthorized,
						"Invalid or expired token",
						"AUTH_INVALID_TOKEN",
						err.Error(),
					)
				} else {
					http.Error(w, `{"status_code":401,"status":"error","message":"Unauthorized"}`, http.StatusUnauthorized)
				}
				return
			}

			ctx := context.WithValue(r.Context(), UserClaimsKey, claims)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// RequireRole enforces role-based access control against the authenticated user claims.
func RequireRole(errWriter func(w http.ResponseWriter, r *http.Request, statusCode int, message, errCode, details string), allowedRoles ...domain.Role) func(http.Handler) http.Handler {
	allowed := make(map[domain.Role]bool)
	for _, role := range allowedRoles {
		allowed[role] = true
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims := GetUserClaims(r.Context())
			role := domain.Role("")
			if claims != nil {
				role = claims.Role
			}
			// Super Admin selalu punya akses penuh (case-insensitive, toleran data lama).
			if claims == nil || (!allowed[role] && !strings.EqualFold(strings.TrimSpace(string(role)), "super administrator") && !strings.EqualFold(strings.TrimSpace(string(role)), "super admin")) {
				if errWriter != nil {
					errWriter(w, r, http.StatusForbidden,
						"Access forbidden: Insufficient role permissions",
						"AUTH_FORBIDDEN",
						"The requested action is not permitted for your assigned role",
					)
				} else {
					http.Error(w, `{"status_code":403,"status":"error","message":"Forbidden"}`, http.StatusForbidden)
				}
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

// GetUserClaims extracts the authenticated user claims from context.
func GetUserClaims(ctx context.Context) *service.JWTClaims {
	if ctx == nil {
		return nil
	}
	if claims, ok := ctx.Value(UserClaimsKey).(*service.JWTClaims); ok {
		return claims
	}
	return nil
}
