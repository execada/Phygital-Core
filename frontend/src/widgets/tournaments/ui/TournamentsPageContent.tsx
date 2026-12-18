"use client";
/* eslint-disable @next/next/no-img-element */
import { useState } from "react";
import Link from "next/link";
import { CalendarDays, MapPin, ArrowRight } from "lucide-react";
import {
  tournamentStatus,
  usePartnerTournaments,
  partnerTournamentService,
} from "@/entities/tournament";
import { usePlatformStore } from "@/entities/platform";
import { useApp } from "@/shared/providers";
import { Badge } from "@/shared/ui/Badge";
import { Button } from "@/shared/ui/Button";
import { EmptyState } from "@/shared/ui/EmptyState";
import { useAuth } from "@/entities/user";

import { RegisterTeamModal } from "@/features/register-team-for-tournament";
import { useAuthModal } from "@/features/auth";
import { CreateTeamModal } from "@/features/create-team";

const statusLabel = { upcoming: "Предстоящий", active: "Идёт", completed: "Завершён" } as const;

export function TournamentsPageContent({ partner = false }: { partner?: boolean }) {
  const { openAuth } = useAuthModal();
  const local = usePartnerTournaments();
  const { user } = useAuth();
  const store = usePlatformStore(),
    { notify } = useApp();
  const tournaments = partner ? local.tournaments : store.state.tournaments;
  const [applyId, setApplyId] = useState<string | null>(null);
  const apply = tournaments.find((item) => item.id === applyId);
  return (
    <>
      <section className="content-section tournaments-list">
        <h2>{partner ? "ДРУГОЕ ОТ ПАРТНЕРОВ" : "ВСЕ ТУРНИРЫ"}</h2>
        {partner && local.error && (
          <p className="form-error" role="alert">
            {local.error}
          </p>
        )}
        {tournaments.length ? (
          tournaments.map((tournament) => {
            const status = tournamentStatus(tournament);
            return (
              <article className="tournament-card glass" key={tournament.id}>
                <div className="tournament-image">
                  <img
                    src={tournament.imageUrl || "/trophy-arena.webp"}
                    alt="Кубок фиджитал-турнира"
                  />
                </div>
                <div>
                  <Badge
                    tone={status === "active" ? "green" : status === "completed" ? "red" : "blue"}
                  >
                    {statusLabel[status]}
                  </Badge>
                  <h3>{tournament.name}</h3>
                  <p className="facts">
                    <span>
                      <CalendarDays />
                      {new Date(tournament.startAt).toLocaleDateString("ru-RU")}
                    </span>
                    <span>
                      <MapPin />
                      {tournament.city}
                    </span>
                  </p>
                  <p>{tournament.description}</p>
                  <div className="card-actions">
                    <Link
                      className="pc-button secondary"
                      href={`/tournaments/${encodeURIComponent(tournament.id)}`}
                    >
                      {partner ? "Подробнее о событии" : "Подробнее о турнире"}
                    </Link>
                    {status !== "completed" && (
                      <Button
                        type="button"
                        variant="primary"
                        onClick={() => setApplyId(tournament.id)}
                      >
                        Зарегистрировать команду <ArrowRight />
                      </Button>
                    )}
                  </div>
                </div>
              </article>
            );
          })
        ) : (
          <EmptyState {...(partner ? { title: "Событий партнеров пока нет" } : {})} />
        )}
      </section>
      {apply && (
        <RegisterTeamModal
          tournament={apply}
          close={() => setApplyId(null)}
          onLogin={() => openAuth("login", partner ? "/tournaments/partners" : "/tournaments")}
          submitApplication={
            partner
              ? async (teamId, tournamentId, info) => {
                  const team = store.state.teams.find((item) => item.id === teamId);
                  if (!team) throw new Error("Команда не найдена");
                  await partnerTournamentService.submitApplication(tournamentId, team, info, user);
                }
              : undefined
          }
          renderCreateTeam={(close, create, preferred) => (
            <CreateTeamModal preferred={preferred} close={close} create={create} />
          )}
          success={() => {
            setApplyId(null);
            notify("Заявка на турнир отправлена");
          }}
        />
      )}
    </>
  );
}
