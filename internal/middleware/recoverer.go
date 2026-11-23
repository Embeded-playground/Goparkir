package middleware

import (
	"fmt"
	"log"
	"net/http"
	"runtime/debug"
)

// Recoverer catches unhandled panics and delegates to the provided error response writer.
func Recoverer(errWriter func(w http.ResponseWriter, r *http.Request, statusCode int, message, errCode, details string)) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if rec := recover(); rec != nil {
					stack := string(debug.Stack())
					reqID := GetRequestID(r.Context())
					log.Printf("[PANIC RECOVERED] RequestID: %s, Error: %v\n%s", reqID, rec, stack)

					if errWriter != nil {
						errWriter(w, r, http.StatusInternalServerError,
							"Internal server error occurred",
							"INTERNAL_PANIC_ERROR",
							fmt.Sprintf("Panic caught: %v", rec),
						)
					} else {
						http.Error(w, `{"status_code":500,"status":"error","message":"Internal Server Error"}`, http.StatusInternalServerError)
					}
				}
			}()

			next.ServeHTTP(w, r)
		})
	}
}
