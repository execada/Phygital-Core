"use client";

import { DisciplineField } from "@/shared/ui/DisciplineField";
import { Button } from "@/shared/ui/Button";
import { useState, type FormEvent } from "react";
import { Plus, Search, UserRound, X } from "lucide-react";
import { Modal } from "@/shared/ui/Modal";
import { SecondaryButton } from "@/shared/ui/Button";
import { Pager } from "@/shared/ui/Pagination";
import type { User } from "@/entities/user";
import { useCatalogPage, usePlatformStore } from "@/entities/platform";

function PlayerPicker({ exclude, choose }: { exclude: string[]; choose: (user: User) => void }) {
  const [query, setQuery] = useState("");
  const { state } = usePlatformStore();
  const { page, pages, setPage, error, loaded } = useCatalogPage("users", query, "USER");
  const users = state.users.filter(
    (user) => !exclude.includes(user.id) && user.status !== "BLOCKED",
  );
  return (
    <>
      <label>
        <Search />
        <input
          aria-label="Поиск зарегистрированных пользователей"
          autoFocus
          value={query}
          onChange={(event) => {
            setQuery(event.target.value);
            setPage(1);
          }}
          placeholder="Имя, фамилия, email или телефон"
        />
      </label>
      {error ? (
        <p role="alert">{error}</p>
      ) : !loaded ? (
        <p>Поиск пользователей…</p>
      ) : !users.length ? (
        <p>Нет доступных игроков на этой странице.</p>
      ) : (
        <div className="search-results">
          {users.map((user) => (
            <button type="button" key={user.id} onClick={() => choose(user)}>
              <UserRound />
              <span>
                <b>
                  {user.firstName} {user.lastName}
                </b>
                <small>{user.email}</small>
              </span>
            </button>
          ))}
        </div>
      )}
      <Pager page={page} pages={pages} onChange={setPage} />
    </>
  );
}

export function TeamBuilderModal({
  onClose,
  onCreated,
}: {
  onClose: () => void;
  onCreated: () => void;
}) {
  const { createTeam } = usePlatformStore();
  const [name, setName] = useState("");
  const [players, setPlayers] = useState<User[]>([]);
  const selectedIds = players.map((item) => item.id);
  const [pickerOpen, setPickerOpen] = useState(false);
  const [captainId, setCaptainId] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  const choose = (user: User) => {
    if (selectedIds.includes(user.id)) return;
    setPlayers((previous) => [...previous, user]);
    setPickerOpen(false);
  };
  const remove = (id: string) => {
    setPlayers((previous) => previous.filter((value) => value.id !== id));
    if (captainId === id) setCaptainId("");
  };
  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (busy) return;
    const discipline = String(
      new FormData(event.currentTarget as HTMLFormElement).get("discipline") ?? "",
    );
    if (!discipline) return setError("Выберите дисциплину");
    setBusy(true);
    setError("");
    try {
      await createTeam({ name, discipline, playerIds: selectedIds, captainId });
      onCreated();
      onClose();
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "Не удалось создать команду");
    } finally {
      setBusy(false);
    }
  };

  return (
    <Modal
      title="Создание команды"
      subtitle="Добавьте зарегистрированных игроков и назначьте капитана."
      onClose={onClose}
      busy={busy}
    >
      <form onSubmit={submit} className="team-builder">
        <label>
          Название команды <b className="required">*</b>
          <input
            value={name}
            onChange={(event) => setName(event.target.value)}
            required
            maxLength={80}
          />
        </label>
        <DisciplineField />
        <fieldset>
          <legend>
            Свободные слоты игроков <b className="required">*</b>
          </legend>
          <div className="dynamic-players">
            {Array.from({ length: Math.max(5, players.length + 1) }, (_, index) => {
              const id = selectedIds[index];
              if (!id)
                return (
                  <button
                    type="button"
                    className="player-slot empty"
                    key={`empty-${index}`}
                    onClick={() => {
                      setPickerOpen(true);
                    }}
                  >
                    <Plus />
                    <span>Свободный слот {index + 1}</span>
                  </button>
                );
              const user = players.find((item) => item.id === id)!;
              return (
                <div className="player-slot filled" key={id}>
                  <span>
                    <UserRound />
                    <span>
                      <b>
                        {user.firstName} {user.lastName}
                      </b>
                      <small>{user.email}</small>
                    </span>
                  </span>
                  <button
                    type="button"
                    className="slot-remove"
                    onClick={() => remove(id)}
                    aria-label={`Удалить ${user.firstName} ${user.lastName}`}
                  >
                    <X />
                  </button>
                </div>
              );
            })}
          </div>
        </fieldset>
        {pickerOpen && (
          <section className="user-search glass">
            <button
              type="button"
              className="search-close"
              onClick={() => setPickerOpen(false)}
              aria-label="Закрыть поиск"
            >
              <X />
            </button>
            <PlayerPicker choose={choose} exclude={selectedIds} />
          </section>
        )}
        <label>
          Капитан команды <b className="required">*</b>
          <select value={captainId} onChange={(event) => setCaptainId(event.target.value)} required>
            <option value="">Выберите игрока из состава</option>
            {selectedIds.map((id) => {
              const user = players.find((item) => item.id === id)!;
              return (
                <option value={id} key={id}>
                  {user.firstName} {user.lastName}
                </option>
              );
            })}
          </select>
        </label>
        {error && (
          <p className="form-error" role="alert">
            {error}
          </p>
        )}
        <div className="form-actions">
          <SecondaryButton type="button" onClick={onClose} disabled={busy}>
            Отмена
          </SecondaryButton>
          <Button variant="primary" className="primary" type="submit" loading={busy}>
            {busy ? "Создание…" : "Создать команду"}
          </Button>
        </div>
      </form>
    </Modal>
  );
}
