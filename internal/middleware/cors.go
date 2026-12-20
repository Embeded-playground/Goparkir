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
			if origin != "" && IsOriginAllowedHost(origin, r.Host, allowedList) {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Access-Control-Allow-Credentials", "true")
				w.Header().Set("Vary", "Origin")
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

func isAllowedOrigin(origin string, allowed map[string]bool) bool {
	if allowed["*"] || allowed[origin] {
		return true
	}
	// Dev convenience: allow localhost/loopback any port when localhost is configured.
	if allowed["http://localhost:4321"] || allowed["http://127.0.0.1:4321"] || allowed["http://localhost"] || allowed["http://127.0.0.1"] {
		if strings.HasPrefix(origin, "http://localhost:") || strings.HasPrefix(origin, "http://127.0.0.1:") || strings.HasPrefix(origin, "https://localhost:") || strings.HasPrefix(origin, "https://127.0.0.1:") {
			return true
		}
	}
	return false
}

// IsOriginAllowedHost checks same-host origin (e.g. page served from LAN IP accessing same host gateway).
func IsOriginAllowedHost(origin, requestHost string, allowed map[string]bool) bool {
	if isAllowedOrigin(origin, allowed) { return true }
	if origin == "" || requestHost == "" { return false }
	oh := originHost(origin)
	rh := requestHostOnly(requestHost)
	return oh != "" && rh != "" && strings.EqualFold(oh, rh)
}
func originHost(origin string) string {
	origin = strings.TrimSpace(origin)
	origin = strings.TrimPrefix(origin, "https://")
	origin = strings.TrimPrefix(origin, "http://")
	if i := strings.IndexByte(origin, '/'); i >= 0 { origin = origin[:i] }
	if i := strings.LastIndexByte(origin, ':'); i >= 0 { return origin[:i] }
	return origin
}
func requestHostOnly(h string) string {
	h = strings.TrimSpace(h)
	if i := strings.LastIndexByte(h, ':'); i >= 0 { return h[:i] }
	return h
}
