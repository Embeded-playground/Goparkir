package middleware

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

type clientRecord struct {
	tokens     float64
	lastUpdate time.Time
}

// IPRateLimiter provides in-memory rate limiting using the token bucket algorithm.
type IPRateLimiter struct {
	mu       sync.Mutex
	clients  map[string]*clientRecord
	rate     float64       // Tokens added per second
	capacity float64       // Maximum burst capacity
	cleanup  time.Duration // Entry expiration duration
	stopChan chan struct{}
}

// NewIPRateLimiter creates an IP-based token bucket rate limiter.
func NewIPRateLimiter(rate float64, capacity float64) *IPRateLimiter {
	limiter := &IPRateLimiter{
		clients:  make(map[string]*clientRecord),
		rate:     rate,
		capacity: capacity,
		cleanup:  10 * time.Minute,
		stopChan: make(chan struct{}),
	}

	go limiter.startCleanup()
	return limiter
}

// Close gracefully stops the cleanup background goroutine.
func (l *IPRateLimiter) Close() {
	select {
	case <-l.stopChan:
		// already closed
	default:
		close(l.stopChan)
	}
}

func (l *IPRateLimiter) allow(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()
	client, exists := l.clients[ip]
	if !exists {
		l.clients[ip] = &clientRecord{
			tokens:     l.capacity - 1,
			lastUpdate: now,
		}
		return true
	}

	elapsed := now.Sub(client.lastUpdate).Seconds()
	client.tokens += elapsed * l.rate
	if client.tokens > l.capacity {
		client.tokens = l.capacity
	}
	client.lastUpdate = now

	if client.tokens >= 1 {
		client.tokens--
		return true
	}

	return false
}

func (l *IPRateLimiter) startCleanup() {
	ticker := time.NewTicker(l.cleanup)
	defer ticker.Stop()

	for {
		select {
		case now := <-ticker.C:
			l.mu.Lock()
			for ip, client := range l.clients {
				if now.Sub(client.lastUpdate) > l.cleanup {
					delete(l.clients, ip)
				}
			}
			l.mu.Unlock()
		case <-l.stopChan:
			return
		}
	}
}

// RateLimit middleware enforces token bucket limits per IP.
func RateLimit(limiter *IPRateLimiter, errWriter func(w http.ResponseWriter, r *http.Request)) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip := extractIP(r)
			if !limiter.allow(ip) {
				if errWriter != nil {
					errWriter(w, r)
				} else {
					http.Error(w, `{"status_code":429,"status":"error","message":"Too many requests"}`, http.StatusTooManyRequests)
				}
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func extractIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		return strings.TrimSpace(parts[0])
	}
	if xri := r.Header.Get("X-Real-IP"); xri != "" {
		return strings.TrimSpace(xri)
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
