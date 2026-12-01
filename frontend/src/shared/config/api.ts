/**
 * Базовый URL REST API.
 *
 * Значение по умолчанию — прод-бэкенд PHYGITAL CORE. Переопределяется на сборке
 * переменной окружения NEXT_PUBLIC_API_URL (см. .env.example).
 */
const DEFAULT_API_BASE_URL = "https://api.80.71.226.126.nip.io/api/v1";

// Прямое обращение к process.env.NEXT_PUBLIC_* нужно, чтобы Next подставил значение на сборке.
const ENV_API_BASE_URL =
  typeof process !== "undefined" ? process.env.NEXT_PUBLIC_API_URL : undefined;

export const API_BASE_URL = (ENV_API_BASE_URL?.trim() || DEFAULT_API_BASE_URL).replace(/\/+$/, "");

/** Корень сервера без `/api/v1` — для ссылок на загруженные файлы. */
export const API_ORIGIN = API_BASE_URL.replace(/\/api\/v1$/, "");
