"use client";

import { useEffect, useRef, useState, useMemo, useDeferredValue } from "react";
import { CircleUserRound, RefreshCw, Search, Send } from "lucide-react";
import { type Team } from "@/entities/team";
import { type User } from "@/entities/user";
import { usePlatformStore } from "@/entities/platform";
import { useAuth, searchUsers } from "@/entities/user";
import { Badge } from "@/shared/ui/Badge";
import { Button } from "@/shared/ui/Button";
import { Modal } from "@/shared/ui/Modal";
import { useTeamLock } from "@/shared/providers";

import { maskPhone } from "@/entities/user";
import { matchesPlayerSearch } from "@/entities/user";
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
  const lockReason = useTeamLock(team.id);
  const [query, setQuery] = useState(""),
    [retryCount, setRetryCount] = useState(0),
    [busy, setBusy] = useState("");
  const [search, setSearch] = useState<{
    query: string;
    items: User[];
    status: "idle" | "loading" | "ready" | "error";
    error: string;
  }>({ query: "", items: [], status: "idle", error: "" });
  const debounced = useDeferredValue(query);
  const loading =
    user?.role !== "ADMIN" &&
    query.trim().length >= 2 &&
    (debounced !== query || search.query !== debounced.trim() || search.status === "loading");
  const failed = query.trim().length >= 2 && search.query === query.trim() ? search.error : "";
  const lock = useRef(false);
  // Админ ищет по уже загруженному списку, капитан — через /users/search.
  const remote = search.items;
  useEffect(() => {
    if (user?.role === "ADMIN") return;
    const value = debounced.trim();
    const controller = new AbortController();
    if (value.length < 2) return;
    const timer = setTimeout(() => {
      setSearch({ query: value, items: [], status: "loading", error: "" });
      searchUsers(value, controller.signal)
        .then((items) => {
          if (!controller.signal.aborted)
            setSearch({ query: value, items, status: "ready", error: "" });
        })
        .catch((reason) => {
          if (!controller.signal.aborted)
            setSearch({
              query: value,
              items: [],
              status: "error",
              error: reason instanceof Error ? reason.message : "Не удалось загрузить игроков",
            });
        });
    }, 250);
    return () => {
      controller.abort();
      clearTimeout(timer);
    };
  }, [debounced, user?.role, retryCount]);
  const results = useMemo(() => {
    const source =
      user?.role === "ADMIN"
        ? store.state.users
        : query.trim().length < 2 || search.query !== debounced.trim() || failed
          ? []
          : remote;
    return source.filter(
      (candidate) =>
        candidate.id !== user?.id &&
        candidate.role !== "ADMIN" &&
        (user?.role !== "ADMIN" || matchesPlayerSearch(candidate, debounced)),
    );
  }, [query, debounced, failed, search.query, store.state.users, remote, user?.id, user?.role]);
  const statusFor = (candidate: User) => {
    if (team.members.some((member) => member.id === candidate.id)) return "member";
    if (candidate.disciplines?.includes(team.discipline)) return "occupied";
    const latest = store.state.invitations.find(
      (item) => item.teamId === team.id && item.recipientId === candidate.id,
    );
    return latest?.status === "accepted" ? "available" : (latest?.status ?? "available");
  };
  const invite = async (candidate: User) => {
    if (lock.current || lockReason) return;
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
  const invitations = store.state.invitations.filter((item) => item.teamId === team.id);
  const cancel = async (id: string) => {
    if (lock.current || lockReason) return;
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
  const retry = () => setRetryCount((value) => value + 1);
  return (
    <Modal
      title={`Пригласить в ${team.name}`}
      subtitle="Игрок войдёт в состав только после принятия приглашения."
      onClose={close}
      busy={Boolean(busy)}
    >
      {lockReason && (
        <p className="team-lock-notice" role="status">
          {lockReason}
        </p>
      )}
      <section className="player-search">
        <label className="search-field">
          <Search />
          <input
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            placeholder="Поиск игрока по имени или фамилии"
            autoFocus
          />
        </label>
        {loading && <p className="loading-line">Ищем зарегистрированных пользователей…</p>}
        {failed && (
          <div className="search-state">
            <p className="form-error">{failed}</p>
            <Button variant="secondary" className="secondary" onClick={retry}>
              <RefreshCw />
              Повторить
            </Button>
          </div>
        )}
        {!loading && !failed && query.trim().length >= 2 && !results.length && (
          <p className="search-state">Ничего не найдено. Проверьте имя или фамилию.</p>
        )}
        {user?.role !== "ADMIN" && query.trim().length < 2 && (
          <p className="search-state">
            Полный каталог игроков появится позже. Пока введите минимум две буквы имени или фамилии
            для поиска.
          </p>
        )}
        <div className="invite-results">
          {!loading &&
            results.map((candidate) => {
              const status = statusFor(candidate);
              return (
                <div className="invite-result" key={candidate.id}>
                  <CircleUserRound />
                  <span>
                    <b>
                      {candidate.firstName} {candidate.lastName}
                    </b>
                    <small>
                      {candidate.phone ? maskPhone(candidate.phone) : "Зарегистрированный игрок"}
                    </small>
                  </span>
                  {status === "available" || status === "declined" || status === "cancelled" ? (
                    <Button
                      variant="secondary"
                      className="secondary"
                      disabled={Boolean(busy) || Boolean(lockReason)}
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
                        : status === "occupied"
                          ? "Уже в этой дисциплине"
                          : "Уже приглашён"}
                    </Badge>
                  )}
                </div>
              );
            })}
        </div>
        {invitations.length > 0 && (
          <div className="invitation-history">
            <h3>Приглашения</h3>
            {invitations.map((invitation) => {
              const recipient = [...store.state.users, ...remote].find(
                (item) => item.id === invitation.recipientId,
              );
              return (
                <div key={invitation.id}>
                  <span>
                    {recipient ? `${recipient.firstName} ${recipient.lastName}` : "Пользователь"}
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
                      disabled={Boolean(busy) || Boolean(lockReason)}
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
