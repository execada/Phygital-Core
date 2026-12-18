"use client";
import { useRef, useState } from "react";
import { Bell, Check, X } from "lucide-react";
import { usePlatformStore } from "@/entities/platform";
import { useAuth } from "@/entities/user";
import { useApp } from "@/shared/providers";
import { Button } from "@/shared/ui/Button";
import { Modal } from "@/shared/ui/Modal";
export function NotificationCenter() {
  const { user } = useAuth(),
    store = usePlatformStore(),
    { notify } = useApp();
  const [open, setOpen] = useState(false),
    [busy, setBusy] = useState(""),
    [error, setError] = useState("");
  const lock = useRef(false);
  if (!user) return null;
  const items = store.state.notifications
    .filter((item) => item.userId === user.id)
    .sort((a, b) => b.createdAt.localeCompare(a.createdAt));
  const unread = items.filter((item) => !item.read).length;
  const markRead = async () => {
    if (lock.current) return;
    lock.current = true;
    setBusy("read");
    setError("");
    try {
      await store.markNotificationsRead();
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "Не удалось отметить уведомления");
    } finally {
      lock.current = false;
      setBusy("");
    }
  };
  const respond = async (id: string, response: "accepted" | "declined") => {
    if (lock.current) return;
    lock.current = true;
    setBusy(id);
    setError("");
    try {
      await store.respondInvitation(id, response);
      const request =
        store.state.invitations.find((item) => item.id === id)?.kind === "join_request";
      notify(
        request
          ? response === "accepted"
            ? "Заявка принята"
            : "Заявка отклонена"
          : response === "accepted"
            ? "Вы присоединились к команде"
            : "Приглашение отклонено",
      );
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "Не удалось обработать приглашение");
    } finally {
      lock.current = false;
      setBusy("");
    }
  };
  return (
    <div className="notification-center">
      <button
        className="notification-bell"
        aria-expanded={open}
        aria-label={`Уведомления${unread ? `: ${unread} непрочитанных` : ""}`}
        onClick={() => {
          setOpen(true);
          if (unread) void markRead();
        }}
      >
        <Bell />
        {unread > 0 && <span>{unread > 99 ? "99+" : unread}</span>}
      </button>
      {open && (
        <Modal
          title="Уведомления"
          onClose={() => setOpen(false)}
          busy={Boolean(busy)}
          className="notification-center-modal"
        >
          {error && (
            <p className="form-error" role="alert">
              {error}
            </p>
          )}
          {unread > 0 && (
            <Button
              disabled={Boolean(busy)}
              loading={busy === "read"}
              onClick={() => void markRead()}
            >
              Отметить прочитанными
            </Button>
          )}
          {!items.length ? (
            <div className="notification-empty">
              <Bell />
              <b>Пока тихо</b>
              <p>Здесь появятся приглашения, заявки в команду и ответы на них.</p>
            </div>
          ) : (
            <div className="notification-list">
              {items.map((item) => {
                const invitation = store.state.invitations.find(
                  (entry) => entry.id === item.invitationId,
                );
                const actionable =
                  item.type === "team_invitation" &&
                  invitation?.status === "pending" &&
                  invitation.recipientId === user.id;
                return (
                  <article className={!item.read ? "unread" : ""} key={item.id}>
                    <div>
                      <b>{item.title || "Уведомление"}</b>
                      {Number.isFinite(Date.parse(item.createdAt)) && (
                        <time dateTime={item.createdAt}>
                          {new Date(item.createdAt).toLocaleString("ru-RU")}
                        </time>
                      )}
                    </div>
                    <p>{item.message || "Дополнительная информация отсутствует."}</p>
                    {invitation?.discipline && <small>{invitation.discipline}</small>}
                    {actionable && (
                      <div className="notification-actions">
                        <Button
                          variant="primary"
                          disabled={Boolean(busy)}
                          loading={busy === invitation.id}
                          onClick={() => void respond(invitation.id, "accepted")}
                        >
                          <Check />
                          Принять
                        </Button>
                        <Button
                          disabled={Boolean(busy)}
                          onClick={() => void respond(invitation.id, "declined")}
                        >
                          <X />
                          Отклонить
                        </Button>
                      </div>
                    )}
                    {item.invitationId && !actionable && (
                      <small>
                        {invitation?.status === "accepted"
                          ? "Приглашение принято"
                          : invitation?.status === "declined"
                            ? "Приглашение отклонено"
                            : invitation?.status === "cancelled"
                              ? "Приглашение отменено"
                              : "Приглашение недоступно или уже обработано"}
                      </small>
                    )}
                  </article>
                );
              })}
            </div>
          )}
        </Modal>
      )}
    </div>
  );
}
