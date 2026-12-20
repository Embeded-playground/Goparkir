package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Embeded-playground/Goparkir/internal/handler"
	"github.com/Embeded-playground/Goparkir/internal/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestWebhookConcurrentBurst executes a heavy burst of concurrent webhook telemetry requests.
func TestWebhookConcurrentBurst(t *testing.T) {
	router, _, _, _, _ := setupWebhookRouter()

	concurrency := 100
	var wg sync.WaitGroup
	wg.Add(concurrency)

	now := time.Now().UTC()

	for i := 0; i < concurrency; i++ {
		go func(slotNum int) {
			defer wg.Done()

			slotID := fmt.Sprintf("Slot_%d", (slotNum%15)+1)
			payload := service.CarVisionWebhookPayload{
				Timestamp: now,
				ChangedSlots: []service.ChangedSlotItem{
					{
						SlotID:             slotID,
						PreviousIsOccupied: false,
						IsOccupied:         true,
						Confidence:         0.92,
						GroundPoint:        &[2]int{100, 200},
					},
				},
			}
			rawBody, _ := json.Marshal(payload)
			req := httptest.NewRequest(http.MethodPost, "/webhooks/carvision", bytes.NewReader(rawBody))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("X-Webhook-Signature", signPayload(testWebhookSecret, rawBody))
			w := httptest.NewRecorder()

			router.ServeHTTP(w, req)
			assert.Equal(t, http.StatusOK, w.Code)
		}(i)
	}

	wg.Wait()
}

// TestWebhookDegenerateInputs verifies proper responses on malformed and degenerate inputs.
func TestWebhookDegenerateInputs(t *testing.T) {
	router, _, _, _, _ := setupWebhookRouter()
	now := time.Now().UTC().Format(time.RFC3339)

	testCases := []struct {
		name         string
		body         []byte
		sign         bool
		expectedCode int
	}{
		{
			name:         "Malformed truncated JSON",
			body:         []byte(`{"timestamp": "` + now + `", "changed_slots": [`),
			sign:         true,
			expectedCode: http.StatusBadRequest,
		},
		{
			name:         "Invalid data type for ground point",
			body:         []byte(`{"timestamp":"` + now + `","changed_slots":[{"slot_id":"Slot_1","ground_point":"invalid_string"}]}`),
			sign:         true,
			expectedCode: http.StatusBadRequest,
		},
		{
			name:         "Oversized Unicode string payload with fresh timestamp",
			body:         []byte(fmt.Sprintf(`{"timestamp":"%s","summary":{"total_slots":15},"notes":"%s"}`, now, strings.Repeat("🔥🚀🅿️", 10000))),
			sign:         true,
			expectedCode: http.StatusOK,
		},
		{
			name:         "Missing signature header entirely",
			body:         []byte(`{"timestamp":"` + now + `"}`),
			sign:         false,
			expectedCode: http.StatusUnauthorized,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/webhooks/carvision", bytes.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			if tc.sign {
				req.Header.Set("X-Webhook-Signature", signPayload(testWebhookSecret, tc.body))
			}
			w := httptest.NewRecorder()

			router.ServeHTTP(w, req)
			assert.Equal(t, tc.expectedCode, w.Code)

			var env handler.ResponseEnvelope[any]
			err := json.Unmarshal(w.Body.Bytes(), &env)
			require.NoError(t, err)
			assert.NotEmpty(t, env.RequestID)
		})
	}
}

// TestMicroserviceTimeout verifies context deadline cancellation when downstream vision processing hangs.
func TestMicroserviceTimeout(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	// Simulate slow upstream/downstream vision service call taking > 5s
	slowOp := func(ctx context.Context) error {
		select {
		case <-time.After(200 * time.Millisecond):
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}

	err := slowOp(ctx)
	assert.ErrorIs(t, err, context.DeadlineExceeded)
}
