package services

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallerPackageService_BuildsTruckTarGzWithoutFormalCredentials(t *testing.T) {
	dir := t.TempDir()
	for _, file := range []string{"bin/vehicle-agent", "bin/gps-agent", "scripts/camera-agent", "scripts/camera-agent-lib.sh", "scripts/configure-wifi.sh", "scripts/configure-cellular.sh"} {
		path := filepath.Join(dir, file)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("test"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	svc := NewInstallerPackageService("https://api.example.com", "rtsp://stream.example.com:8554", dir)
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
		"install.sh", "bin/vehicle-agent", "bin/gps-agent", "scripts/camera-agent", "scripts/camera-agent-lib.sh", "scripts/configure-wifi.sh", "scripts/configure-cellular.sh",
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

	if err := os.Remove(filepath.Join(dir, "bin/gps-agent")); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.BuildTarGz(InstallerPackageParams{TruckID: "truck", RegistrationToken: "token"}); err == nil || !strings.Contains(err.Error(), "bin/gps-agent") {
		t.Fatal("missing GPS binary must block download")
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
	for _, setting := range []string{
		"CAMERA_MAIN_HEIGHT=480", "CAMERA_MAIN_FPS=10", "CAMERA_MAIN_BITRATE=800k",
		"CAMERA_MAIN_BUFFER=1600k", "CAMERA_MAIN_GOP=20", "CAMERA_SUB_ENABLED=false", "CAMERA_SUB_HEIGHT=360",
		"CAMERA_SUB_FPS=4", "CAMERA_SUB_BITRATE=150k", "CAMERA_SUB_BUFFER=300k", "CAMERA_SUB_GOP=8",
	} {
		if !strings.Contains(cfg, "\n"+setting+"\n") {
			t.Errorf("truck-config.env missing stream setting %s", setting)
		}
	}

	ahd := files["config/ahd-mapping.env"]
	if !strings.Contains(ahd, "cam01=/dev/video11") || !strings.Contains(ahd, "cam08=/dev/video0") {
		t.Errorf("ahd-mapping.env missing expected LPA3588 mapping: %s", ahd)
	}
	testInstallerDependencySelection(t, files["install.sh"])
}

func testInstallerDependencySelection(t *testing.T, script string) {
	t.Helper()
	start := strings.Index(script, "missing_packages=()")
	end := strings.Index(script, "install -d -m 0755 /etc/vehicle-agent")
	if start < 0 || end <= start {
		t.Fatal("installer dependency section not found")
	}
	fragment := script[start:end]
	for _, tc := range []struct {
		name          string
		ffmpegPresent bool
		pluginPresent bool
		wantInstall   string
	}{
		{"all present", true, true, ""},
		{"only ffmpeg missing", false, true, "install -y --no-install-recommends ffmpeg"},
		{"plugin missing", true, false, "install -y --no-install-recommends gstreamer1.0-plugins-good"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			write := func(name, content string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0755); err != nil {
					t.Fatal(err)
				}
			}
			for _, name := range []string{"v4l2-ctl", "gst-launch-1.0", "ffmpeg-template"} {
				write(name, "#!/bin/sh\nexit 0\n")
			}
			if tc.ffmpegPresent {
				write("ffmpeg", "#!/bin/sh\nexit 0\n")
			}
			write("gst-inspect-1.0", "#!/bin/sh\n[ -f \"$GST_FLAG\" ]\n")
			write("apt-get", "#!/bin/sh\nprintf '%s\\n' \"$*\" >> \"$APT_LOG\"\nif [ \"$1\" = install ]; then /bin/cp \"$FAKE_BIN/ffmpeg-template\" \"$FAKE_BIN/ffmpeg\"; : > \"$GST_FLAG\"; fi\n")
			flag := filepath.Join(dir, "plugin-present")
			if tc.pluginPresent {
				if err := os.WriteFile(flag, nil, 0600); err != nil {
					t.Fatal(err)
				}
			}
			logPath := filepath.Join(dir, "apt.log")
			cmd := exec.Command("/bin/bash", "-e", "-c", fragment)
			cmd.Env = append(os.Environ(), "PATH="+dir, "FAKE_BIN="+dir, "GST_FLAG="+flag, "APT_LOG="+logPath)
			if output, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("dependency selection failed: %v: %s", err, output)
			}
			log, err := os.ReadFile(logPath)
			if err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			if tc.wantInstall == "" && len(log) != 0 {
				t.Fatalf("unexpected apt calls: %s", log)
			}
			if tc.wantInstall != "" && string(log) != "update\n"+tc.wantInstall+"\n" {
				t.Fatalf("unexpected apt calls: %s", log)
			}
		})
	}
}
