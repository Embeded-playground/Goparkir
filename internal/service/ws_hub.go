package service

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/Embeded-playground/Goparkir/internal/domain"
	"github.com/gorilla/websocket"
)

// WSClient represents an active WebSocket connection managed by the hub.
type WSClient struct {
	Hub  *WSHub
	Conn *websocket.Conn
	Send chan []byte

	done chan struct{}
	once sync.Once
}

func (c *WSClient) ensureDone() {
	if c.done == nil {
		c.done = make(chan struct{})
	}
}

// Done returns a channel that is closed when the client is disconnected.
func (c *WSClient) Done() <-chan struct{} {
	c.ensureDone()
	return c.done
}

func (c *WSClient) close() {
	c.ensureDone()
	c.once.Do(func() {
		close(c.done)
		if c.Conn != nil {
			_ = c.Conn.Close()
		}
	})
}

// SlotStateChangedData contains the detailed payload for a live slot update frame.
type SlotStateChangedData struct {
	Slot struct {
		ID          string            `json:"id"`
		Name        string            `json:"name"`
		Sector      string            `json:"sector"`
		Status      domain.SlotStatus `json:"status"`
		IsOccupied  bool              `json:"is_occupied"`
		Confidence  float64           `json:"confidence"`
		GroundPoint string            `json:"ground_point"`
		StateLocked bool              `json:"state_locked"`
		Notes       string            `json:"notes"`
	} `json:"slot"`
	Guidance struct {
		GateStatus      string `json:"gate_status"`
		GateColor       string `json:"gate_color"`
		RecommendedSlot string `json:"recommended_slot"`
		AvailableCount  int    `json:"available_count"`
	} `json:"guidance"`
}

// WSBroadcastEvent conforms strictly to the RFC 6455 broadcast frame contract in PRD 4.6.
type WSBroadcastEvent struct {
	Event     string               `json:"event"`
	RequestID string               `json:"request_id"`
	Timestamp string               `json:"timestamp"`
	Data      SlotStateChangedData `json:"data"`
}

// WSHub coordinates thread-safe client lifecycle and event multiplexing.
type WSHub struct {
	clients    map[*WSClient]bool
	broadcast  chan []byte
	register   chan *WSClient
	unregister chan *WSClient
	stop       chan struct{}
	mu         sync.RWMutex
}

// NewWSHub initializes a new real-time WebSocket hub.
func NewWSHub() *WSHub {
	return &WSHub{
		clients:    make(map[*WSClient]bool),
		broadcast:  make(chan []byte, 1024),
		register:   make(chan *WSClient),
		unregister: make(chan *WSClient),
		stop:       make(chan struct{}),
	}
}

// Run executes the hub event multiplexer loop in the background.
func (h *WSHub) Run() {
	for {
		select {
		case client := <-h.register:
			if client == nil {
				continue
			}
			client.ensureDone()
			h.mu.Lock()
			h.clients[client] = true
			h.mu.Unlock()

		case client := <-h.unregister:
			if client == nil {
				continue
			}
			h.mu.Lock()
			if _, ok := h.clients[client]; ok {
				delete(h.clients, client)
				client.close()
			}
			h.mu.Unlock()

		case message := <-h.broadcast:
			h.mu.RLock()
			for client := range h.clients {
				select {
				case client.Send <- message:
				default:
					// Slow client buffer full: deregister asynchronously without blocking broadcast loop
					go h.Unregister(client)
				}
			}
			h.mu.RUnlock()

		case <-h.stop:
			h.mu.Lock()
			for client := range h.clients {
				delete(h.clients, client)
				client.close()
			}
			h.mu.Unlock()
			return
		}
	}
}

// Register adds a new client to the hub.
func (h *WSHub) Register(client *WSClient) {
	if client == nil {
		return
	}
	client.ensureDone()
	select {
	case h.register <- client:
	case <-h.stop:
		client.close()
	}
}

// Unregister disconnects and removes a client from the hub.
func (h *WSHub) Unregister(client *WSClient) {
	if client == nil {
		return
	}
	select {
	case h.unregister <- client:
	case <-h.stop:
		client.close()
	}
}

// Close gracefully terminates the hub loop and disconnects all clients.
func (h *WSHub) Close() {
	select {
	case <-h.stop:
	default:
		close(h.stop)
	}
}

// ClientCount returns the number of currently connected subscribers.
func (h *WSHub) ClientCount() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.clients)
}

// BroadcastSlotStateChanged serializes and broadcasts a slot event to all active clients.
func (h *WSHub) BroadcastSlotStateChanged(slot *domain.ParkingSlot, guidance *GuidanceResult) int {
	event := WSBroadcastEvent{
		Event:     "SLOT_STATE_CHANGED",
		RequestID: generateWSEventID(),
		Timestamp: time.Now().UTC().Format(time.RFC3339),
	}

	event.Data.Slot.ID = slot.ID
	event.Data.Slot.Name = slot.Name
	event.Data.Slot.Sector = slot.Sector
	event.Data.Slot.Status = slot.Status
	event.Data.Slot.IsOccupied = slot.IsOccupied
	event.Data.Slot.Confidence = slot.Confidence
	event.Data.Slot.GroundPoint = slot.GroundPoint
	event.Data.Slot.StateLocked = slot.StateLocked
	event.Data.Slot.Notes = slot.Notes

	if guidance != nil {
		event.Data.Guidance.GateStatus = guidance.GateDisplay.Status
		event.Data.Guidance.GateColor = guidance.GateDisplay.StatusColor
		if guidance.Recommendation != nil {
			event.Data.Guidance.RecommendedSlot = guidance.Recommendation.SlotID
		}
		event.Data.Guidance.AvailableCount = guidance.Capacity.AvailableSlots
	}

	payload, err := json.Marshal(event)
	if err != nil {
		return 0
	}

	select {
	case h.broadcast <- payload:
	case <-h.stop:
		return 0
	}

	return h.ClientCount()
}

func generateWSEventID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("ws-evt-%x", b)
}

// Broadcast sends a generic event envelope to all clients (used by frame worker / calibration updates).
func (h *WSHub) Broadcast(event string, data any, _ string) int {
	payload := map[string]any{
		"event":      event,
		"request_id": generateWSEventID(),
		"timestamp":  time.Now().UTC().Format(time.RFC3339),
		"data":       data,
	}
	msg, err := json.Marshal(payload)
	if err != nil {
		return 0
	}
	select {
	case h.broadcast <- msg:
	case <-h.stop:
		return 0
	}
	return h.ClientCount()
}
