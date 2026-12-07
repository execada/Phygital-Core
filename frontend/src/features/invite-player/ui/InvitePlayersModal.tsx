"use client";

import { useEffect, useRef, useState, useId } from "react";
import { CircleUserRound, RefreshCw, Search, Send } from "lucide-react";
import { type Team } from "@/entities/team";
import { type User } from "@/entities/user";
import { usePlatformStore } from "@/entities/platform";
import { useAuth, loadPlayerPage } from "@/entities/user";
import { Badge } from "@/shared/ui/Badge";
import { Button } from "@/shared/ui/Button";
import { Modal } from "@/shared/ui/Modal";
export function InvitePlayersModal({
  team,
  close,
  notify,
}: {
  team: Team;
  close: () => void;
  notify: (message: string) => void;
}) {
  const store = usePlatformStore();
  const { user } = useAuth();
  const resultsId = useId();
  const [query, setQuery] = useState(""),
    [page, setPage] = useState(1),
    [retryCount, setRetryCount] = useState(0),
    [busy, setBusy] = useState("");
  const [search, setSearch] = useState<{
    query: string;
    page: number;
    hasMore: boolean;
    items: User[];
    status: "idle" | "loading" | "ready" | "error";
    error: string;
  }>({ query: "", page: 1, hasMore: false, items: [], status: "idle", error: "" });
  const value = query.trim();
  const canLoad = !value || Array.from(value).length >= 2;
  const current = search.query === value && search.page === page;
  const loading =
    Boolean(user?.id) &&
    canLoad &&
    (!current || search.status === "idle" || search.status === "loading");
  const failed = canLoad && current ? search.error : "";
  const lock = useRef(false);
  useEffect(() => {
    const controller = new AbortController();
    if (!canLoad || !user?.id) return;
    const timer = setTimeout(
      () => {
        setSearch({ query: value, page, items: [], hasMore: false, status: "loading", error: "" });
        loadPlayerPage(value, page, controller.signal)
          .then(({ items, hasMore }) => {
            if (!controller.signal.aborted)
              setSearch({ query: value, page, items, hasMore, status: "ready", error: "" });
          })
          .catch((reason) => {
            if (!controller.signal.aborted)
              setSearch({
                query: value,
                page,
                items: [],
                hasMore: false,
                status: "error",
                error: reason instanceof Error ? reason.message : "Не удалось загрузить игроков",
              });
          });
      },
      value ? 250 : 0,
    );
    return () => {
      controller.abort();
      clearTimeout(timer);
    };
  }, [value, page, canLoad, user?.id, retryCount]);
  const results =
    !user?.id || !canLoad || !current || search.status !== "ready"
      ? []
      : search.items.filter(
          (candidate) => candidate.id && candidate.id !== user?.id && candidate.role !== "ADMIN",
        );
  const statusFor = (candidate: User) => {
    if (team.members.some((member) => member.id === candidate.id)) return "member";
    const pending = store.state.invitations.find(
      (item) =>
        item.teamId === team.id &&
        item.status === "pending" &&
        (item.kind === "join_request" ? item.senderId : item.recipientId) === candidate.id,
    );
    return pending ? (pending.kind === "join_request" ? "request" : "pending") : "available";
  };
  const invite = async (candidate: User) => {
    if (lock.current) return;
    lock.current = true;
    setBusy(candidate.id);
    try {
      await store.sendInvitation(team.id, candidate.id);
      notify(`Приглашение для ${candidate.firstName} отправлено`);
    } catch (reason) {
      notify(
        `Ошибка: ${reason instanceof Error ? reason.message : "Не удалось отправить приглашение"}`,
      );
    } finally {
      setBusy("");
      lock.current = false;
    }
  };
  const invitations = store.state.invitations.filter(
    (item) => item.teamId === team.id && item.kind !== "join_request",
  );
  const cancel = async (id: string) => {
    if (lock.current) return;
    lock.current = true;
    setBusy(id);
    try {
      await store.cancelInvitation(id);
      notify("Приглашение отменено");
    } catch (reason) {
      notify(
        `Ошибка: ${reason instanceof Error ? reason.message : "Не удалось отменить приглашение"}`,
      );
    } finally {
      setBusy("");
      lock.current = false;
    }
  };
  const retry = () => {
    setSearch({ query: value, page, items: [], hasMore: false, status: "loading", error: "" });
    setRetryCount((count) => count + 1);
  };
  return (
    <Modal
      title={`Пригласить в ${team.name}`}
      subtitle="Игрок войдёт в состав только после принятия приглашения."
      onClose={close}
      busy={Boolean(busy)}
    >
      <section className="player-search">
        <label className="search-field">
          <Search />
          <input
            value={query}
            onChange={(event) => {
              if (event.target.value.trim() !== value) {
                setPage(1);
                setSearch({
                  query: "",
                  page: 1,
                  items: [],
                  hasMore: false,
                  status: "idle",
                  error: "",
                });
              }
              setQuery(event.target.value);
            }}
            aria-label="Поиск игроков"
            aria-controls={resultsId}
            autoComplete="off"
            placeholder="Имя, фамилия, e-mail или телефон"
            autoFocus
          />
        </label>
        {loading && (
          <p className="loading-line" role="status">
            {value ? "Ищем игроков…" : "Загружаем игроков…"}
          </p>
        )}
        {failed && (
          <div className="search-state">
            <p className="form-error">{failed}</p>
            <Button variant="secondary" className="secondary" onClick={retry}>
              <RefreshCw />
              Повторить
            </Button>
          </div>
        )}
        {!canLoad && <p className="search-state">Введите хотя бы два символа для поиска.</p>}
        {canLoad && current && search.status === "ready" && !results.length && (
          <p className="search-state">
            {value ? "Ничего не найдено. Проверьте запрос." : "На этой странице нет игроков."}
          </p>
        )}
        <div id={resultsId} hidden={!results.length}>
          <ul
            className="invite-results"
            aria-label={value ? "Найденные игроки" : "Каталог игроков"}
          >
            {results.map((candidate) => {
              const status = statusFor(candidate);
              return (
                <li className="invite-result" key={candidate.id}>
                  <CircleUserRound />
                  <span>
                    <b>
                      {candidate.firstName} {candidate.lastName}
                    </b>
                    <small>Зарегистрированный игрок</small>
                  </span>
                  {status === "available" ? (
                    <Button
                      variant="secondary"
                      className="secondary"
                      disabled={Boolean(busy)}
                      aria-label={`Пригласить ${candidate.firstName} ${candidate.lastName}`}
                      loading={busy === candidate.id}
                      onClick={() => void invite(candidate)}
                    >
                      <Send />
                      {busy === candidate.id ? "Отправка…" : "Пригласить"}
                    </Button>
                  ) : (
                    <Badge tone={status === "member" ? "green" : "blue"}>
                      {status === "member"
                        ? "Уже в составе"
                        : status === "request"
                          ? "Заявка в уведомлениях"
                          : "Уже приглашён"}
                    </Badge>
                  )}
                </li>
              );
            })}
          </ul>
        </div>
        {canLoad && (page > 1 || (current && search.hasMore)) && (
          <nav className="invite-pagination" aria-label="Страницы списка игроков">
            <Button
              variant="secondary"
              disabled={page === 1 || Boolean(busy)}
              onClick={() => setPage(page - 1)}
            >
              Назад
            </Button>
            <span aria-live="polite">Страница {page}</span>
            <Button
              variant="secondary"
              disabled={!current || !search.hasMore || Boolean(busy)}
              onClick={() => setPage(page + 1)}
            >
              Дальше
            </Button>
          </nav>
        )}
        {invitations.length > 0 && (
          <div className="invitation-history">
            <h3>Приглашения</h3>
            {invitations.map((invitation) => {
              const recipient = [...store.state.users, ...results].find(
                (item) => item.id === invitation.recipientId,
              );
              return (
                <div key={invitation.id}>
                  <span>
                    {recipient
                      ? `${recipient.firstName} ${recipient.lastName}`
                      : invitation.recipientName || "Пользователь"}
                  </span>
                  <Badge
                    tone={
                      invitation.status === "accepted"
                        ? "green"
                        : invitation.status === "declined" || invitation.status === "cancelled"
                          ? "red"
                          : "blue"
                    }
                  >
                    {invitation.status === "pending"
                      ? "Ожидает ответа"
                      : invitation.status === "accepted"
                        ? "Принято"
                        : invitation.status === "declined"
                          ? "Отклонено"
                          : "Отменено"}
                  </Badge>
                  {invitation.status === "pending" && (
                    <button
                      className="text-button"
                      disabled={Boolean(busy)}
                      onClick={() => void cancel(invitation.id)}
                    >
                      {busy === invitation.id ? "Отмена…" : "Отменить"}
                    </button>
                  )}
                </div>
              );
            })}
          </div>
        )}
      </section>
    </Modal>
  );
}
