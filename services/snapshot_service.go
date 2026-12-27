package services

import (
	"context"
	"errors"
	"net/url"
	"os/exec"
	"sync"
	"time"
)

var ErrSnapshotBusy = errors.New("snapshot capacity is busy")

type snapshotEntry struct {
	data []byte
	at   time.Time
	done chan struct{}
	err  error
}

// SnapshotService keeps a small, short-lived in-memory cache and limits FFmpeg
// processes. Work only starts when a viewer requests a snapshot.
type SnapshotService struct {
	mu      sync.Mutex
	entries map[string]*snapshotEntry
	slots   chan struct{}
	capture func(context.Context, string) ([]byte, error)
}

func NewSnapshotService() *SnapshotService {
	return &SnapshotService{entries: make(map[string]*snapshotEntry), slots: make(chan struct{}, 2), capture: captureSnapshot}
}

func captureSnapshot(ctx context.Context, input string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "ffmpeg", "-hide_banner", "-loglevel", "error", "-rtsp_transport", "tcp", "-threads", "1", "-i", input, "-frames:v", "1", "-vf", "scale=320:-2", "-f", "image2pipe", "-vcodec", "mjpeg", "-threads", "1", "pipe:1")
	return cmd.Output()
}

// Get shares a capture for the same camera across authorized viewers.
func (s *SnapshotService) Get(ctx context.Context, truck, camera, user, token string) ([]byte, time.Time, error) {
	key := truck + "/" + camera
	now := time.Now()
	s.mu.Lock()
	for k, e := range s.entries {
		if e.done == nil && now.Sub(e.at) > 2*time.Minute {
			delete(s.entries, k)
		}
	}
	if e := s.entries[key]; e != nil {
		if e.done != nil {
			done := e.done
			s.mu.Unlock()
			select {
			case <-done:
				return e.data, e.at, e.err
			case <-ctx.Done():
				return nil, time.Time{}, ctx.Err()
			}
		}
		if now.Sub(e.at) < time.Minute {
			data, at, err := e.data, e.at, e.err
			s.mu.Unlock()
			return data, at, err
		}
		delete(s.entries, key)
	}
	if len(s.entries) >= 512 {
		s.mu.Unlock()
		return nil, time.Time{}, ErrSnapshotBusy
	}
	select {
	case s.slots <- struct{}{}:
	default:
		s.mu.Unlock()
		return nil, time.Time{}, ErrSnapshotBusy
	}
	entry := &snapshotEntry{done: make(chan struct{})}
	s.entries[key] = entry
	s.mu.Unlock()
	u := &url.URL{Scheme: "rtsp", Host: "mediamtx:8554", Path: "/" + truck + "/" + camera + "/main", RawQuery: url.Values{"token": []string{token}}.Encode()}
	captureCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	data, err := s.capture(captureCtx, u.String())
	cancel()
	if err == nil && (len(data) < 4 || len(data) > 1<<20 || data[0] != 0xff || data[1] != 0xd8) {
		err = errors.New("invalid snapshot")
	}
	s.mu.Lock()
	entry.data, entry.at, entry.err = data, time.Now(), err
	close(entry.done)
	entry.done = nil
	time.AfterFunc(2*time.Minute, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.entries[key] == entry {
			delete(s.entries, key)
		}
	})
	s.mu.Unlock()
	<-s.slots
	return data, entry.at, err
}
