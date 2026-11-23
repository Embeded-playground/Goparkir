package tests

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/Embeded-playground/Goparkir/internal/service"
	"github.com/stretchr/testify/assert"
)

func TestWebhookConcurrentBurst(t *testing.T) {
	router, _, _, _, _ := setupWebhookRouter()

	concurrency := 50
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
						GroundPoint:        [2]int{100, 200},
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
