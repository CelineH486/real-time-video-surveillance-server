package services

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"io"
	"strings"
	"testing"
)

func TestInstallerPackageService_BuildsTruckTarGzWithoutFormalCredentials(t *testing.T) {
	svc := NewInstallerPackageService("https://api.example.com", "rtsp://stream.example.com:8554", "")
	data, err := svc.BuildTarGz(InstallerPackageParams{
		TruckID:           "11111111-2222-4333-8444-555555555555",
		DisplayID:         7,
		CustomName:        "台北一號巡邏車",
		RegistrationToken: "one-time-reg-token-xyz",
	})
	if err != nil {
		t.Fatalf("BuildTarGz error = %v", err)
	}

	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("gzip.NewReader: %v", err)
	}
	defer gz.Close()

	tr := tar.NewReader(gz)
	files := map[string]string{}
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("tar.Next: %v", err)
		}
		content, err := io.ReadAll(tr)
		if err != nil {
			t.Fatalf("read %s: %v", hdr.Name, err)
		}
		files[hdr.Name] = string(content)
	}

	requiredFiles := []string{
		"install.sh",
		"config/truck-config.env",
		"config/ahd-mapping.env",
		"systemd/vehicle-agent.service",
		"systemd/gps-agent.service",
		"systemd/camera-agent@.service",
		"README.txt",
	}
	for _, name := range requiredFiles {
		if _, ok := files[name]; !ok {
			t.Errorf("missing required file %q in installer package", name)
		}
	}

	cfg := files["config/truck-config.env"]
	if !strings.Contains(cfg, "TRUCK_ID=11111111-2222-4333-8444-555555555555") {
		t.Errorf("truck-config.env missing TRUCK_ID: %s", cfg)
	}
	if !strings.Contains(cfg, "REGISTRATION_TOKEN=one-time-reg-token-xyz") {
		t.Errorf("truck-config.env missing REGISTRATION_TOKEN: %s", cfg)
	}
	if strings.Contains(cfg, "DEVICE_TOKEN=") {
		t.Errorf("installer package MUST NOT contain formal DEVICE_TOKEN: %s", cfg)
	}
	if !strings.Contains(cfg, "CAMERA_ENCODER=auto") {
		t.Errorf("truck-config.env should include configurable CAMERA_ENCODER=auto: %s", cfg)
	}

	ahd := files["config/ahd-mapping.env"]
	if !strings.Contains(ahd, "cam01=/dev/video11") || !strings.Contains(ahd, "cam08=/dev/video0") {
		t.Errorf("ahd-mapping.env missing expected LPA3588 mapping: %s", ahd)
	}
}
