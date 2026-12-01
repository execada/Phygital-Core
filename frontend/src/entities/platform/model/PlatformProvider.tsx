"use client";

import { createContext, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import { type User, type authService } from "@/entities/user/@x/platform";
import { platformService } from "../api/platformService";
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
import { type PlatformActions } from "./types";

const PlatformContext = createContext<PlatformActions | null>(null);
const PlatformLoadingContext = createContext(true);

export function PlatformProvider({
                                   children,
                                   actor: signedInUser,
                                   accountService,
                                 }: {
  children: ReactNode;
  actor: User | null;
  accountService: typeof authService;
}) {
  const [state, setState] = useState(initialState);
  const [storageError, setStorageError] = useState("");
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    let active = true;

    const refresh = async () => {
      if (active) setLoading(true);
      const token = localStorage.getItem("jwt_token");

      // Все списки API отдаёт конвертом {items, meta}; null — запрос не удался.
      const loadList = async (path: string, withAuth = false): Promise<unknown[] | null> => {
        try {
          const res = await fetch(`${API_BASE_URL}${path}`, {
            headers: withAuth && token ? { Authorization: `Bearer ${token}` } : undefined,
          });
          if (!res.ok) return null;
          return unwrapItems(await res.json());
        } catch (error) {
          console.error(`Ошибка загрузки ${path}:`, error);
          return null;
        }
      };

      const [teamsRaw, tournamentsRaw, invitationsRaw, notificationsRaw, applicationsRaw] =
        await Promise.all([
          loadList("/teams"),
          loadList("/tournaments"),
          token ? loadList("/invitations", true) : null,
          token ? loadList("/notifications", true) : null,
          token ? loadList("/tournament-applications", true) : null,
        ]);

      // Админские списки доступны только администратору, обычному пользователю бэкенд вернёт 403.
      const canLoadAdminData = signedInUser?.role === "ADMIN" && Boolean(token);
      const [usersRaw, feedbackRaw, logsRaw] = canLoadAdminData
        ? await Promise.all([
            loadList("/admin/users", true),
            loadList("/admin/feedback", true),
            loadList("/admin/logs", true),
          ])
        : [null, null, null];

      try {
        const saved = await platformService.getState(initialState);
        if (active) {
          setState({
            ...saved,
            teams: (teamsRaw ?? []).map(toTeam),
            tournaments: (tournamentsRaw ?? []).map(toTournament),
            invitations: (invitationsRaw ?? []).map(toInvitation),
            notifications: (notificationsRaw ?? []).map(toNotification),
            tournamentApplications: (applicationsRaw ?? []).map(toApplication),
            users: (usersRaw ?? []).map(toUser),
            feedback: (feedbackRaw ?? []).map(toFeedback),
            logs: (logsRaw ?? []).map(toAdminLog),
          });
          setStorageError("");
        }
      } catch (err) {
        if (active) {
          setStorageError(
              "Не удалось загрузить локальные данные. Проверьте доступ к хранилищу и перезагрузите страницу.",
          );
        }
      } finally {
        if (active) setLoading(false);
      }
    };

    const handleRefresh = () => {
      void refresh();
    };

    const unsubscribe = platformService.subscribe(handleRefresh);
    handleRefresh();

    return () => {
      active = false;
      unsubscribe();
    };
  }, [signedInUser?.role]);

  useEffect(() => {
    const sync = (event: Event) => {
      const detail = (event as CustomEvent<User>).detail;
      if (!detail?.id) return;
      void platformService
          .updateState((previous) => {
            const exists = previous.users.some((item) => item.id === detail.id);
            const users = exists
                ? previous.users.map((item) => (item.id === detail.id ? { ...item, ...detail } : item))
                : [...previous.users, { ...detail, createdAt: new Date().toISOString() }];
            return { ...previous, users };
          }, initialState)
          .then(setState)
          .catch(() => setStorageError("Не удалось сохранить данные пользователя"));
    };
    window.addEventListener("phygital:user-sync", sync);
    return () => window.removeEventListener("phygital:user-sync", sync);
  }, []);

  const actions = useMemo(
      () =>
          createPlatformActions(
              state,
              signedInUser,
              accountService,
              async (change) => {
                const next = await platformService.updateState(change, initialState);
                setState(next);
              },
              setStorageError,
          ),
      [state, signedInUser, accountService],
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

// App-level features may decorate actions without changing their API implementation.
export function PlatformActionsProvider({ value, children }: { value: PlatformActions; children: ReactNode }) {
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
