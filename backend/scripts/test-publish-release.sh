#!/usr/bin/env bash
# Exercise the deploy control flow without touching Docker or production.
set -euo pipefail
cd "$(dirname "$0")/.."
root=$(mktemp -d "${TMPDIR:-/tmp}/phygital-publish-test.XXXXXX")
trap 'rm -rf "$root"' EXIT
mkdir "$root/bin"
export PATH="$root/bin:$PATH"
export SHA=0123456789abcdef0123456789abcdef01234567
export TRACE="$root/trace"
cat > "$root/bin/docker" <<'MOCK'
#!/usr/bin/env bash
set -eu
printf '%s\n' "$*" >> "$TRACE"
case "$*" in
  'inspect -f {{.Id}} phygital-frontend') echo old-frontend ;;
  'inspect -f {{.State.Running}} old-frontend') echo true ;;
  'inspect -f {{index .Config.Labels '*old-frontend) ;;
  'inspect -f {{len .Mounts}} old-frontend') echo 0 ;;
  'inspect -f {{.HostConfig.NetworkMode}} old-frontend') echo default ;;
  'inspect -f {{len .NetworkSettings.Networks}} old-frontend') echo 1 ;;
  'inspect -f {{range '*old-frontend) echo '127.0.0.1 3001' ;;
  'container inspect '*) exit 1 ;;
  'info -f {{.DockerRootDir}}') echo /var/lib/docker ;;
  'image inspect '*) echo "$SHA" ;;
  'port '*3000/tcp) echo 127.0.0.1:3101 ;;
  'compose exec -T db '*pg_dump*) [ "$SCENARIO" != backup_failure ] && echo dump ;;
  'compose exec -T db pg_restore -l') grep -qx dump ;;
  'compose exec -T db '*psql*) echo t ;;
  'compose ps -q api') echo old-api ;;
  'inspect -f {{.Config.Image}} old-api') echo phygital-api:latest ;;
  'inspect -f {{.Image}} old-api') echo sha256:old-api ;;
  load\ *|run\ *|rm\ *|image\ tag\ *|build\ *|compose\ config\ *|compose\ up\ *|rename\ *|stop\ *|create\ *|start\ *) ;;
  *) printf 'Unexpected Docker command: %s\n' "$*" >&2; exit 2 ;;
esac
MOCK
cat > "$root/bin/curl" <<'MOCK'
#!/usr/bin/env bash
set -eu
[[ " ${*} " != *' -- -o '* ]] || exit 2
url=${!#}
case "$url" in
  */phygital-release.txt)
    if [[ $SCENARIO == frontend_failure && $url == https://site.example/* ]]; then echo old; else echo "$SHA"; fi ;;
  *) if [[ " $* " == *' -w '* ]]; then echo 200; else echo ok; fi ;;
esac
MOCK
cat > "$root/bin/df" <<'MOCK'
#!/usr/bin/env bash
printf 'Filesystem blocks used available capacity mount\n'
if [[ $SCENARIO == low_disk ]]; then echo '/dev/mock 2000 1999 1 99% /'; else echo '/dev/mock 2000000000 0 2000000000 0% /'; fi
MOCK
printf '#!/usr/bin/env bash\nexit 0\n' > "$root/bin/flock"
chmod +x "$root/bin/"*

app="$root/app"
stage="$root/stage"
sed "s|^app=/opt/phygital$|app='$app'|" deploy/publish-release.sh > "$root/publish.sh"
for scenario in success low_disk backup_failure frontend_failure; do
  export SCENARIO=$scenario
  rm -rf "$app" "$stage"
  mkdir "$app" "$stage"
  : > "$TRACE"
  echo keep > "$app/.env"
  for file in phygital-api docker-compose.yml Dockerfile.runtime; do
    echo old > "$app/$file"
    echo new > "$stage/$file"
  done
  echo 200000000 > "$stage/frontend-image.bytes"
  touch "$stage/frontend-image.tar.gz"
  (cd "$stage" && sha256sum phygital-api docker-compose.yml Dockerfile.runtime frontend-image.* > SHA256SUMS)
  status=0
  bash "$root/publish.sh" "$stage" "$SHA" https://api.example https://site.example > "$root/output" 2>&1 || status=$?
  [[ $(cat "$app/.env") == keep ]]
  if [[ $scenario == success ]]; then
    if ((status != 0)); then cat "$root/output" >&2; exit 1; fi
    grep -q 'Release .* is live' "$root/output"
    grep -q '^new$' "$app/phygital-api"
    grep -q '^rename old-frontend' "$TRACE"
  else
    ((status != 0))
    grep -q '^old$' "$app/phygital-api"
    case "$scenario" in
      low_disk) grep -q 'Not enough disk space' "$root/output"; if grep -q '^load ' "$TRACE"; then exit 1; fi ;;
      backup_failure) grep -q 'Release failed' "$root/output"; if grep -Eq '^build |^rename ' "$TRACE"; then exit 1; fi ;;
      frontend_failure) grep -q '^rename phygital-frontend-ci-rollback-.* phygital-frontend$' "$TRACE"; grep -q '^image tag phygital-api:ci-rollback-.* phygital-api:latest$' "$TRACE" ;;
    esac
  fi
  # The only service Compose can replace here is api, with --no-deps.
  if grep '^compose up ' "$TRACE" | grep -v -- '--no-deps .* api$'; then exit 1; fi
  printf 'PASS: %s\n' "$scenario"
done
