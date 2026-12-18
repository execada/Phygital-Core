"use client";
import { Pager } from "@/shared/ui/Pagination";

import { useState } from "react";
import { Eye } from "lucide-react";
import { usePlatformStore, useCatalogPage } from "@/entities/platform";
import { useAuth } from "@/entities/user";
import {
  usePartnerTournaments,
  partnerTournamentService,
  isPartnerApplicationId,
} from "@/entities/tournament";
import { AdminPageHeader } from "@/shared/ui/SectionHeader";
import { Badge } from "@/shared/ui/Badge";
import { DataTable } from "@/shared/ui/DataTable";

import { useAction } from "@/shared/hooks";
import { ActionError } from "@/shared/ui/ActionError";
import { AdminFilters } from "@/features/filter-admin-data";
import { statusText } from "@/entities/tournament-application";
import { statusTone } from "@/entities/tournament-application";
import { ApplicationPanel } from "@/entities/tournament-application";
export function ApplicationsAdmin() {
  const store = usePlatformStore(),
    { busy, error, run } = useAction();
  const { user } = useAuth();
  const local = usePartnerTournaments();

  const tournaments = [...store.state.tournaments, ...local.tournaments];
  const [search, setSearch] = useState(""),
    [status, setStatus] = useState("ALL"),
    [selected, setSelected] = useState<(typeof store.state.tournamentApplications)[number] | null>(
      null,
    );
  const {
    page,
    pages,
    setPage,
    total,
    error: listError,
    refresh,
  } = useCatalogPage("tournamentApplications", search, status);
  const allApplications = [...store.state.tournamentApplications, ...local.applications];
  const applications = [
    ...store.state.tournamentApplications,
    ...(page === 1 ? local.applications : []).filter((item) => {
      const team = store.state.teams.find((value) => value.id === item.teamId)?.name ?? "";
      const tournament = tournaments.find((value) => value.id === item.tournamentId)?.name ?? "";
      return (
        (status === "ALL" || item.status === status) &&
        `${team} ${tournament} ${item.captainName}`.toLowerCase().includes(search.toLowerCase())
      );
    }),
  ];
  return (
    <>
      <AdminPageHeader
        title="ЗАЯВКИ НА ТУРНИРЫ"
        description="Просмотр и обработка заявок команд."
      />
      <AdminFilters
        search={search}
        setSearch={(value) => {
          setSearch(value);
          setPage(1);
        }}
        status={status}
        setStatus={(value) => {
          setStatus(value);
          setPage(1);
        }}
        onReset={() => {
          setSearch("");
          setPage(1);
          setStatus("ALL");
        }}
      />
      <DataTable
        headers={["Команда", "Капитан", "Турнир", "Дата", "Статус", "Просмотр"]}
        rows={applications.map((item) => [
          item.teamName ?? store.state.teams.find((team) => team.id === item.teamId)?.name ?? "—",
          item.captainName,
          item.tournamentName ??
            tournaments.find((tournament) => tournament.id === item.tournamentId)?.name ??
            "—",
          item.createdAt,
          <Badge key="s" tone={statusTone[item.status]}>
            {statusText[item.status]}
          </Badge>,
          <button
            key="v"
            className="icon-button"
            onClick={() => setSelected(item)}
            aria-label="Просмотреть"
          >
            <Eye />
          </button>,
        ])}
      />
      <Pager page={page} pages={pages} onChange={setPage} />
      <p role="status">{listError || "Заявок на сервере — " + total}</p>
      <ActionError message={error} />
      <ActionError message={local.error ?? ""} />
      {selected && (
        <ApplicationPanel
          title="Заявка на турнир"
          body={
            <>
              <h3>
                {selected.teamName ??
                  store.state.teams.find((team) => team.id === selected.teamId)?.name}
              </h3>
              <p>Капитан: {selected.captainName}</p>
              <p>{selected.additionalInfo || "Дополнительная информация не указана"}</p>
              <Badge
                tone={
                  statusTone[
                    allApplications.find((item) => item.id === selected.id)?.status ??
                      selected.status
                  ]
                }
              >
                {
                  statusText[
                    allApplications.find((item) => item.id === selected.id)?.status ??
                      selected.status
                  ]
                }
              </Badge>
            </>
          }
          close={() => setSelected(null)}
          approve={() =>
            void run(
              "approve",
              () =>
                isPartnerApplicationId(selected.id)
                  ? partnerTournamentService
                      .updateApplicationStatus(selected.id, "APPROVED", user)
                      .then(() => {})
                  : store.updateTournamentApplication(selected.id, "APPROVED").then(refresh),
              "Заявка одобрена",
            )
          }
          reject={() =>
            void run(
              "reject",
              () =>
                isPartnerApplicationId(selected.id)
                  ? partnerTournamentService
                      .updateApplicationStatus(selected.id, "REJECTED", user)
                      .then(() => {})
                  : store.updateTournamentApplication(selected.id, "REJECTED").then(refresh),
              "Заявка отклонена",
            )
          }
          busy={Boolean(busy)}
        />
      )}
    </>
  );
}
