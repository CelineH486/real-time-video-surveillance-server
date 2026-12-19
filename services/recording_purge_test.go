package services

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

type stubCloudPrefixDeleter struct {
	deletedPrefixes []string
	err             error
}

func (s *stubCloudPrefixDeleter) DeletePrefix(_ context.Context, prefix string) error {
	s.deletedPrefixes = append(s.deletedPrefixes, prefix)
	return s.err
}

func TestRecordingPurger_DeletesLocalDirectoriesAndCloudPrefix(t *testing.T) {
	base := t.TempDir()
	recDir := filepath.Join(base, "recordings")
	statusDir := filepath.Join(base, "recording-status")
	stateDir := filepath.Join(base, "upload-state")
	simDir := filepath.Join(base, "sim-bucket")

	truckID := "truck-purge-1"
	for _, dir := range []string{recDir, statusDir, stateDir, simDir} {
		target := filepath.Join(dir, truckID, "cam01", "main")
		if err := os.MkdirAll(target, 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(filepath.Join(target, "clip.mp4"), []byte("data"), 0o644); err != nil {
			t.Fatalf("write file: %v", err)
		}
		// Ensure another truck's files are untouched
		other := filepath.Join(dir, "other-truck", "cam01", "main")
		if err := os.MkdirAll(other, 0o755); err != nil {
			t.Fatalf("mkdir other: %v", err)
		}
		if err := os.WriteFile(filepath.Join(other, "keep.mp4"), []byte("keep"), 0o644); err != nil {
			t.Fatalf("write other: %v", err)
		}
	}

	cloud := &stubCloudPrefixDeleter{}
	purger := NewTruckRecordingPurger([]string{recDir, statusDir, stateDir, simDir}, cloud)
	if err := purger.PurgeTruckRecordings(context.Background(), truckID); err != nil {
		t.Fatalf("PurgeTruckRecordings error = %v", err)
	}

	for _, dir := range []string{recDir, statusDir, stateDir, simDir} {
		if _, err := os.Stat(filepath.Join(dir, truckID)); !os.IsNotExist(err) {
			t.Errorf("expected %s/%s to be removed", dir, truckID)
		}
		if _, err := os.Stat(filepath.Join(dir, "other-truck", "cam01", "main", "keep.mp4")); err != nil {
			t.Errorf("other-truck file should remain intact: %v", err)
		}
	}
	if len(cloud.deletedPrefixes) != 1 || cloud.deletedPrefixes[0] != truckID+"/" {
		t.Errorf("cloud deletedPrefixes = %v, want [%s/]", cloud.deletedPrefixes, truckID)
	}
}

func TestRecordingPurger_PropagatesCloudError(t *testing.T) {
	cloud := &stubCloudPrefixDeleter{err: errors.New("gcs timeout")}
	purger := NewTruckRecordingPurger([]string{t.TempDir()}, cloud)
	if err := purger.PurgeTruckRecordings(context.Background(), "truck-fail"); err == nil {
		t.Fatal("expected error when cloud deletion fails, got nil")
	}
}
