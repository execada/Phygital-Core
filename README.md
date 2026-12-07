# PHYGITAL CORE

Монорепозиторий проекта: бэкенд и фронтенд лежат рядом.

```
Phygital-Core/
├── backend/    # Go 1.26 + PostgreSQL 16, REST API /api/v1
└── frontend/   # Next.js (React 19 + TypeScript, Vinext/Cloudflare)
```

- Продовый фронтенд: `https://site.80.71.226.126.nip.io/`
- Прод API: `https://api.80.71.226.126.nip.io` (`/healthz`, `/readyz`)

## Бэкенд

```bash
cp -n .env.example .env         # заполнить секреты; существующий файл не перезаписываем
chmod 600 .env
make -C backend build-image
docker compose --env-file .env -f backend/docker-compose.yml up -d --build
curl http://127.0.0.1:8086/healthz

make -C backend test             # интеграционные тесты требуют TEST_DATABASE_URL
```

Репозиторий: `execada/Phygital-Core` (CI/CD: [.github/workflows/ci.yml](.github/workflows/ci.yml),
деплой: [backend/deploy/](backend/deploy/)).

## Фронтенд

```bash
cd frontend
npm run install:ci
npm run typecheck
npm run test:api
npm run test:flows
npm run build
```

Фронтенд не использует серверные секреты из корневого `.env`.

## Связка

API для браузера: `https://api.80.71.226.126.nip.io/api/v1`.
