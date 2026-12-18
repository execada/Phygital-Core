"use client";
import { usePathname } from "next/navigation";
import { CatalogContext } from "./catalog";
import { getToken } from "@/shared/session";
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
    [readyScope, setReadyScope] = useState("");
  const live = useRef<PlatformState>(emptyState),
    revision = useRef(0),
    actorId = useRef(signedInUser?.id);
  const pathname = (usePathname() || "/").replace(/\/$/, "") || "/";
  const scope = pathname + "|" + (signedInUser?.id ?? "") + "|" + (signedInUser?.role ?? "");
  const catalog = useMemo(
    () => ({
      scope,
      publish(page: Partial<PlatformState>) {
        live.current = { ...live.current, ...page };
        setState(live.current);
      },
    }),
    [scope],
  );

  useEffect(() => {
    actorId.current = signedInUser?.id;
    const controller = new AbortController();
    const { signal } = controller;
    const token = signedInUser?.id ? getToken() : null;
    const admin = signedInUser?.role === "ADMIN" && !!token;
    const inAdmin = admin && pathname.startsWith("/admin");
    const directory = pathname === "/teams" || pathname === "/admin/teams";

    const profile = pathname === "/profile";
    const detail = pathname.startsWith("/tournaments/") && pathname !== "/tournaments/partners";
    const events = pathname.startsWith("/tournaments");
    const editor = admin && pathname === "/admin/tournaments";
    const transactions =
      !!token && (admin ? pathname === "/admin/teams" || detail : profile || directory || events);
    const tournamentId = detail ? pathname.split("/").pop() : "";
    live.current = emptyState;
    revision.current++;

    let fetching = false,
      queued = false;
    const load = async (path: string, auth = false, onePage = false) => {
      const items: unknown[] = [];
      for (let page = 1; ; page++) {
        const url = path + (path.includes("?") ? "&" : "?") + "page=" + page + "&limit=100";
        const res = await fetch(API_BASE_URL + url, {
          signal,
          headers: auth ? { Authorization: "Bearer " + token } : undefined,
        });
        if (!res.ok) throw new Error();
        const body = (await res.json()) as { meta?: { total?: number } };
        const batch = unwrapItems(body);
        items.push(...batch);
        const total = body?.meta?.total;
        if (
          onePage ||
          !batch.length ||
          (typeof total === "number" ? items.length >= total : batch.length < 100)
        )
          return items;
      }
    };
    const refresh = async (background = false) => {
      if (signal.aborted) return;
      if (fetching) {
        if (!background) queued = true;
        return;
      }
      fetching = true;
      const version = revision.current;
      const changes: Partial<PlatformState> = {};
      const jobs: Promise<void>[] = [];
      if (token) {
        jobs.push(
          load("/notifications", true).then((items) => {
            changes.notifications = items.map(toNotification);
          }),
        );
        if (!admin) {
          jobs.push(
            Promise.all([
              load("/invitations?box=incoming", true),
              directory || profile || events
                ? load("/invitations?box=outgoing", true)
                : Promise.resolve([]),
            ]).then(([incoming, outgoing]) => {
              const entries = [...incoming, ...outgoing].map(toInvitation);
              changes.invitations = Array.from(
                new Map(entries.map((item) => [item.id, item])).values(),
              );
            }),
          );
        }
      }
      if (!background) {
        if (editor || detail) {
          jobs.push(
            load("/teams").then((items) => {
              changes.teams = items.map(toTeam);
            }),
          );
        } else if ((profile || events) && token) {
          jobs.push(
            load("/me/teams", true, true).then((items) => {
              changes.teams = items.map(toTeam);
            }),
          );
        }
        if (pathname === "/" || events || transactions || editor) {
          jobs.push(
            load("/tournaments").then((items) => {
              changes.tournaments = items.map(toTournament);
            }),
          );
        }
        if (transactions)
          jobs.push(
            load(
              "/tournament-applications" +
                (admin && tournamentId && /^\d+$/.test(tournamentId)
                  ? "?tournamentId=" + tournamentId
                  : ""),
              true,
            ).then((items) => {
              changes.tournamentApplications = items.map(toApplication);
            }),
          );

        if (inAdmin) {
          if (pathname === "/admin/invitations")
            jobs.push(
              load("/admin/invitations", true).then((items) => {
                changes.invitations = items.map(toInvitation);
              }),
            );
          if (pathname === "/admin/feedback")
            jobs.push(
              load("/admin/feedback", true).then((items) => {
                changes.feedback = items.map(toFeedback);
              }),
            );
          if (pathname === "/admin" || pathname === "/admin/logs")
            jobs.push(
              load("/admin/logs", true).then((items) => {
                changes.logs = items.map(toAdminLog);
              }),
            );
        }
      }
      const results = await Promise.allSettled(jobs);
      fetching = false;
      if (signal.aborted) return;
      if (version === revision.current) {
        live.current = { ...live.current, ...changes };
        setState(live.current);
        if (!background)
          setStorageError(
            results.some((r) => r.status === "rejected")
              ? "Не все данные удалось загрузить. Обновите страницу."
              : "",
          );
        if (
          background &&
          changes.invitations?.some((item) => item.status === "accepted" && pending.has(item.id))
        ) {
          window.dispatchEvent(new Event("phygital:platform-refresh"));
        }
        if (changes.invitations)
          pending = new Set(
            changes.invitations.filter((item) => item.status === "pending").map((item) => item.id),
          );
      } else if (!background) {
        queued = true;
      }
      setReadyScope(scope);
      if (queued) {
        queued = false;
        void refresh();
      }
    };
    let pending = new Set<string>();
    const poll = () => {
      if (document.visibilityState !== "hidden") void refresh(true);
    };
    const reload = () => {
      void refresh();
    };
    void refresh();
    const timer = token ? setInterval(poll, 20000) : undefined;
    if (token) window.addEventListener("focus", poll);
    window.addEventListener("phygital:platform-refresh", reload);
    return () => {
      controller.abort();
      clearInterval(timer);
      window.removeEventListener("focus", poll);
      window.removeEventListener("phygital:platform-refresh", reload);
    };
  }, [pathname, scope, signedInUser?.id, signedInUser?.role]);
  const loading = scope !== readyScope;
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
        loading ? emptyState : state,
        signedInUser,
        accountService,
        // The factory only stores this callback; mutations run in event handlers, never in render.
        // eslint-disable-next-line react-hooks/refs
        mutate,
        setStorageError,
      ),
    [state, loading, signedInUser, accountService, mutate],
  );
  return (
    <CatalogContext.Provider value={catalog}>
      <PlatformLoadingContext.Provider value={loading}>
        <PlatformContext.Provider value={actions}>
          {!loading && storageError && (
            <p className="storage-error" role="alert">
              {storageError}
            </p>
          )}
          {children}
        </PlatformContext.Provider>
      </PlatformLoadingContext.Provider>
    </CatalogContext.Provider>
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
