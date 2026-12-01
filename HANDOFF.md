# HANDOFF — PHYGITAL CORE

Краткий контекст для новой сессии. Полная документация: `backend/README.md`, `backend/docs/API.md`.

## Структура репозитория

```
Phygital-Core/           # git: execada/Phygital-Core
├── backend/             # Go 1.24 + PostgreSQL 16 + Docker + Caddy, REST /api/v1
├── frontend/            # Next.js; отдельный git внутри папки, в репозиторий бэкенда не входит
├── .github/workflows/   # CI/CD; все шаги запускаются с working-directory: backend
└── HANDOFF.md
```

Git-команды бэкенда — из корня репозитория (`git status`, `git commit`), сборка и тесты — из `backend/`.

## Что это

Свежий бэкенд PHYGITAL CORE: Go 1.24 + PostgreSQL 16 + Docker + Caddy, REST `/api/v1`, JWT, роли `USER`/`ADMIN`, e-mail коды через Brevo.

- Локально: `/Users/execada/excda/Phygital-Core` (монорепо: бэкенд в `backend/`, фронтенд в `frontend/`).
- GitHub: `execada/Phygital-Core` (main).
- Прод: `https://api.80.71.226.126.nip.io` (health: `/healthz`).
- Сервер: `root@80.71.226.126`, приложение в `/opt/phygital`, Caddy + Docker Compose, PostgreSQL в контейнере.
- CI/CD: GitHub Actions — `go vet`, unit + интеграционные тесты на PostgreSQL 16, сборка, деплой по SSH. Секреты репозитория настроены.
- Админ: `admin@phygitalcore.ru`; пароль в `/opt/phygital/.env` (`ADMIN_PASSWORD`).
- Brevo: ключ взят из `/opt/vrhome/backend.env`, отправитель `sunfiz.w@gmail.com` (домена phygitalcore.ru в Brevo пока нет).

## Принятые решения заказчика

1. Пользователь может быть в нескольких командах, но только в разных дисциплинах (`UNIQUE(user_id, discipline)`).
2. Капитан выходит / аккаунт удалён → команда удаляется каскадно.
3. `endAt` турнира обязателен, `endAt > startAt`.
4. `teamSize` и `maxTeams` обязательны, задаёт админ; лимит проверяется при одобрении заявки.
5. Повторная заявка после отказа запрещена (`UNIQUE(team_id, tournament_id)`).
6. Партнёрские турниры — этап 2, не реализованы.
7. Телефон/Telegram/дата рождения видны только владельцу и админам.
8. Публичный номер турнира генерируется сервером (`PC-YYYY-NNNNNN`), менять нельзя.
9. Дамп старой MySQL будет передан позже — миграция отдельным этапом.
10. Фронтенд — наш проект: лежит в `frontend/` (отдельный git), правим свободно.
11. PostgreSQL.
12. «Активность» = уникальные пользователи с действиями за день (`analytics_events`).

## Реализовано

Регистрация с кодом на почту, вход, сброс пароля кодом, админский сброс на `12345678`, смена пароля,
отзыв сессии (`token_version`), профиль и аватар, команды и приглашения, уведомления, турниры со статусом
по датам, заявки, обратная связь, админка (пользователи, команды, приглашения, заявки, обращения, логи,
статистика), загрузка изображений, rate limit, CORS, бэкапы БД + uploads, healthcheck.

## Что осталось

- DNS `api.phygitalcore.ru → 80.71.226.126` (сейчас nip.io), затем переключить Caddy и `PUBLIC_BASE_URL`.
- Подтвердить домен в Brevo и перейти на `no-reply@phygitalcore.ru`.
- Миграция данных из старой MySQL (ждём дамп).
- Партнёрские турниры (этап 2).
- Фронтенд: данные и действия уже ходят на новый API через адаптеры; остались загрузка файлов через `/uploads`, поля `teamSize/maxTeams` в форме турнира и переписать устаревший `test:feedback` — см. `backend/docs/FRONTEND-INTEGRATION.md`.
- Опционально: метрики Prometheus.

## Проверки

```bash
cd backend
go vet ./...
go test ./... -count=1        # интеграционные требуют TEST_DATABASE_URL
```

```bash
curl https://api.80.71.226.126.nip.io/healthz
```

E2E на проде: 33/33 сценариев (авторизация, команды, приглашения, заявки, фидбек, статистика, логи, upload).
