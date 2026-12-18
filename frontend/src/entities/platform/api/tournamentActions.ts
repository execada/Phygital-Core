import { getToken } from "@/shared/session";
import { API_BASE_URL } from "@/shared/config";
import { toApplication, toTournament } from "./adapters";
import { type PlatformActions } from "../model/types";
import { type ActionContext } from "./actionContext";

import { toInstant } from "@/shared/datetime";
const DEFAULT_TEAM_SIZE = 5;
const DEFAULT_MAX_TEAMS = 16;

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
          additionalInfo: additionalInfo.trim(),
        }),
      });

      if (!response.ok)
        throw new Error(
          ((await response.json().catch(() => null)) as { message?: string } | null)?.message ||
            "Ошибка отправки заявки",
        );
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
        !draft.startAt ||
        !draft.endAt ||
        !draft.discipline
      )
        throw new Error("Заполните обязательные поля");
      if (draft.shortDescription.length > 500)
        throw new Error("Краткое описание не должно превышать 500 символов");

      if (draft.endAt && new Date(draft.endAt) <= new Date(draft.startAt))
        throw new Error("Окончание должно быть позднее начала");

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
          startAt: toInstant(draft.startAt),
          endAt: toInstant(draft.endAt, true),
          registrationEndsAt: null,
          description: draft.fullDescription?.trim() || draft.shortDescription.trim(),
          discipline: draft.discipline,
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
      const { updatedAt: version, imageName, ...changes } = patch;
      if (!version) throw new Error("Обновите карточку турнира перед сохранением");
      if (changes.startAt !== undefined) changes.startAt = toInstant(changes.startAt);
      if (changes.endAt !== undefined) changes.endAt = toInstant(changes.endAt ?? "", true);
      const response = await fetch(`${BASE_URL}/tournaments/${id}`, {
        method: "PATCH",
        headers: {
          "Content-Type": "application/json",
          Authorization: `Bearer ${getToken()}`,
        },
        body: JSON.stringify({ ...changes, version }),
      });
      if (!response.ok) {
        const body = (await response.json().catch(() => null)) as { message?: string } | null;
        throw new Error(body?.message || "Ошибка сервера при обновлении турнира");
      }
      const saved = toTournament(await response.json());
      await commitAdmin("Изменение", "Турнир", id, "Обновлены данные турнира", (previous) => ({
        ...previous,
        tournaments: previous.tournaments.map((item) =>
          item.id === id ? { ...saved, imageName } : item,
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

      if (!response.ok)
        throw new Error(
          ((await response.json().catch(() => null)) as { message?: string } | null)?.message ||
            "Ошибка обновления статуса заявки",
        );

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
