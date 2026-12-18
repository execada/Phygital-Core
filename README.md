# PHYGITAL CORE

Монорепозиторий проекта: бэкенд и фронтенд лежат рядом.

```
Phygital-Core/
├── backend/    # Go 1.26 + PostgreSQL 16, REST API /api/v1
└── frontend/   # Next.js (React 19 + TypeScript, Vinext/Cloudflare)
```

- Продовый фронтенд: `https://site.80.71.226.126.nip.io/`
- Прод API: `https://api.80.71.226.126.nip.io` (`/healthz`, `/readyz`)

Перед выпуском проверь доступность `pg_trgm` для миграции 0005 и [настройки доверенного прокси](backend/README.md).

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

## Выкладка через GitHub Actions

В [CI/CD](.github/workflows/ci.yml) push в `main` и pull request запускают проверки без выкладки. Для публикации открой **Actions → CI/CD → Run workflow**, выбери `main` и включи `deploy`. На сервер попадут бинарник API и образ фронтенда из этого запуска. На сервере не нужно устанавливать Node.js или собирать фронтенд.

В окружении `production` настрой ключи `SSH_HOST`, `SSH_USER`, `SSH_KEY` и `SSH_KNOWN_HOSTS`. `SSH_PORT` нужен только для порта, отличного от `22`. Ключ хоста должен быть проверен заранее. Учётной записи нужны права на `/opt/phygital` и запуск Docker. Для ручного подтверждения перед выкладкой можно добавить обязательного ревьюера окружения `production`.

Для публикации обязательно задай переменную **репозитория** `PRODUCTION_API_ORIGIN` как HTTPS origin без пути и завершающего слэша. Для другого адреса сайта задай `PRODUCTION_SITE_ORIGIN`. Скрипт рассчитан на отдельный контейнер `phygital-frontend` без подключённых томов. Для обычной сети он берёт локальный порт из единственного проброса `127.0.0.1`. Если контейнер запущен с сетью `host`, задай `PRODUCTION_FRONTEND_PORT` в окружении `production` по конфигурации reverse proxy. Если схема запуска другая, скрипт остановится до замены контейнеров.

До переключения скрипт проверяет свободное место, контрольные суммы файлов и запуск нового фронтенда. Он сохраняет дамп PostgreSQL в `/opt/phygital/backups/ci-*`, прежний образ API и прежний контейнер фронтенда. Серверный `.env`, контейнер базы и тома остаются на месте. После переключения скрипт проверяет `/readyz`, миграции `0004` и `0005`, а также SHA фронтенда по публичному `/phygital-release.txt`. При ошибке он пытается вернуть прежние контейнеры. Миграции автоматически не отменяются. После успешной проверки оставь одну рабочую версию для отката и отдельно следи за размером старых образов и копий. Не используй общую очистку Docker на сервере с другими проектами.
