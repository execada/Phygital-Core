import { getToken } from "@/shared/session";
import { API_BASE_URL } from "@/shared/config";

import type { User } from "../model/types";

/**
 * Поиск игроков для приглашения (доступен капитану и админу).
 * Бэкенд отдаёт имя, аватар и занятые дисциплины без контактных данных.
 */
export async function searchUsers(query: string, signal?: AbortSignal): Promise<User[]> {
  if (!query.trim()) return [];
  return (await loadPlayerPage(query, 1, signal)).items;
}

export async function loadPlayerPage(
  query: string,
  page: number,
  signal?: AbortSignal,
): Promise<{ items: User[]; hasMore: boolean }> {
  const value = query.trim();
  if (value && Array.from(value).length < 2) return { items: [], hasMore: false };

  const token = getToken();
  if (!token) throw new Error("Войдите в аккаунт, чтобы найти игроков");

  const params = new URLSearchParams({ page: String(page) });
  if (value) params.set("q", value);
  const response = await fetch(`${API_BASE_URL}/users/search?${params}`, {
    signal,
    headers: { Authorization: `Bearer ${token}` },
  });
  if (!response.ok) {
    const error = (await response.json().catch(() => ({}))) as { message?: string };
    throw new Error(error.message || "Не удалось загрузить игроков. Повторите поиск.");
  }

  const data = (await response.json()) as { items?: unknown[]; hasMore?: boolean };
  const items = Array.isArray(data?.items) ? data.items : [];
  const players = items
    .filter((raw) => (raw as Record<string, unknown>)?.role !== "ADMIN")
    .map((raw) => {
      const dto = (raw && typeof raw === "object" ? raw : {}) as Record<string, unknown>;
      const value = (key: string) => (typeof dto[key] === "string" ? (dto[key] as string) : "");
      return {
        id: dto.id == null ? "" : String(dto.id),
        firstName: value("firstName"),
        lastName: value("lastName"),
        email: "",
        phone: "",
        telegram: "",
        birthDate: "",
        role: "USER" as const,
        avatar: value("avatar") || value("avatarUrl") || undefined,
        disciplines: Array.isArray(dto.disciplines)
          ? dto.disciplines.filter((item): item is string => typeof item === "string")
          : [],
      };
    });
  return { items: players, hasMore: data?.hasMore === true };
}
