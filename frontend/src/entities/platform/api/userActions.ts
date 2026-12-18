import { getToken } from "@/shared/session";
import { type PlatformActions } from "../model/types";
import { type ActionContext } from "./actionContext";
import { API_BASE_URL } from "@/shared/config";
import { toUser } from "./adapters";

export function createUserActions(
  context: ActionContext,
): Pick<PlatformActions, "createUser" | "updateUser" | "resetPassword" | "deleteUser"> {
  const { state, signedInUser, requireAdmin, commitAdmin, fullName, setStorageError } = context;

  const BASE_URL = `${API_BASE_URL}/admin/users`;

  return {
    createUser: async (payload) => {
      requireAdmin();
      // Пустой пароль переводит аккаунт на активацию одноразовым кодом.
      if (payload.password && payload.password.length < 8)
        throw new Error("Пароль должен содержать не менее 8 символов");

      const response = await fetch(BASE_URL, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          Authorization: `Bearer ${getToken()}`,
        },
        body: JSON.stringify(payload),
      });

      if (!response.ok) {
        const err = (await response.json()) as { message?: string };
        throw new Error(err.message || "Ошибка создания пользователя");
      }

      const data = (await response.json()) as { user?: unknown; activationDelivery?: string };
      const account = toUser(data.user ?? data);

      await commitAdmin(
        "Создание",
        "Пользователь",
        account.id,
        `Создан пользователь ${fullName(account)}`,
        (previous) => ({
          ...previous,
          users: [
            ...previous.users.filter((item) => item.id !== account.id),
            { ...account, createdAt: new Date().toISOString() },
          ],
        }),
      );
      if (data.activationDelivery === "failed")
        setStorageError(
          "Пользователь создан. Код активации не доставлен. Повторите отправку через сброс пароля.",
        );
    },

    updateUser: async (id, patch) => {
      requireAdmin();
      const existing = state.users.find((user) => user.id === id);
      if (!existing) throw new Error("Пользователь не найден");

      const response = await fetch(`${BASE_URL}/${id}`, {
        method: "PATCH", // Изменили PUT на PATCH
        headers: {
          "Content-Type": "application/json",
          Authorization: `Bearer ${getToken()}`,
        },
        body: JSON.stringify({
          firstName: patch.firstName ?? existing.firstName,
          lastName: patch.lastName ?? existing.lastName,
          email: patch.email ?? existing.email,
          phone: patch.phone ?? existing.phone,
          telegram: patch.telegram ?? existing.telegram,
          birthDate: patch.birthDate ?? existing.birthDate,
          bio: patch.bio ?? existing.bio,
          avatar: patch.avatar ?? existing.avatar ?? "",
          role: patch.role ?? existing.role,
          status: existing.status ?? "ACTIVE",
        }),
      });

      if (!response.ok) throw new Error("Ошибка обновления пользователя");

      await commitAdmin(
        "Изменение",
        "Пользователь",
        id,
        "Обновлены данные пользователя",
        (previous) => ({
          ...previous,
          users: previous.users.map((user) => (user.id === id ? { ...user, ...patch } : user)),
        }),
      );
    },

    resetPassword: async (id) => {
      requireAdmin();
      const existing = state.users.find((user) => user.id === id);
      if (!existing) throw new Error("Пользователь не найден");

      const response = await fetch(`${BASE_URL}/${id}/reset-password`, {
        method: "POST",
        headers: { Authorization: `Bearer ${getToken()}` },
      });

      if (!response.ok) throw new Error("Ошибка сброса пароля");

      await commitAdmin(
        "Сброс пароля",
        "Пользователь",
        id,
        "Код для восстановления отправлен на email пользователя",
        (previous) => previous,
      );
    },

    deleteUser: async (id) => {
      requireAdmin();
      if (id === signedInUser?.id) throw new Error("Нельзя удалить текущий аккаунт");

      if (
        state.teams.some((team) =>
          team.members.some((member) => member.id === id && member.captain),
        )
      )
        throw new Error("Сначала назначьте другого капитана в командах пользователя");

      const response = await fetch(`${BASE_URL}/${id}`, {
        method: "DELETE",
        headers: { Authorization: `Bearer ${getToken()}` },
      });

      if (!response.ok)
        throw new Error(
          ((await response.json().catch(() => null)) as { message?: string } | null)?.message ||
            "Ошибка удаления пользователя",
        );

      await commitAdmin("Удаление", "Пользователь", id, "Пользователь удалён", (previous) => ({
        ...previous,
        users: previous.users.filter((user) => user.id !== id),
        teams: previous.teams.map((team) => ({
          ...team,
          members: team.members.filter((member) => member.id !== id),
        })),
        invitations: previous.invitations.filter(
          (item) => item.recipientId !== id && item.senderId !== id,
        ),
        notifications: previous.notifications.filter((item) => item.userId !== id),
      }));
    },
  };
}
