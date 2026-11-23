package service

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/Embeded-playground/Goparkir/internal/domain"
	"github.com/Embeded-playground/Goparkir/internal/repository"
)

// GateDisplay holds the entrance LED sign and landing page gate banner state.
type GateDisplay struct {
	Status      string `json:"status"`
	StatusColor string `json:"status_color"`
	SubText     string `json:"sub_text"`
	IsFull      bool   `json:"is_full"`
}

// Recommendation holds details for the closest available recommended bay.
type Recommendation struct {
	SlotID               string `json:"slot_id"`
	SlotName             string `json:"slot_name"`
	Sector               string `json:"sector"`
	DistanceWeight       int    `json:"distance_weight"`
	PrimaryInstruction   string `json:"primary_instruction"`
	SecondaryInstruction string `json:"secondary_instruction"`
	BadgeLabel           string `json:"badge_label"`
}

// CapacitySummary aggregates current campus bay distribution metrics.
type CapacitySummary struct {
	TotalSlots           int     `json:"total_slots"`
	AvailableSlots       int     `json:"available_slots"`
	OccupiedSlots        int     `json:"occupied_slots"`
	ReservedSlots        int     `json:"reserved_slots"`
	MaintenanceSlots     int     `json:"maintenance_slots"`
	OccupancyRatePercent float64 `json:"occupancy_rate_percent"`
}

// GuidanceResult combines gate display, nearest bay recommendation, and capacity overview.
type GuidanceResult struct {
	GateDisplay    GateDisplay     `json:"gate_display"`
	Recommendation *Recommendation `json:"recommendation"`
	Capacity       CapacitySummary `json:"capacity"`
}

// PublicSlotCard provides simplified preview data for landing page interactive cards.
type PublicSlotCard struct {
	ID            string  `json:"id"`
	Name          string  `json:"name"`
	Sector        string  `json:"sector"`
	Status        string  `json:"status"`
	StatusLabel   string  `json:"status_label"`
	CarPlate      *string `json:"car_plate"`
	Duration      *string `json:"duration"`
	IsRecommended bool    `json:"is_recommended"`
}

// GuidanceService calculates optimal driver slot guidance based on proximity rankings.
type GuidanceService struct {
	slotRepo repository.SlotRepository
}

// NewGuidanceService creates a new GuidanceService instance.
func NewGuidanceService(slotRepo repository.SlotRepository) *GuidanceService {
	return &GuidanceService{slotRepo: slotRepo}
}

// CalculateGuidance evaluates slot telemetries and calculates the nearest available parking bay.
func (s *GuidanceService) CalculateGuidance(slots []*domain.ParkingSlot) *GuidanceResult {
	var (
		totalSlots       = len(slots)
		availableSlots   = 0
		occupiedSlots    = 0
		reservedSlots    = 0
		maintenanceSlots = 0
		candidates       []*domain.ParkingSlot
	)

	for _, slot := range slots {
		switch slot.Status {
		case domain.SlotStatusAvailable:
			if !slot.IsOccupied && !slot.StateLocked {
				availableSlots++
				candidates = append(candidates, slot)
			} else {
				occupiedSlots++
			}
		case domain.SlotStatusOccupied:
			occupiedSlots++
		case domain.SlotStatusReserved:
			reservedSlots++
		case domain.SlotStatusMaintenance:
			maintenanceSlots++
		}
	}

	var occupancyRate float64
	if totalSlots > 0 {
		rate := (float64(occupiedSlots+reservedSlots+maintenanceSlots) / float64(totalSlots)) * 100.0
		occupancyRate = math.Round(rate*100) / 100
	}

	capacity := CapacitySummary{
		TotalSlots:           totalSlots,
		AvailableSlots:       availableSlots,
		OccupiedSlots:        occupiedSlots,
		ReservedSlots:        reservedSlots,
		MaintenanceSlots:     maintenanceSlots,
		OccupancyRatePercent: occupancyRate,
	}

	// If no slots are available, set full state and recommend overflow parking
	if len(candidates) == 0 {
		return &GuidanceResult{
			GateDisplay: GateDisplay{
				Status:      "AREA PENUH (ANTRE)",
				StatusColor: "red",
				SubText:     "Parkir Penuh - Silakan Menuju ke Gedung B",
				IsFull:      true,
			},
			Recommendation: nil,
			Capacity:       capacity,
		}
	}

	// Sort candidates by DistanceWeight ASC (1: Front -> 2: Middle -> 3: Back), then numeric slot order
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].DistanceWeight != candidates[j].DistanceWeight {
			return candidates[i].DistanceWeight < candidates[j].DistanceWeight
		}
		return parseSlotNumber(candidates[i].ID) < parseSlotNumber(candidates[j].ID)
	})

	best := candidates[0]
	secondaryText := "Paling dekat dengan akses pintu masuk lobby Main Hall."
	if best.DistanceWeight == 2 {
		secondaryText = "Baris tengah dengan akses jalur pejalan kaki yang nyaman."
	} else if best.DistanceWeight >= 3 {
		secondaryText = "Baris belakang dekat dengan gerbang keluar kampus."
	}

	return &GuidanceResult{
		GateDisplay: GateDisplay{
			Status:      "SILAKAN MASUK",
			StatusColor: "green",
			SubText:     "Kapasitas Parkir Tersedia",
			IsFull:      false,
		},
		Recommendation: &Recommendation{
			SlotID:               best.ID,
			SlotName:             best.Name,
			Sector:               best.Sector,
			DistanceWeight:       best.DistanceWeight,
			PrimaryInstruction:   fmt.Sprintf("Silakan Menuju ke %s", best.Name),
			SecondaryInstruction: secondaryText,
			BadgeLabel:           "Direkomendasikan Sistem",
		},
		Capacity: capacity,
	}
}

func parseSlotNumber(id string) int {
	if len(id) > 5 && strings.HasPrefix(id, "Slot_") {
		num := 0
		for i := 5; i < len(id); i++ {
			c := id[i]
			if c >= '0' && c <= '9' {
				num = num*10 + int(c-'0')
			}
		}
		return num
	}
	return 0
}

// GetPublicGuidance retrieves current guidance state from the database.
func (s *GuidanceService) GetPublicGuidance(ctx context.Context) (*GuidanceResult, error) {
	slots, err := s.slotRepo.GetAllSlots(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to load slots for guidance: %w", err)
	}
	return s.CalculateGuidance(slots), nil
}

// GetPublicSlotCards retrieves the first 4 slots for homepage interactive cards.
func (s *GuidanceService) GetPublicSlotCards(ctx context.Context) ([]PublicSlotCard, error) {
	slots, err := s.slotRepo.GetAllSlots(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to load slots for cards: %w", err)
	}

	guidance := s.CalculateGuidance(slots)
	recommendedID := ""
	if guidance.Recommendation != nil {
		recommendedID = guidance.Recommendation.SlotID
	}

	limit := 4
	if len(slots) < limit {
		limit = len(slots)
	}

	cards := make([]PublicSlotCard, 0, limit)
	for i := 0; i < limit; i++ {
		slot := slots[i]
		statusLabel := "TERSEDIA"
		switch slot.Status {
		case domain.SlotStatusOccupied:
			statusLabel = "TERISI"
		case domain.SlotStatusReserved:
			statusLabel = "BOOTH"
		case domain.SlotStatusMaintenance:
			statusLabel = "PERBAIKAN"
		}

		cards = append(cards, PublicSlotCard{
			ID:            slot.ID,
			Name:          slot.Name,
			Sector:        slot.Sector,
			Status:        string(slot.Status),
			StatusLabel:   statusLabel,
			CarPlate:      nil,
			Duration:      nil,
			IsRecommended: slot.ID == recommendedID,
		})
	}

	return cards, nil
}
