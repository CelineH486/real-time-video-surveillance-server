package services

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSnapshotUsesCompleteQueryToken(t *testing.T) {
	s := NewSnapshotService()
	want := strings.Repeat("x", 250)
	s.capture = func(_ context.Context, input string) ([]byte, error) {
		u, err := url.Parse(input)
		if err != nil {
			return nil, err
		}
		if u.User != nil || u.Query().Get("token") != want {
			t.Error("snapshot did not preserve the complete token in the query")
		}
		return []byte{0xff, 0xd8, 0xff, 0xd9}, nil
	}
	if _, _, err := s.Get(context.Background(), "truck", "cam", "user", want); err != nil {
		t.Fatal(err)
	}
}

func TestSnapshotSharedAndCached(t *testing.T) {
	s := NewSnapshotService()
	started, release := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	s.capture = func(context.Context, string) ([]byte, error) {
		calls.Add(1)
		close(started)
		<-release
		return []byte{0xff, 0xd8, 0xff, 0xd9}, nil
	}
	var wg sync.WaitGroup
	wg.Add(2)
	for i := 0; i < 2; i++ {
		go func() {
			defer wg.Done()
			if _, _, err := s.Get(context.Background(), "truck", "cam", "user", "token"); err != nil {
				t.Error(err)
			}
		}()
		if i == 0 {
			<-started
		}
	}
	close(release)
	wg.Wait()
	if _, _, err := s.Get(context.Background(), "truck", "cam", "other", "other-token"); err != nil {
		t.Fatal(err)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("captures = %d, want 1", got)
	}
}

func TestSnapshotLimitAndFailureBackoff(t *testing.T) {
	s := NewSnapshotService()
	started, release := make(chan struct{}, 2), make(chan struct{})
	s.capture = func(context.Context, string) ([]byte, error) {
		started <- struct{}{}
		<-release
		return nil, errors.New("offline")
	}
	var wg sync.WaitGroup
	for _, cam := range []string{"one", "two"} {
		wg.Add(1)
		go func() { defer wg.Done(); _, _, _ = s.Get(context.Background(), "truck", cam, "user", "token") }()
	}
	<-started
	<-started
	if _, _, err := s.Get(context.Background(), "truck", "three", "user", "token"); !errors.Is(err, ErrSnapshotBusy) {
		t.Fatalf("got %v", err)
	}
	close(release)
	wg.Wait()
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.entries) != 2 {
		t.Fatal("failed captures should be throttled")
	}
}

func TestSnapshotCacheExpires(t *testing.T) {
	s := NewSnapshotService()
	s.entries["truck/cam"] = &snapshotEntry{data: []byte{1}, at: time.Now().Add(-61 * time.Second)}
	s.capture = func(context.Context, string) ([]byte, error) { return []byte{0xff, 0xd8, 0xff, 0xd9}, nil }
	data, _, err := s.Get(context.Background(), "truck", "cam", "user", "token")
	if err != nil || len(data) != 4 {
		t.Fatalf("snapshot: %v %v", data, err)
	}
}
