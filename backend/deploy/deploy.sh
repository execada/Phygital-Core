#!/usr/bin/env bash
# Deploy from the local machine: builds a linux/amd64 binary and copies it to the server.
# Usage: SSH_HOST=root@80.71.226.126 ./deploy/deploy.sh
set -euo pipefail
SSH_HOST="${SSH_HOST:-root@80.71.226.126}"
APP_DIR="${APP_DIR:-/opt/phygital}"
DOMAIN="${DOMAIN:-api.80.71.226.126.nip.io}"

cd "$(dirname "$0")/.."

echo ">> building linux/amd64"
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o phygital-api ./cmd/api

echo ">> uploading"
ssh "$SSH_HOST" "mkdir -p $APP_DIR/deploy"
scp -q phygital-api docker-compose.yml Dockerfile.runtime "$SSH_HOST:$APP_DIR/"
scp -q deploy/install.sh deploy/restart.sh deploy/Caddyfile "$SSH_HOST:$APP_DIR/deploy/"

echo ">> installing"
ssh "$SSH_HOST" "cd $APP_DIR && DOMAIN='$DOMAIN' bash deploy/install.sh"

echo ">> smoke test"
curl -fsS --connect-timeout 5 --max-time 10 --retry 3 --retry-connrefused "https://$DOMAIN/readyz" && echo
