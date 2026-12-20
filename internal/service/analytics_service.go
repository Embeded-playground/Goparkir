package service

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/Embeded-playground/Goparkir/internal/domain"
	"github.com/Embeded-playground/Goparkir/internal/repository"
)

// AnalyticsService encapsulates aggregation algorithms for parking metrics, traffic histograms, and audit logs.
type AnalyticsService struct {
	slotRepo      repository.SlotRepository
	sessionRepo   repository.SessionRepository
	analyticsRepo repository.AnalyticsRepository
}

// NewAnalyticsService constructs an AnalyticsService instance.
func NewAnalyticsService(
	slotRepo repository.SlotRepository,
	sessionRepo repository.SessionRepository,
	analyticsRepo repository.AnalyticsRepository,
) *AnalyticsService {
	return &AnalyticsService{
		slotRepo:      slotRepo,
		sessionRepo:   sessionRepo,
		analyticsRepo: analyticsRepo,
	}
}

// GetSummary calculates high-level KPI cards for the requested period.
func (s *AnalyticsService) GetSummary(ctx context.Context, period string) (*domain.AnalyticsSummary, error) {
	now := time.Now().UTC()
	startOfDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	endOfDay := startOfDay.Add(24 * time.Hour)

	sessions, err := s.sessionRepo.GetSessionsInRange(ctx, startOfDay, endOfDay)
	if err != nil {
		return nil, fmt.Errorf("failed to load sessions for summary: %w", err)
	}

	allSlots, err := s.slotRepo.GetAllSlots(ctx, "all")
	if err != nil {
		return nil, fmt.Errorf("failed to load slots for summary: %w", err)
	}

	totalSlots := len(allSlots)
	if totalSlots == 0 {
		totalSlots = 15
	}

	occupiedCount := 0
	for _, sl := range allSlots {
		if sl.IsOccupied {
			occupiedCount++
		}
	}

	currentOccupancy := (float64(occupiedCount) / float64(totalSlots)) * 100.0

	// Aggregate duration and turnover
	totalServed := len(sessions)
	totalDurationMin := 0
	completedCount := 0
	for _, sess := range sessions {
		if sess.DurationMinutes > 0 {
			totalDurationMin += sess.DurationMinutes
			completedCount++
		}
	}

	avgDuration := 0
	if completedCount > 0 {
		avgDuration = totalDurationMin / completedCount
	}

	turnoverRatio := 0.0
	if totalSlots > 0 {
		turnoverRatio = math.Round((float64(totalServed)/float64(totalSlots))*10.0) / 10.0
	}

	// Calculate peak hour and peak occupancy from hourly distribution
	hourlyRecords, _ := s.GetHourlyTraffic(ctx, period)
	peakOccupancy := 0.0
	peakHour := "11:00 - 12:00"
	for _, h := range hourlyRecords {
		pct := float64(h.CapacityPercent)
		if pct > peakOccupancy {
			peakOccupancy = pct
			peakHour = fmt.Sprintf("%s - %02d:00", h.Hour, parseHour(h.Hour)+1)
		}
	}

	if peakOccupancy == 0 && currentOccupancy > 0 {
		peakOccupancy = currentOccupancy
	}

	return &domain.AnalyticsSummary{
		Period:                   period,
		TotalVehiclesServed:      totalServed,
		PeakOccupancyRatePercent: math.Round(peakOccupancy*10.0) / 10.0,
		PeakHour:                 peakHour,
		AverageDurationMinutes:   avgDuration,
		TurnoverRatio:            turnoverRatio,
		CurrentOccupancyPercent:  math.Round(currentOccupancy*10.0) / 10.0,
	}, nil
}

// GetHourlyTraffic calculates inflow, outflow, and net flow from 07:00 to 17:00.
func (s *AnalyticsService) GetHourlyTraffic(ctx context.Context, _ string) ([]domain.HourlyTrafficRecord, error) {
	now := time.Now().UTC()
	startOfDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	endOfDay := startOfDay.Add(24 * time.Hour)

	sessions, err := s.sessionRepo.GetSessionsInRange(ctx, startOfDay, endOfDay)
	if err != nil {
		return nil, fmt.Errorf("failed to query sessions: %w", err)
	}

	inflows := make(map[int]int)
	outflows := make(map[int]int)

	for _, sess := range sessions {
		inHour := sess.EnteredAt.Hour()
		inflows[inHour]++
		if sess.ExitedAt != nil {
			outHour := sess.ExitedAt.Hour()
			outflows[outHour]++
		}
	}

	const totalSlots = 15
	var records []domain.HourlyTrafficRecord
	runningVehicles := 0

	for h := 7; h <= 17; h++ {
		in := inflows[h]
		out := outflows[h]
		net := in - out
		runningVehicles += net
		if runningVehicles < 0 {
			runningVehicles = 0
		}
		if runningVehicles > totalSlots {
			runningVehicles = totalSlots
		}

		capacityPct := int(math.Round((float64(runningVehicles) / float64(totalSlots)) * 100.0))
		isPeak := capacityPct >= 85 || runningVehicles >= 13

		records = append(records, domain.HourlyTrafficRecord{
			Hour:            fmt.Sprintf("%02d:00", h),
			CapacityPercent: capacityPct,
			VehiclesCount:   runningVehicles,
			Inflow:          in,
			Outflow:         out,
			NetFlow:         net,
			IsPeak:          isPeak,
		})
	}

	return records, nil
}

// GetDurationDistribution calculates duration histogram distribution buckets.
func (s *AnalyticsService) GetDurationDistribution(ctx context.Context) (*domain.DurationDistribution, error) {
	completedSessions, err := s.sessionRepo.GetCompletedSessions(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to load completed sessions: %w", err)
	}

	bucketUnder30m := 0
	bucket1to2h := 0
	bucket2to4h := 0
	bucketOver4h := 0
	totalCount := len(completedSessions)

	for _, sess := range completedSessions {
		d := sess.DurationMinutes
		switch {
		case d < 30:
			bucketUnder30m++
		case d <= 120:
			bucket1to2h++
		case d <= 240:
			bucket2to4h++
		default:
			bucketOver4h++
		}
	}

	calcPct := func(count int) float64 {
		if totalCount == 0 {
			return 0.0
		}
		return math.Round((float64(count)/float64(totalCount))*100.0*10.0) / 10.0
	}

	return &domain.DurationDistribution{
		Buckets: []domain.DurationBucket{
			{Label: "< 30 Minutes", Percentage: calcPct(bucketUnder30m), Count: bucketUnder30m},
			{Label: "1 - 2 Hours", Percentage: calcPct(bucket1to2h), Count: bucket1to2h},
			{Label: "2 - 4 Hours", Percentage: calcPct(bucket2to4h), Count: bucket2to4h},
			{Label: "> 4 Hours", Percentage: calcPct(bucketOver4h), Count: bucketOver4h},
		},
		AverageWaitTimeSeconds: 18.5,
	}, nil
}

// GetTelemetryLogs retrieves paginated operational audit logs.
func (s *AnalyticsService) GetTelemetryLogs(ctx context.Context, page, perPage int) ([]domain.TelemetryLogResponse, *repository.AnalyticsRepository, int, int, error) {
	if page < 1 {
		page = 1
	}
	if perPage < 1 || perPage > 100 {
		perPage = 10
	}

	offset := (page - 1) * perPage
	logs, totalItems, err := s.analyticsRepo.GetTelemetryLogs(ctx, offset, perPage)
	if err != nil {
		return nil, nil, 0, 0, fmt.Errorf("failed to load telemetry logs: %w", err)
	}

	totalPages := int(math.Ceil(float64(totalItems) / float64(perPage)))
	if totalPages == 0 {
		totalPages = 1
	}

	responses := make([]domain.TelemetryLogResponse, len(logs))
	for i, l := range logs {
		responses[i] = domain.TelemetryLogResponse{
			ID:             l.ID,
			Time:           l.RecordedAt.Format("15:04:05"),
			Location:       l.Location,
			OccupancyRate:  l.OccupancyLabel,
			Status:         l.Status,
			Recommendation: l.Recommendation,
			RecordedAt:     l.RecordedAt.Format(time.RFC3339),
		}
	}

	return responses, &s.analyticsRepo, totalItems, totalPages, nil
}

func parseHour(hStr string) int {
	var h int
	_, _ = fmt.Sscanf(hStr, "%d:00", &h)
	return h
}
