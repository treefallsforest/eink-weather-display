#!/usr/bin/env bash
set -euo pipefail

export PATH="$HOME/.local/go/bin:$PATH"
DEVICE_HOST="${1:?Usage: ./deploy/deploy.sh <DEVICE_IP>}"

echo "==> Building static ARMv7 binary..."
GOOS=linux GOARCH=arm GOARM=7 CGO_ENABLED=0 go build -ldflags="-s -w" -o build/eink-weather-display .

echo "==> Deploying to root@${DEVICE_HOST}:/home/root/weather/ ..."
ssh -o HostKeyAlgorithms=+ssh-rsa -o PubkeyAcceptedAlgorithms=+ssh-rsa "root@${DEVICE_HOST}" "mkdir -p /home/root/weather && systemctl stop weather-display.service 2>/dev/null || true"
scp -O -o HostKeyAlgorithms=+ssh-rsa -o PubkeyAcceptedAlgorithms=+ssh-rsa \
  build/eink-weather-display config.json deploy/weather-display.service "root@${DEVICE_HOST}:/home/root/weather/"

echo "==> Restarting weather-display service..."
ssh -o HostKeyAlgorithms=+ssh-rsa -o PubkeyAcceptedAlgorithms=+ssh-rsa "root@${DEVICE_HOST}" \
  "chmod +x /home/root/weather/eink-weather-display && cp /home/root/weather/weather-display.service /etc/systemd/system/weather-display.service && systemctl daemon-reload && systemctl enable --now weather-display.service && systemctl status weather-display.service --no-pager -l"
