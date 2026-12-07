#!/usr/bin/env bash
# Run from the Compose project directory on the API host.
set -euo pipefail

if [[ ! -s .env ]]; then
  echo 'Missing server .env; refusing to start a release.' >&2
  exit 1
fi

function diagnostics() {
  echo 'Deployment failed. Container state:' >&2
  docker compose ps -a >&2 || true
  echo 'Inspect service logs on the server (they may contain private data).' >&2
}
trap diagnostics ERR

docker compose config --quiet
# Build before touching running services. Keep the DB and its volumes intact.
docker compose build api
docker compose up -d --wait --wait-timeout 120

# Compose also checks /readyz, but this verifies the published host port.
for ((attempt=1; attempt<=15; attempt++)); do
  if curl --noproxy '*' -fsS --connect-timeout 2 --max-time 4 http://127.0.0.1:8086/readyz >/dev/null 2>&1; then
    echo 'API is ready, including its database connection.'
    exit 0
  fi
  sleep 2
done
diagnostics
exit 1
