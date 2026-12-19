#!/usr/bin/env bash
set -euo pipefail
systemctl enable --now NetworkManager
nmcli radio wifi on
read -r -p 'Wi-Fi SSID: ' ssid
[[ -n "$ssid" ]] || exit 1
nmcli --ask device wifi connect "$ssid"
uuid="$(nmcli -t -f UUID,TYPE connection show --active | awk -F: '$2=="802-11-wireless" {print $1; exit}')"
[[ -n "$uuid" ]]
nmcli connection modify uuid "$uuid" connection.autoconnect yes connection.autoconnect-retries 0 802-11-wireless.powersave 2
