package services

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"real-time-video-surveillance-system/storage"
)

type CloudPrefixDeleter interface {
	DeletePrefix(ctx context.Context, prefix string) error
}

type TruckRecordingPurger struct {
	localRoots []string
	cloud      CloudPrefixDeleter
}

func NewTruckRecordingPurger(localRoots []string, cloud CloudPrefixDeleter) *TruckRecordingPurger {
	cleaned := make([]string, 0, len(localRoots))
	for _, root := range localRoots {
		if trimmed := strings.TrimSpace(root); trimmed != "" {
			cleaned = append(cleaned, trimmed)
		}
	}
	return &TruckRecordingPurger{
		localRoots: cleaned,
		cloud:      cloud,
	}
}

func NewTruckRecordingPurgerFromEnv(ctx context.Context) (*TruckRecordingPurger, error) {
	roots := []string{
		strings.TrimSpace(os.Getenv("RECORDINGS_DIR")),
		strings.TrimSpace(os.Getenv("RECORDING_STATUS_DIR")),
		strings.TrimSpace(os.Getenv("UPLOAD_STATE_DIR")),
		strings.TrimSpace(os.Getenv("SIMULATED_BUCKET_DIR")),
	}
	// Default MediaMTX recording paths if not overridden
	if roots[0] == "" {
		roots[0] = "/recordings"
	}
	if roots[1] == "" {
		roots[1] = "/recording-status"
	}

	var cloud CloudPrefixDeleter
	if bucket := strings.TrimSpace(os.Getenv("GCS_BUCKET")); bucket != "" {
		c, err := storage.NewCloud(ctx, bucket)
		if err != nil {
			return nil, fmt.Errorf("init GCS client for recording purge: %w", err)
		}
		cloud = c
	}
	return NewTruckRecordingPurger(roots, cloud), nil
}

// PurgeTruckRecordings immediately removes all local recording/state directories
// and cloud objects under <truckID>/, bypassing any 7-day retention window.
func (p *TruckRecordingPurger) PurgeTruckRecordings(ctx context.Context, truckID string) error {
	if truckID == "" || strings.ContainsAny(truckID, `/\`) || strings.Contains(truckID, "..") {
		return fmt.Errorf("invalid truck ID for recording purge")
	}
	for _, root := range p.localRoots {
		target := filepath.Join(root, truckID)
		if err := os.RemoveAll(target); err != nil {
			return fmt.Errorf("remove local recording dir %s: %w", target, err)
		}
	}
	if p.cloud != nil {
		if err := p.cloud.DeletePrefix(ctx, truckID+"/"); err != nil {
			return err
		}
	}
	return nil
}
