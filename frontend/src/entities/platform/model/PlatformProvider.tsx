"use client";
import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { type User, type authService } from "@/entities/user/@x/platform";
import { API_BASE_URL } from "@/shared/config";
import {
  toAdminLog,
  toApplication,
  toFeedback,
  toInvitation,
  toNotification,
  toTeam,
  toTournament,
  toUser,
  unwrapItems,
} from "../api/adapters";
import { createPlatformActions } from "../api/createPlatformActions";
import { initialState } from "./initialState";
import { type PlatformActions, type PlatformState } from "./types";
const PlatformContext = createContext<PlatformActions | null>(null);
const PlatformLoadingContext = createContext(true);
const emptyState: PlatformState = {
  ...initialState,
  users: [],
  teams: [],
  tournaments: [],
  invitations: [],
  notifications: [],
  tournamentApplications: [],
  feedback: [],
  logs: [],
};
export function PlatformProvider({
  children,
  actor: signedInUser,
  accountService,
}: {
  children: ReactNode;
  actor: User | null;
  accountService: typeof authService;
}) {
  const [state, setState] = useState(emptyState),
    [storageError, setStorageError] = useState(""),
    [loading, setLoading] = useState(true);
  const live = useRef<PlatformState>(emptyState),
    revision = useRef(0),
    actorId = useRef(signedInUser?.id);
  useEffect(() => {
    actorId.current = signedInUser?.id;
    let active = true,
      fetching = false,
      refreshQueued = false;
    // Server-backed data stays in memory; legacy browser snapshots cannot resurrect notifications.
    live.current = {
      ...emptyState,
      teams: live.current.teams,
      tournaments: live.current.tournaments,
    };
    revision.current++;
    setState(live.current);
    setLoading(true);
    const refresh = async () => {
      if (!active) return;
      if (fetching) {
        refreshQueued = true;
        return;
      }
      fetching = true;
      const version = revision.current;
      const token = localStorage.getItem("jwt_token");
      const loadList = async (path: string, auth = false): Promise<unknown[] | null> => {
        try {
          const items: unknown[] = [];
          for (let page = 1; page <= 20; page++) {
            const response = await fetch(
              `${API_BASE_URL}${path}${path.includes("?") ? "&" : "?"}page=${page}&limit=100`,
              { headers: auth && token ? { Authorization: `Bearer ${token}` } : undefined },
            );
            if (!response.ok) return null;
            const body = (await response.json()) as {
              items?: unknown[];
              meta?: { total?: number };
            };
            const batch = unwrapItems(body);
            items.push(...batch);
            if (
              !batch.length ||
              (typeof body?.meta?.total === "number"
                ? items.length >= body.meta.total
                : batch.length < 100)
            )
              break;
          }
          return items;
        } catch {
          return null;
        }
      };
      try {
        const [teams, tournaments, incoming, outgoing, notifications, applications] =
          await Promise.all([
            loadList("/teams"),
            loadList("/tournaments"),
            token
              ? loadList(
                  signedInUser?.role === "ADMIN"
                    ? "/admin/invitations"
                    : "/invitations?box=incoming",
                  true,
                )
              : Promise.resolve([]),
            token && signedInUser?.role !== "ADMIN"
              ? loadList("/invitations?box=outgoing", true)
              : Promise.resolve([]),
            token ? loadList("/notifications", true) : Promise.resolve([]),
            token ? loadList("/tournament-applications", true) : Promise.resolve([]),
          ]);
        const [users, feedback, logs] =
          signedInUser?.role === "ADMIN" && token
            ? await Promise.all([
                loadList("/admin/users", true),
                loadList("/admin/feedback", true),
                loadList("/admin/logs", true),
              ])
            : [[], [], []];
        if (!active || version !== revision.current) return;
        const previous = live.current;
        const invitations =
          incoming !== null && outgoing !== null
            ? [
                ...new Map(
                  [...incoming, ...outgoing].map((raw) => {
                    const item = toInvitation(raw);
                    return [item.id, item] as const;
                  }),
                ).values(),
              ]
            : previous.invitations;
        const next: PlatformState = {
          ...previous,
          teams: teams === null ? previous.teams : teams.map(toTeam),
          tournaments: tournaments === null ? previous.tournaments : tournaments.map(toTournament),
          invitations,
          notifications:
            notifications === null ? previous.notifications : notifications.map(toNotification),
          tournamentApplications:
            applications === null
              ? previous.tournamentApplications
              : applications.map(toApplication),
          users: users === null ? previous.users : users.map(toUser),
          feedback: feedback === null ? previous.feedback : feedback.map(toFeedback),
          logs: logs === null ? previous.logs : logs.map(toAdminLog),
        };
        live.current = next;
        setState(next);
        setStorageError(
          teams === null || tournaments === null || notifications === null
            ? "Не все данные удалось обновить. Повторим при возвращении на страницу."
            : "",
        );
      } finally {
        fetching = false;
        if (active) {
          setLoading(false);
          if (refreshQueued) {
            refreshQueued = false;
            void refresh();
          }
        }
      }
    };
    const refreshVisible = () => {
      if (document.visibilityState !== "hidden") void refresh();
    };
    void refresh();
    const timer = setInterval(refreshVisible, 20000);
    window.addEventListener("focus", refreshVisible);
    window.addEventListener("phygital:platform-refresh", refreshVisible);
    return () => {
      active = false;
      clearInterval(timer);
      window.removeEventListener("focus", refreshVisible);
      window.removeEventListener("phygital:platform-refresh", refreshVisible);
    };
  }, [signedInUser?.id, signedInUser?.role]);
  const mutate = useCallback(
    async (change: (previous: PlatformState) => PlatformState) => {
      if (actorId.current !== signedInUser?.id) return;
      const next = change(live.current);
      revision.current++;
      live.current = next;
      setState(next);
    },
    [signedInUser?.id],
  );
  const actions = useMemo(
    () =>
      createPlatformActions(
        state,
        signedInUser,
        accountService,
        // The factory only stores this callback; mutations run in event handlers, never in render.
        // eslint-disable-next-line react-hooks/refs
        mutate,
        setStorageError,
      ),
    [state, signedInUser, accountService, mutate],
  );
  return (
    <PlatformLoadingContext.Provider value={loading}>
      <PlatformContext.Provider value={actions}>
        {storageError && (
          <p className="storage-error" role="alert">
            {storageError}
          </p>
        )}
        {children}
      </PlatformContext.Provider>
    </PlatformLoadingContext.Provider>
  );
}
export function PlatformActionsProvider({
  value,
  children,
}: {
  value: PlatformActions;
  children: ReactNode;
}) {
  return <PlatformContext.Provider value={value}>{children}</PlatformContext.Provider>;
}
export function usePlatformLoading() {
  return useContext(PlatformLoadingContext);
}
export function usePlatformStore() {
  const value = useContext(PlatformContext);
  if (!value) throw new Error("usePlatformStore requires PlatformProvider");
  return value;
}
