"use client";

import { Button } from "@/shared/ui/Button";
import { useState } from "react";
import { Search } from "lucide-react";
import { usePlatformStore } from "@/entities/platform";
import { Badge } from "@/shared/ui/Badge";
import { DataTable } from "@/shared/ui/DataTable";
import { AdminPageHeader } from "@/shared/ui/SectionHeader";

const labels = {
  pending: "Ожидает",
  accepted: "Принято",
  declined: "Отклонено",
  cancelled: "Отменено",
} as const;

export function InvitationsAdminContent() {
  const { state } = usePlatformStore();
  const [query, setQuery] = useState(""),
    [status, setStatus] = useState("all");
  const rows = state.invitations.filter((item) => {
    const haystack = [item.teamName, item.discipline, item.senderName, item.recipientName]
      .join(" ")
      .toLowerCase();
    return (status === "all" || item.status === status) && haystack.includes(query.toLowerCase());
  });
  return (
    <>
      <AdminPageHeader
        title="ПРИГЛАШЕНИЯ"
        description="Приглашения капитанов и заявки игроков на вступление в команды."
      />
      <div className="admin-tools">
        <label>
          <Search />
          <input
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            placeholder="Команда, капитан или игрок"
          />
        </label>
        <select value={status} onChange={(event) => setStatus(event.target.value)}>
          <option value="all">Все статусы</option>
          <option value="pending">Ожидает</option>
          <option value="accepted">Принято</option>
          <option value="declined">Отклонено</option>
          <option value="cancelled">Отменено</option>
        </select>
        <Button
          variant="secondary"
          className="secondary"
          onClick={() => {
            setQuery("");
            setStatus("all");
          }}
        >
          Сбросить
        </Button>
      </div>
      {rows.length ? (
        <DataTable
          headers={["Команда", "Капитан", "Игрок", "Дата отправки", "Статус"]}
          rows={rows.map((item) => {
            const request = item.kind === "join_request";
            return [
              [item.teamName, item.discipline].filter(Boolean).join(" · ") || "Удалённая команда",
              (request ? item.recipientName : item.senderName) || "—",
              (request ? item.senderName : item.recipientName) || "—",
              new Date(item.createdAt).toLocaleString("ru-RU"),
              <Badge
                key={item.id}
                tone={
                  item.status === "accepted"
                    ? "green"
                    : item.status === "declined" || item.status === "cancelled"
                      ? "red"
                      : "blue"
                }
              >
                {labels[item.status]}
              </Badge>,
            ];
          })}
        />
      ) : (
        <div className="admin-empty glass">
          <h2>Приглашений пока нет</h2>
          <p>Здесь отображаются приглашения и заявки на вступление.</p>
        </div>
      )}
    </>
  );
}
