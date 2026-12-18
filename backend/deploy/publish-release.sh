#!/usr/bin/env bash
# Run on the production host with an uploaded, checksum-verified CI release.
set -euo pipefail
umask 077
stage=${1:?release directory}
sha=${2:?commit SHA}
api_origin=${3:?public API origin}
site_origin=${4:?public site origin}
port=${5:-}
app=/opt/phygital
frontend=phygital-frontend
rollback="phygital-frontend-ci-rollback-${sha:0:12}"
api_rollback="phygital-api:ci-rollback-${sha:0:12}"
image="phygital-frontend:$sha"
[[ $sha =~ ^[0-9a-f]{40}$ && $api_origin == https://* && $site_origin == https://* ]]
cd "$app"
exec 9> .deploy.lock
flock -n 9 || { echo 'Another deployment is in progress.' >&2; exit 1; }
test -s .env
(cd "$stage" && sha256sum -c SHA256SUMS)
# Refuse to guess the proxy port or replace a container managed by another Compose project.
old=$(docker inspect -f '{{.Id}}' "$frontend")
[[ $(docker inspect -f '{{.State.Running}}' "$old") == true ]]
if [[ -n $(docker inspect -f '{{index .Config.Labels "com.docker.compose.project"}}' "$old") || $(docker inspect -f '{{len .Mounts}}' "$old") != 0 ]]; then
  echo 'Frontend must be a standalone container without mounts. Review the existing service before deploying.' >&2
  exit 1
fi
mode=$(docker inspect -f '{{.HostConfig.NetworkMode}}' "$old")
case "$mode" in
  default|bridge)
    [[ $(docker inspect -f '{{len .NetworkSettings.Networks}}' "$old") == 1 ]]
    mapping=$(docker inspect -f '{{range $p, $bindings := .HostConfig.PortBindings}}{{range $bindings}}{{println .HostIp .HostPort}}{{end}}{{end}}' "$old")
    if [[ ! $mapping =~ ^127\.0\.0\.1\ ([0-9]{1,5})$ ]]; then
      echo 'Expected one localhost frontend binding; inspect the reverse proxy before deploying.' >&2
      exit 1
    fi
    detected=${BASH_REMATCH[1]}
    [[ -z $port || $port == "$detected" ]]
    port=$detected
    ;;
  host) : "${port:?Set PRODUCTION_FRONTEND_PORT to the existing reverse-proxy port}" ;;
  *) echo "Unsupported frontend network mode: $mode" >&2; exit 1 ;;
esac
[[ $port =~ ^[1-9][0-9]{0,4}$ ]] && ((port <= 65535))
if docker container inspect "$rollback" >/dev/null 2>&1; then
  echo "Rollback container $rollback already exists. Review it before retrying." >&2
  exit 1
fi

curl_ok() {
  curl -fsS --connect-timeout 4 --max-time 8 --retry 8 --retry-all-errors --retry-delay 2 --retry-max-time 65 "${@:2}" -- "$1"
}
verify_frontend() {
  local marker
  marker=$(curl_ok "$1/phygital-release.txt") && [[ $marker == "$sha" ]] && [[ $(curl_ok "$1/" -o /dev/null -w '%{http_code}') == 200 ]]
}
curl_ok "http://127.0.0.1:$port/" >/dev/null
curl_ok 'http://127.0.0.1:8086/readyz' >/dev/null

# Check the image store separately in case Docker uses a different filesystem.
image_bytes=$(cat "$stage/frontend-image.bytes")
[[ $image_bytes =~ ^[1-9][0-9]{0,11}$ ]]
available() { df -PB1 -- "$1" | awk 'NR==2 {print $4}'; }
app_free=$(available "$app")
docker_root=$(docker info -f '{{.DockerRootDir}}')
docker_free=$(available "$docker_root")
[[ $app_free =~ ^[0-9]+$ && $docker_free =~ ^[0-9]+$ ]]
if (( app_free < 536870912 || docker_free < 2 * image_bytes + 536870912 )); then
  echo 'Not enough disk space for the release, image layers and database backup.' >&2
  exit 1
fi

docker load -i "$stage/frontend-image.tar.gz"
[[ $(docker image inspect -f '{{index .Config.Labels "org.opencontainers.image.revision"}}' "$image") == "$sha" ]]
preview="phygital-frontend-ci-preview-${sha:0:12}"
api_changed=0
frontend_changed=0
preview_started=0
new_frontend_created=0
mkdir -p "$app/backups"
backup=$(mktemp -d "$app/backups/ci-${sha:0:12}.XXXXXX")
finish() {
  local status=$?
  trap - EXIT
  set +e
  if ((preview_started)); then docker rm -f "$preview" >/dev/null; fi
  if ((status != 0)); then
    echo "Release failed. Backup directory: $backup" >&2
    if ((frontend_changed)); then
      if ((new_frontend_created)); then docker rm -f "$frontend" >/dev/null; fi
      docker rename "$rollback" "$frontend" && docker start "$frontend" >/dev/null || echo 'Frontend rollback needs manual intervention.' >&2
    fi
    if ((api_changed)); then
      cp -p "$backup"/{docker-compose.yml,Dockerfile.runtime,phygital-api} "$app/" &&
        docker image tag "$api_rollback" "$old_api_image" &&
        docker compose up -d --no-deps --no-build --pull never --wait --wait-timeout 120 api || echo 'API rollback needs manual intervention.' >&2
      echo 'The database was not reverted. Check applied migrations before any manual restore.' >&2
    fi
  fi
  exit "$status"
}
trap finish EXIT

docker run -d --name "$preview" --log-driver json-file --log-opt max-size=10m --log-opt max-file=2 -p 127.0.0.1::3000 "$image" >/dev/null
preview_started=1
verify_frontend "http://$(docker port "$preview" 3000/tcp)"
docker rm -f "$preview" >/dev/null
preview_started=0

cp -p docker-compose.yml Dockerfile.runtime phygital-api "$backup/"
docker compose exec -T db sh -ec 'exec pg_dump -Fc -U "$POSTGRES_USER" -d "$POSTGRES_DB"' > "$backup/postgres.dump.partial"
test -s "$backup/postgres.dump.partial"
docker compose exec -T db pg_restore -l < "$backup/postgres.dump.partial" >/dev/null
mv "$backup/postgres.dump.partial" "$backup/postgres.dump"
old_api=$(docker compose ps -q api)
test -n "$old_api"
old_api_image=$(docker inspect -f '{{.Config.Image}}' "$old_api")
[[ $old_api_image == phygital-api:latest ]]
docker image tag "$(docker inspect -f '{{.Image}}' "$old_api")" "$api_rollback"

# Build from the binary and runtime recipe only; keep server files out of Docker's context.
mkdir "$stage/api-context"
install -m 755 "$stage/phygital-api" "$stage/api-context/phygital-api"
install -m 644 "$stage/Dockerfile.runtime" "$stage/api-context/Dockerfile"
api_changed=1
docker build -t "$old_api_image" "$stage/api-context"
install -m 755 "$stage/phygital-api" phygital-api
install -m 644 "$stage/Dockerfile.runtime" Dockerfile.runtime
install -m 644 "$stage/docker-compose.yml" docker-compose.yml
docker compose config --quiet
docker compose up -d --no-deps --no-build --pull never --wait --wait-timeout 120 api
curl_ok 'http://127.0.0.1:8086/readyz' >/dev/null
curl_ok "${api_origin%/}/readyz" >/dev/null
migration=$(docker compose exec -T db sh -ec 'exec psql -XAt -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c "$1"' sh \
  "SELECT count(*)=2 FROM schema_migrations WHERE version IN ('0004_team_recruitment.sql','0005_catalog_search.sql')")
[[ $migration == t ]]

docker rename "$old" "$rollback"
frontend_changed=1
docker stop "$rollback" >/dev/null
docker create --name "$frontend" --restart unless-stopped --log-driver json-file \
  --log-opt max-size=10m --log-opt max-file=3 -p "127.0.0.1:$port:3000" "$image" >/dev/null
new_frontend_created=1
docker start "$frontend" >/dev/null
verify_frontend "http://127.0.0.1:$port"
verify_frontend "${site_origin%/}"
printf 'Release %s is live. Backup: %s. Previous frontend: %s. Previous API image: %s.\n' \
  "$sha" "$backup" "$rollback" "$api_rollback"
