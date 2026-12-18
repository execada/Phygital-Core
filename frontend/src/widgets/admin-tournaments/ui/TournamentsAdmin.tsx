"use client";

import { Button } from "@/shared/ui/Button";
import { useState } from "react";
import { Eye, FileText, PenLine, Plus, Trash2 } from "lucide-react";
import {
  tournamentStatus,
  type Tournament,
  usePartnerTournaments,
  partnerTournamentService,
  isPartnerTournamentId,
  useTournamentPages,
  getTournamentPageDefaults,
  tournamentPageService,
} from "@/entities/tournament";
import { useAuth } from "@/entities/user";
import { usePlatformStore, type TournamentDraft } from "@/entities/platform";
import { AdminPageHeader } from "@/shared/ui/SectionHeader";
import { Badge } from "@/shared/ui/Badge";
import { DataTable } from "@/shared/ui/DataTable";
import { GlowButton } from "@/shared/ui/Button";

import { useAction } from "@/shared/hooks";
import { ActionError } from "@/shared/ui/ActionError";
import { Confirm } from "@/shared/ui/ConfirmDialog";
import { AdminFilters } from "@/features/filter-admin-data";
import { TournamentForm } from "@/features/manage-tournament";
import { TournamentPageEditor } from "@/features/edit-tournament-page";
import { editorDateTime } from "@/shared/datetime";

function coreChanges(draft: TournamentDraft, initial: Tournament): Partial<Tournament> {
  const changes: Partial<Tournament> = {};
  if (draft.name.trim() !== initial.name.trim()) changes.name = draft.name.trim();
  if (draft.shortDescription.trim() !== initial.shortDescription.trim())
    changes.shortDescription = draft.shortDescription.trim();
  if ((draft.fullDescription ?? "").trim() !== initial.description.trim())
    changes.description = draft.fullDescription?.trim() ?? "";
  if (draft.discipline && draft.discipline !== initial.discipline)
    changes.discipline = draft.discipline;
  if (draft.city.trim() !== initial.city.trim()) changes.city = draft.city.trim();
  if (editorDateTime(draft.startAt) !== editorDateTime(initial.startAt))
    changes.startAt = draft.startAt;
  if (editorDateTime(draft.endAt, true) !== editorDateTime(initial.endAt, true))
    changes.endAt = draft.endAt ?? "";
  if ((draft.imageName ?? "") !== (initial.imageName ?? "")) changes.imageName = draft.imageName;
  if ((draft.imageUrl ?? "") !== (initial.imageUrl ?? "")) changes.imageUrl = draft.imageUrl ?? "";
  if (draft.teamSize !== undefined && draft.teamSize !== (initial.teamSize ?? 5))
    changes.teamSize = draft.teamSize;
  if (draft.maxTeams !== undefined && draft.maxTeams !== (initial.maxTeams ?? 16))
    changes.maxTeams = draft.maxTeams;
  return changes;
}

export function TournamentsAdmin() {
  const store = usePlatformStore();
  const { busy, error, run } = useAction();
  const { user } = useAuth();
  const local = usePartnerTournaments();
  const pageContent = useTournamentPages();
  const partnerService = partnerTournamentService;
  const tournaments = [...store.state.tournaments, ...local.tournaments];
  const venueFor = (tournament: Tournament) =>
    isPartnerTournamentId(tournament.id)
      ? (pageContent.pages[tournament.id]?.venue ?? getTournamentPageDefaults(tournament).venue)
      : getTournamentPageDefaults(tournament).venue;
  const [search, setSearch] = useState(""),
    [city, setCity] = useState("ALL"),
    [date, setDate] = useState(""),
    [create, setCreate] = useState(false),
    [selected, setSelected] = useState<Tournament | null>(null),
    [editing, setEditing] = useState<Tournament | null>(null),
    [pageEditing, setPageEditing] = useState<Tournament | null>(null),
    [confirm, setConfirm] = useState(false);
  const cities = [...new Set(tournaments.map((item) => item.city))],
    filtered = tournaments.filter(
      (item) =>
        item.name.toLowerCase().includes(search.toLowerCase()) &&
        (city === "ALL" || item.city === city) &&
        (!date || editorDateTime(item.startAt).slice(0, 10) === date),
    );
  return (
    <>
      <AdminPageHeader
        title="ТУРНИРЫ"
        description="Статус турнира рассчитывается по датам. После создания турнира откройте его и выберите «Страница турнира» для настройки блоков."
        actions={
          <GlowButton onClick={() => setCreate(true)}>
            <Plus /> Создать турнир
          </GlowButton>
        }
      />
      <AdminFilters
        search={search}
        setSearch={setSearch}
        onReset={() => {
          setSearch("");
          setCity("ALL");
          setDate("");
        }}
        extra={
          <>
            <select
              aria-label="Фильтр города"
              value={city}
              onChange={(event) => setCity(event.target.value)}
            >
              <option value="ALL">Все города</option>
              {cities.map((value) => (
                <option key={value}>{value}</option>
              ))}
            </select>
            <input
              aria-label="Фильтр даты"
              type="date"
              value={date}
              onChange={(event) => setDate(event.target.value)}
            />
          </>
        }
      />
      <DataTable
        headers={["Турнир", "Дата", "Город", "Статус", "Действия"]}
        rows={filtered.map((item) => [
          <span key="name">
            {item.name}
            {isPartnerTournamentId(item.id) && (
              <small className="partner-local-label">ОТ ПАРТНЕРОВ · локально</small>
            )}
          </span>,
          new Date(item.startAt).toLocaleString("ru-RU"),
          item.city,
          <Badge
            key="s"
            tone={
              tournamentStatus(item) === "completed"
                ? "red"
                : tournamentStatus(item) === "active"
                  ? "green"
                  : "blue"
            }
          >
            {tournamentStatus(item) === "completed"
              ? "Завершён"
              : tournamentStatus(item) === "active"
                ? "Идёт"
                : "Предстоящий"}
          </Badge>,
          <button
            className="icon-button"
            key="v"
            onClick={() => setSelected(item)}
            aria-label="Просмотреть"
          >
            <Eye />
          </button>,
        ])}
      />
      <ActionError message={error} />
      <ActionError message={local.error ?? ""} />
      <ActionError message={pageContent.error ?? ""} />
      {pageEditing && (
        <TournamentPageEditor
          key={pageEditing.id}
          tournament={pageEditing}
          content={pageContent.pages[pageEditing.id]}
          teams={store.state.teams}
          close={() => setPageEditing(null)}
        />
      )}
      {(create || editing) && (
        <TournamentForm
          tournament={editing}
          venue={editing ? venueFor(editing) : undefined}
          saveError={error}
          destination={editing && isPartnerTournamentId(editing.id) ? "PARTNER" : "PHYGITAL"}
          close={() => {
            setCreate(false);
            setEditing(null);
          }}
          save={(draft, destination, venue) =>
            void run(
              "tournament-save",
              async () => {
                if (editing) {
                  const current = tournaments.find((item) => item.id === editing.id);
                  if (!current) throw new Error("Турнир больше недоступен");
                  const normalizedVenue = venue?.trim();
                  if (venue !== undefined && user?.role !== "ADMIN")
                    throw new Error("Изменять место проведения может только администратор");
                  if (venue !== undefined && !normalizedVenue)
                    throw new Error("Укажите место проведения");
                  const venueChanged =
                    normalizedVenue !== undefined && normalizedVenue !== venueFor(editing);
                  const patch = coreChanges(draft, editing);
                  if (isPartnerTournamentId(editing.id)) {
                    if (Object.keys(patch).length)
                      await partnerService.updateTournament(editing.id, patch, user);
                    if (venueChanged) {
                      await partnerTournamentService.updateVenue(editing.id, normalizedVenue, user);
                      if (pageContent.pages[editing.id])
                        await tournamentPageService.saveVenue(editing, normalizedVenue, user);
                    }
                  } else {
                    if (venueChanged) patch.venue = normalizedVenue;
                    if (Object.keys(patch).length)
                      await store.updateTournament(editing.id, {
                        ...patch,
                        updatedAt: editing.updatedAt,
                      });
                  }
                } else if (destination === "PARTNER") {
                  await partnerService.createTournament(draft, user);
                } else {
                  await store.createTournament(draft);
                }
              },
              editing ? "Турнир обновлён" : "Турнир создан",
            ).then((ok) => {
              if (!ok) return;
              setCreate(false);
              setEditing(null);
            })
          }
          busy={busy === "tournament-save"}
        />
      )}{" "}
      {selected && (
        <aside className="side-panel glass">
          <button onClick={() => setSelected(null)} aria-label="Закрыть">
            ×
          </button>
          <h2>{selected.name}</h2>
          <Badge>{selected.city}</Badge>
          <p>{selected.shortDescription}</p>
          <p>
            {new Date(selected.startAt).toLocaleString("ru-RU")}
            {selected.endAt ? ` — ${new Date(selected.endAt).toLocaleString("ru-RU")}` : ""}
          </p>
          <GlowButton
            onClick={() => {
              setEditing(selected);
              setSelected(null);
            }}
          >
            <PenLine /> Редактировать
          </GlowButton>
          <Button
            onClick={() => {
              setPageEditing(selected);
              setSelected(null);
            }}
          >
            <FileText /> Страница турнира
          </Button>
          <Button variant="danger" className="danger" onClick={() => setConfirm(true)}>
            <Trash2 /> Удалить турнир
          </Button>
        </aside>
      )}
      {confirm && selected && (
        <Confirm
          title="Удалить турнир?"
          text="Турнир исчезнет из списка и публичной части."
          close={() => setConfirm(false)}
          confirm={() =>
            void run(
              "delete-tournament",
              () =>
                isPartnerTournamentId(selected.id)
                  ? partnerService.deleteTournament(selected.id, user)
                  : store.deleteTournament(selected.id).then(() => {}),
              "Турнир удалён",
            ).then((ok) => {
              if (!ok) return;
              setConfirm(false);
              setSelected(null);
            })
          }
          busy={busy === "delete-tournament"}
        />
      )}
    </>
  );
}
