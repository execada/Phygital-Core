"use client";

import { useEffect, useState } from "react";
import { getToken } from "@/shared/session";
import { API_BASE_URL } from "@/shared/config";
import Link from "next/link";
import { usePathname } from "next/navigation";
import {
  BarChart3,
  BellRing,
  Clock3,
  FileText,
  Trophy,
  UsersRound,
  UserRound,
  MessageSquareText,
} from "lucide-react";
import { usePlatformStore } from "@/entities/platform";

export const items = [
  ["/admin", "Статистика", BarChart3],
  ["/admin/users", "Пользователи", UserRound],
  ["/admin/teams", "Команды", UsersRound],
  ["/admin/invitations", "Приглашения", BellRing],
  ["/admin/tournaments", "Турниры", Trophy],
  ["/admin/tournament-applications", "Заявки на турниры", FileText],
  ["/admin/feedback", "Обращения", MessageSquareText],
  ["/admin/logs", "Логи", Clock3],
] as const;

export function AdminLayout({ children }: { children: React.ReactNode }) {
  const path = usePathname(),
    { state } = usePlatformStore(),
    [unreadCount, setUnreadCount] = useState(0),
    unread =
      path === "/admin/feedback"
        ? state.feedback.filter((item) => item.status === "new" && !item.viewedAt).length
        : unreadCount;
  useEffect(() => {
    if (path === "/admin/feedback") return;
    const controller = new AbortController();
    void fetch(API_BASE_URL + "/admin/feedback?status=unread&limit=1", {
      signal: controller.signal,
      headers: { Authorization: "Bearer " + getToken() },
    })
      .then(async (response) => {
        if (!response.ok) return;
        const data = (await response.json()) as { meta: { total: number } };
        if (!controller.signal.aborted) setUnreadCount(data.meta.total);
      })
      .catch(() => {});
    return () => controller.abort();
  }, [path]);
  return (
    <div className="admin-layout">
      <aside className="admin-sidebar">
        <p>АДМИН-ПАНЕЛЬ</p>
        {items.map(([href, label, Icon]) => (
          <Link key={href} href={href} className={path === href ? "active" : ""}>
            <Icon />
            {label}
            {href === "/admin/feedback" && unread > 0 && (
              <span className="feedback-count">{unread}</span>
            )}
          </Link>
        ))}
        <Link href="/">← Вернуться на сайт</Link>
      </aside>
      <section className="admin-workspace">{children}</section>
    </div>
  );
}
