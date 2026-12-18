// Vite подставляет адрес только для явно запрошенной релизной сборки.
// В разработке, тестах и обычной сборке запросы браузера идут на тот же origin.
declare const __PHYGITAL_BUILD_API_URL__: string | undefined;

export const API_BASE_URL =
  typeof __PHYGITAL_BUILD_API_URL__ !== "undefined" ? __PHYGITAL_BUILD_API_URL__ : "/api/v1";

/** Корень сервера без `/api/v1`, для ссылок на загруженные файлы. */
export const API_ORIGIN = API_BASE_URL.replace(/\/api\/v1$/, "");
