package tests

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Embeded-playground/Goparkir/internal/domain"
	"github.com/Embeded-playground/Goparkir/internal/service"
)

func BenchmarkWSHubBroadcast500Clients(b *testing.B) {
	hub := service.NewWSHub()
	go hub.Run()
	defer hub.Close()

	const numClients = 500
	clients := make([]*service.WSClient, numClients)

	var receivedCount atomic.Int32
	stopReaders := make(chan struct{})
	var wg sync.WaitGroup

	for i := 0; i < numClients; i++ {
		client := &service.WSClient{
			Hub:  hub,
			Send: make(chan []byte, 256),
		}
		clients[i] = client
		hub.Register(client)

		wg.Add(1)
		go func(c *service.WSClient) {
			defer wg.Done()
			for {
				select {
				case <-c.Send:
					receivedCount.Add(1)
				case <-stopReaders:
					return
				}
			}
		}(client)
	}

	// Wait until all 500 clients are registered in the hub
	for {
		if hub.ClientCount() == numClients {
			break
		}
		time.Sleep(time.Millisecond)
	}

	slot := &domain.ParkingSlot{
		ID:          "Slot_1",
		Name:        "Slot 01",
		Sector:      "Baris Depan",
		Status:      domain.SlotStatusOccupied,
		IsOccupied:  true,
		Confidence:  0.98,
		GroundPoint: "[640, 810]",
	}
	guidance := &service.GuidanceResult{
		GateDisplay: service.GateDisplay{
			Status:      "SILAKAN MASUK",
			StatusColor: "green",
		},
		Capacity: service.CapacitySummary{
			TotalSlots:     15,
			AvailableSlots: 6,
			OccupiedSlots:  9,
		},
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		receivedCount.Store(0)
		hub.BroadcastSlotStateChanged(slot, guidance)

		// Await delivery to all 500 concurrent connections
		for receivedCount.Load() < numClients {
			time.Sleep(10 * time.Microsecond)
		}
	}
	b.StopTimer()

	close(stopReaders)
	for _, c := range clients {
		hub.Unregister(c)
	}
	wg.Wait()
}
