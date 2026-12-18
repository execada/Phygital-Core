import { getToken } from "@/shared/session";
import { API_BASE_URL } from "@/shared/config";
import { type PlatformActions } from "../model/types";
import { type ActionContext } from "./actionContext";
export function createNotificationActions(
  context: ActionContext,
): Pick<PlatformActions, "markNotificationsRead"> {
  const { signedInUser, state, mutate } = context;
  return {
    markNotificationsRead: async () => {
      if (!signedInUser) throw new Error("Требуется авторизация");
      const ids = new Set(
        state.notifications
          .filter((item) => item.userId === signedInUser.id && !item.read)
          .map((item) => item.id),
      );
      if (!ids.size) return;
      const response = await fetch(`${API_BASE_URL}/notifications/read-all`, {
        method: "POST",
        headers: { Authorization: `Bearer ${getToken()}` },
      });
      if (!response.ok)
        throw new Error("Не удалось отметить уведомления прочитанными. Повторите попытку.");
      await mutate((previous) => ({
        ...previous,
        notifications: previous.notifications.map((item) =>
          item.userId === signedInUser.id && ids.has(item.id) ? { ...item, read: true } : item,
        ),
      }));
    },
  };
}
