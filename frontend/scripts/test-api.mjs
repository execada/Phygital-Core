// npm run test:api — HTTP-сервисы фронтенда на моке fetch, без браузера.
// Модули собираются esbuild'ом (алиасы @/ берутся из tsconfig) и исполняются в Node.
import assert from "node:assert/strict";
import { mkdir } from "node:fs/promises";
import path from "node:path";
import { pathToFileURL } from "node:url";
import { build } from "esbuild";

const outputDirectory = path.resolve("node_modules/.cache");
await mkdir(outputDirectory, { recursive: true });
const outfile = path.join(outputDirectory, "phygital-front-api-test.mjs");
await build({
  stdin: {
    contents: `
      export { feedbackService } from "./src/entities/feedback/service.ts";
      export { authService } from "./src/entities/user/api/authService.ts";
      export { toTeam, toTournament, toUser, unwrapItems } from "./src/entities/platform/api/adapters.ts";
      export { API_BASE_URL } from "./src/shared/config/api.ts";
    `,
    resolveDir: process.cwd(),
    loader: "ts",
  },
  bundle: true,
  format: "esm",
  platform: "node",
  outfile,
  logLevel: "silent",
});

const storage = new Map();
const persistent = new Map();
globalThis.localStorage = {
  getItem: (key) => persistent.get(key) ?? null,
  setItem: (key, value) => persistent.set(key, value),
  removeItem: (key) => persistent.delete(key),
};
globalThis.sessionStorage = {
  getItem: (key) => (storage.has(key) ? storage.get(key) : null),
  setItem: (key, value) => void storage.set(key, String(value)),
  removeItem: (key) => void storage.delete(key),
};

const calls = [];
const routes = [];
const route = (method, suffix, reply) => {
  const index = routes.findIndex((item) => item.method === method && item.suffix === suffix);
  if (index >= 0) routes.splice(index, 1);
  routes.push({ method, suffix, reply });
};
const json = (body, status = 200) =>
  new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });

globalThis.fetch = async (url, init = {}) => {
  calls.push({ url: String(url), init });
  const method = init.method ?? "GET";
  const match = routes.find((item) => item.method === method && String(url).endsWith(item.suffix));
  return match ? match.reply(init) : json({ message: "not found", code: "NOT_FOUND" }, 404);
};
const lastCall = () => calls[calls.length - 1];
const bodyOf = (call) => JSON.parse(String(call.init.body ?? "{}"));

const api = await import(`${pathToFileURL(outfile).href}?v=${Date.now()}`);
const { feedbackService, authService, toTeam, toTournament, toUser, unwrapItems, API_BASE_URL } =
  api;

let assertions = 0;
const check = (actual, expected) => {
  assert.deepEqual(actual, expected);
  assertions++;
};
const rejects = async (action, pattern) => {
  await assert.rejects(action, pattern);
  assertions++;
};

// --- конфиг и адаптеры -----------------------------------------------------
check(API_BASE_URL, "/api/v1");
check(unwrapItems({ items: [1, 2], meta: { total: 2 } }), [1, 2]);
check(unwrapItems(null), []);
check(
  toTeam({
    id: 7,
    name: "Team",
    discipline: "Фиджитал-спорт",
    members: [{ userId: 3, firstName: "Иван", lastName: "Петров", captain: true }],
  }),
  {
    id: "7",
    name: "Team",
    discipline: "Фиджитал-спорт",
    members: [{ id: "3", name: "Иван Петров", captain: true }],
    createdAt: undefined,
    updatedAt: undefined,
  },
);
check(toTournament({ id: 1, status: "ONGOING", teamSize: 5, maxTeams: 16 }).status, "ONGOING");
check(toTournament({ id: 1, teamSize: 5, maxTeams: 16 }).teamSize, 5);
check(toUser({ id: 2, role: "ADMIN", status: "BLOCKED" }).status, "BLOCKED");

// --- обратная связь --------------------------------------------------------
const draft = { name: "  QA  ", email: "QA@EXAMPLE.RU ", topic: "Другое", message: " Текст " };
await rejects(() => feedbackService.createFeedback({ ...draft, email: "bad" }), /email|почт/i);
check(calls.length, 0);

route("POST", "/feedback", () => json({ id: "1", ...draft, status: "new" }, 201));
const created = await feedbackService.createFeedback(draft);
check(created.id, "1");
check(bodyOf(lastCall()).email, "qa@example.ru");
check(bodyOf(lastCall()).name, "QA");
check(lastCall().init.method, "POST");

route("GET", "/admin/feedback", () =>
  json({ items: [{ id: "1", name: "QA", status: "new" }], meta: { total: 1, page: 1, limit: 20 } }),
);
const admin = { role: "ADMIN" };
check((await feedbackService.getFeedbackList(admin)).length, 1);
check(lastCall().url.endsWith("/admin/feedback"), true);
await rejects(() => feedbackService.getFeedbackList({ role: "USER" }), /администратор|доступ/i);

route("PUT", "/admin/feedback/1/viewed", () => json({ message: "Unavailable" }, 503));
await rejects(() => feedbackService.markViewed("1", admin), /просмотренным/);
route("PUT", "/admin/feedback/1/viewed", () => json({ id: "1" }));
await feedbackService.markViewed("1", admin);
check(lastCall().url.endsWith("/admin/feedback/1/viewed"), true);

route("PUT", "/admin/feedback/1/status", () => json({ id: "1", status: "closed" }));
await feedbackService.updateFeedbackStatus("1", "closed", admin);
check(bodyOf(lastCall()).status, "closed");

// --- авторизация -----------------------------------------------------------
route("POST", "/auth/login", () => json({ token: "jwt-1", user: { id: "1", role: "USER" } }));
const signed = await authService.login("user@example.ru", "password123");
check(signed.id, "1");
check(storage.get("jwt_token"), "jwt-1");
check(persistent.has("jwt_token"), false);
await authService.login("user@example.ru", "password123", true);
check(persistent.get("jwt_token"), "jwt-1");
check(storage.has("jwt_token"), false);
route("GET", "/auth/me", () => json({}, 503));
await authService.getCurrentUser();
check(persistent.get("jwt_token"), "jwt-1");
authService.clearSession();
check(persistent.has("jwt_token"), false);

route("POST", "/auth/register", () =>
  json({ user: { id: "2", email: "new@example.ru" }, requiresVerification: true }, 201),
);
storage.delete("jwt_token");
const registered = await authService.register({
  firstName: "Новый",
  lastName: "Игрок",
  email: "new@example.ru",
  password: "password123",
});
check(registered.user.id, "2");
check(registered.requiresVerification, true);
check(storage.has("jwt_token"), false);

route("POST", "/auth/register", () =>
  json({ user: { id: "2" }, token: "jwt-direct", requiresVerification: false }, 201),
);
const direct = await authService.register({
  firstName: "Test",
  lastName: "User",
  email: "new@example.ru",
  password: "password123",
});
check(direct.requiresVerification, false);
check(storage.get("jwt_token"), "jwt-direct");

route("POST", "/auth/verify-email", () => json({ token: "jwt-2", user: { id: "2" } }));
await authService.verifyEmail("new@example.ru", "123456");
check(storage.get("jwt_token"), "jwt-2");

route("POST", "/auth/login", () =>
  json({ message: "Подтвердите e-mail", code: "EMAIL_NOT_VERIFIED" }, 403),
);
await assert.rejects(
  () => authService.login("new@example.ru", "password123"),
  (error) => error.code === "EMAIL_NOT_VERIFIED",
);
assertions++;

route("POST", "/auth/logout", () => json({ status: "ok" }));
await authService.logout();
check(lastCall().url.endsWith("/auth/logout"), true);
check(storage.has("jwt_token"), false);

route("POST", "/auth/change-password", () => json({ token: "jwt-3" }));
storage.set("jwt_token", "jwt-2");
await authService.changePassword("2", "old-password", "new-password");
check(storage.get("jwt_token"), "jwt-3");

// Восстановление пароля использует код из письма и сохраняет ошибки сервера.
route("POST", "/auth/forgot-password", () => json({ status: "ok" }));
await authService.forgotPassword("user@example.ru");
check(bodyOf(lastCall()), { email: "user@example.ru" });
route("POST", "/auth/resend-code", () => json({ status: "ok" }));
await authService.resendCode("user@example.ru", "reset_password");
check(bodyOf(lastCall()), { email: "user@example.ru", purpose: "reset_password" });
route("POST", "/auth/reset-password", () =>
  json({ message: "Неверный или истёкший код", code: "INVALID_CODE" }, 400),
);
await rejects(
  () => authService.resetPassword("user@example.ru", "000000", "new-password"),
  /Неверный или истёкший код/,
);
check(storage.get("jwt_token"), "jwt-3");
route("POST", "/auth/reset-password", () => json({ status: "ok" }));
await authService.resetPassword("user@example.ru", "123456", "new-password");
check(bodyOf(lastCall()), {
  email: "user@example.ru",
  code: "123456",
  newPassword: "new-password",
});
authService.clearSession();
check(storage.has("jwt_token"), false);

// Email change requires the existing JWT and rotates it only on confirmation.
storage.set("jwt_token", "before-email-change");
route("POST", "/auth/change-email/request", () => json({ status: "sent" }));
await authService.requestEmailChange("new@example.ru", "old-password");
check(lastCall().init.headers.Authorization, "Bearer before-email-change");
check(bodyOf(lastCall()), { newEmail: "new@example.ru", currentPassword: "old-password" });
check(storage.get("jwt_token"), "before-email-change");
route("POST", "/auth/change-email/confirm", () =>
  json({ code: "INVALID_CODE", message: "Неверный код" }, 400),
);
await rejects(() => authService.confirmEmailChange("new@example.ru", "000000"), /Неверный код/);
check(storage.get("jwt_token"), "before-email-change");
route("POST", "/auth/change-email/confirm", () =>
  json({ token: "after-email-change", user: { id: "1", email: "new@example.ru" } }),
);
check((await authService.confirmEmailChange("new@example.ru", "123456")).email, "new@example.ru");
check(lastCall().init.headers.Authorization, "Bearer before-email-change");
check(bodyOf(lastCall()), { newEmail: "new@example.ru", code: "123456" });
check(storage.get("jwt_token"), "after-email-change");

console.log(`PASS: ${assertions} assertions, ${calls.length} fetch calls`);
