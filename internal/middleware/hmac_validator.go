package middleware

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"strings"
	"time"
)

type payloadTimestamp struct {
	Timestamp *time.Time `json:"timestamp"`
}

// ValidateHMAC validates webhook auth via X-API-Key and/or X-Webhook-Signature (HMAC-SHA256).
// A request is accepted when either credential is valid (constant-time compare).
func ValidateHMAC(secret string, errWriter func(w http.ResponseWriter, r *http.Request, statusCode int, message, errCode, details string)) func(http.Handler) http.Handler {
	secretBytes := []byte(secret)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			rawBody, err := io.ReadAll(r.Body)
			if err != nil {
				if errWriter != nil {
					errWriter(w, r, http.StatusBadRequest, "Failed to read request body", "INVALID_REQUEST_BODY", err.Error())
				} else {
					http.Error(w, `{"status_code":400,"status":"error","message":"Invalid body"}`, http.StatusBadRequest)
				}
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(rawBody))

			apiKey := strings.TrimSpace(r.Header.Get("X-API-Key"))
			sigHeader := strings.TrimSpace(r.Header.Get("X-Webhook-Signature"))
			if apiKey == "" && sigHeader == "" {
				if errWriter != nil {
					errWriter(w, r, http.StatusUnauthorized,
						"Webhook integrity validation failed: Invalid HMAC signature",
						"WEBHOOK_INVALID_SIGNATURE",
						"Missing X-API-Key or X-Webhook-Signature header",
					)
				} else {
					http.Error(w, `{"status_code":401,"status":"error","message":"Missing signature"}`, http.StatusUnauthorized)
				}
				return
			}

			apiKeyValid := false
			if apiKey != "" {
				apiKeyValid = subtle.ConstantTimeCompare([]byte(apiKey), secretBytes) == 1
			}

			sigValid := false
			if sigHeader != "" {
				expectedSigHex := strings.TrimPrefix(sigHeader, "sha256=")
				mac := hmac.New(sha256.New, secretBytes)
				mac.Write(rawBody)
				computedSigHex := hex.EncodeToString(mac.Sum(nil))
				sigValid = subtle.ConstantTimeCompare([]byte(strings.ToLower(expectedSigHex)), []byte(strings.ToLower(computedSigHex))) == 1
			}

			if !apiKeyValid && !sigValid {
				if errWriter != nil {
					errWriter(w, r, http.StatusUnauthorized,
						"Webhook integrity validation failed: Invalid HMAC signature",
						"WEBHOOK_INVALID_SIGNATURE",
						"HMAC-SHA256 signature or X-API-Key verification failed",
					)
				} else {
					http.Error(w, `{"status_code":401,"status":"error","message":"Invalid signature"}`, http.StatusUnauthorized)
				}
				return
			}

			// Anti-replay: verify payload timestamp within 30 seconds when present.
			var ts payloadTimestamp
			if err := json.Unmarshal(rawBody, &ts); err == nil && ts.Timestamp != nil {
				timeDiff := math.Abs(time.Since(*ts.Timestamp).Seconds())
				if timeDiff > 30.0 {
					if errWriter != nil {
						errWriter(w, r, http.StatusBadRequest,
							"Webhook request timestamp expired",
							"WEBHOOK_EXPIRED_TIMESTAMP",
							"Timestamp difference exceeds 30 seconds replay window",
						)
					} else {
						http.Error(w, `{"status_code":400,"status":"error","message":"Expired timestamp"}`, http.StatusBadRequest)
					}
					return
				}
			}

			next.ServeHTTP(w, r)
		})
	}
}
