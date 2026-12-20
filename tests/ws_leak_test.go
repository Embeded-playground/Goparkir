package tests

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Embeded-playground/Goparkir/internal/domain"
	"github.com/Embeded-playground/Goparkir/internal/handler"
	"github.com/Embeded-playground/Goparkir/internal/service"
	"github.com/go-chi/chi/v5"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/goleak"
)

func TestWebSocketLifecycleAndGoleak(t *testing.T) {
	defer goleak.VerifyNone(t)

	hub := service.NewWSHub()
	go hub.Run()

	wsHandler := handler.NewWSHandler(hub, "*")
	r := chi.NewRouter()
	wsHandler.RegisterRoutes(r)

	server := httptest.NewServer(r)
	defer server.Close()

	wsURL := "ws" + strings.TrimPrefix(server.URL, "http") + "/ws/live-slots"

	// Connect 3 clients
	numClients := 3
	conns := make([]*websocket.Conn, numClients)
	for i := 0; i < numClients; i++ {
		conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
		require.NoError(t, err)
		conns[i] = conn
	}

	// Wait for registration
	time.Sleep(50 * time.Millisecond)
	assert.Equal(t, numClients, hub.ClientCount())

	// Broadcast an event
	slot := &domain.ParkingSlot{
		ID:          "Slot_1",
		Name:        "Slot 01",
		Sector:      "Baris Depan",
		Status:      domain.SlotStatusOccupied,
		IsOccupied:  true,
		Confidence:  0.96,
		GroundPoint: "[640, 810]",
	}
	guidance := &service.GuidanceResult{
		GateDisplay: service.GateDisplay{
			Status:      "SILAKAN MASUK",
			StatusColor: "green",
		},
		Capacity: service.CapacitySummary{AvailableSlots: 5},
	}

	count := hub.BroadcastSlotStateChanged(slot, guidance)
	assert.Equal(t, numClients, count)

	// Verify all clients receive the broadcast frame
	for i := 0; i < numClients; i++ {
		_ = conns[i].SetReadDeadline(time.Now().Add(2 * time.Second))
		_, msg, err := conns[i].ReadMessage()
		require.NoError(t, err)

		var evt service.WSBroadcastEvent
		err = json.Unmarshal(msg, &evt)
		require.NoError(t, err)
		assert.Equal(t, "SLOT_STATE_CHANGED", evt.Event)
		assert.Equal(t, "Slot_1", evt.Data.Slot.ID)
		assert.Equal(t, "SILAKAN MASUK", evt.Data.Guidance.GateStatus)
	}

	// Client sends heartbeat ping frame
	pingMsg := []byte(`{"action":"PING","timestamp":"2026-11-23T18:50:50Z"}`)
	err := conns[0].WriteMessage(websocket.TextMessage, pingMsg)
	require.NoError(t, err)

	_ = conns[0].SetReadDeadline(time.Now().Add(2 * time.Second))
	_, pongMsg, err := conns[0].ReadMessage()
	require.NoError(t, err)

	var pongResp map[string]string
	_ = json.Unmarshal(pongMsg, &pongResp)
	assert.Equal(t, "PONG", pongResp["event"])

	// Close client connections cleanly
	for i := 0; i < numClients; i++ {
		_ = conns[i].WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
		_ = conns[i].Close()
	}

	hub.Close()
	time.Sleep(100 * time.Millisecond)
}

func TestWebSocketBroadcastUnregisterRace(t *testing.T) {
	defer goleak.VerifyNone(t)

	hub := service.NewWSHub()
	go hub.Run()

	wsHandler := handler.NewWSHandler(hub, "*")
	r := chi.NewRouter()
	wsHandler.RegisterRoutes(r)
	server := httptest.NewServer(r)
	defer server.Close()

	wsURL := "ws" + strings.TrimPrefix(server.URL, "http") + "/ws/live-slots"
	const n = 10
	conns := make([]*websocket.Conn, 0, n)
	for i := 0; i < n; i++ {
		conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
		require.NoError(t, err)
		conns = append(conns, conn)
	}
	time.Sleep(50 * time.Millisecond)

	slot := &domain.ParkingSlot{ID: "Slot_1", Name: "Slot 01", Sector: "Baris Depan", Status: domain.SlotStatusOccupied, IsOccupied: true}
	guidance := &service.GuidanceResult{GateDisplay: service.GateDisplay{Status: "SILAKAN MASUK", StatusColor: "green"}, Capacity: service.CapacitySummary{AvailableSlots: 5}}

	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-stop:
				return
			default:
				hub.BroadcastSlotStateChanged(slot, guidance)
			}
		}
	}()

	for _, conn := range conns {
		_ = conn.Close()
		time.Sleep(5 * time.Millisecond)
	}
	close(stop)
	<-done
	hub.Close()
	time.Sleep(100 * time.Millisecond)
}
