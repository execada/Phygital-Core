import { API_BASE_URL } from "@/shared/config";
import { toApplication, toTournament } from "./adapters";
import { type PlatformActions } from "../model/types";
import { type ActionContext } from "./actionContext";


const DEFAULT_DISCIPLINE = "Фиджитал-спорт";
const DEFAULT_TEAM_SIZE = 5;
const DEFAULT_MAX_TEAMS = 16;

// Бэкенд ждёт полный ISO-8531-таймстемп с зоной; дата без времени дополняется.
function toIso(value: string, time: string): string {
  if (!value) return value;
  if (value.includes("T")) return value;
  return `${value}T${time}+05:00`;
}

function nextDay(value: string): string {
  const date = new Date(value.includes("T") ? value : `${value}T00:00:00`);
  if (Number.isNaN(date.getTime())) return value;
  date.setDate(date.getDate() + 1);
  return date.toISOString().slice(0, 10);
}

export function createTournamentActions(
  context: ActionContext,
): Pick<
  PlatformActions,
  | "submitTournamentApplication"
  | "createTournament"
  | "updateTournament"
  | "deleteTournament"
  | "updateTournamentApplication"
> {
  const { state, signedInUser, mutate, withLog, commitAdmin, fullName } = context;

  const getToken = () => localStorage.getItem("jwt_token");
  const BASE_URL = API_BASE_URL;

  return {
    // ПОДАЧА ЗАЯВКИ
    submitTournamentApplication: async (teamId, tournamentId, additionalInfo) => {
      if (!signedInUser) throw new Error("Требуется авторизация");
      const team = state.teams.find((item) => item.id === teamId),
        tournament = state.tournaments.find((item) => item.id === tournamentId);
      if (!team || !tournament) throw new Error("Команда или турнир не найдены");

      if (
        state.tournamentApplications.some(
          (item) =>
            item.teamId === teamId &&
            item.tournamentId === tournamentId &&
            item.status !== "REJECTED",
        )
      )
        throw new Error("Заявка этой команды уже отправлена");

      const response = await fetch(`${BASE_URL}/tournament-applications`, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          Authorization: `Bearer ${getToken()}`,
        },
        body: JSON.stringify({
          teamId,
          tournamentId,
          captainName: fullName(signedInUser),
          additionalInfo: additionalInfo.trim(),
        }),
      });

      if (!response.ok) throw new Error("Ошибка отправки заявки");
      const savedApp = toApplication(await response.json());

      await mutate((previous) =>
        withLog(
          {
            ...previous,
            tournamentApplications: [savedApp, ...previous.tournamentApplications],
          },
          fullName(signedInUser),
          "Создание",
          "Заявка на турнир",
          savedApp.id,
          `Подана заявка команды «${team.name}» на «${tournament.name}»`,
        ),
      );
    },

    // СОЗДАНИЕ ТУРНИРА
    createTournament: async (draft) => {
      if (
        !draft.name.trim() ||
        !draft.shortDescription.trim() ||
        !draft.city.trim() ||
        !draft.startAt // <-- Обязательна только дата начала
      )
        throw new Error("Заполните обязательные поля");
      if (draft.shortDescription.length > 500)
        throw new Error("Краткое описание не должно превышать 500 символов");

      // Проверяем окончание только если оно указано
      if (draft.endAt && new Date(draft.endAt) <= new Date(draft.startAt))
        throw new Error("Окончание должно быть позднее начала");

      // Бэкенд требует и дату окончания: если её не указали — берём следующий день.
      const response = await fetch(`${BASE_URL}/tournaments`, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          Authorization: `Bearer ${getToken()}`,
        },
        body: JSON.stringify({
          name: draft.name.trim(),
          shortDescription: draft.shortDescription.trim(),
          city: draft.city.trim(),
          teamSize: draft.teamSize ?? DEFAULT_TEAM_SIZE,
          maxTeams: draft.maxTeams ?? DEFAULT_MAX_TEAMS,
          // Если startAt пришел как "YYYY-MM-DD", добавляем время "00:00:00"
          startAt: toIso(draft.startAt, "00:00:00"),
          endAt: toIso(draft.endAt || nextDay(draft.startAt), "23:59:59"),
          registrationEndsAt: null,
          description: draft.fullDescription?.trim() || draft.shortDescription.trim(),
          discipline: draft.discipline || DEFAULT_DISCIPLINE,
          format: "",
          venue: "",
          rules: [],
          imageUrl: draft.imageUrl,
        }),
      });

      if (!response.ok) throw new Error("Ошибка сервера при создании турнира");
      const savedTournament = toTournament(await response.json());

      await commitAdmin(
        "Создание",
        "Турнир",
        savedTournament.id,
        `Создан турнир «${savedTournament.name}»`,
        (previous) => ({
          ...previous,
          tournaments: [...previous.tournaments, savedTournament],
        }),
      );
    },

    // ОБНОВЛЕНИЕ ТУРНИРА
    updateTournament: async (id, patch) => {
      const existing = state.tournaments.find((item) => item.id === id);
      if (!existing) throw new Error("Турнир не найден");
      const next = { ...existing, ...patch };

      if (
        !next.name.trim() ||
        !next.shortDescription.trim() ||
        !next.city.trim() ||
        !next.startAt // <-- Обязательна только дата начала
      )
        throw new Error("Заполните обязательные поля");

      if (next.endAt && new Date(next.endAt) <= new Date(next.startAt))
        throw new Error("Окончание должно быть позднее начала");

      const response = await fetch(`${BASE_URL}/tournaments/${id}`, {
        method: "PUT",
        headers: {
          "Content-Type": "application/json",
          Authorization: `Bearer ${getToken()}`,
        },
        body: JSON.stringify({
          name: next.name.trim(),
          shortDescription: next.shortDescription.trim(),
          city: next.city.trim(),
          teamSize: next.teamSize ?? DEFAULT_TEAM_SIZE,
          maxTeams: next.maxTeams ?? DEFAULT_MAX_TEAMS,
          startAt: toIso(next.startAt, "00:00:00"),
          endAt: toIso(next.endAt || nextDay(next.startAt), "23:59:59"),
          registrationEndsAt: null,
          description: next.description,
          discipline: next.discipline || DEFAULT_DISCIPLINE,
          format: next.format,
          venue: next.venue,
          rules: next.rules,
          imageUrl: next.imageUrl,
        }),
      });

      if (!response.ok) throw new Error("Ошибка сервера при обновлении турнира");

      await commitAdmin("Изменение", "Турнир", id, "Обновлены данные турнира", (previous) => ({
        ...previous,
        tournaments: previous.tournaments.map((item) =>
          item.id === id
            ? {
                ...next,
                name: next.name.trim(),
                city: next.city.trim(),
                shortDescription: next.shortDescription.trim(),
              }
            : item,
        ),
      }));
    },

    // УДАЛЕНИЕ ТУРНИРА
    deleteTournament: async (id) => {
      const response = await fetch(`${BASE_URL}/tournaments/${id}`, {
        method: "DELETE",
        headers: { Authorization: `Bearer ${getToken()}` },
      });

      if (!response.ok) throw new Error("Ошибка сервера при удалении турнира");

      await commitAdmin(
        "Удаление",
        "Турнир",
        id,
        "Турнир и связанные заявки удалены",
        (previous) => ({
          ...previous,
          tournaments: previous.tournaments.filter((tournament) => tournament.id !== id),
          tournamentApplications: previous.tournamentApplications.filter(
            (item) => item.tournamentId !== id,
          ),
        }),
      );
    },

    // ОБНОВЛЕНИЕ СТАТУСА ЗАЯВКИ
    updateTournamentApplication: async (id, status) => {
      const response = await fetch(`${BASE_URL}/tournament-applications/${id}/status`, {
        method: "PUT",
        headers: {
          "Content-Type": "application/json",
          Authorization: `Bearer ${getToken()}`,
        },
        body: JSON.stringify({ status }),
      });

      if (!response.ok) throw new Error("Ошибка обновления статуса заявки");

      await commitAdmin(
        status === "APPROVED" ? "Одобрение" : "Отклонение",
        "Заявка на турнир",
        id,
        `Статус заявки изменён на ${status}`,
        (previous) => ({
          ...previous,
          tournamentApplications: previous.tournamentApplications.map((application) =>
            application.id === id ? { ...application, status } : application,
          ),
        }),
      );
    },
  };
}
