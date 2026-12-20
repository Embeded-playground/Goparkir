package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/Embeded-playground/Goparkir/internal/domain"
	"github.com/Embeded-playground/Goparkir/internal/repository"
)

// FrameWorkerService pulls latest frames per camera, calls vision /infer,
// applies results to DB (Mode B), and broadcasts updates over WS.
type FrameWorkerService struct {
	stream       *VideoStreamService
	slotService  *SlotService
	sessionRepo  repository.SessionRepository
	broadcast    func(event string, data any, slotID string) int
	carVisionURL string
	apiKey       string
	interval     time.Duration
	applyResult  bool
	cameraIDs    []string

	httpClient  *http.Client
	mu          sync.Mutex
	lastSeq     map[string]uint64
	frameID     map[string]uint64
	lastBC      map[string]uint64
	transitions *SlotTransitionTracker
}

func NewFrameWorkerService(stream *VideoStreamService, slotService *SlotService, sessionRepo repository.SessionRepository, broadcast func(event string, data any, slotID string) int, carVisionURL, apiKey string, interval time.Duration, applyResult bool) *FrameWorkerService {
	if interval <= 0 {
		interval = 400 * time.Millisecond
	}
	return &FrameWorkerService{
		stream: stream, slotService: slotService, sessionRepo: sessionRepo, broadcast: broadcast,
		carVisionURL: carVisionURL, apiKey: apiKey, interval: interval, applyResult: applyResult,
		cameraIDs:  []string{"cam01"},
		httpClient: &http.Client{Timeout: 8 * time.Second},
		lastSeq:    map[string]uint64{}, frameID: map[string]uint64{}, lastBC: map[string]uint64{},
		transitions: NewSlotTransitionTracker(3, 3*time.Second),
	}
}

func NewMultiFrameWorkerService(stream *VideoStreamService, slotService *SlotService, sessionRepo repository.SessionRepository, broadcast func(event string, data any, slotID string) int, carVisionURL, apiKey string, interval time.Duration, applyResult bool, cameraIDs []string) *FrameWorkerService {
	s := NewFrameWorkerService(stream, slotService, sessionRepo, broadcast, carVisionURL, apiKey, interval, applyResult)
	ids := make([]string, 0, len(cameraIDs))
	for _, id := range cameraIDs {
		if id != "" {
			ids = append(ids, id)
		}
	}
	if len(ids) > 0 {
		s.cameraIDs = ids
	}
	return s
}

func (s *FrameWorkerService) Run(ctx context.Context) {
	log.Printf("[worker] frame worker started cams=%v interval=%s apply_result=%v vision=%s", s.cameraIDs, s.interval, s.applyResult, s.carVisionURL)
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()
	next := 0
	for {
		select {
		case <-ctx.Done():
			log.Printf("[worker] frame worker stopped")
			return
		case <-ticker.C:
			// Round-robin: 1 inference per tick total (fair across cameras, no vision queue).
			n := len(s.cameraIDs)
			if n == 0 {
				continue
			}
			for i := 0; i < n; i++ {
				camID := s.cameraIDs[(next+i)%n]
				frame, seq := s.stream.LatestByCamera(camID)
				last := s.lastSeq[camID]
				if len(frame) == 0 || seq == 0 || seq == last {
					continue
				}
				s.lastSeq[camID] = seq
				s.frameID[camID]++
				fid := s.frameID[camID]
				frameCtx, cancel := context.WithTimeout(ctx, s.frameTimeout())
				err := s.processFrame(frameCtx, frame, fid, camID)
				cancel()
				next = (next + i + 1) % n
				if err != nil {
					log.Printf("[worker][%s] process frame #%d failed: %v", camID, fid, err)
				}
				break
			}
		}
	}
}

func (s *FrameWorkerService) frameTimeout() time.Duration {
	// give YOLO enough room on low-spec CPU; still bounded.
	timeout := 2 * s.interval
	if timeout < 2*time.Second {
		timeout = 2 * time.Second
	}
	if timeout > 8*time.Second {
		timeout = 8 * time.Second
	}
	if ct := s.httpClient.Timeout; ct > 0 && timeout > ct {
		timeout = ct
	}
	return timeout
}

type visionDetectResponse struct {
	CameraID  string `json:"camera_id"`
	SessionID string `json:"session_id"`
	FrameID   int    `json:"frame_id"`
	Timestamp string `json:"timestamp"`
	Summary   struct {
		TotalSlots    int `json:"total_slots"`
		OccupiedSlots int `json:"occupied_slots"`
		EmptySlots    int `json:"empty_slots"`
	} `json:"summary"`
	Slots []struct {
		SlotID     string  `json:"slot_id"`
		IsOccupied bool    `json:"is_occupied"`
		Confidence float64 `json:"confidence"`
	} `json:"slots"`
	Vehicles []struct {
		TrackID    int        `json:"track_id"`
		ClassID    int        `json:"class_id"`
		ClassName  string     `json:"class_name"`
		Confidence float64    `json:"confidence"`
		BBox       [4]float64 `json:"bbox"`
	} `json:"vehicles"`
	Detections []struct {
		TrackID    int        `json:"track_id"`
		ClassID    int        `json:"class_id"`
		ClassName  string     `json:"class_name"`
		Confidence float64    `json:"confidence"`
		BBox       [4]float64 `json:"bbox"`
	} `json:"detections"`
}

func (s *FrameWorkerService) processFrame(ctx context.Context, frame []byte, frameID uint64, cameraID string) error {
	slots, err := s.slotService.GetAllSlots(ctx, cameraID)
	if err != nil {
		return fmt.Errorf("load slots: %w", err)
	}
	slotMap := make(map[string]*domain.ParkingSlot, len(slots))
	slotPolys := make([]map[string]any, 0, len(slots))
	for _, slot := range slots {
		slotMap[slot.ID] = slot
		if len(slot.Polygon) == 4 {
			slotPolys = append(slotPolys, map[string]any{"id": slot.ID, "polygon": slot.Polygon})
		}
	}

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	part, err := writer.CreateFormFile("file", fmt.Sprintf("frame-%d.jpg", frameID))
	if err != nil {
		return fmt.Errorf("create form file: %w", err)
	}
	if _, err := part.Write(frame); err != nil {
		return fmt.Errorf("write frame: %w", err)
	}
	if err := writer.Close(); err != nil {
		return fmt.Errorf("close writer: %w", err)
	}

	// /api/v1/infer = stateless, no webhook back (Mode B)
	u := fmt.Sprintf("%s/api/v1/infer?camera_id=%s&session_id=default&frame_id=%d&annotated=false", s.carVisionURL, url.QueryEscape(cameraID), frameID)
	if len(slotPolys) > 0 {
		if raw, err := json.Marshal(slotPolys); err == nil {
			q := reqURLQuery(u)
			q.Set("slots", string(raw))
			u = qURL(u, q)
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, body)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	if s.apiKey != "" {
		req.Header.Set("X-API-Key", s.apiKey)
	}

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("send frame: %w", err)
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("vision status %d: %s", resp.StatusCode, string(respBody))
	}
	if !s.applyResult {
		return nil
	}

	var det visionDetectResponse
	if err := json.Unmarshal(respBody, &det); err != nil {
		return fmt.Errorf("decode vision response: %w", err)
	}
	if det.CameraID == "" {
		det.CameraID = cameraID
	}
	return s.applyDetection(ctx, &det, slots, slotMap, cameraID)
}

func (s *FrameWorkerService) applyDetection(ctx context.Context, det *visionDetectResponse, slots []*domain.ParkingSlot, slotMap map[string]*domain.ParkingSlot, cameraID string) error {
	if s.transitions == nil {
		s.transitions = NewSlotTransitionTracker(3, 3*time.Second)
	}
	changed := make([]map[string]any, 0)
	now := time.Now().UTC()

	for _, sl := range det.Slots {
		slot, ok := slotMap[sl.SlotID]
		if !ok {
			continue
		}
		if slot.StateLocked {
			s.transitions.Reset(cameraID, slot.ID)
			continue
		}

		committed := slot.Status
		newStatus := domain.SlotStatusAvailable
		if sl.IsOccupied {
			newStatus = domain.SlotStatusOccupied
		}

		if newStatus != committed {
			if !s.transitions.Observe(cameraID, slot.ID, newStatus, now) {
				// Not stable yet: keep committed status in DB/WS, refresh confidence only.
				if slot.Confidence != sl.Confidence {
					slot.Confidence = sl.Confidence
					slot.IsOccupied = committed == domain.SlotStatusOccupied
					slot.UpdatedAt = now
					s.slotService.UpdateCachedSlotConfidence(cameraID, slot.ID, sl.Confidence, slot.IsOccupied, committed)
				}
				continue
			}
		} else {
			s.transitions.Reset(cameraID, slot.ID)
			if slot.Confidence != sl.Confidence || slot.IsOccupied != sl.IsOccupied {
				slot.Confidence = sl.Confidence
				slot.IsOccupied = sl.IsOccupied
				slot.UpdatedAt = now
				s.slotService.UpdateCachedSlotConfidence(cameraID, slot.ID, sl.Confidence, sl.IsOccupied, committed)
			}
			continue
		}

		// Confirmed transition: commit status + session lifecycle.
		prev := committed
		slot.IsOccupied = sl.IsOccupied
		slot.Status = newStatus
		slot.Confidence = sl.Confidence
		slot.UpdatedAt = now
		s.slotService.UpdateCachedSlotConfidence(cameraID, slot.ID, sl.Confidence, sl.IsOccupied, newStatus)

		if err := s.slotService.UpdateSlot(ctx, slot); err != nil {
			log.Printf("[worker][%s] update slot %s failed: %v", cameraID, slot.ID, err)
			continue
		}
		log.Printf("[worker][%s] applied slot=%s status=%s conf=%.3f frame=%d", cameraID, slot.ID, newStatus, slot.Confidence, det.FrameID)
		changed = append(changed, map[string]any{"slot_id": slot.ID, "previous_is_occupied": prev == domain.SlotStatusOccupied, "is_occupied": slot.IsOccupied, "confidence": slot.Confidence})
		if newStatus == domain.SlotStatusOccupied {
			startParkingSession(ctx, s.slotService, s.sessionRepo, slot.ID, slot.Sector, now)
		} else {
			closeParkingSession(ctx, s.sessionRepo, slot.ID, now)
		}
	}

	dets := det.Detections
	if len(dets) == 0 {
		dets = det.Vehicles
	}
	frameID := uint64(det.FrameID)
	s.mu.Lock()
	last := s.lastBC[cameraID]
	s.mu.Unlock()
	if s.broadcast == nil || (frameID > 0 && frameID < last) {
		if frameID > 0 && frameID < last {
			log.Printf("[worker][%s] skip out-of-order frame=%d < last_broadcast=%d", cameraID, frameID, last)
		}
		return nil
	}

	total, occ, avail := 0, 0, 0
	for _, slot := range slots {
		total++
		if slot.Status == domain.SlotStatusOccupied {
			occ++
		} else if slot.Status == domain.SlotStatusAvailable {
			avail++
		}
	}
	payload := map[string]any{"camera_id": cameraID, "source": "vision-worker", "frame_id": det.FrameID, "timestamp": det.Timestamp,
		"summary": map[string]any{"total_slots": total, "occupied_slots": occ, "empty_slots": avail, "occupied": occ, "available": avail},
		"slots":   slots, "changed_slots": changed, "detections": dets}
	for _, ch := range changed {
		slotID, _ := ch["slot_id"].(string)
		slot := slotMap[slotID]
		if slot == nil {
			continue
		}
		s.broadcast("SLOT_STATE_CHANGED", map[string]any{"camera_id": cameraID, "slot": slot, "summary": payload["summary"], "changed_slots": []map[string]any{ch}, "detections": dets, "slots": slots}, slotID)
	}
	// Always push full slots+detections so UI stays in sync even when no status transition occurs.
	s.broadcast("VISION_FRAME", map[string]any{"camera_id": cameraID, "frame_id": det.FrameID, "detections": dets, "summary": payload["summary"], "slots": slots}, cameraID)
	s.mu.Lock()
	if frameID >= s.lastBC[cameraID] {
		s.lastBC[cameraID] = frameID
	}
	s.mu.Unlock()
	return nil
}

func reqURLQuery(raw string) url.Values {
	u, err := url.Parse(raw)
	if err != nil {
		return url.Values{}
	}
	return u.Query()
}
func qURL(raw string, q url.Values) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	u.RawQuery = q.Encode()
	return u.String()
}
