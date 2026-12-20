package tests

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/Embeded-playground/Goparkir/internal/domain"
	"github.com/Embeded-playground/Goparkir/internal/repository/memory"
	"github.com/Embeded-playground/Goparkir/internal/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConcurrencySlotOverridesAndWebSocket(t *testing.T) {
	slotRepo := memory.NewMemorySlotRepository()
	slotService := service.NewSlotService(slotRepo)
	guidanceService := service.NewGuidanceService(slotRepo)
	sessionRepo := memory.NewMemorySessionRepository()

	hub := service.NewWSHub()
	go hub.Run()
	defer hub.Close()

	webhookService := service.NewWebhookService(
		slotService,
		guidanceService,
		sessionRepo,
		hub.BroadcastSlotStateChanged,
	)

	// Register 10 subscriber clients to WebSocket hub
	const numSubscribers = 10
	subscribers := make([]*service.WSClient, numSubscribers)
	stopSubscribers := make(chan struct{})
	var subWg sync.WaitGroup

	for i := 0; i < numSubscribers; i++ {
		c := &service.WSClient{
			Hub:  hub,
			Send: make(chan []byte, 1024),
		}
		subscribers[i] = c
		hub.Register(c)

		subWg.Add(1)
		go func(client *service.WSClient) {
			defer subWg.Done()
			for {
				select {
				case <-client.Send:
				case <-stopSubscribers:
					return
				}
			}
		}(c)
	}

	// 50 concurrent goroutines executing manual slot overrides
	// 50 concurrent goroutines sending vision webhook events
	const concurrency = 50
	var workerWg sync.WaitGroup
	workerWg.Add(concurrency * 2)

	ctx := context.Background()

	// Override workers
	for i := 0; i < concurrency; i++ {
		go func(workerID int) {
			defer workerWg.Done()
			slotID := fmt.Sprintf("Slot_%d", (workerID%15)+1)
			_, err := slotService.OverrideSlotStatus(
				ctx,
				slotID,
				domain.SlotStatusReserved,
				fmt.Sprintf("Reserved by worker %d", workerID),
				true,
				fmt.Sprintf("admin-%d", workerID),
			)
			assert.NoError(t, err)
		}(i)
	}

	// Webhook workers
	for i := 0; i < concurrency; i++ {
		go func(workerID int) {
			defer workerWg.Done()
			slotID := fmt.Sprintf("Slot_%d", (workerID%15)+1)
			payload := &service.CarVisionWebhookPayload{
				Timestamp: time.Now().UTC(),
				Summary: service.CarVisionSummary{
					TotalSlots:    15,
					OccupiedSlots: 8,
					EmptySlots:    7,
				},
				ChangedSlots: []service.ChangedSlotItem{
					{
						SlotID:             slotID,
						PreviousIsOccupied: false,
						IsOccupied:         true,
						Confidence:         0.95,
						GroundPoint:        &[2]int{500, 600},
					},
				},
			}
			_, err := webhookService.IngestTelemetry(ctx, payload)
			assert.NoError(t, err)
		}(i)
	}

	workerWg.Wait()

	close(stopSubscribers)
	for _, c := range subscribers {
		hub.Unregister(c)
	}
	subWg.Wait()

	// Verify all 15 slots remain intact and readable
	allSlots, err := slotService.GetAllSlots(ctx, "cam01")
	require.NoError(t, err)
	assert.Len(t, allSlots, 15)
}
