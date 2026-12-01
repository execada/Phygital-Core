"use client";

import {
  useCallback,
  useEffect,
  useMemo,
  useState,
  useSyncExternalStore,
  type ReactNode,
} from "react";
import { PlatformActionsProvider, usePlatformStore } from "@/entities/platform";
import { partnerTournamentService, usePartnerTournaments } from "@/entities/tournament";
import { useAuth } from "@/entities/user";
import { TeamLockContext } from "@/shared/providers";
import { decorateTeamActions } from "../lib/decorateTeamActions";
import { getTeamLockReason } from "../lib/policy";
import { teamLockLedger } from "../model/lockLedger";

export function TeamLockProvider({ children }: { children: ReactNode }) {
  const store = usePlatformStore();
  const { user } = useAuth();
  const partners = usePartnerTournaments();
  const ledger = useSyncExternalStore(
    teamLockLedger.subscribe,
    teamLockLedger.getSnapshot,
    teamLockLedger.getServerSnapshot,
  );
  const [pending, setPending] = useState<ReadonlySet<string>>(() => new Set<string>());
  const [, refresh] = useState(0);
  useEffect(() => {
    const timer = setInterval(() => refresh((value) => value + 1), 30000);
    return () => clearInterval(timer);
  }, []);
  const reason = useCallback(
    (teamId: string) => {
      if (pending.has(teamId))
        return "Действие с командой выполняется. Дождитесь завершения перед изменением состава или отправкой заявки.";
      let local = partners;
      try {
        local = { ...partnerTournamentService.getState(), error: null };
      } catch {
        /* Server locks still apply. */
      }
      return getTeamLockReason(
        teamId,
        [...store.state.tournamentApplications, ...local.applications],
        [...store.state.tournaments, ...local.tournaments],
        teamLockLedger.getSnapshot().locks,
      );
    },
    [pending, partners, store],
  );
  const actions = useMemo(
    () =>
      decorateTeamActions(
        store,
        reason,
        (lock) => teamLockLedger.save(lock),
        (teamId, tournamentId) => teamLockLedger.release(teamId, tournamentId),
        (teamId, active) => {
          setPending((previous) => {
            const next = new Set(previous);
            if (active) next.add(teamId);
            else next.delete(teamId);
            return next;
          });
        },
        async (teamId, tournamentId, info) => {
          const team = store.state.teams.find((item) => item.id === teamId);
          if (!team) throw new Error("Команда не найдена");
          await partnerTournamentService.submitApplication(tournamentId, team, info, user);
        },
      ),
    [store, reason, user],
  );
  return (
    <TeamLockContext.Provider value={reason}>
      <PlatformActionsProvider value={actions}>
        {ledger.error && (
          <p className="storage-error" role="alert">
            {ledger.error}
          </p>
        )}
        {children}
      </PlatformActionsProvider>
    </TeamLockContext.Provider>
  );
}
