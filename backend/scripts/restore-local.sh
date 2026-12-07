#!/usr/bin/env bash
# Локальный стенд: поднимает отдельный PostgreSQL и заливает в него дамп.
# Запуск (из backend/): ./scripts/restore-local.sh ../phygital_backup.dump
set -euo pipefail
cd "$(dirname "$0")/.."

DUMP="${1:-../phygital_backup_fixed.dump}"
CONTAINER="${CONTAINER:-phygital-db-local}"
PORT="${PORT:-5440}"
PASSWORD="${POSTGRES_PASSWORD:-phygital-local}"
DB="${DB:-phygital_db}"

command -v docker >/dev/null || { echo "нужен docker (Docker Desktop)"; exit 1; }
[ -s "$DUMP" ] || { echo "файл дампа не найден: $DUMP"; exit 1; }

echo ">> пересоздаю контейнер $CONTAINER (порт $PORT)"
docker rm -f "$CONTAINER" >/dev/null 2>&1 || true
docker run -d --name "$CONTAINER" \
  -e POSTGRES_PASSWORD="$PASSWORD" -e POSTGRES_DB="$DB" \
  -p "127.0.0.1:${PORT}:5432" postgres:16-alpine >/dev/null

echo ">> жду PostgreSQL"
for _ in $(seq 1 40); do
  docker exec "$CONTAINER" pg_isready -U postgres -d "$DB" >/dev/null 2>&1 && break
  sleep 1
done

case "$DUMP" in
  *.sql.gz|*.sql)
    echo ">> проверяю SQL-дамп"
    if ! (gzip -t "$DUMP" 2>/dev/null || true) || [ ! -s "$DUMP" ]; then
      echo "файл дампа пустой или битый"; exit 1
    fi
    echo ">> psql (SQL-дамп)"
    if [[ "$DUMP" == *.gz ]]; then
      gunzip -c "$DUMP" | docker exec -i "$CONTAINER" psql -q -U postgres -d "$DB" >/dev/null
    else
      docker exec -i "$CONTAINER" psql -q -U postgres -d "$DB" < "$DUMP" >/dev/null
    fi
    ;;
  *)
    echo ">> проверяю custom-дамп (pg_restore -l)"
    if ! docker run --rm -i postgres:16-alpine pg_restore -l < "$DUMP" >/dev/null 2>&1; then
      echo "Дамп не читается: файл обрезан или повреждён. Пересоздай его на сервере (pg_dump -Fc)."; exit 1
    fi
    echo ">> pg_restore"
    docker exec -i "$CONTAINER" pg_restore -U postgres -d "$DB" --no-owner --no-privileges < "$DUMP"
    ;;
esac

echo ">> данные:"
docker exec "$CONTAINER" psql -U postgres -d "$DB" -Atc "
select 'users=' || count(*) from users
union all select 'teams=' || count(*) from teams
union all select 'tournaments=' || count(*) from tournaments
union all select 'applications=' || count(*) from tournament_applications
union all select 'feedback=' || count(*) from feedback;"

cat <<TXT

DATABASE_URL=postgres://postgres:${PASSWORD}@127.0.0.1:${PORT}/${DB}?sslmode=disable
Остановить: docker rm -f ${CONTAINER}
TXT
