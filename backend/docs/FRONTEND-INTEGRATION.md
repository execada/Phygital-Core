# Интеграция фронтенда с бэкендом

Бэкенд готов и задеплоен. Фронтенд лежит в `frontend/` (отдельный git) и уже переведён на единый
базовый URL: `src/shared/config/api.ts` берёт `NEXT_PUBLIC_API_URL`, по умолчанию
`https://api.80.71.226.126.nip.io/api/v1`. Часть данных по-прежнему идёт через локальный
`src/shared/api/localDataSource.ts` (IndexedDB/localStorage) — ниже, что осталось перевести на HTTP.

## Что сделано и что осталось

Сделано:

1. **Загрузка данных** — `PlatformProvider` тянет списки с API (`/teams`, `/tournaments`,
   `/invitations`, `/notifications`, `/tournament-applications`, а для админа ещё `/admin/users`,
   `/admin/feedback`, `/admin/logs`) и раскладывает ответы через
   `src/entities/platform/api/adapters.ts` (конверт `{items, meta}` → массив, DTO → типы фронта).
2. **Конфиг** — `src/shared/config/api.ts`, `NEXT_PUBLIC_API_URL`, дефолт
   `https://api.80.71.226.126.nip.io/api/v1`.
3. **Токен** — `localStorage["jwt_token"]`, выход теперь вызывает `POST /auth/logout`.
4. **Аутентификация** — подтверждение e-mail кодом, вход при `EMAIL_NOT_VERIFIED`, восстановление
   пароля (e-mail → код → новый пароль) реализованы в `AuthModal`/`AuthProvider`.
5. **Действия** — команды (`POST /teams`, `/admin/teams`, `/teams/{id}/leave`, `/teams/{id}/captain`),
   приглашения (`POST /invitations`, `DELETE /invitations/{id}`), заявки, турниры, админ-пользователи.

Осталось:

1. **Загрузка изображений** — турниры и аватар через `POST /uploads` и `POST /me/avatar` (multipart),
   сейчас картинка читается в data-URL прямо в форме.
2. **Турнирная форма** — бэкенд требует `endAt`, `teamSize`, `maxTeams`; сейчас подставляются значения
   по умолчанию (`+1 день`, 5 игроков, 16 команд) — поля стоит вынести в форму.
3. **Тесты** — `npm run test:api` проверяет адаптеры, обратную связь и авторизацию на моке `fetch`.

## Соответствие операций

| `PlatformActions` | HTTP |
|---|---|
| `createUser` | `POST /admin/users` |
| `updateUser` | `PATCH /admin/users/{id}` |
| `resetPassword` | `POST /admin/users/{id}/reset-password` |
| `deleteUser` | `DELETE /admin/users/{id}` |
| `createTeam` | `POST /teams` (USER) или `POST /admin/teams` (ADMIN) |
| `createCaptainTeam` | `POST /teams` |
| `sendInvitation` | `POST /invitations` (уведомление создаёт сервер) |
| `respondInvitation` | `POST /invitations/{id}/accept|decline` |
| `cancelInvitation` | `DELETE /invitations/{id}` |
| `markNotificationsRead` | `POST /notifications/read-all` |
| `submitTournamentApplication` | `POST /tournament-applications` |
| `updateTeam` | `PATCH /teams/{id}` |
| `addTeamMember` | `POST /teams/{id}/members` |
| `removeTeamMember` | `DELETE /teams/{id}/members/{userId}` |
| `leaveTeam` | `POST /teams/{id}/leave` |
| `assignCaptain` | `POST /teams/{id}/captain` |
| `deleteTeam` | `DELETE /teams/{id}` (ADMIN) |
| `createTournament` | `POST /tournaments` |
| `updateTournament` | `PATCH /tournaments/{id}` |
| `deleteTournament` | `DELETE /tournaments/{id}` |
| `updateTournamentApplication` | `PATCH /tournament-applications/{id}/status` |

## Приглашения, уведомления и смена e-mail

- Капитан выбирает игрока из `GET /users/search?q=…` и отправляет его `id` в `POST /invitations`
  как `recipientId`. Список игроков админки для отправки не нужен. Входящие и исходящие списки
  загружаются отдельно с `box=incoming` и `box=outgoing`.
- `GET /notifications` возвращает активные уведомления. После `POST /notifications/read-all`
  прочитанные записи исчезают при повторном запросе, кроме приглашений, ожидающих ответа.
  Для истории используйте `GET /notifications?unreadOnly=false`.
- Форма смены e-mail с JWT вызывает
  `POST /auth/change-email/request` с `{newEmail, currentPassword}`, затем
  `POST /auth/change-email/confirm` с `{newEmail, code}`. После успеха сохранить новый JWT и
  обновить профиль из поля `user`. Для повторной отправки форма возвращается к вводу текущего пароля и использует первый маршрут.

## Чего в текущем UI нет, но API уже поддерживает

- статистика (`GET /admin/stats`) — карточки и график по дням;
- загрузка файлов (баннер, галерея, аватар);
- пагинация и поиск на публичных списках (API готов, UI — по согласованию);
- отображение `teamSize`/`maxTeams` и проверка состава перед заявкой.

## Порядок

1. Согласовать правки (файлы `src/shared/api/*`, `src/features/auth/*`, формы).
2. Добавить `httpDataSource` и переключатель `NEXT_PUBLIC_DATA_SOURCE=http|local` для безопасного отката.
3. Прогнать e2e-сценарии на staging.
4. Переключить прод, оставить `local` как fallback на один релиз.
