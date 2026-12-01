#!/usr/bin/env bash
# Idempotent installer for the PHYGITAL CORE API. Run as root on the server.
set -euo pipefail

APP_DIR="${APP_DIR:-/opt/phygital}"
DOMAIN="${DOMAIN:-api.80.71.226.126.nip.io}"
CADDY_SNIPPET="/etc/caddy/phygital.caddy"
CADDY_MAIN="/etc/caddy/Caddyfile"

cd "$APP_DIR"

if [ ! -f .env ]; then
  echo ">> generating .env"
  POSTGRES_PASSWORD="$(openssl rand -hex 24)"
  JWT_SECRET="$(openssl rand -hex 48)"
  ADMIN_PASSWORD="$(openssl rand -base64 18 | tr -d '/+=' | cut -c1-16)"
  METRICS_TOKEN="$(openssl rand -hex 24)"
  cat > .env <<ENV
APP_ENV=production
POSTGRES_DB=phygital
POSTGRES_USER=phygital
POSTGRES_PASSWORD=${POSTGRES_PASSWORD}
JWT_SECRET=${JWT_SECRET}
JWT_TTL_HOURS=24
CORS_ORIGINS=https://phygitalcore.ru,https://www.phygitalcore.ru,http://localhost:5173,http://localhost:3000
PUBLIC_BASE_URL=https://${DOMAIN}
BREVO_API_KEY=${BREVO_API_KEY:-}
BREVO_SENDER_EMAIL=${BREVO_SENDER_EMAIL:-no-reply@phygitalcore.ru}
BREVO_SENDER_NAME=${BREVO_SENDER_NAME:-PHYGITAL CORE}
REQUIRE_EMAIL_VERIFICATION=${REQUIRE_EMAIL_VERIFICATION:-true}
ADMIN_EMAIL=${ADMIN_EMAIL:-admin@phygitalcore.ru}
ADMIN_PASSWORD=${ADMIN_PASSWORD}
APP_TIMEZONE=Europe/Moscow
MAX_UPLOAD_MB=10
METRICS_TOKEN=${METRICS_TOKEN}
ENV
  chmod 600 .env
else
  echo ">> .env already exists, keeping it"
fi

if [ -n "${BREVO_API_KEY:-}" ] && ! grep -q '^BREVO_API_KEY=.' .env; then
  echo ">> applying brevo settings"
  grep -v '^BREVO_API_KEY=' .env > .env.tmp || true
  printf 'BREVO_API_KEY=%s\n' "$BREVO_API_KEY" >> .env.tmp
  if [ -n "${BREVO_SENDER_EMAIL:-}" ]; then
    grep -v '^BREVO_SENDER_EMAIL=' .env.tmp > .env.tmp2 || true
    printf 'BREVO_SENDER_EMAIL=%s\n' "$BREVO_SENDER_EMAIL" >> .env.tmp2
    mv .env.tmp2 .env.tmp
  fi
  mv .env.tmp .env
  chmod 600 .env
fi

echo ">> building image (prebuilt binary)"
docker compose build
docker compose up -d

echo ">> waiting for health"
for i in $(seq 1 40); do
  if curl -fsS http://127.0.0.1:8086/healthz >/dev/null 2>&1; then
    echo ">> api is up"
    break
  fi
  sleep 2
done

echo ">> configuring caddy for ${DOMAIN}"
sed "s#^api\.80\.71\.226\.126\.nip\.io {#${DOMAIN} {#" deploy/Caddyfile > "$CADDY_SNIPPET"
if ! grep -q "import ${CADDY_SNIPPET}" "$CADDY_MAIN"; then
  printf '\nimport %s\n' "$CADDY_SNIPPET" >> "$CADDY_MAIN"
fi
if caddy validate --config "$CADDY_MAIN" >/dev/null 2>&1; then
  if command -v systemctl >/dev/null 2>&1; then
    systemctl reload caddy 2>/dev/null || systemctl restart caddy
  else
    caddy reload --config "$CADDY_MAIN" 2>/dev/null || true
  fi
else
  echo "!! caddy config invalid, reverting import"
  sed -i "\#import ${CADDY_SNIPPET}#d" "$CADDY_MAIN" || true
  systemctl reload caddy 2>/dev/null || true
  exit 1
fi
echo ">> done: https://${DOMAIN}/healthz"
