package handler

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/Embeded-playground/Goparkir/internal/service"
	"github.com/go-chi/chi/v5"
	"github.com/gorilla/websocket"
)

const (
	writeWait      = 10 * time.Second
	pongWait       = 60 * time.Second
	pingPeriod     = (pongWait * 9) / 10
	maxMessageSize = 512
)

// WSHandler manages WebSocket upgrade handshakes and client streaming pumps.
type WSHandler struct {
	hub            *service.WSHub
	upgrader       websocket.Upgrader
	allowedOrigins map[string]bool
}

// NewWSHandler creates a new WebSocket handler instance.
func NewWSHandler(hub *service.WSHub, allowedOriginsConfig string) *WSHandler {
	origins := make(map[string]bool)
	for _, o := range strings.Split(allowedOriginsConfig, ",") {
		trimmed := strings.TrimSpace(o)
		if trimmed != "" {
			origins[trimmed] = true
		}
	}

	return &WSHandler{
		hub: hub,
		upgrader: websocket.Upgrader{
			ReadBufferSize:  1024,
			WriteBufferSize: 1024,
			CheckOrigin: func(r *http.Request) bool {
				origin := r.Header.Get("Origin")
				if origin == "" || origins["*"] || origins[origin] {
					return true
				}
				return false
			},
		},
		allowedOrigins: origins,
	}
}

// RegisterRoutes registers the WebSocket upgrade route onto the router.
func (h *WSHandler) RegisterRoutes(r chi.Router) {
	r.Get("/ws/live-slots", h.ServeWS)
}

// ServeWS upgrades the HTTP connection to WebSocket protocol and initializes reader/writer loops.
func (h *WSHandler) ServeWS(w http.ResponseWriter, r *http.Request) {
	conn, err := h.upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("[WS UPGRADE ERROR] %v", err)
		return
	}

	client := &service.WSClient{
		Hub:  h.hub,
		Conn: conn,
		Send: make(chan []byte, 256),
	}

	h.hub.Register(client)

	go h.writePump(client)
	go h.readPump(client)
}

type clientPingFrame struct {
	Action    string `json:"action"`
	Timestamp string `json:"timestamp"`
}

type serverPongFrame struct {
	Event     string `json:"event"`
	RequestID string `json:"request_id"`
	Timestamp string `json:"timestamp"`
}

func (h *WSHandler) readPump(c *service.WSClient) {
	defer func() {
		c.Hub.Unregister(c)
		_ = c.Conn.Close()
	}()

	c.Conn.SetReadLimit(maxMessageSize)
	_ = c.Conn.SetReadDeadline(time.Now().Add(pongWait))
	c.Conn.SetPongHandler(func(string) error {
		_ = c.Conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})

	for {
		_, message, err := c.Conn.ReadMessage()
		if err != nil {
			break
		}

		// Handle client JSON heartbeat ping frame
		var ping clientPingFrame
		if err := json.Unmarshal(message, &ping); err == nil && ping.Action == "PING" {
			pong := serverPongFrame{
				Event:     "PONG",
				RequestID: generateWSPongID(),
				Timestamp: time.Now().UTC().Format(time.RFC3339),
			}
			pongBytes, _ := json.Marshal(pong)
			select {
			case c.Send <- pongBytes:
			default:
			}
		}
	}
}

func (h *WSHandler) writePump(c *service.WSClient) {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		_ = c.Conn.Close()
	}()

	for {
		select {
		case message, ok := <-c.Send:
			_ = c.Conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				// Channel closed by hub
				_ = c.Conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}

			w, err := c.Conn.NextWriter(websocket.TextMessage)
			if err != nil {
				return
			}
			_, _ = w.Write(message)

			// Drain buffered messages in the same frame
			n := len(c.Send)
			for i := 0; i < n; i++ {
				_, _ = w.Write([]byte{'\n'})
				_, _ = w.Write(<-c.Send)
			}

			if err := w.Close(); err != nil {
				return
			}

		case <-ticker.C:
			_ = c.Conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.Conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

func generateWSPongID() string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("ws-pong-%x", b)
}
