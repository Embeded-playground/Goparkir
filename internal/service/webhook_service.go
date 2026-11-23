package service

import (
	"context"
	"fmt"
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
	GroundPoint        [2]int  `json:"ground_point"`
}

// CarVisionSummary encapsulates vision counts across the 15 monitored bays.
type CarVisionSummary struct {
	TotalSlots    int `json:"total_slots"`
	OccupiedSlots int `json:"occupied_slots"`
	EmptySlots    int `json:"empty_slots"`
}

// CarVisionWebhookPayload represents the incoming JSON contract from Python CarVision.
type CarVisionWebhookPayload struct {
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
}

// BroadcastDispatcher defines a pluggable callback to broadcast live events to WebSocket subscribers.
type BroadcastDispatcher func(slot *domain.ParkingSlot, guidance *GuidanceResult) int

// WebhookService ingests computer vision telemetries, maintains session durations, and triggers guidance updates.
type WebhookService struct {
	slotService     *SlotService
	guidanceService *GuidanceService
	sessionRepo     repository.SessionRepository
	dispatcher      BroadcastDispatcher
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
	}
}

// SetDispatcher configures the real-time WebSocket broadcast dispatcher.
func (s *WebhookService) SetDispatcher(dispatcher BroadcastDispatcher) {
	s.dispatcher = dispatcher
}

// IngestTelemetry processes telemetry events, ignores manually locked slots, updates parking sessions, and recalculates guidance.
func (s *WebhookService) IngestTelemetry(ctx context.Context, payload *CarVisionWebhookPayload) (*WebhookIngestResult, error) {
	processedCount := 0
	ignoredLockedCount := 0
	broadcastClientCount := 0
	now := time.Now().UTC()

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

		groundPointStr := fmt.Sprintf("[%d, %d]", item.GroundPoint[0], item.GroundPoint[1])
		updated, err := s.slotService.UpdateCameraDetection(ctx, item.SlotID, item.IsOccupied, item.Confidence, groundPointStr)
		if err != nil {
			return nil, fmt.Errorf("failed to update detection on %s: %w", item.SlotID, err)
		}

		if updated {
			processedCount++
			refreshedSlot, _ := s.slotService.GetSlotByID(ctx, item.SlotID)
			if refreshedSlot != nil {
				updatedSlots = append(updatedSlots, refreshedSlot)
			}

			// Session lifecycle tracking
			if item.IsOccupied && !item.PreviousIsOccupied {
				// Vehicle arrival: Start new parking session
				_ = s.sessionRepo.Create(ctx, &domain.ParkingSession{
					SlotID:    slot.ID,
					Sector:    slot.Sector,
					EnteredAt: now,
					Status:    domain.SessionStatusEntered,
				})
			} else if !item.IsOccupied && item.PreviousIsOccupied {
				// Vehicle departure: Close open parking session
				if activeSession, err := s.sessionRepo.GetActiveSessionBySlot(ctx, slot.ID); err == nil && activeSession != nil {
					durationMin := int(now.Sub(activeSession.EnteredAt).Minutes())
					if durationMin < 1 {
						durationMin = 1
					}
					_ = s.sessionRepo.CloseSession(ctx, activeSession.ID, now, durationMin)
				}
			}
		}
	}

	// Recalculate guidance with refreshed slot states
	allSlots, err := s.slotService.GetAllSlots(ctx)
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

	return &WebhookIngestResult{
		ProcessedSlotsCount:         processedCount,
		IgnoredLockedSlotsCount:     ignoredLockedCount,
		BroadcastedWebsocketClients: broadcastClientCount,
		NewGateStatus:               guidance.GateDisplay.Status,
	}, nil
}
