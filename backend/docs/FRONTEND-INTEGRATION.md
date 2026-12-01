# Интеграция фронтенда с бэкендом

Бэкенд готов и задеплоен. Фронтенд лежит в `frontend/` (отдельный git) и уже переведён на единый
базовый URL: `src/shared/config/api.ts` берёт `NEXT_PUBLIC_API_URL`, по умолчанию
`https://api.80.71.226.126.nip.io/api/v1`. Часть данных по-прежнему идёт через локальный
`src/shared/api/localDataSource.ts` (IndexedDB/localStorage) — ниже, что осталось перевести на HTTP.

## Что нужно изменить (минимальный объём)

1. **Новый источник данных** `src/shared/api/httpDataSource.ts`, реализующий существующий интерфейс `DataSource`.
2. **Конфиг**: сделано — `frontend/src/shared/config/api.ts`, `NEXT_PUBLIC_API_URL` (`.env.example`), дефолт `https://api.80.71.226.126.nip.io/api/v1`.
3. **Токен**: `localStorage["jwt_token"]` (уже используется в старом `apiClient.ts`).
4. **Форма входа**: ошибки `EMAIL_NOT_VERIFIED` → показать ввод кода; добавить шаг «код из письма» после регистрации.
5. **Восстановление пароля**: экран «забыли пароль» → e-mail → код → новый пароль (новый UI-сценарий).
6. **Списки**: API отдаёт `{items, meta}` — адаптер разворачивает в массив для текущих компонентов.
7. **Загрузка изображений**: турниры и аватар теперь через `POST /uploads` и `POST /me/avatar` (multipart), а не data-URL в localStorage.

## Соответствие операций

| `PlatformActions` | HTTP |
|---|---|
| `createUser` | `POST /auth/register` + `POST /auth/verify-email` |
| `updateUser` | `PATCH /auth/me` |
| `resetPassword` | `POST /admin/users/{id}/reset-password` |
| `deleteUser` | `DELETE /admin/users/{id}` |
| `createTeam` | `POST /teams` (USER) или `POST /admin/teams` (ADMIN) |
| `createCaptainTeam` | `POST /teams` |
| `sendInvitation` | `POST /invitations` |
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

## Чего в текущем UI нет, но API уже поддерживает

- ввод кода подтверждения e-mail и кода сброса пароля;
- статистика (`GET /admin/stats`) — карточки и график по дням;
- загрузка файлов (баннер, галерея, аватар);
- пагинация и поиск на публичных списках (API готов, UI — по согласованию);
- отображение `teamSize`/`maxTeams` и проверка состава перед заявкой.

## Порядок

1. Согласовать правки (файлы `src/shared/api/*`, `src/features/auth/*`, формы).
2. Добавить `httpDataSource` и переключатель `NEXT_PUBLIC_DATA_SOURCE=http|local` для безопасного отката.
3. Прогнать e2e-сценарии на staging.
4. Переключить прод, оставить `local` как fallback на один релиз.
