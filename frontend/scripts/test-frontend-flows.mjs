// Regression checks with a mocked API. No real accounts or server data are changed.
import assert from "node:assert/strict";
import path from "node:path";
import { pathToFileURL } from "node:url";
import { mkdir } from "node:fs/promises";
import { build } from "esbuild";

const directory = path.resolve("node_modules/.cache/frontend-flows");
await mkdir(directory, { recursive: true });
const outfile = path.join(directory, "services.mjs");
await build({
  stdin: {
    contents: `
    export {editorDateTime,toInstant} from "./src/shared/datetime";
    export {createTeamActions} from "./src/entities/platform/api/teamActions";
    export {createInvitationActions} from "./src/entities/platform/api/invitationActions";
    export {createNotificationActions} from "./src/entities/platform/api/notificationActions";
    export {loadPlayerPage, searchUsers} from "./src/entities/user/api/searchUsers";
    export {validateTournamentPage,getTournamentPageDefaults,tournamentSections} from "./src/entities/tournament/model/page-content";
    export {tournamentPageService,getTournamentPagesSnapshot} from "./src/entities/tournament/api/tournamentPageService";
    export {partnerTournamentService,getPartnerTournamentSnapshot} from "./src/entities/tournament/api/partnerTournamentService";
  `,
    resolveDir: process.cwd(),
    loader: "ts",
  },
  bundle: true,
  platform: "node",
  format: "esm",
  outfile,
  logLevel: "silent",
});
const memory = new Map();
globalThis.localStorage = {
  getItem: (key) => memory.get(key) ?? null,
  setItem: (key, value) => memory.set(key, String(value)),
  removeItem: (key) => memory.delete(key),
};
globalThis.sessionStorage = { getItem: () => null };
globalThis.window = Object.assign(new EventTarget(), { localStorage });
localStorage.setItem("jwt_token", "test-token");
const api = await import(pathToFileURL(outfile).href);
const calls = [];
let handler;
globalThis.fetch = async (url, init = {}) => {
  calls.push({ url: String(url), ...init });
  if (!handler) throw Error(`Unexpected API request: ${url}`);
  return handler(String(url), init);
};
const json = (body, status = 200) =>
  new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
const captain = {
  id: "1",
  firstName: "Анна",
  lastName: "Сонина",
  role: "USER",
  email: "captain@test.invalid",
};
const player = { id: "2", firstName: "Никита", lastName: "Шавров", role: "USER" };
const admin = { ...captain, id: "99", role: "ADMIN" };
const team = {
  id: "10",
  name: "Вектор",
  discipline: "CS2",
  members: [{ id: "1", name: "Анна Сонина", captain: true }],
};
const invitation = {
  id: "20",
  teamId: "10",
  senderId: "1",
  recipientId: "2",
  status: "pending",
  createdAt: new Date().toISOString(),
};
const notification = {
  id: "30",
  userId: "2",
  title: "Приглашение",
  message: "Вас пригласили",
  type: "team_invitation",
  invitationId: "20",
  read: false,
  createdAt: new Date().toISOString(),
};
const empty = () => ({
  users: [],
  teams: [structuredClone(team)],
  tournaments: [],
  invitations: [],
  notifications: [],
  tournamentApplications: [],
  feedback: [],
  logs: [],
});
let state = empty();
const context = (user) => ({
  state,
  signedInUser: user,
  mutate: async (change) => {
    state = change(state);
  },
  withLog: (previous) => previous,
  fullName: (user) => `${user.firstName} ${user.lastName}`,
});
let checks = 0;
function check(actual, expected) {
  assert.deepEqual(actual, expected);
  checks++;
}
async function rejects(action, pattern) {
  await assert.rejects(action, pattern);
  checks++;
}

const zone = process.env.TZ;
try {
  for (const [tz, expected] of [
    ["Asia/Yekaterinburg", "07:00"],
    ["Europe/Moscow", "09:00"],
    ["UTC", "12:00"],
  ]) {
    process.env.TZ = tz;
    const instant = api.toInstant("2028-01-21T12:00");
    check(instant, "2028-01-21T" + expected + ":00.000Z");
    check(api.editorDateTime(instant), "2028-01-21T12:00");
  }
  process.env.TZ = "America/New_York";
  assert.throws(() => api.toInstant("2026-03-08T02:30"), /время/);
  checks++;
  assert.throws(() => api.toInstant(""), /время/);
  checks++;
} finally {
  if (zone === undefined) delete process.env.TZ;
  else process.env.TZ = zone;
}
handler = () => json({ ...team, id: "11", discipline: "Гонки" }, 201);
const extraTeam = await api.createTeamActions(context(captain)).createCaptainTeam("Beta", "Гонки");
check(JSON.parse(calls.at(-1).body), { name: "Beta", discipline: "Гонки" });
check(extraTeam.discipline, "Гонки");
check(state.teams.length, 2);
handler = () => json({ deleted: true });
await api.createTeamActions(context(captain)).leaveTeam("11");
check(
  state.teams.map((t) => t.id),
  ["10"],
);

// Found API users must be invitable without a private /admin/users directory.
handler = () => json(invitation, 201);
await api.createInvitationActions(context(captain)).sendInvitation("10", "2");
check(JSON.parse(calls.at(-1).body), { teamId: "10", recipientId: "2" });
check(state.invitations[0].recipientId, "2");
const before = calls.length;
await rejects(
  () => api.createInvitationActions(context(captain)).sendInvitation("10", "2"),
  /уже приглашён/i,
);
await rejects(
  () => api.createInvitationActions(context(captain)).sendInvitation("10", "1"),
  /другого игрока/i,
);
await rejects(
  () => api.createInvitationActions(context(player)).sendInvitation("10", "3"),
  /капитан/i,
);
check(calls.length, before);
state.users = [admin];
await rejects(
  () => api.createInvitationActions(context(captain)).sendInvitation("10", "99"),
  /другого игрока/i,
);
state = empty();
handler = () => json({ message: "Турнир уже начался" }, 409);
await rejects(
  () => api.createInvitationActions(context(captain)).sendInvitation("10", "2"),
  /Турнир уже начался/,
);
check(state.invitations.length, 0);

// Accepted invitations update the canonical roster; declining never adds a member.
state = { ...empty(), invitations: [invitation], notifications: [notification] };
handler = (url, init) =>
  init.method === "PUT"
    ? json({ ...invitation, status: "accepted" })
    : json({
        ...team,
        members: [
          { userId: "1", firstName: "Анна", lastName: "Сонина", captain: true },
          { userId: "2", firstName: "Никита", lastName: "Шавров" },
        ],
      });
await rejects(
  () => api.createInvitationActions(context(captain)).respondInvitation("20", "accepted"),
  /другому пользователю/i,
);
await api.createInvitationActions(context(player)).respondInvitation("20", "accepted");
check(state.invitations[0].status, "accepted");
check(
  state.teams[0].members.map((item) => item.id),
  ["1", "2"],
);
check(state.notifications[0].read, true);
state = { ...empty(), invitations: [invitation], notifications: [notification] };
handler = () => json({ ...invitation, status: "declined" });
await api.createInvitationActions(context(player)).respondInvitation("20", "declined");
check(state.invitations[0].status, "declined");
check(state.teams[0].members.length, 1);
state = { ...empty(), invitations: [invitation] };
await rejects(
  () => api.createInvitationActions(context(player)).cancelInvitation("20"),
  /капитан/i,
);
handler = () => new Response(null, { status: 204 });
await api.createInvitationActions(context(captain)).cancelInvitation("20");
check(state.invitations[0].status, "cancelled");

// The captain receives team applications and can accept the applicant.
state = empty();
const request = { ...invitation, id: "21", senderId: "2", recipientId: "1", kind: "join_request" };
handler = () => json(request, 201);
await api.createInvitationActions(context(player)).requestToJoinTeam("10");
check(calls.at(-1).url.endsWith("/teams/10/join-requests"), true);
check(calls.at(-1).method, "POST");
check(state.invitations[0].kind, "join_request");
await rejects(
  () => api.createInvitationActions(context(player)).respondInvitation("21", "accepted"),
  /другому пользователю/i,
);
handler = (url, init) =>
  init.method === "PUT"
    ? json({ ...request, status: "accepted" })
    : json({
        ...team,
        members: [
          { userId: "1", firstName: "Анна", lastName: "Сонина", captain: true },
          { userId: "2", firstName: "Никита", lastName: "Шавров" },
        ],
      });
await api.createInvitationActions(context(captain)).respondInvitation("21", "accepted");
check(state.invitations[0].status, "accepted");
check(
  state.teams[0].members.map((item) => item.id),
  ["1", "2"],
);

// Read state changes only after the backend confirms persistence.
state = {
  ...empty(),
  notifications: [notification, { ...notification, id: "other", userId: "1" }],
};
handler = () => json({}, 503);
await rejects(
  () => api.createNotificationActions(context(player)).markNotificationsRead(),
  /Не удалось/,
);
check(state.notifications[0].read, false);
handler = () => json({ updated: 1 });
await api.createNotificationActions(context(player)).markNotificationsRead();
check(calls.at(-1).url.endsWith("/notifications/read-all"), true);
check(
  state.notifications.map((item) => item.read),
  [true, false],
);

// Search: backend errors are not disguised as an empty result, contacts are private.
handler = () =>
  json({ items: [{ ...player, id: 2, disciplines: ["CS2"], phone: "private" }, admin] });
const result = await api.searchUsers("шавров");
check(result.length, 1);
check(result[0].id, "2");
check(result[0].phone, "");
check(result[0].disciplines, ["CS2"]);
check(calls.at(-1).url.includes(encodeURIComponent("шавров")), true);
const count = calls.length;
check(await api.searchUsers("н"), []);
check(calls.length, count);
handler = () => json({ message: "Поиск временно недоступен" }, 500);
await rejects(() => api.searchUsers("Иван"), /временно недоступен/);

// The unfiltered catalog opens at once and can request subsequent pages.
handler = () => json({ items: [{ ...player, id: 2 }], hasMore: true });
const catalog = await api.loadPlayerPage(" ", 1);
check(
  catalog.items.map((item) => item.id),
  ["2"],
);
check(catalog.hasMore, true);
check(new URL(calls.at(-1).url, "http://127.0.0.1").searchParams.has("q"), false);
handler = () => json({ items: [], hasMore: false });
check(await api.loadPlayerPage("Иван", 2), { items: [], hasMore: false });
check(new URL(calls.at(-1).url, "http://127.0.0.1").searchParams.get("page"), "2");
check(new URL(calls.at(-1).url, "http://127.0.0.1").searchParams.get("q"), "Иван");

// Optional blocks preserve old documents and partner page settings without touching backend.
const tournament = {
  id: "local-partner-example",
  name: "Событие партнёров",
  publicNumber: "1",
  discipline: "",
  format: "",
  city: "Екатеринбург",
  venue: "",
  description: "Описание",
  shortDescription: "Событие",
  rules: [],
  startAt: "2099-12-19T12:00:00Z",
  endAt: "2099-12-20T12:00:00Z",
  registrationEndsAt: "",
};
const defaults = api.getTournamentPageDefaults(tournament);
check(defaults.sections.stages, false);
const disabled = Object.fromEntries(Object.keys(api.tournamentSections).map((key) => [key, false]));
const blank = {
  ...defaults,
  venue: "",
  teamSize: "",
  teamLimit: "",
  organizerName: "",
  organizerUrl: "",
  about: "",
  disciplines: [],
  rules: [],
  stages: ["", "", ""],
  sections: disabled,
};
check(api.validateTournamentPage(blank).sections, disabled);
await rejects(
  async () => api.validateTournamentPage({ ...blank, sections: { stages: "false" } }),
  /видимости/i,
);
await rejects(
  async () => api.validateTournamentPage({ ...blank, organizerUrl: "javascript:alert(1)" }),
  /ссылку/i,
);
const old = { ...defaults };
delete old.sections;
check(api.validateTournamentPage(old).sections, undefined);
const requestCount = calls.length;
await rejects(
  () => api.tournamentPageService.save(tournament.id, blank, captain),
  /администратор/i,
);
await api.tournamentPageService.save(tournament.id, blank, admin);
check(api.getTournamentPagesSnapshot().pages[tournament.id].sections, disabled);
check(calls.length, requestCount);
const created = await api.partnerTournamentService.createTournament(
  {
    name: "Событие",
    shortDescription: "Кратко",
    city: "Екатеринбург",
    startAt: tournament.startAt,
    endAt: tournament.endAt,
  },
  admin,
);
await api.partnerTournamentService.submitApplication(created.id, team, "Тест", captain);
check(api.getPartnerTournamentSnapshot().applications[0].teamId, "10");
check(calls.length, requestCount);

// Render the real detail component: visibility, standalone prize and partner data sources.
const uiFile = path.join(directory, "detail.mjs");
await build({
  stdin: {
    contents: `import React from "react";import {renderToStaticMarkup} from "react-dom/server";import {TournamentDetail} from "./src/widgets/tournament-detail/ui/TournamentDetail";export const render=(props)=>renderToStaticMarkup(React.createElement(TournamentDetail,props));`,
    resolveDir: process.cwd(),
    loader: "tsx",
  },
  bundle: true,
  format: "esm",
  platform: "node",
  outfile: uiFile,
  packages: "external",
  logLevel: "silent",
  plugins: [
    {
      name: "test-context",
      setup(builder) {
        const mocks = {
          "@/entities/platform":
            "export const usePlatformStore=()=>globalThis.__testUI.store;export const usePlatformLoading=()=>false;",
          "@/entities/user": "export const useAuth=()=>({user:globalThis.__testUI.user});",
          "@/shared/providers": "export const useApp=()=>({notify:()=>{}});",
          "@/features/auth": "export const useAuthModal=()=>({openAuth:()=>{}});",
          "@/features/register-team-for-tournament": "export const RegisterTeamModal=()=>null;",
          "@/features/create-team": "export const CreateTeamModal=()=>null;",
          "@/features/team-help": "export const NoTeamHelp=()=>null;",
          "next/link":
            'import React from "react";export default function Link(props){return React.createElement("a",props,props.children)}',
          "@/entities/tournament": `export * from ${JSON.stringify(path.join(process.cwd(), "src/entities/tournament/model/page-content.ts").replaceAll("\\", "/"))};export {tournamentStatus} from ${JSON.stringify(path.join(process.cwd(), "src/entities/tournament/lib/status.ts").replaceAll("\\", "/"))};export const usePartnerTournaments=()=>globalThis.__testUI.partners;export const useTournamentPages=()=>globalThis.__testUI.pages;export const isPartnerTournamentId=id=>id.startsWith("local-partner-");export const partnerTournamentService={};`,
        };
        builder.onResolve({ filter: /.*/ }, (args) =>
          args.path in mocks ? { path: args.path, namespace: "test-context" } : undefined,
        );
        builder.onLoad({ filter: /.*/, namespace: "test-context" }, (args) => ({
          contents: mocks[args.path],
          loader: "tsx",
          resolveDir: process.cwd(),
        }));
      },
    },
  ],
});
globalThis.__testUI = {
  user: captain,
  store: { state: empty() },
  partners: { tournaments: [tournament], applications: [], error: null },
  pages: { pages: { [tournament.id]: blank }, error: null },
};
const { render } = await import(pathToFileURL(uiFile).href);
let html = render({ id: tournament.id });
check(html.includes("Турнир пока недоступен"), false);
check(html.includes("td-hero glass"), false);
check(html.includes("Как проходит турнир"), false);
check(html.includes("td-teams glass"), false);
__testUI.pages.pages[tournament.id] = {
  ...blank,
  prize: "Подарки победителям",
  sections: { ...disabled, prize: true },
};
html = render({ id: tournament.id });
check(html.includes("Подарки победителям"), true);
check(html.includes("Как проходит турнир"), false);
check(html.includes("td-prize--standalone"), true);
__testUI.pages.pages[tournament.id] = { ...defaults, sections: { stages: true } };
html = render({ id: tournament.id });
check(html.includes("Как проходит турнир"), true);
check(html.includes('href="/tournaments/partners"'), true);
check(html.includes("Описание"), true);
console.log(
  `PASS: ${checks} frontend flow assertions (mock API, optional sections, partner page rendering).`,
);
