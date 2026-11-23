package middleware

import (
	"net/http"
	"strings"
)

// CORS configures cross-origin resource sharing headers based on allowed origins.
func CORS(allowedOriginsConfig string) func(http.Handler) http.Handler {
	allowedList := make(map[string]bool)
	for _, o := range strings.Split(allowedOriginsConfig, ",") {
		trimmed := strings.TrimSpace(o)
		if trimmed != "" {
			allowedList[trimmed] = true
		}
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			if origin != "" && (allowedList[origin] || allowedList["*"]) {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Access-Control-Allow-Credentials", "true")
			} else if allowedList["*"] {
				w.Header().Set("Access-Control-Allow-Origin", "*")
			}

			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Request-ID, X-Webhook-Signature")
			w.Header().Set("Access-Control-Expose-Headers", "X-Request-ID")

			// Security headers
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("X-Frame-Options", "DENY")
			w.Header().Set("X-XSS-Protection", "1; mode=block")

			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
