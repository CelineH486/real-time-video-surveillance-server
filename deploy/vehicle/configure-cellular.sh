#!/usr/bin/env bash
set -euo pipefail

if [[ "$EUID" -ne 0 ]]; then
  echo 'Run as root: sudo bash scripts/configure-cellular.sh' >&2
  exit 1
fi
if systemctl cat quectel-cm.service >/dev/null 2>&1; then
  echo 'Existing quectel-cm.service found. Keeping its configuration.'
  systemctl enable --now quectel-cm.service
  exit 0
fi
if systemctl is-active --quiet ModemManager.service; then
  echo 'ModemManager is active. Configure its existing cellular connection instead of starting another modem manager.' >&2
  exit 1
fi
quectel_command="$(command -v quectel-CM || true)"
if [[ -z "$quectel_command" ]]; then
  echo 'quectel-CM is missing. Install the modem vendor package before enabling 4G.' >&2
  exit 1
fi
cat > /etc/systemd/system/quectel-cm.service <<EOF_UNIT
[Unit]
Description=Quectel 4G Connection Manager
After=systemd-udev-settle.service

[Service]
Type=simple
ExecStart=${quectel_command}
Restart=always
RestartSec=10

[Install]
WantedBy=multi-user.target
EOF_UNIT
systemctl daemon-reload
systemctl enable --now quectel-cm.service
echo '4G service started. Verify SIM, APN and connectivity with journalctl -u quectel-cm.service -b.'
