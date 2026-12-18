import { type Team } from "@/entities/team/@x/platform";
import { type Tournament } from "@/entities/tournament/@x/platform";
import { type User } from "@/entities/user/@x/platform";
import { type TeamInvitation } from "@/entities/team-invitation/@x/platform";
import { type AppNotification } from "@/entities/notification/@x/platform";
import { type TournamentApplication } from "@/entities/tournament-application/@x/platform";
import { type Feedback } from "@/entities/feedback/@x/platform";
import { type AdminLog } from "@/entities/admin-log/@x/platform";

type Dict = Record<string, unknown>;

const rec = (value: unknown): Dict => (value && typeof value === "object" ? (value as Dict) : {});

const list = (value: unknown): unknown[] => (Array.isArray(value) ? value : []);

const text = (value: unknown): string => (typeof value === "string" ? value : "");

const id = (value: unknown): string => (value == null ? "" : String(value));

const positive = (value: unknown): number | undefined => {
  const parsed = Number(value);
  return Number.isFinite(parsed) && parsed > 0 ? parsed : undefined;
};

const fullName = (first: unknown, last: unknown): string => `${text(first)} ${text(last)}`.trim();

/** Ответы бэкенда отдают списки в конверте `{items, meta}`. */
export function unwrapItems(data: unknown): unknown[] {
  if (Array.isArray(data)) return data;
  return list(rec(data).items);
}

export function toTeam(dto: unknown): Team {
  const value = rec(dto);
  return {
    id: id(value.id),
    name: text(value.name),
    discipline: text(value.discipline),
    members: list(value.members).map((raw) => {
      const member = rec(raw);
      return {
        id: id(member.userId ?? member.id),
        name: fullName(member.firstName, member.lastName) || text(member.name),
        captain: Boolean(member.captain),
      };
    }),
    createdAt: text(value.createdAt) || undefined,
    updatedAt: text(value.updatedAt) || undefined,
  };
}

export function toTournament(dto: unknown): Tournament {
  const value = rec(dto);
  return {
    id: id(value.id),
    publicNumber: text(value.publicNumber),
    ...(typeof value.updatedAt === "string" ? { updatedAt: value.updatedAt } : {}),
    name: text(value.name),
    discipline: text(value.discipline),
    format: text(value.format),
    city: text(value.city),
    venue: text(value.venue),
    shortDescription: text(value.shortDescription),
    description: text(value.description),
    startAt: text(value.startAt),
    endAt: text(value.endAt),
    registrationEndsAt: text(value.registrationEndsAt),
    rules: list(value.rules).map(text),
    imageUrl: text(value.imageUrl) || undefined,
    teamSize: positive(value.teamSize),
    maxTeams: positive(value.maxTeams),
    status: (text(value.status) as Tournament["status"]) || undefined,
  };
}

export function toUser(dto: unknown): User {
  const value = rec(dto);
  return {
    id: id(value.id),
    firstName: text(value.firstName),
    lastName: text(value.lastName),
    email: text(value.email),
    phone: text(value.phone),
    telegram: text(value.telegram),
    birthDate: text(value.birthDate),
    role: value.role === "ADMIN" ? "ADMIN" : "USER",
    status: value.status === "BLOCKED" ? "BLOCKED" : "ACTIVE",
    bio: text(value.bio),
    avatar: text(value.avatar) || undefined,
    createdAt: text(value.createdAt) || undefined,
  };
}

export function toInvitation(dto: unknown): TeamInvitation {
  const value = rec(dto);
  return {
    id: id(value.id),
    teamId: id(value.teamId),
    teamName: text(value.teamName) || undefined,
    discipline: text(value.discipline) || undefined,
    senderId: id(value.senderId),
    recipientId: id(value.recipientId),
    kind: value.kind === "join_request" ? "join_request" : "invitation",
    senderName: text(value.senderName) || undefined,
    recipientName: text(value.recipientName) || undefined,
    status: (text(value.status) || "pending") as TeamInvitation["status"],
    createdAt: text(value.createdAt),
    respondedAt: text(value.respondedAt) || undefined,
  };
}

export function toNotification(dto: unknown): AppNotification {
  const value = rec(dto);
  return {
    id: id(value.id),
    userId: id(value.userId),
    type: (text(value.type) || "system") as AppNotification["type"],
    title: text(value.title),
    message: text(value.message),
    createdAt: text(value.createdAt),
    read: Boolean(value.read),
    invitationId: value.invitationId == null ? undefined : id(value.invitationId),
  };
}

export function toApplication(dto: unknown): TournamentApplication {
  const value = rec(dto);
  return {
    id: id(value.id),
    teamId: id(value.teamId),
    teamName: text(value.teamName) || undefined,
    discipline: text(value.discipline) || undefined,
    tournamentId: id(value.tournamentId),
    tournamentName: text(value.tournamentName) || undefined,
    captainName: text(value.captainName),
    additionalInfo: text(value.additionalInfo),
    status: (text(value.status) || "NEW") as TournamentApplication["status"],
    createdAt: text(value.createdAt),
  };
}

export function toFeedback(dto: unknown): Feedback {
  const value = rec(dto);
  return {
    id: id(value.id),
    name: text(value.name),
    email: text(value.email),
    topic: text(value.topic),
    message: text(value.message),
    status: (text(value.status) || "new") as Feedback["status"],
    createdAt: text(value.createdAt),
    updatedAt: text(value.updatedAt),
    viewedAt: text(value.viewedAt) || undefined,
  };
}

export function toAdminLog(dto: unknown): AdminLog {
  const value = rec(dto);
  const details = value.details;
  return {
    id: id(value.id),
    date: text(value.date),
    admin: text(value.admin),
    action: text(value.action),
    entityType: text(value.entityType),
    entityId: text(value.entityId),
    details: details == null ? "" : typeof details === "string" ? details : JSON.stringify(details),
  };
}
