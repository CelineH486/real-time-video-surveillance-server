package services

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"fmt"
	"net/url"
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

	if s.assetsDir == "" {
		return nil, fmt.Errorf("missing vehicle installer assets directory")
	}
	for _, endpoint := range []struct{ address, scheme string }{{s.apiBaseURL, "https"}, {s.mediaServerURL, "rtsp"}} {
		u, err := url.Parse(endpoint.address)
		if err != nil || u.Scheme != endpoint.scheme || u.Hostname() == "" || u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.User != nil || (u.Scheme == "rtsp" && u.Port() == "") {
			return nil, fmt.Errorf("invalid public %s installer endpoint", endpoint.scheme)
		}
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
# Initial stream profile: adjust after validating camera and uplink capacity.
CAMERA_MAIN_HEIGHT=480
CAMERA_MAIN_FPS=10
CAMERA_MAIN_BITRATE=800k
CAMERA_MAIN_BUFFER=1600k
CAMERA_MAIN_GOP=20
CAMERA_SUB_ENABLED=false
CAMERA_SUB_HEIGHT=360
CAMERA_SUB_FPS=4
CAMERA_SUB_BITRATE=150k
CAMERA_SUB_BUFFER=300k
CAMERA_SUB_GOP=8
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
  echo "Please run as root: sudo bash install.sh" >&2
  exit 1
fi

script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"

cd "${script_dir}"
[[ "$(uname -m)" == aarch64 ]] || { echo 'Linux ARM64 required'; exit 1; }
for file in bin/{vehicle-agent,gps-agent} scripts/{camera-agent,camera-agent-lib.sh,configure-wifi.sh,configure-cellular.sh} config/{truck-config,ahd-mapping}.env systemd/{vehicle-agent,gps-agent,camera-agent@}.service; do
  [[ -s "$file" ]] || { echo "Missing $file"; exit 1; }
done
if [[ -s /etc/vehicle-agent/credentials.env ]]; then
  echo 'Already registered. Check vehicle-agent.service before replacing credentials.'
  exit 1
fi
if systemctl is-active --quiet camera-agent.service || systemctl is-enabled --quiet camera-agent.service; then
  echo 'Legacy camera-agent.service detected. Resolve duplicate camera services first.'
  exit 1
fi
read -r -p 'Configure Wi-Fi? [y/N] ' wifi
if [[ "$wifi" == [Yy] ]]; then bash scripts/configure-wifi.sh; fi
read -r -p 'Configure Quectel 4G auto-connect? [y/N] ' cellular
if [[ "$cellular" == [Yy] ]]; then bash scripts/configure-cellular.sh; fi
# Install only missing components. Some vendor images include a working
# GStreamer plugin in packages that conflict with Ubuntu's newer good plugins.
missing_packages=()
if ! command -v ffmpeg >/dev/null 2>&1 || ! ffmpeg -version >/dev/null 2>&1; then
  missing_packages+=(ffmpeg)
fi
command -v v4l2-ctl >/dev/null 2>&1 || missing_packages+=(v4l-utils)
if ! command -v gst-launch-1.0 >/dev/null 2>&1 || ! command -v gst-inspect-1.0 >/dev/null 2>&1; then
  missing_packages+=(gstreamer1.0-tools)
fi
if ! command -v gst-inspect-1.0 >/dev/null 2>&1 || ! gst-inspect-1.0 v4l2src >/dev/null 2>&1; then
  missing_packages+=(gstreamer1.0-plugins-good)
fi
if ((${#missing_packages[@]})); then
  apt-get update
  apt-get install -y --no-install-recommends "${missing_packages[@]}"
fi
ffmpeg -version >/dev/null
command -v gst-launch-1.0 >/dev/null
command -v v4l2-ctl >/dev/null
gst-inspect-1.0 v4l2src >/dev/null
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

install -m 0755 bin/vehicle-agent bin/gps-agent scripts/camera-agent /usr/local/bin/
install -m 0644 scripts/camera-agent-lib.sh /usr/local/lib/vehicle-agent/

install -m 0644 "${script_dir}/systemd/vehicle-agent.service" /etc/systemd/system/vehicle-agent.service
install -m 0644 "${script_dir}/systemd/gps-agent.service" /etc/systemd/system/gps-agent.service
install -m 0644 "${script_dir}/systemd/camera-agent@.service" /etc/systemd/system/camera-agent@.service

# Perform one-time registration to obtain per-truck formal credential (0600)
systemctl daemon-reload
/usr/local/bin/vehicle-agent --register --config /etc/vehicle-agent/truck-config.env --credentials /etc/vehicle-agent/credentials.env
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
   mkdir -m 700 /tmp/truck-installer
   tar -xzf truck-%d-installer.tar.gz -C /tmp/truck-installer
3. Run installer as root:
   cd /tmp/truck-installer && sudo ./install.sh
   Choose y to connect to Wi-Fi using NetworkManager or press Enter if online.
   Choose y for Quectel 4G auto-connect if needed. The modem, SIM, and quectel-CM must be installed.
   Keep the device online. Ubuntu packages may be installed via apt.
   Default main stream: 480p, 10 fps, 800 kbps; sub: 360p, 4 fps, 150 kbps.
4. Cameras follow Admin stream switches automatically. Verify after 10 seconds:
   systemctl list-units 'camera-agent@*.service'
   Check live video and GPS updates in the dashboard.
   Remove the extracted directory and archive after verification.
   sudo systemctl status vehicle-agent.service gps-agent.service
   journalctl -u vehicle-agent.service -n 50 --no-pager

Notes:
- The one-time registration token in config/truck-config.env expires in 24 hours
  and is automatically scrubbed after successful registration.
- Formal device credentials are stored in /etc/vehicle-agent/credentials.env (mode 0600).
- This installer is for initial registration and does not upgrade registered devices.
  Reissuing an installer can revoke a registered vehicle's active credential.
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

	for _, name := range []string{"bin/vehicle-agent", "bin/gps-agent", "scripts/camera-agent", "scripts/camera-agent-lib.sh", "scripts/configure-wifi.sh", "scripts/configure-cellular.sh"} {
		raw, err := os.ReadFile(filepath.Join(s.assetsDir, name))
		if err != nil || len(raw) == 0 {
			return nil, fmt.Errorf("missing or empty installer asset: %s", name)
		}
		mode := int64(0755)
		if name == "scripts/camera-agent-lib.sh" {
			mode = 0644
		}
		if err := addFile(name, raw, mode); err != nil {
			return nil, err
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
