import { API_BASE_URL } from "@/shared/config";
import { type PlatformActions } from "../model/types";
import { type InvitationStatus } from "@/entities/team-invitation/@x/platform";
import { type ActionContext } from "./actionContext";
import { toInvitation, toTeam } from "./adapters";

export function createInvitationActions(
  context: ActionContext,
): Pick<
  PlatformActions,
  "sendInvitation" | "requestToJoinTeam" | "respondInvitation" | "cancelInvitation"
> {
  const { state, signedInUser, mutate, withLog, fullName } = context;

  const getToken = () => localStorage.getItem("jwt_token");
  const BASE_URL = API_BASE_URL;

  return {
    // ОТПРАВКА ПРИГЛАШЕНИЯ
    sendInvitation: async (teamId, recipientId) => {
      if (!signedInUser) throw new Error("Требуется авторизация");
      const team = state.teams.find((item) => item.id === teamId),
        recipient = state.users.find((item) => item.id === recipientId);
      if (!team) throw new Error("Команда не найдена");
      if (!recipientId || recipientId === signedInUser.id || recipient?.role === "ADMIN")
        throw new Error("Выберите другого игрока");
      if (team.members.some((item) => item.id === recipientId))
        throw new Error("Игрок уже в составе");
      if (
        state.invitations.some(
          (item) =>
            item.teamId === teamId &&
            (item.kind === "join_request" ? item.senderId : item.recipientId) === recipientId &&
            item.status === "pending",
        )
      )
        throw new Error("Игрок уже приглашён");

      if (!team.members.some((member) => member.id === signedInUser.id && member.captain))
        throw new Error("Приглашения может отправлять только капитан");

      // Сервер проверяет получателя, права капитана и ограничения состава.
      const response = await fetch(`${BASE_URL}/invitations`, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          Authorization: `Bearer ${getToken()}`,
        },
        body: JSON.stringify({
          teamId,
          recipientId,
        }),
      });

      if (!response.ok) {
        const error = (await response.json().catch(() => ({}))) as { message?: string };
        throw new Error(error.message || "Не удалось отправить приглашение");
      }
      // Уведомление получателю бэкенд создаёт сам вместе с приглашением.
      const savedInvitation = toInvitation(await response.json());

      await mutate((previous) =>
        withLog(
          {
            ...previous,
            invitations: [savedInvitation, ...previous.invitations],
          },
          fullName(signedInUser),
          "Приглашение",
          "Команда",
          teamId,
          recipient ? `Приглашён игрок ${fullName(recipient)}` : "Игрок приглашён в команду",
        ),
      );
      window.dispatchEvent(new Event("phygital:platform-refresh"));
    },

    requestToJoinTeam: async (teamId) => {
      if (!signedInUser) throw new Error("Войдите в аккаунт, чтобы отправить заявку");
      const result = await fetch(`${BASE_URL}/teams/${teamId}/join-requests`, {
        method: "POST",
        headers: { Authorization: `Bearer ${getToken()}` },
      });
      if (!result.ok) {
        const error = (await result.json().catch(() => ({}))) as { message?: string };
        throw new Error(error.message || "Не удалось отправить заявку");
      }
      const request = toInvitation(await result.json());
      await mutate((previous) => ({
        ...previous,
        invitations: [request, ...previous.invitations.filter((item) => item.id !== request.id)],
      }));
      window.dispatchEvent(new Event("phygital:platform-refresh"));
    },

    // ОТВЕТ НА ПРИГЛАШЕНИЕ (Принять/Отклонить)
    respondInvitation: async (invitationId, response) => {
      if (!signedInUser) throw new Error("Требуется авторизация");
      const invitation = state.invitations.find((item) => item.id === invitationId);
      if (!invitation || invitation.status !== "pending")
        throw new Error("Приглашение уже обработано");
      if (invitation.recipientId !== signedInUser.id)
        throw new Error("Это приглашение предназначено другому пользователю");

      // Меняем статус и получаем актуальный состав команды.
      const res = await fetch(`${BASE_URL}/invitations/${invitationId}/status`, {
        method: "PUT",
        headers: {
          "Content-Type": "application/json",
          Authorization: `Bearer ${getToken()}`,
        },
        body: JSON.stringify({ status: response }),
      });

      if (!res.ok) {
        const error = (await res.json().catch(() => ({}))) as { message?: string };
        throw new Error(error.message || "Не удалось сохранить ответ");
      }

      const team = state.teams.find((item) => item.id === invitation.teamId);
      const canonical =
        response === "accepted"
          ? await fetch(`${BASE_URL}/teams/${invitation.teamId}`, {
              headers: { Authorization: `Bearer ${getToken()}` },
            })
              .then(async (result) => (result.ok ? toTeam(await result.json()) : null))
              .catch(() => null)
          : null;

      const now = new Date().toISOString(),
        accepted = response === "accepted";

      // 2. Обновляем локальное состояние
      await mutate((previous) => {
        const teams =
          accepted && invitation.kind !== "join_request"
            ? previous.teams.map((item) =>
                item.id === invitation.teamId &&
                !item.members.some((member) => member.id === signedInUser.id)
                  ? {
                      ...item,
                      updatedAt: now,
                      members: [
                        ...item.members,
                        { id: signedInUser.id, name: fullName(signedInUser) },
                      ],
                    }
                  : item,
              )
            : previous.teams;

        const invitations = previous.invitations.map((item) =>
          item.id === invitationId
            ? { ...item, status: response as InvitationStatus, respondedAt: now }
            : item,
        );

        // ВАЖНО: Помечаем связанное уведомление как прочитанное локально
        const notifications = previous.notifications.map((item) =>
          item.invitationId === invitationId && item.userId === signedInUser.id
            ? { ...item, read: true }
            : item,
        );

        return withLog(
          {
            ...previous,
            teams: canonical
              ? [...teams.filter((item) => item.id !== canonical.id), canonical]
              : teams,
            invitations,
            notifications,
          },
          fullName(signedInUser),
          accepted ? "Принятие" : "Отклонение",
          "Приглашение",
          invitationId,
          `${accepted ? "Принято" : "Отклонено"} приглашение в «${team?.name || "команду"}»`,
        );
      });

      window.dispatchEvent(new Event("phygital:platform-refresh"));
    },

    // ОТМЕНА ПРИГЛАШЕНИЯ
    cancelInvitation: async (invitationId) => {
      if (!signedInUser) throw new Error("Требуется авторизация");
      const invitation = state.invitations.find((item) => item.id === invitationId);
      const team = state.teams.find((item) => item.id === invitation?.teamId);
      if (!invitation || invitation.status !== "pending")
        throw new Error("Приглашение уже обработано");
      if (
        invitation.kind === "join_request"
          ? invitation.senderId !== signedInUser.id
          : !team?.members.some((member) => member.id === signedInUser.id && member.captain)
      )
        throw new Error(
          invitation.kind === "join_request"
            ? "Отозвать заявку может только её автор"
            : "Отменить приглашение может только капитан",
        );

      const res = await fetch(`${BASE_URL}/invitations/${invitationId}`, {
        method: "DELETE",
        headers: { Authorization: `Bearer ${getToken()}` },
      });

      if (!res.ok) throw new Error("Ошибка отмены приглашения");

      await mutate((previous) =>
        withLog(
          {
            ...previous,
            invitations: previous.invitations.map((item) =>
              item.id === invitationId
                ? { ...item, status: "cancelled", respondedAt: new Date().toISOString() }
                : item,
            ),
            // Помечаем уведомление как прочитанное при отмене
            notifications: previous.notifications.map((item) =>
              item.invitationId === invitationId && item.userId === signedInUser.id
                ? { ...item, read: true }
                : item,
            ),
          },
          fullName(signedInUser),
          "Отмена",
          "Приглашение",
          invitationId,
          "Приглашение отменено капитаном",
        ),
      );
      window.dispatchEvent(new Event("phygital:platform-refresh"));
    },
  };
}
