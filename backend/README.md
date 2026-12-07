# PHYGITAL CORE — Backend

Новый серверный бэкенд платформы PHYGITAL CORE: Go 1.26 + PostgreSQL 16 + Docker + Caddy.
REST API с префиксом `/api/v1`, JWT-авторизация, роли `USER`/`ADMIN`, e-mail коды через Brevo.

## Что реализовано

- регистрация с подтверждением e-mail кодом (Brevo), вход по e-mail и паролю, JWT;
- восстановление пароля кодом из письма, смена пароля, выход с отзывом сессии (`token_version`);
- профиль: имя, фамилия, телефон, Telegram, дата рождения, «о себе», аватар; смена e-mail с подтверждением нового адреса;
- команды: создание, состав, капитан, приглашения, выход, удаление;
- пользователь может состоять в нескольких командах, но **только в разных дисциплинах** (`UNIQUE(user_id, discipline)`);
- приглашения со статусами `pending/accepted/declined/cancelled`, атомарное принятие в транзакции;
- уведомления в БД: приглашение, результат приглашения, системные; непрочитанные, отметка прочтения;
- турниры: автоматический публичный номер `PC-YYYY-NNNNNN` (неизменяемый), статус по датам;
- страница турнира: место, размер команды, лимит команд, организатор, дисциплины, три этапа, правила, приз, история, галерея, победитель;
- заявки команд: только капитан, уникальность `(team, tournament)`, проверка размера состава, лимит команд при одобрении;
- обратная связь: публичная форма, статусы, просмотр, поиск, фильтры, пагинация;
- админка: пользователи, команды, приглашения, заявки, обращения, журнал, статистика;
- статистика: карточки + график по дням (пользователи, команды, приглашения, обращения, активность);
- журнал действий администратора (append-only, переживает удаление сущностей);
- загрузка изображений (JPEG/PNG/WebP/GIF, лимит 10 МБ), аватар;
- rate limiting на регистрацию/вход/коды/форму, CORS, security-заголовки, graceful shutdown;
- метрики Prometheus на `GET /metrics` (HTTP-запросы, задержки, пул БД) без внешних зависимостей.

## Принятые решения (по согласованию с заказчиком)

| № | Вопрос | Решение |
|---|--------|---------|
| 1 | Сколько команд у пользователя | Несколько, но только в разных дисциплинах |
| 2 | Капитан выходит / аккаунт удалён | Команда удаляется (каскадно приглашения и заявки) |
| 3 | Турнир без даты окончания | `endAt` обязателен, проверяется `endAt > startAt` |
| 4 | Размер команды и лимит команд | Обязательные поля, задаёт админ; лимит проверяется при одобрении |
| 5 | Повторная заявка после отказа | Запрещена (`UNIQUE(team_id, tournament_id)`) |
| 6 | Партнёрские турниры | Не входят в текущий объём (этап 2) |
| 7 | Кто видит телефон/Telegram/дату рождения | Только сам пользователь и администраторы |
| 8 | Публичный номер турнира | Генерируется сервером, менять нельзя |
| 9 | Дамп старой БД | Будет передан позже, миграция отдельным этапом |
| 10 | Правки фронтенда | Только по согласованию |
| 11 | СУБД | PostgreSQL |
| 12 | Метрика «активность» | Уникальные пользователи с действиями за день (`analytics_events`) |

## Структура

```
cmd/api              — точка входа
internal/config      — конфигурация из ENV
internal/model       — доменные модели и ошибки
internal/security    — JWT (HS256), bcrypt, коды
internal/store       — PostgreSQL, миграции, запросы
internal/api         — роутер, middleware, обработчики
internal/mail        — Brevo API
internal/metrics     — Prometheus-экспорт (/metrics)
internal/store/migrations — SQL-миграции (embed, применяются на старте)
deploy               — Caddy, install.sh, deploy.sh
.github/workflows    — CI/CD
```

## Локальный запуск

Из корня репозитория:

```bash
cp -n .env.example .env       # заполнить POSTGRES_PASSWORD и JWT_SECRET
chmod 600 .env
make -C backend build-image
docker compose --env-file .env -f backend/docker-compose.yml up -d --build
curl http://127.0.0.1:8086/readyz
```

Чтобы использовать уже развёрнутый PostgreSQL, задайте `DATABASE_URL` в том же `.env` и запустите
`docker compose --env-file .env -f backend/docker-compose.yml up -d --build --no-deps api`.
Строка подключения должна быть доступна из контейнера API. Продовый `.env` в `/opt/phygital`
остаётся на месте: деплой не копирует локальный файл и не заменяет его секреты.

Тесты:

```bash
go test ./...                                  # unit, интеграционные пропускаются без БД
TEST_DATABASE_URL='postgres://user:pass@localhost:5432/phygital_test?sslmode=disable' go test ./... -count=1
```

Интеграционные тесты проверяют инварианты БД: одна команда на дисциплину, одно активное приглашение,
лимит команд, размер состава, каскады при удалении капитана, длину графика статистики.
В CI поднимается PostgreSQL 16 и прогоняется полный набор.

Без Docker:

```bash
export DATABASE_URL='postgres://phygital:pass@localhost:5432/phygital?sslmode=disable'
export JWT_SECRET='0123456789abcdef0123456789abcdef'
go run ./cmd/api
```

Миграции применяются автоматически при старте. При первом запуске создаётся администратор из `ADMIN_EMAIL`/`ADMIN_PASSWORD`. Его адрес меняется через настройки сервера, чтобы при перезапуске не создать второй аккаунт.

## Переменные окружения

| Переменная | Обязательна | Описание |
|---|---|---|
| `DATABASE_URL` | да | строка подключения PostgreSQL |
| `JWT_SECRET` | да | минимум 32 символа |
| `JWT_TTL_HOURS` | нет | срок access-токена, по умолчанию 24 |
| `CORS_ORIGINS` | нет | список origin через запятую |
| `PUBLIC_BASE_URL` | нет | базовый URL для ссылок на загруженные файлы |
| `UPLOAD_DIR` | нет | каталог загрузок, по умолчанию `/data/uploads` |
| `BREVO_API_KEY` | для писем | ключ Brevo API v3 |
| `BREVO_SENDER_EMAIL` | нет | отправитель, должен быть подтверждён в Brevo |
| `REQUIRE_EMAIL_VERIFICATION` | нет | `true` — вход только после кода из письма |
| `ADMIN_EMAIL` / `ADMIN_PASSWORD` | для bootstrap | первый администратор |
| `APP_TIMEZONE` | нет | `Europe/Moscow` |
| `MAX_UPLOAD_MB` | нет | лимит загрузки, по умолчанию 10 |
| `METRICS_TOKEN` | нет | Bearer-токен для `GET /metrics`; пусто — метрики доступны только с loopback |
| `DISCIPLINES` | нет | список дисциплин через запятую |

## API

Полное описание: [docs/API.md](docs/API.md), машиночитаемая спецификация: [docs/openapi.yaml](docs/openapi.yaml). Кратко:

- `POST /api/v1/auth/register|login|verify-email|resend-code|forgot-password|reset-password`
- `GET|PATCH /api/v1/auth/me`, `POST /api/v1/auth/change-password|logout`
- `GET|POST /api/v1/teams`, `GET|PATCH|DELETE /api/v1/teams/{id}`, `.../members`, `.../captain`, `.../leave`
- `GET|POST /api/v1/invitations`, `.../{id}/accept|decline`, `DELETE /api/v1/invitations/{id}`
- `GET /api/v1/notifications`, `/unread-count`, `/read-all`, `POST /{id}/read`
- `GET|POST /api/v1/tournaments`, `GET|PATCH|DELETE /{id}`
- `GET|POST /api/v1/tournament-applications`, `PATCH /{id}/status`
- `POST /api/v1/feedback`, `GET /api/v1/admin/feedback`, `.../viewed`, `.../status`
- `GET /api/v1/admin/{users,teams,invitations,applications,stats,logs}`

Формат списков: `{ "items": [...], "meta": { "total", "page", "limit" } }`.
Формат ошибки: `{ "message": "...", "code": "CODE", "fields": {...} }`.

## Brevo

Используется `POST https://api.brevo.com/v3/smtp/email` с заголовком `api-key`.
Письма: код подтверждения регистрации, код восстановления пароля, временный пароль от администратора.
Домен отправителя (`BREVO_SENDER_EMAIL`) должен быть подтверждён в Brevo (SPF/DKIM), иначе письма будут отклонены.

Без `BREVO_API_KEY` сервис работает, но коды пишутся в лог (`email not sent`) — режим разработки.

## Деплой

```bash
SSH_HOST=root@80.71.226.126 DOMAIN=api.80.71.226.126.nip.io ./deploy/deploy.sh
```

Скрипт собирает `linux/amd64`, копирует бинарник и compose, генерирует `.env` с секретами (если его нет), поднимает контейнеры и настраивает Caddy.

Публичный адрес по умолчанию — `https://api.80.71.226.126.nip.io` (валидный TLS через Let's Encrypt).
Когда `api.phygitalcore.ru` будет указывать A-записью на сервер, достаточно:

```bash
DOMAIN=api.phygitalcore.ru ./deploy/deploy.sh
```

## CI/CD

`.github/workflows/ci.yml`: на каждый push — `go vet`, `go test`, сборка; на push в `main` — деплой по SSH.

Секреты репозитория:

| Секрет | Значение |
|---|---|
| `SSH_HOST` | `80.71.226.126` |
| `SSH_USER` | `root` |
| `SSH_KEY` | приватный ключ с доступом на сервер |
| `SSH_PORT` | `22` (необязательно) |

CI: `go vet`, unit + интеграционные тесты на PostgreSQL 16, сборка; на push в `main` — деплой по SSH.

## Интеграция с фронтендом

Текущий фронтенд работает на `localDataSource` (IndexedDB/localStorage) и не вызывает API.
Контракт бэкенда совпадает по смыслу и camelCase-полям с типами `src/entities/*`, но списки отдаются в конверте `{items, meta}`.
Для переключения нужен тонкий адаптер в `src/shared/api` (замена `localDataSource` на HTTP-источник) — это изменение фронтенда, выполняется только после согласования.

Отличия, которые нужно учесть при интеграции:

- `Team.members[]` содержит `userId`, `firstName`, `lastName`, `captain`, `joinedAt`;
- `Tournament` содержит `teamSize`, `maxTeams`, `venue`, `organizerName`, `prize`, `history`, `stages`, `gallery`, `status`;
- `User` содержит `avatar`, `emailVerified`, `mustChangePassword`;
- уведомления отдаются с `read: boolean`, как в текущих типах.

## Безопасность

- bcrypt cost 12, JWT HS256 с `token_version` (logout инвалидирует все сессии);
- роль проверяется на сервере, администратор не может изменить свою роль, удалить/заблокировать себя или остаться без администраторов;
- администратор не может входить в игровой состав;
- rate limit: регистрация 5/мин, вход 10/мин, коды 3/мин, форма 5/мин;
- входные данные валидируются на сервере, SQL — только параметризованные запросы;
- секреты только в `.env` (chmod 600), в коде их нет.
