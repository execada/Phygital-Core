"use client";
import { createContext, useContext, useEffect, useState } from "react";
import { API_BASE_URL } from "@/shared/config";
import { getToken } from "@/shared/session";
import { toApplication, toTeam, toUser } from "../api/adapters";
import type { PlatformState } from "./types";

const catalogs = {
  users: { path: "/admin/users", limit: 5, filter: "role" },
  teams: { path: "/teams", limit: 24, filter: "discipline" },
  tournamentApplications: { path: "/admin/applications", limit: 20, filter: "status" },
};
type Catalog = keyof typeof catalogs;
export const CatalogContext = createContext<{
  scope: string;
  publish: (page: Partial<PlatformState>) => void;
} | null>(null);

export function useCatalogPage(kind: Catalog, search: string, filter = "ALL", linkedTeam = "") {
  const context = useContext(CatalogContext);
  const [page, setPage] = useState(1);
  const [total, setTotal] = useState(0);
  const [loadedKey, setLoadedKey] = useState("");
  const [error, setError] = useState("");
  const [revision, setRevision] = useState(0);
  const { path, limit, filter: field } = catalogs[kind];
  const query = search.trim();
  const requestKey = JSON.stringify([context?.scope, kind, page, query, filter]);
  const loaded = loadedKey === requestKey;
  const pages = Math.max(1, Math.ceil(total / limit));
  const refresh = () => setRevision((i) => i + 1);
  useEffect(() => {
    if (!context) return;
    const controller = new AbortController();
    const { signal } = controller;
    const reload = () => setRevision((i) => i + 1);
    window.addEventListener("phygital:platform-refresh", reload);
    const timer = setTimeout(
      async () => {
        try {
          setError("");
          const params = new URLSearchParams({ page: String(page), limit: String(limit) });
          if (query) params.set("q", query);
          if (filter !== "ALL") params.set(field, filter);
          const response = await fetch(`${API_BASE_URL}${path}?${params}`, {
            signal,
            headers: kind === "teams" ? undefined : { Authorization: `Bearer ${getToken()}` },
          });
          if (!response.ok) throw new Error();
          const data = (await response.json()) as { items: unknown[]; meta: { total: number } };
          if (signal.aborted) return;
          const count = data.meta.total;
          const last = Math.max(1, Math.ceil(count / limit));
          if (page > last) {
            setPage(last);
            return;
          }
          if (kind === "teams") {
            const teams = data.items.map(toTeam);
            // An invitation link can point outside the current search page.
            if (/^\d+$/.test(linkedTeam) && !teams.some((item) => item.id === linkedTeam)) {
              const linked = await fetch(`${API_BASE_URL}/teams/${linkedTeam}`, { signal });
              if (linked.ok) teams.push(toTeam(await linked.json()));
            }
            if (signal.aborted) return;
            context.publish({ teams });
          } else if (kind === "users") context.publish({ users: data.items.map(toUser) });
          else context.publish({ tournamentApplications: data.items.map(toApplication) });
          setTotal(count);
          setLoadedKey(requestKey);
        } catch {
          if (!signal.aborted) setError("Не удалось загрузить список. Повторите запрос.");
        }
      },
      query ? 250 : 0,
    );
    return () => {
      clearTimeout(timer);
      controller.abort();
      window.removeEventListener("phygital:platform-refresh", reload);
    };
  }, [requestKey, context, kind, field, filter, page, query, limit, path, linkedTeam, revision]);
  return { page, pages, setPage, total, limit, error, loaded, refresh };
}
