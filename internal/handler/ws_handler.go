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
	devMode := origins["*"] || origins["http://localhost:4321"] || origins["http://127.0.0.1:4321"] || origins["http://localhost"] || origins["http://127.0.0.1"]

	return &WSHandler{
		hub: hub,
		upgrader: websocket.Upgrader{
			ReadBufferSize:  1024,
			WriteBufferSize: 1024,
			CheckOrigin: func(r *http.Request) bool {
				origin := r.Header.Get("Origin")
				if origin == "" {
					// client non-browser tidak mengirim Origin; izinkan hanya di dev/demo
					return devMode
				}
				if origins["*"] || origins[origin] {
					return true
				}
				// allow localhost/loopback any port in dev configs
				if origins["http://localhost:4321"] || origins["http://127.0.0.1:4321"] || origins["http://localhost"] || origins["http://127.0.0.1"] {
					o := origin
					for _, p := range []string{"https://", "http://"} {
						o = strings.TrimPrefix(o, p)
					}
					if i := strings.IndexByte(o, '/'); i >= 0 {
						o = o[:i]
					}
					if i := strings.LastIndexByte(o, ':'); i >= 0 {
						o = o[:i]
					}
					if o == "localhost" || o == "127.0.0.1" {
						return true
					}
				}
				// allow same-host access (LAN/Tailscale)
				if origin != "" {
					oh := origin
					for _, p := range []string{"https://", "http://"} {
						oh = strings.TrimPrefix(oh, p)
					}
					if i := strings.IndexByte(oh, '/'); i >= 0 {
						oh = oh[:i]
					}
					if i := strings.LastIndexByte(oh, ':'); i >= 0 {
						oh = oh[:i]
					}
					rh := r.Host
					if i := strings.LastIndexByte(rh, ':'); i >= 0 {
						rh = rh[:i]
					}
					if oh != "" && rh != "" && strings.EqualFold(oh, rh) {
						return true
					}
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
	r.Get("/ws", h.ServeWS)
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
	defer c.Hub.Unregister(c)

	c.Conn.SetReadLimit(maxMessageSize)
	_ = c.Conn.SetReadDeadline(time.Now().Add(pongWait))
	c.Conn.SetPongHandler(func(string) error {
		_ = c.Conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})

	for {
		_, message, err := c.Conn.ReadMessage()
		if err != nil {
			return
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
			case <-c.Done():
				return
			default:
			}
		}

		select {
		case <-c.Done():
			return
		default:
		}
	}
}

func (h *WSHandler) writePump(c *service.WSClient) {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		c.Hub.Unregister(c)
	}()

	for {
		select {
		case <-c.Done():
			return
		case message, ok := <-c.Send:
			if !ok {
				_ = c.Conn.SetWriteDeadline(time.Now().Add(writeWait))
				_ = c.Conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			_ = c.Conn.SetWriteDeadline(time.Now().Add(writeWait))
			w, err := c.Conn.NextWriter(websocket.TextMessage)
			if err != nil {
				return
			}
			if _, err := w.Write(message); err != nil {
				_ = w.Close()
				return
			}

			// Drain buffered messages in the same frame
			n := len(c.Send)
			for i := 0; i < n; i++ {
				select {
				case next, ok := <-c.Send:
					if !ok {
						_ = w.Close()
						return
					}
					if _, err := w.Write([]byte{'\n'}); err != nil {
						_ = w.Close()
						return
					}
					if _, err := w.Write(next); err != nil {
						_ = w.Close()
						return
					}
				case <-c.Done():
					_ = w.Close()
					return
				default:
				}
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
