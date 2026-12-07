#!/usr/bin/env bash
# Exercises deployment control flow without contacting the Docker daemon or a server.
set -euo pipefail

script="$(cd "$(dirname "$0")/../deploy" && pwd)/restart.sh"
work=$(mktemp -d "${TMPDIR:-/tmp}/phygital-deploy-test.XXXXXX")
trap 'rm -rf "$work"' EXIT
mkdir "$work/bin"
export CALLS="$work/calls"
cat > "$work/bin/docker" <<'STUB'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$CALLS"
if [[ "$*" == 'compose up -d --wait --wait-timeout 120' && "${FAIL_COMPOSE:-0}" == 1 ]]; then exit 1; fi
STUB
cat > "$work/bin/curl" <<'STUB'
#!/usr/bin/env bash
[[ "${*: -1}" == 'http://127.0.0.1:8086/readyz' ]] || exit 1
printf '%s\n' curl >> "$CALLS"
case "$MODE" in
  ready) [[ $(grep -c '^curl$' "$CALLS") -ge 3 ]];;
  *) exit 1;;
esac
STUB
printf '#!/bin/sh\nexit 0\n' > "$work/bin/sleep"
chmod +x "$work/bin/"*
export PATH="$work/bin:$PATH"
cd "$work"
if MODE=ready bash "$script" >output 2>&1; then echo 'Missing .env should fail'; exit 1; fi
[[ ! -e "$CALLS" ]]
printf 'APP_ENV=test\n' > .env
MODE=ready bash "$script" >output 2>&1
[[ $(grep -c '^curl$' "$CALLS") == 3 ]]
: > "$CALLS"
if MODE=never bash "$script" >output 2>&1; then echo 'Readiness timeout should fail'; exit 1; fi
[[ $(grep -c '^curl$' "$CALLS") == 15 ]]
grep -qx 'compose ps -a' "$CALLS"
: > "$CALLS"
if MODE=ready FAIL_COMPOSE=1 bash "$script" >output 2>&1; then echo 'Compose failure should propagate'; exit 1; fi
! grep -qx curl "$CALLS"
grep -qx 'compose ps -a' "$CALLS"
printf '%s\n' 'PASS: missing configuration, delayed readiness, readiness timeout, Compose failure'
