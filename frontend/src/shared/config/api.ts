/**
 * Базовый URL REST API.
 *
 * Значение по умолчанию — прод-бэкенд PHYGITAL CORE. Переопределяется на сборке
 * переменной окружения NEXT_PUBLIC_API_URL (см. .env.example).
 */
const DEFAULT_API_BASE_URL = "https://api.80.71.226.126.nip.io/api/v1";

// Прямое обращение к process.env.NEXT_PUBLIC_* нужно, чтобы Next/Vite подставили значение
// на сборке. В браузере без такой подстановки `process` отсутствует — отсюда try/catch.
const ENV_API_BASE_URL = (() => {
  // Dev-стенд передаёт адрес в рантайме — он приоритетнее сборки.
  const runtime = (globalThis as { __PHYGITAL_API_URL__?: string }).__PHYGITAL_API_URL__;
  if (runtime) return runtime;
  try {
    const value = process.env.NEXT_PUBLIC_API_URL;
    if (!value) return undefined;
    // Относительный путь имеет смысл только в браузере: Node не умеет fetch("/api/v1").
    if (typeof window !== "undefined" || /^https?:\/\//i.test(value)) return value;
    return undefined;
  } catch {
    return undefined;
  }
})();

export const API_BASE_URL = (ENV_API_BASE_URL?.trim() || DEFAULT_API_BASE_URL).replace(/\/+$/, "");

/** Корень сервера без `/api/v1` — для ссылок на загруженные файлы. */
export const API_ORIGIN = API_BASE_URL.replace(/\/api\/v1$/, "");
