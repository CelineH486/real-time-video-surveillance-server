package services

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type InstallerPackageParams struct {
	TruckID           string
	DisplayID         int
	CustomName        string
	RegistrationToken string
}

type InstallerPackageService struct {
	apiBaseURL     string
	mediaServerURL string
	assetsDir      string
}

func NewInstallerPackageService(apiBaseURL, mediaServerURL, assetsDir string) *InstallerPackageService {
	return &InstallerPackageService{
		apiBaseURL:     strings.TrimRight(strings.TrimSpace(apiBaseURL), "/"),
		mediaServerURL: strings.TrimRight(strings.TrimSpace(mediaServerURL), "/"),
		assetsDir:      strings.TrimSpace(assetsDir),
	}
}

func (s *InstallerPackageService) BuildTarGz(params InstallerPackageParams) ([]byte, error) {
	if strings.TrimSpace(params.TruckID) == "" || strings.TrimSpace(params.RegistrationToken) == "" {
		return nil, fmt.Errorf("truckId and registrationToken are required")
	}

	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	now := time.Now().UTC()

	addFile := func(name string, content []byte, mode int64) error {
		hdr := &tar.Header{
			Name:    name,
			Mode:    mode,
			Size:    int64(len(content)),
			ModTime: now,
		}
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		_, err := tw.Write(content)
		return err
	}

	truckConfig := fmt.Sprintf(`# Auto-generated Vehicle Agent configuration
# Internal identifier is always Truck UUID (never displayId).
TRUCK_ID=%s
API_BASE_URL=%s
MEDIA_SERVER_URL=%s
REGISTRATION_TOKEN=%s
POLL_INTERVAL=10s
# Configurable hybrid encoder: auto | mpp | x264
CAMERA_ENCODER=auto
CAMERA_FOURCC=UYVY
CAMERA_PIXEL_FORMAT=uyvy422
CAMERA_WIDTH=1920
CAMERA_HEIGHT=1080
CAMERA_FPS=25
CAMERA_RETRY_SECONDS=5
GPS_SERIAL_PORT=/dev/ttyUSB1
GPS_CONTROL_PORT=/dev/ttyUSB2
GPS_UPLOAD_INTERVAL=1s
GPS_AUTO_START=true
GPS_CONFIGURE_SERIAL=false
`, params.TruckID, s.apiBaseURL, s.mediaServerURL, params.RegistrationToken)

	ahdMapping := `# LPA3588 / RK3588 verified single-camera AHD device mapping
cam01=/dev/video11
cam02=/dev/video12
cam03=/dev/video13
cam04=/dev/video14
cam05=/dev/video3
cam06=/dev/video2
cam07=/dev/video1
cam08=/dev/video0
`

	installScript := `#!/usr/bin/env bash
set -euo pipefail

if [[ "${EUID}" -ne 0 ]]; then
  echo "Please run as root: sudo ./install.sh" >&2
  exit 1
fi

script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"

install -d -m 0755 /etc/vehicle-agent /etc/vehicle-agent/cameras /usr/local/lib/vehicle-agent
install -m 0600 "${script_dir}/config/truck-config.env" /etc/vehicle-agent/truck-config.env
install -m 0644 "${script_dir}/config/ahd-mapping.env" /etc/vehicle-agent/ahd-mapping.env

# Generate per-camera env files from ahd-mapping.env
while IFS='=' read -r cam_id dev_path; do
  [[ -z "${cam_id}" || "${cam_id}" == \#* ]] && continue
  cat > "/etc/vehicle-agent/cameras/${cam_id}.env" <<EOF
CAMERA_ID=${cam_id}
CAMERA_DEVICE=${dev_path}
EOF
  chmod 0644 "/etc/vehicle-agent/cameras/${cam_id}.env"
done < /etc/vehicle-agent/ahd-mapping.env

# Install binaries & scripts if bundled
for bin_name in vehicle-agent gps-agent; do
  if [[ -f "${script_dir}/bin/${bin_name}" ]]; then
    install -m 0755 "${script_dir}/bin/${bin_name}" "/usr/local/bin/${bin_name}"
  fi
done
if [[ -f "${script_dir}/scripts/camera-agent" ]]; then
  install -m 0755 "${script_dir}/scripts/camera-agent" /usr/local/bin/camera-agent
fi
if [[ -f "${script_dir}/scripts/camera-agent-lib.sh" ]]; then
  install -m 0644 "${script_dir}/scripts/camera-agent-lib.sh" /usr/local/lib/vehicle-agent/camera-agent-lib.sh
fi

install -m 0644 "${script_dir}/systemd/vehicle-agent.service" /etc/systemd/system/vehicle-agent.service
install -m 0644 "${script_dir}/systemd/gps-agent.service" /etc/systemd/system/gps-agent.service
install -m 0644 "${script_dir}/systemd/camera-agent@.service" /etc/systemd/system/camera-agent@.service

# Perform one-time registration to obtain per-truck formal credential (0600)
if [[ -x /usr/local/bin/vehicle-agent ]]; then
  /usr/local/bin/vehicle-agent --register --config /etc/vehicle-agent/truck-config.env --credentials /etc/vehicle-agent/credentials.env
else
  echo "WARNING: /usr/local/bin/vehicle-agent not found; place ARM64 binary and run registration manually." >&2
  exit 2
fi

systemctl daemon-reload
systemctl enable --now vehicle-agent.service
systemctl enable --now gps-agent.service

echo "Vehicle Agent installed and registered successfully."
`

	vehicleService := `[Unit]
Description=Vehicle Agent Control Daemon
After=NetworkManager.service network-online.target
Wants=NetworkManager.service network-online.target

[Service]
Type=simple
EnvironmentFile=/etc/vehicle-agent/truck-config.env
EnvironmentFile=/etc/vehicle-agent/credentials.env
ExecStart=/usr/local/bin/vehicle-agent --config /etc/vehicle-agent/truck-config.env --credentials /etc/vehicle-agent/credentials.env
Restart=always
RestartSec=5

[Install]
WantedBy=multi-user.target
`

	gpsService := `[Unit]
Description=Truck GPS location uploader
After=network-online.target vehicle-agent.service
Wants=network-online.target

[Service]
Type=simple
EnvironmentFile=/etc/vehicle-agent/truck-config.env
EnvironmentFile=/etc/vehicle-agent/credentials.env
ExecStart=/usr/local/bin/gps-agent
Restart=always
RestartSec=5

[Install]
WantedBy=multi-user.target
`

	cameraTemplateService := `[Unit]
Description=AHD camera stream publisher (%i)
After=NetworkManager.service network-online.target
Wants=NetworkManager.service network-online.target

[Service]
Type=simple
EnvironmentFile=/etc/vehicle-agent/truck-config.env
EnvironmentFile=/etc/vehicle-agent/credentials.env
EnvironmentFile=/etc/vehicle-agent/cameras/%i.env
ExecStart=/usr/local/bin/camera-agent
Restart=always
RestartSec=5

[Install]
WantedBy=multi-user.target
`

	displayLabel := fmt.Sprintf("Truck-%d", params.DisplayID)
	if strings.TrimSpace(params.CustomName) != "" {
		displayLabel = fmt.Sprintf("%s（Truck-%d）", strings.TrimSpace(params.CustomName), params.DisplayID)
	}
	readme := fmt.Sprintf(`Vehicle Agent Installer Package
===============================
Truck: %s
Truck UUID: %s

Installation Steps (on LPA3588 / RK3588 Linux ARM64):
1. Copy this .tar.gz archive via USB to the vehicle computer.
2. Extract:
   tar -xzf truck-%d-installer.tar.gz -C /tmp/truck-installer
3. Run installer as root:
   cd /tmp/truck-installer && sudo ./install.sh
4. Verify services:
   sudo systemctl status vehicle-agent.service gps-agent.service
   journalctl -u vehicle-agent.service -n 50 --no-pager

Notes:
- The one-time registration token in config/truck-config.env expires in 24 hours
  and is automatically scrubbed after successful registration.
- Formal device credentials are stored in /etc/vehicle-agent/credentials.env (mode 0600).
- To switch encoder mode, edit CAMERA_ENCODER (auto | mpp | x264) in /etc/vehicle-agent/truck-config.env.
`, displayLabel, params.TruckID, params.DisplayID)

	entries := []struct {
		name string
		data string
		mode int64
	}{
		{"install.sh", installScript, 0o755},
		{"config/truck-config.env", truckConfig, 0o600},
		{"config/ahd-mapping.env", ahdMapping, 0o644},
		{"systemd/vehicle-agent.service", vehicleService, 0o644},
		{"systemd/gps-agent.service", gpsService, 0o644},
		{"systemd/camera-agent@.service", cameraTemplateService, 0o644},
		{"README.txt", readme, 0o644},
	}
	for _, e := range entries {
		if err := addFile(e.name, []byte(e.data), e.mode); err != nil {
			return nil, err
		}
	}

	// Optionally bundle prebuilt ARM64 binaries & camera-agent scripts from assetsDir
	if s.assetsDir != "" {
		optionalAssets := []struct {
			src  string
			dest string
			mode int64
		}{
			{filepath.Join(s.assetsDir, "bin", "vehicle-agent"), "bin/vehicle-agent", 0o755},
			{filepath.Join(s.assetsDir, "bin", "gps-agent"), "bin/gps-agent", 0o755},
			{filepath.Join(s.assetsDir, "scripts", "camera-agent"), "scripts/camera-agent", 0o755},
			{filepath.Join(s.assetsDir, "scripts", "camera-agent-lib.sh"), "scripts/camera-agent-lib.sh", 0o644},
		}
		for _, asset := range optionalAssets {
			raw, err := os.ReadFile(asset.src)
			if err == nil {
				if err := addFile(asset.dest, raw, asset.mode); err != nil {
					return nil, err
				}
			}
		}
	}

	if err := tw.Close(); err != nil {
		return nil, err
	}
	if err := gz.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
