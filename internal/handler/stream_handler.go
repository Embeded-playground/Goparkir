package handler

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/Embeded-playground/Goparkir/internal/service"
	"github.com/go-chi/chi/v5"
)

// StreamHandler serves live MJPEG stream and snapshot from the ffmpeg frame buffer.
type StreamHandler struct {
	stream *service.VideoStreamService
}

func NewStreamHandler(stream *service.VideoStreamService) *StreamHandler {
	return &StreamHandler{stream: stream}
}

func (h *StreamHandler) RegisterRoutes(r chi.Router) {
	r.Get("/stream/video", h.Video)
	r.Get("/stream/snapshot.jpg", h.Snapshot)
	r.Get("/cameras", h.Cameras)
}

func cameraIDFromRequest(r *http.Request) string {
	id := strings.TrimSpace(r.URL.Query().Get("camera_id"))
	if id == "" {
		return "cam01"
	}
	return id
}

func (h *StreamHandler) Cameras(w http.ResponseWriter, r *http.Request) {
	cams := h.stream.Cameras()
	WriteSuccess(w, r, http.StatusOK, "Camera list retrieved", &cams, nil)
}

func (h *StreamHandler) Snapshot(w http.ResponseWriter, r *http.Request) {
	cameraID := cameraIDFromRequest(r)
	frame, _ := h.stream.LatestByCamera(cameraID)
	if len(frame) == 0 {
		WriteError(w, r, http.StatusServiceUnavailable, "Video stream belum tersedia", "STREAM_OFFLINE", "Belum ada frame dari sumber video kamera "+cameraID, nil)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate, max-age=0")
	w.Header().Set("Pragma", "no-cache")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(frame)
}

func (h *StreamHandler) Video(w http.ResponseWriter, r *http.Request) {
	cameraID := cameraIDFromRequest(r)
	flusher, ok := w.(http.Flusher)
	if !ok {
		WriteError(w, r, http.StatusInternalServerError, "Streaming tidak didukung", "STREAM_UNSUPPORTED", "ResponseWriter tidak mendukung flush", nil)
		return
	}
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{})

	w.Header().Set("Content-Type", "multipart/x-mixed-replace; boundary=frame")
	w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate, max-age=0")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	ch, ok := h.stream.SubscribeByCamera(cameraID)
	if !ok {
		WriteError(w, r, http.StatusNotFound, "Kamera tidak ditemukan", "CAMERA_NOT_FOUND", "camera_id tidak terdaftar: "+cameraID, nil)
		return
	}
	defer h.stream.UnsubscribeByCamera(cameraID, ch)

	if frame, _ := h.stream.LatestByCamera(cameraID); len(frame) > 0 {
		if err := writeMJPEGFrame(w, frame); err != nil {
			return
		}
		flusher.Flush()
	}

	keepalive := time.NewTicker(2 * time.Second)
	defer keepalive.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case frame, ok := <-ch:
			if !ok {
				return
			}
			if len(frame) == 0 {
				continue
			}
			if err := writeMJPEGFrame(w, frame); err != nil {
				return
			}
			flusher.Flush()
			drained := 0
		drain:
			for drained < 8 {
				select {
				case next, ok := <-ch:
					if !ok {
						return
					}
					if len(next) > 0 {
						frame = next
						drained++
					}
				default:
					break drain
				}
			}
			_ = frame
		case <-keepalive.C:
			if frame, _ := h.stream.LatestByCamera(cameraID); len(frame) > 0 {
				if err := writeMJPEGFrame(w, frame); err != nil {
					return
				}
				flusher.Flush()
			}
		}
	}
}

func writeMJPEGFrame(w http.ResponseWriter, frame []byte) error {
	if _, err := fmt.Fprintf(w, "--frame\r\nContent-Type: image/jpeg\r\nContent-Length: %d\r\n\r\n", len(frame)); err != nil {
		return err
	}
	if _, err := w.Write(frame); err != nil {
		return err
	}
	_, err := w.Write([]byte("\r\n"))
	return err
}
