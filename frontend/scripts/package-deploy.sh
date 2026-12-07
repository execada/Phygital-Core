#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
sha=${1:?commit SHA is required}
out=${2:?output directory is required}
[[ $sha =~ ^[0-9a-f]{40}$ ]]
mkdir -p "$out"
context=$(mktemp -d)
container="phygital-ci-${sha:0:12}"
cleanup() {
  if [[ -n ${container_id:-} ]]; then docker rm -f "$container_id" >/dev/null 2>&1 || true; fi
  rm -rf "$context"
}
trap cleanup EXIT
cp Dockerfile.deploy "$context/Dockerfile"
cp -R dist "$context/dist"
printf '%s\n' "$sha" > "$context/dist/client/phygital-release.txt"
image="phygital-frontend:$sha"
docker build --label "org.opencontainers.image.revision=$sha" -t "$image" "$context"
container_id=$(docker run -d --name "$container" -p 127.0.0.1::3000 "$image")
port=$(docker port "$container" 3000/tcp)
if ! marker=$(curl -fsS --retry 15 --retry-all-errors --retry-delay 2 --retry-max-time 60 --max-time 5 "http://$port/phygital-release.txt") || [[ $marker != "$sha" ]] || ! curl -fsS --max-time 10 "http://$port/" >/dev/null; then
  docker logs --tail 60 "$container" >&2 || true
  exit 1
fi
if [[ ${SAVE_IMAGE:-true} == true ]]; then
  docker image inspect -f '{{.Size}}' "$image" > "$out/frontend-image.bytes"
  docker save "$image" | gzip -1 > "$out/frontend-image.tar.gz"
fi
