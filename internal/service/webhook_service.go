package service

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/Embeded-playground/Goparkir/internal/domain"
	"github.com/Embeded-playground/Goparkir/internal/repository"
)

// ChangedSlotItem describes an individual parking bay state transition emitted by YOLO.
type ChangedSlotItem struct {
	SlotID             string  `json:"slot_id"`
	PreviousIsOccupied bool    `json:"previous_is_occupied"`
	IsOccupied         bool    `json:"is_occupied"`
	Confidence         float64 `json:"confidence"`
	GroundPoint        *[2]int `json:"ground_point,omitempty"`
}

// CarVisionSummary encapsulates vision counts across the 15 monitored bays.
type CarVisionSummary struct {
	TotalSlots    int `json:"total_slots"`
	OccupiedSlots int `json:"occupied_slots"`
	EmptySlots    int `json:"empty_slots"`
}

// CarVisionWebhookPayload represents the incoming JSON contract from Python CarVision.
type CarVisionWebhookPayload struct {
	EventID      string            `json:"event_id"`
	Timestamp    time.Time         `json:"timestamp"`
	Summary      CarVisionSummary  `json:"summary"`
	ChangedSlots []ChangedSlotItem `json:"changed_slots"`
}

// WebhookIngestResult represents the processed outcome returned to CarVision.
type WebhookIngestResult struct {
	ProcessedSlotsCount         int    `json:"processed_slots_count"`
	IgnoredLockedSlotsCount     int    `json:"ignored_locked_slots_count"`
	BroadcastedWebsocketClients int    `json:"broadcasted_websocket_clients"`
	NewGateStatus               string `json:"new_gate_status"`
	DuplicateEvent              bool   `json:"duplicate_event,omitempty"`
}

// BroadcastDispatcher defines a pluggable callback to broadcast live events to WebSocket subscribers.
type BroadcastDispatcher func(slot *domain.ParkingSlot, guidance *GuidanceResult) int

type eventDeduper struct {
	mu   sync.Mutex
	seen map[string]time.Time
	ttl  time.Duration
}

func newEventDeduper(ttl time.Duration) *eventDeduper {
	return &eventDeduper{seen: make(map[string]time.Time), ttl: ttl}
}

func (d *eventDeduper) cleanupLocked(now time.Time) {
	for k, ts := range d.seen {
		if now.Sub(ts) > d.ttl {
			delete(d.seen, k)
		}
	}
}

func (d *eventDeduper) has(id string) bool {
	if d == nil || id == "" {
		return false
	}
	now := time.Now().UTC()
	d.mu.Lock()
	defer d.mu.Unlock()
	d.cleanupLocked(now)
	_, ok := d.seen[id]
	return ok
}

func (d *eventDeduper) mark(id string) {
	if d == nil || id == "" {
		return
	}
	now := time.Now().UTC()
	d.mu.Lock()
	d.cleanupLocked(now)
	d.seen[id] = now
	d.mu.Unlock()
}

// WebhookService ingests computer vision telemetries, maintains session durations, and triggers guidance updates.
type WebhookService struct {
	slotService     *SlotService
	guidanceService *GuidanceService
	sessionRepo     repository.SessionRepository
	dispatcher      BroadcastDispatcher
	deduper         *eventDeduper
}

// NewWebhookService creates a new WebhookService instance.
func NewWebhookService(
	slotService *SlotService,
	guidanceService *GuidanceService,
	sessionRepo repository.SessionRepository,
	dispatcher BroadcastDispatcher,
) *WebhookService {
	return &WebhookService{
		slotService:     slotService,
		guidanceService: guidanceService,
		sessionRepo:     sessionRepo,
		dispatcher:      dispatcher,
		deduper:         newEventDeduper(10 * time.Minute),
	}
}

// SetDispatcher configures the real-time WebSocket broadcast dispatcher.
func (s *WebhookService) SetDispatcher(dispatcher BroadcastDispatcher) {
	s.dispatcher = dispatcher
}

func groundPointString(gp *[2]int) string {
	if gp == nil {
		return ""
	}
	// [0,0] is treated as unknown/missing to avoid overwriting canonical coordinates.
	if gp[0] == 0 && gp[1] == 0 {
		return ""
	}
	return fmt.Sprintf("[%d, %d]", gp[0], gp[1])
}

// IngestTelemetry processes telemetry events, ignores manually locked slots, updates parking sessions, and recalculates guidance.
func (s *WebhookService) IngestTelemetry(ctx context.Context, payload *CarVisionWebhookPayload) (*WebhookIngestResult, error) {
	processedCount := 0
	ignoredLockedCount := 0
	broadcastClientCount := 0
	now := time.Now().UTC()

	if payload != nil && payload.EventID != "" && s.deduper != nil && s.deduper.has(payload.EventID) {
		allSlots, err := s.slotService.GetAllSlots(ctx, "all")
		if err != nil {
			return nil, fmt.Errorf("failed to fetch all slots: %w", err)
		}
		guidance := s.guidanceService.CalculateGuidance(allSlots)
		return &WebhookIngestResult{
			ProcessedSlotsCount:         0,
			IgnoredLockedSlotsCount:     0,
			BroadcastedWebsocketClients: 0,
			NewGateStatus:               guidance.GateDisplay.Status,
			DuplicateEvent:              true,
		}, nil
	}

	var updatedSlots []*domain.ParkingSlot

	for _, item := range payload.ChangedSlots {
		slot, err := s.slotService.GetSlotByID(ctx, item.SlotID)
		if err != nil {
			continue
		}

		// Operator manual override lock protection
		if slot.StateLocked {
			ignoredLockedCount++
			continue
		}

		gp := groundPointString(item.GroundPoint)
		updated, err := s.slotService.UpdateCameraDetection(ctx, item.SlotID, item.IsOccupied, item.Confidence, gp)
		if err != nil {
			return nil, fmt.Errorf("failed to update detection on %s: %w", item.SlotID, err)
		}

		if updated {
			processedCount++
			refreshedSlot, _ := s.slotService.GetSlotByID(ctx, item.SlotID)
			if refreshedSlot != nil {
				updatedSlots = append(updatedSlots, refreshedSlot)
			}

			// Session lifecycle tracking (guard empty/invalid slot + no duplicate open session).
			if item.IsOccupied && !item.PreviousIsOccupied {
				startParkingSession(ctx, s.slotService, s.sessionRepo, slot.ID, slot.Sector, now)
			} else if !item.IsOccupied && item.PreviousIsOccupied {
				closeParkingSession(ctx, s.sessionRepo, slot.ID, now)
			}
		}
	}

	// Recalculate guidance with refreshed slot states
	allSlots, err := s.slotService.GetAllSlots(ctx, "all")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch all slots: %w", err)
	}

	guidance := s.guidanceService.CalculateGuidance(allSlots)

	// Broadcast updates to WebSocket clients if configured
	if s.dispatcher != nil {
		for _, us := range updatedSlots {
			count := s.dispatcher(us, guidance)
			if count > broadcastClientCount {
				broadcastClientCount = count
			}
		}
	}

	if payload != nil && payload.EventID != "" && s.deduper != nil {
		s.deduper.mark(payload.EventID)
	}

	return &WebhookIngestResult{
		ProcessedSlotsCount:         processedCount,
		IgnoredLockedSlotsCount:     ignoredLockedCount,
		BroadcastedWebsocketClients: broadcastClientCount,
		NewGateStatus:               guidance.GateDisplay.Status,
	}, nil
}
