package service

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	maxFFmpegStderrBytes = 4096
	streamErrTailBytes   = 300
)

type CameraStreamInfo struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Source string `json:"source"`
	Active bool   `json:"active"`
	Mode   string `json:"mode"`
}

// VideoStreamService manages ffmpeg MJPEG streams per camera.
type VideoStreamService struct {
	mode    string
	mu      sync.RWMutex
	streams map[string]*cameraStream
}

type cameraStream struct {
	id, label, source, mode string
	mu      sync.RWMutex
	latest  []byte
	subs    map[chan []byte]struct{}
	seq     uint64
	active  bool
}

func NewVideoStreamService(source string) *VideoStreamService {
	return NewVideoStreamServiceWithMode(source, "demo")
}

func NewVideoStreamServiceWithMode(source, mode string) *VideoStreamService {
	s := &VideoStreamService{mode: normalizeMode(mode), streams: make(map[string]*cameraStream)}
	src := strings.TrimSpace(source)
	if src != "" {
		s.streams["cam01"] = &cameraStream{id: "cam01", label: "Cam 01", source: src, mode: s.mode, subs: make(map[chan []byte]struct{})}
	}
	return s
}

func NewMultiVideoStreamService(cams []struct{ ID, Label, Source string }, mode string) *VideoStreamService {
	s := &VideoStreamService{mode: normalizeMode(mode), streams: make(map[string]*cameraStream)}
	for _, c := range cams {
		id := strings.TrimSpace(c.ID)
		src := strings.TrimSpace(c.Source)
		if id == "" || src == "" {
			continue
		}
		label := strings.TrimSpace(c.Label)
		if label == "" { label = strings.ToUpper(id) }
		s.streams[id] = &cameraStream{id: id, label: label, source: src, mode: s.mode, subs: make(map[chan []byte]struct{})}
	}
	return s
}

func normalizeMode(mode string) string {
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode == "production" { return "production" }
	return "demo"
}

func (s *VideoStreamService) Mode() string { return normalizeMode(s.mode) }

func (s *VideoStreamService) Source() string {
	s.mu.RLock(); defer s.mu.RUnlock()
	if c, ok := s.streams["cam01"]; ok { return c.source }
	for _, c := range s.streams { return c.source }
	return ""
}

func (s *VideoStreamService) camera(id string) *cameraStream {
	if strings.TrimSpace(id) == "" { id = "cam01" }
	s.mu.RLock(); defer s.mu.RUnlock()
	return s.streams[id]
}

func (s *VideoStreamService) LatestByCamera(cameraID string) ([]byte, uint64) {
	c := s.camera(cameraID)
	if c == nil { return nil, 0 }
	return c.latestFrame()
}
func (s *VideoStreamService) Latest() ([]byte, uint64) { return s.LatestByCamera("cam01") }

func (s *VideoStreamService) SubscribeByCamera(cameraID string) (chan []byte, bool) {
	c := s.camera(cameraID)
	if c == nil { return nil, false }
	return c.subscribe(), true
}
func (s *VideoStreamService) Subscribe() chan []byte { ch, _ := s.SubscribeByCamera("cam01"); return ch }

func (s *VideoStreamService) UnsubscribeByCamera(cameraID string, ch chan []byte) {
	c := s.camera(cameraID)
	if c != nil { c.unsubscribe(ch) }
}
func (s *VideoStreamService) Unsubscribe(ch chan []byte) { s.UnsubscribeByCamera("cam01", ch) }

func (s *VideoStreamService) Cameras() []CameraStreamInfo {
	s.mu.RLock(); defer s.mu.RUnlock()
	out := make([]CameraStreamInfo, 0, len(s.streams))
	for _, c := range s.streams {
		c.mu.RLock()
		out = append(out, CameraStreamInfo{ID: c.id, Label: c.label, Source: c.source, Active: c.active, Mode: c.mode})
		c.mu.RUnlock()
	}
	// stable order cam01..cam03
	if len(out) > 1 {
		// tiny manual sort by id
		for i:=0;i<len(out);i++{ for j:=i+1;j<len(out);j++{ if out[j].ID < out[i].ID { out[i],out[j]=out[j],out[i] } } }
	}
	return out
}

// Run starts a supervisor per camera. It never crashes on bad/offline source.
func (s *VideoStreamService) Run(ctx context.Context) {
	s.mu.RLock()
	cams := make([]*cameraStream, 0, len(s.streams))
	for _, c := range s.streams { cams = append(cams, c) }
	s.mu.RUnlock()
	if len(cams) == 0 {
		log.Printf("[stream] no camera sources configured; stream disabled")
		return
	}
	var wg sync.WaitGroup
	for _, c := range cams {
		wg.Add(1)
		go func(cam *cameraStream) { defer wg.Done(); cam.run(ctx) }(c)
	}
	<-ctx.Done()
	wg.Wait()
}

func (c *cameraStream) latestFrame() ([]byte, uint64) {
	c.mu.RLock(); defer c.mu.RUnlock()
	if len(c.latest) == 0 { return nil, 0 }
	out := make([]byte, len(c.latest)); copy(out, c.latest)
	return out, c.seq
}
func (c *cameraStream) subscribe() chan []byte {
	ch := make(chan []byte, 1)
	c.mu.Lock(); c.subs[ch] = struct{}{}; c.mu.Unlock()
	return ch
}
func (c *cameraStream) unsubscribe(ch chan []byte) {
	c.mu.Lock()
	if _, ok := c.subs[ch]; ok { delete(c.subs, ch); close(ch) }
	c.mu.Unlock()
}
func (c *cameraStream) setActive(v bool) { c.mu.Lock(); c.active = v; c.mu.Unlock() }
func (c *cameraStream) publish(frame []byte) {
	c.mu.Lock()
	c.latest = frame; c.seq++; c.active = true
	for ch := range c.subs {
		select { case <-ch: default: }
		select { case ch <- frame: default: }
	}
	c.mu.Unlock()
}

func (c *cameraStream) run(ctx context.Context) {
	if strings.TrimSpace(c.source) == "" {
		log.Printf("[stream][%s] source kosong, kamera dilewati", c.id)
		return
	}
	backoff := time.Second
	for {
		if ctx.Err() != nil { c.setActive(false); return }
		started := time.Now()
		err := c.runOnce(ctx)
		if ctx.Err() != nil { c.setActive(false); return }
		c.setActive(false)
		if time.Since(started) > 10*time.Second { backoff = time.Second } // reset setelah stream stabil
		reason := "error"
		if err == nil || err == io.EOF { reason = "eof" }
		log.Printf("[stream][%s] ffmpeg %s: %v (restart in %s, mode=%s, src=%s)", c.id, reason, err, backoff, c.mode, c.source)
		select {
		case <-ctx.Done():
			c.setActive(false); return
		case <-time.After(backoff):
		}
		if reason == "eof" { backoff = 500 * time.Millisecond } else {
			backoff *= 2
			if backoff > 15*time.Second { backoff = 15 * time.Second }
		}
	}
}

func (c *cameraStream) runOnce(ctx context.Context) error {
	args := c.ffmpegArgs()
	cmd := exec.CommandContext(ctx, "ffmpeg", args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil { return err }
	stderr := newTailBuffer(maxFFmpegStderrBytes)
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil { return err }
	log.Printf("[stream][%s] ffmpeg started pid=%d src=%s", c.id, cmd.Process.Pid, c.source)
	errCh := make(chan error, 1)
	go func() {
		errCh <- scanMJPEG(stdout, func(frame []byte) {
			cp := make([]byte, len(frame)); copy(cp, frame); c.publish(cp)
		})
	}()
	var runErr error
	select {
	case <-ctx.Done():
		_ = cmd.Process.Kill(); _ = cmd.Wait(); return ctx.Err()
	case runErr = <-errCh:
		_ = cmd.Process.Kill(); _ = cmd.Wait()
	}
	if runErr != nil && runErr != io.EOF {
		msg := strings.TrimSpace(stderr.String())
		if msg != "" { return &streamErr{cause: runErr, stderr: msg} }
		return runErr
	}
	return io.EOF
}

type streamErr struct { cause error; stderr string }
func (e *streamErr) Error() string { return e.cause.Error() + ": " + e.stderr }

type tailBuffer struct { max int; buf bytes.Buffer }
func newTailBuffer(max int) *tailBuffer { if max <= 0 { max = maxFFmpegStderrBytes }; return &tailBuffer{max:max} }
func (t *tailBuffer) Write(p []byte) (int, error) {
	n := len(p)
	if t.max <= 0 { return n, nil }
	if len(p) >= t.max { t.buf.Reset(); _, _ = t.buf.Write(p[len(p)-t.max:]); return n, nil }
	if t.buf.Len()+len(p) <= t.max { _, _ = t.buf.Write(p); return n, nil }
	keep := append(t.buf.Bytes()[t.buf.Len()-(t.max-len(p)):], p...)
	t.buf.Reset(); _, _ = t.buf.Write(keep); return n, nil
}
func (t *tailBuffer) String() string {
	s := t.buf.String()
	if len(s) > streamErrTailBytes { s = s[len(s)-streamErrTailBytes:] }
	return s
}

func (c *cameraStream) resolveSource() string {
	src := strings.TrimSpace(c.source)
	if src == "" { return src }
	lower := strings.ToLower(src)
	if strings.HasPrefix(lower, "rtsp://") || strings.HasPrefix(lower, "rtsps://") || strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") || filepath.IsAbs(src) { return src }
	if _, err := os.Stat(src); err == nil { return src }
	for _, base := range []string{filepath.Join("..", ".."), filepath.Join(".."), "."} {
		p := filepath.Clean(filepath.Join(base, src))
		if _, err := os.Stat(p); err == nil { return p }
	}
	return src
}

func (c *cameraStream) ffmpegArgs() []string {
	src := c.resolveSource()
	args := []string{"-hide_banner", "-loglevel", "error"}
	lower := strings.ToLower(src)
	isStream := strings.HasPrefix(lower, "rtsp://") || strings.HasPrefix(lower, "rtsps://") || strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://")
	if c.mode == "production" {
		if strings.HasPrefix(lower, "rtsp://") || strings.HasPrefix(lower, "rtsps://") {
			args = append(args, "-rtsp_transport", "tcp", "-stimeout", "5000000")
		}
		args = append(args,
			"-reconnect", "1", "-reconnect_streamed", "1", "-reconnect_delay_max", "5",
			"-rw_timeout", "5000000", "-i", src,
		)
	} else {
		// Demo mode: -stream_loop -1 and -re MUST be before -i.
		if isStream {
			args = append(args, "-reconnect", "1", "-reconnect_streamed", "1", "-reconnect_delay_max", "5", "-i", src)
		} else {
			args = append(args, "-stream_loop", "-1", "-re", "-i", src)
		}
	}
	args = append(args, "-an", "-vf", "scale=1920:-2", "-f", "image2pipe", "-vcodec", "mjpeg", "-q:v", "5", "pipe:1")
	return args
}

func scanMJPEG(r io.Reader, onFrame func([]byte)) error {
	br := bufio.NewReaderSize(r, 256*1024)
	buf := make([]byte, 0, 256*1024)
	for {
		b, err := br.ReadByte()
		if err != nil { return err }
		buf = append(buf, b)
		n := len(buf)
		if n >= 2 && buf[n-2] == 0xFF && buf[n-1] == 0xD8 {
			if n > 2 { buf = append(buf[:0], 0xFF, 0xD8); n = 2 }
		}
		if n >= 2 && buf[n-2] == 0xFF && buf[n-1] == 0xD9 && n > 4 {
			frame := make([]byte, len(buf)); copy(frame, buf); onFrame(frame); buf = buf[:0]
		}
		if len(buf) > 10*1024*1024 { buf = buf[:0] }
	}
}
