# PHYGITAL CORE

Монорепозиторий проекта: бэкенд и фронтенд лежат рядом и живут независимо.

```
Phygital-Core/
├── backend/    # Go 1.24 + PostgreSQL 16, REST API /api/v1
└── frontend/   # Next.js (React 19 + TypeScript, Vinext/Cloudflare) — отдельный git-репозиторий
```

- Прод API: `https://api.80.71.226.126.nip.io` (health: `/healthz`)
- Бэкенд: [backend/README.md](backend/README.md), контракт: [backend/docs/API.md](backend/docs/API.md)
- Фронтенд: [frontend/README.md](frontend/README.md)
- Контекст для новой сессии: [HANDOFF.md](HANDOFF.md)

## Бэкенд

```bash
cd backend
cp .env.example .env
docker compose up -d --build     # PostgreSQL + API на 127.0.0.1:8086
curl http://127.0.0.1:8086/healthz

make test    # go test ./... (интеграционные — нужен TEST_DATABASE_URL)
make build
```

Репозиторий: `execada/Phygital-Core` (CI/CD — [.github/workflows/ci.yml](.github/workflows/ci.yml),
сборка и тесты в `backend/`).

## Фронтенд

```bash
cd frontend
npm install
npm run dev          # http://localhost:5173
npm run typecheck
npm run build
```

Репозиторий: `shablnskliy/Phygital-Core-Frontend`. Папка исключена из git бэкенда (`.gitignore`),
git-команды выполняются внутри `frontend/`.

## Связка

Фронтенд сейчас ходит на старый домен `https://phygitalcore.ru/api/v1` (захардкожен в
`frontend/src/shared/api/apiClient.ts`, `src/entities/platform/model/PlatformProvider.tsx` и
`src/entities/platform/api/*Actions.ts`). Новый API — `https://api.80.71.226.126.nip.io/api/v1`,
план переключения: [backend/docs/FRONTEND-INTEGRATION.md](backend/docs/FRONTEND-INTEGRATION.md).
