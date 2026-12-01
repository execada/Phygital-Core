#!/usr/bin/env bash
# Daily PostgreSQL + uploads backup with 7-day retention.
set -euo pipefail
cd /opt/phygital
PG_USER=$(grep -E '^POSTGRES_USER=' .env | cut -d= -f2-)
PG_DB=$(grep -E '^POSTGRES_DB=' .env | cut -d= -f2-)
PG_USER=${PG_USER:-phygital}
PG_DB=${PG_DB:-phygital}
mkdir -p backups

STAMP=$(date +%F-%H%M)
DB_FILE="backups/phygital-${STAMP}.sql.gz"
docker compose exec -T db pg_dump -U "$PG_USER" "$PG_DB" | gzip > "$DB_FILE"

UPLOAD_VOLUME=$(docker volume ls -q | grep -E 'phygital_uploads$' | head -1 || true)
if [ -n "$UPLOAD_VOLUME" ]; then
  docker run --rm -v "${UPLOAD_VOLUME}:/data:ro" -v "$PWD/backups:/backup" alpine:3.20 \
    tar czf "/backup/uploads-${STAMP}.tgz" -C /data . 2>/dev/null || true
fi

find backups -name 'phygital-*.sql.gz' -mtime +7 -delete
find backups -name 'uploads-*.tgz' -mtime +7 -delete
echo "$(date -Is) backup ok: $DB_FILE ($(du -h "$DB_FILE" | cut -f1))"
