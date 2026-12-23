package main

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	gcs "cloud.google.com/go/storage"
)

type blockingCloud struct {
	mu      sync.Mutex
	objects map[string]*gcs.ObjectAttrs
	entered chan struct{}
	release chan struct{}
}

func (c *blockingCloud) Attrs(_ context.Context, key string) (*gcs.ObjectAttrs, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if obj := c.objects[key]; obj != nil {
		return obj, nil
	}
	return nil, gcs.ErrObjectNotExist
}
func (c *blockingCloud) Upload(_ context.Context, key, path string, metadata map[string]string) (*gcs.ObjectAttrs, error) {
	c.entered <- struct{}{}
	<-c.release
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	crc, err := checksumCRC32C(path)
	if err != nil {
		return nil, err
	}
	obj := &gcs.ObjectAttrs{Size: info.Size(), Generation: 42, Metadata: metadata, CRC32C: crc}
	c.mu.Lock()
	c.objects[key] = obj
	c.mu.Unlock()
	return obj, nil
}

func TestCloudScanRunsConfiguredNumberOfWorkers(t *testing.T) {
	w, source, markerPath, _ := setup(t)
	marker(t, markerPath, "16")
	second := filepath.Join(filepath.Dir(source), "second.mp4")
	if err := os.WriteFile(second, []byte("recorded content"), 0644); err != nil {
		t.Fatal(err)
	}
	secondMarker := filepath.Join(filepath.Dir(markerPath), "second.mp4.complete")
	marker(t, secondMarker, "16")
	third := filepath.Join(filepath.Dir(source), "third.mp4")
	if err := os.WriteFile(third, []byte("recorded content"), 0644); err != nil {
		t.Fatal(err)
	}
	marker(t, filepath.Join(filepath.Dir(markerPath), "third.mp4.complete"), "16")
	c := &blockingCloud{objects: make(map[string]*gcs.ObjectAttrs), entered: make(chan struct{}, 3), release: make(chan struct{})}
	w.cloud = c
	w.uploadWorkers = 2
	done := make(chan error, 1)
	go func() { done <- w.scan() }()
	for i := 0; i < 2; i++ {
		select {
		case <-c.entered:
		case <-time.After(3 * time.Second):
			close(c.release)
			<-done
			t.Fatal("expected two concurrent uploads")
		}
	}
	select {
	case <-c.entered:
		close(c.release)
		<-done
		t.Fatal("more uploads ran than configured")
	case <-time.After(200 * time.Millisecond):
	}
	close(c.release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if status(t, w).Status != "uploaded" {
		t.Fatal("first upload did not complete")
	}
	data, err := os.ReadFile(filepath.Join(w.states, "truck001", "cam01", "main", "second.mp4.json"))
	if err != nil || len(data) == 0 {
		t.Fatalf("second upload state missing: %v", err)
	}
}
