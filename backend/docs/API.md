# API PHYGITAL CORE v1

Базовый URL: `https://<host>/api/v1`
Авторизация: `Authorization: Bearer <JWT>`
Формат: JSON, camelCase. Списки: `{"items": [...], "meta": {"total", "page", "limit"}}`.
Ошибки: `{"message": "...", "code": "...", "fields": {"field": "..."}}`.
Машинночитаемая спецификация: [`openapi.yaml`](openapi.yaml) (OpenAPI 3.1).

## Аутентификация

| Метод | Путь | Доступ | Тело / параметры |
|---|---|---|---|
| POST | `/auth/register` | — | `firstName, lastName, email, password` |
| POST | `/auth/login` | — | `email, password` → `{token, expiresAt, user}` |
| POST | `/auth/verify-email` | — | `email, code` → `{token, expiresAt, user}` |
| POST | `/auth/resend-code` | — | `email, purpose: verify_email\|reset_password` |
| POST | `/auth/forgot-password` | — | `email` |
| POST | `/auth/reset-password` | — | `email, code, newPassword` |
| GET | `/auth/me` | JWT | — |
| PATCH | `/auth/me` | JWT | `firstName, lastName, phone, telegram, birthDate, bio, avatar` |
| POST | `/auth/change-password` | JWT | `currentPassword, newPassword` → новый токен |
| POST | `/auth/change-email/request` | JWT | `newEmail, currentPassword` → `{status: "sent"}` |
| POST | `/auth/change-email/confirm` | JWT | `newEmail, code` → `{token, expiresAt, user}` |
| POST | `/auth/logout` | JWT | — (инвалидирует все сессии) |

Коды живут 15 минут, максимум 5 попыток, повторная отправка не чаще раза в минуту.
При смене e-mail старый адрес остаётся действующим до подтверждения. Затем предыдущие токены
отзываются: клиент должен сохранить новый `token` из ответа. Для повторной отправки кода смены
e-mail используется `/auth/change-email/request`, а не `/auth/resend-code`.

## Команды

| Метод | Путь | Доступ |
|---|---|---|
| GET | `/teams?discipline&q&page&limit` | все |
| GET | `/teams/{id}` | все |
| POST | `/teams` | USER (не ADMIN), тело `{name, discipline}` |
| PATCH | `/teams/{id}` | капитан или админ, `{name}` |
| DELETE | `/teams/{id}` | админ |
| POST | `/teams/{id}/members` | капитан или админ, `{userId}` |
| DELETE | `/teams/{id}/members/{userId}` | капитан или админ |
| POST | `/teams/{id}/captain` | капитан или админ, `{userId}` |
| POST | `/teams/{id}/leave` | участник; капитан → команда удаляется |
| GET | `/me/teams` | JWT |
| GET | `/users/search?q=` | капитан или админ; поиск по имени, точному e-mail или от 4 цифр телефона; ответ без контактных данных |

Инварианты: у команды один капитан, он входит в состав. Игрок может состоять в нескольких командах одной или разных дисциплин.

## Приглашения и уведомления

| Метод | Путь | Доступ |
|---|---|---|
| POST | `/invitations` | капитан, `{teamId, recipientId}` |
| POST | `/teams/{id}/join-requests` | игрок вне команды, без тела запроса |
| GET | `/invitations?box=incoming\|outgoing&status&page&limit` | JWT |
| POST | `/invitations/{id}/accept` | получатель |
| POST | `/invitations/{id}/decline` | получатель |
| PUT | `/invitations/{id}/status` | получатель, `{status: accepted\|declined}` (совместимость) |
| DELETE | `/invitations/{id}` | капитан (отмена приглашения) или автор (отзыв заявки) |
| GET | `/notifications?unreadOnly&page&limit` | JWT |
| GET | `/notifications/unread-count` | JWT |
| POST | `/notifications/{id}/read` | JWT |
| POST | `/notifications/read-all` | JWT |

Без `unreadOnly` центр уведомлений показывает непрочитанное и приглашения, которые ещё ждут ответа.
`unreadOnly=true` — только непрочитанное; `unreadOnly=false` — история. Прочтение не удаляет
записи, а принятие, отклонение или отмена убирает исходное приглашение из активного списка.
Запись содержит `kind`: `invitation` или `join_request`. Заявку получает капитан. Одновременно допускается одно приглашение или заявка без ответа на пару «команда и игрок».

При отправке приглашения `TEAM_NOT_FOUND` и `RECIPIENT_NOT_FOUND` различают отсутствующую команду и игрока.

## Турниры

| Метод | Путь | Доступ |
|---|---|---|
| GET | `/tournaments?discipline&city&status&q&page&limit` | все |
| GET | `/tournaments/{id}` | все (с этапами и галереей) |
| POST | `/tournaments` | админ |
| PATCH/PUT | `/tournaments/{id}` | админ; PATCH требует `version` из `updatedAt` |
| DELETE | `/tournaments/{id}` | админ |

Тело турнира:

```json
{
  "name": "Фиджитал Баскетбол",
  "discipline": "Фиджитал-спорт",
  "format": "5×5 · LAN + REAL",
  "city": "Екатеринбург",
  "venue": "Кампус КЦТ",
  "shortDescription": "Реальные броски. Цифровые победы.",
  "description": "Полное описание",
  "startAt": "2027-10-25T09:00:00+05:00",
  "endAt": "2027-10-27T19:00:00+05:00",
  "registrationEndsAt": "2027-10-20T23:59:00+05:00",
  "imageUrl": "/uploads/banner.webp",
  "rules": ["Пункт 1"],
  "teamSize": 5,
  "maxTeams": 16,
  "organizerName": "PHYGITAL CORE",
  "organizerUrl": "https://phygitalcore.ru",
  "prize": "Призовой фонд",
  "history": "История турнира",
  "winnerTeamId": null,
  "stages": [
    {"position": 1, "title": "Онлайн", "description": "", "startAt": null, "endAt": null}
  ],
  "gallery": ["/uploads/1.webp"]
}
```

Обязательны: `name`, `discipline`, `city`, `shortDescription` (≤500), `startAt`, `endAt`, `teamSize`, `maxTeams`.
`publicNumber` и `status` вычисляются сервером. Статусы: `UPCOMING`, `ONGOING`, `FINISHED`.

При подаче заявки на турнир API проверяет `teamSize` и сохраняет состав на момент подачи. Игрок не может быть в двух заявленных составах одного турнира (`TOURNAMENT_ROSTER_OVERLAP`); заявки со статусом `REJECTED` не учитываются. Изменения текущего состава не переносятся в заявку автоматически.

## Заявки на турниры

| Метод | Путь | Доступ |
|---|---|---|
| GET | `/tournament-applications?tournamentId&teamId&status&q&page&limit` | админ — все, капитан — только свои |
| POST | `/tournament-applications` | капитан, `{teamId, tournamentId, additionalInfo}` |
| PATCH | `/tournament-applications/{id}/status` | админ, `{status: APPROVED\|REJECTED}` |

Проверки: капитан команды, турнир не начался, регистрация открыта, состав равен `teamSize`, нет дубля заявки, при одобрении — размер сохранённого состава и лимит `maxTeams`. Если размер изменился, сервер вернёт `409 TEAM_SIZE_MISMATCH`.

## Обратная связь

| Метод | Путь | Доступ |
|---|---|---|
| POST | `/feedback` | все, `{name, email, topic, message}` |
| GET | `/admin/feedback?status&q&page&limit` | админ |
| GET | `/admin/feedback/{id}` | админ |
| PUT | `/admin/feedback/{id}/viewed` | админ |
| PUT | `/admin/feedback/{id}/status` | админ, `{status: new\|in_progress\|closed}` |

Темы: «Участие в турнире», «Регистрация команды», «Правила турнира», «Предложение сотрудничества», «Технические вопросы», «Другое».

## Админка

| Метод | Путь | Описание |
|---|---|---|
| GET | `/admin/users?q&role&page&limit` | список пользователей |
| POST | `/admin/users` | создание (при пустом пароле владелец получает код активации) |
| PATCH | `/admin/users/{id}` | изменение, роль, статус |
| POST | `/admin/users/{id}/reset-password` | отправка одноразового кода владельцу, без пароля в ответе |
| DELETE | `/admin/users/{id}` | удаление после передачи капитанства |
| GET/POST | `/admin/teams` | список / создание `{name, discipline, memberIds, captainId}` |
| GET/PATCH/DELETE | `/admin/teams/{id}` | управление |
| GET | `/admin/invitations?status&page&limit` | все приглашения |
| GET | `/admin/applications` | все заявки |
| GET | `/admin/stats?period=today\|7d\|30d\|month\|year\|custom&from&to` | статистика |
| GET | `/admin/logs?q&action&entityType&page&limit` | журнал |

`/admin/stats` возвращает:

```json
{
  "period": "30d",
  "from": "2026-11-01T00:00:00+03:00",
  "to": "2026-12-01T00:00:00+03:00",
  "cards": {"newUsers":0,"teams":0,"tournaments":0,"applications":0,"approvedApplications":0,"invitations":0,"feedback":0,"adminActions":0},
  "chart": [{"date":"2026-11-01","users":0,"teams":0,"invitations":0,"feedback":0,"activity":0}]
}
```

## Загрузки

| Метод | Путь | Доступ |
|---|---|---|
| POST | `/uploads` | JWT, multipart `file` → `{url, name}` |
| POST | `/me/avatar` | JWT, multipart `file` → обновлённый пользователь |
| GET | `/uploads/{name}` | все |

Допустимо: JPEG, PNG, WebP, GIF; до 10 МБ.

## Служебные

`GET /healthz` — процесс жив; `GET /readyz` — БД доступна.
`GET /metrics` — метрики Prometheus. Доступ: с loopback-адреса, либо с `Authorization: Bearer $METRICS_TOKEN`/
`X-Metrics-Token`, если токен задан; иначе 404.

### Частичные обновления

В `PATCH /auth/me` пропущенные поля сохраняются; пустая строка очищает необязательное поле. Старый `PUT` использует те же правила. Загрузка аватара меняет только ссылку на аватар.

Для турнира передайте в `PATCH` исходный `updatedAt` как `version` и только изменённые поля. `null` очищает `registrationEndsAt` и `winnerTeamId`, `[]` очищает коллекцию. Устаревшая версия возвращает `409 TOURNAMENT_CONFLICT`. Берите новую версию из ответа. `PUT` оставлен для старых клиентов: пропуски сохраняются, но проверка версии выполняется только при её передаче.

При восстановлении администратор запрашивает код, владелец подтверждает его через `/auth/reset-password` и выбирает новый пароль. В момент подтверждения API отзывает прежние токены. Создание без заданного пароля возвращает `activationDelivery`: при `failed` аккаунт уже существует, повторите отправку кода для существующего аккаунта.

### Сеансы, даты и лимиты

Клиент хранит токен в `sessionStorage`. При выборе «Запомнить меня» он использует `localStorage`. Срок действия JWT задаёт `JWT_TTL_HOURS`. Выход очищает обе записи и запрашивает отзыв на сервере.

Форма турнира показывает местное время браузера и отправляет RFC 3339 в UTC. Для старых запросов без смещения применяется `APP_TIMEZONE`. Обе даты обязательны. Дисциплины для команды и турнира берутся из `GET /disciplines`. Игрок может входить в команды разных и одинаковых дисциплин.

`GET /admin/stats` кеширует стандартный период на пять секунд. Для `custom` допустим интервал от `from` до даты не позднее `from` плюс один календарный год. `GET /admin/feedback?status=unread` возвращает новые непросмотренные обращения. Попытка удалить капитана через админку вернёт `409 CAPTAIN_TRANSFER_REQUIRED`.

Загрузка допускает до 30 запросов в минуту с адреса. Максимум 8 192 пикселя по каждой стороне и 12 млн пикселей всего. Некорректное изображение получает 415, превышение лимита тела 413, переполнение каталога 507.
