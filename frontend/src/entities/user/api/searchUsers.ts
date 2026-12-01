import { API_BASE_URL } from "@/shared/config";

import type { User } from "../model/types";

/**
 * Поиск игроков для приглашения (доступен капитану и админу).
 * Бэкенд отдаёт только непубличные поля карточки: имя, аватар и занятые дисциплины.
 */
export async function searchUsers(query: string): Promise<User[]> {
  const value = query.trim();
  if (value.length < 2) return [];

  const token = localStorage.getItem("jwt_token");
  if (!token) return [];

  const response = await fetch(`${API_BASE_URL}/users/search?q=${encodeURIComponent(value)}`, {
    headers: { Authorization: `Bearer ${token}` },
  });
  if (!response.ok) return [];

  const data = (await response.json()) as { items?: unknown[] };
  const items = Array.isArray(data?.items) ? data.items : [];
  return items.map((raw) => {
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
      avatar: value("avatar") || undefined,
    };
  });
}
