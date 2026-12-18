/** @param {string} command @param {string | undefined} release @param {string | undefined} value */
export function resolveBuildApiUrl(command, release, value) {
  if (command !== "build" || release !== "1") return "/api/v1";
  let url;
  try {
    url = new URL(value ?? "");
  } catch {
    throw new Error("Release requires NEXT_PUBLIC_API_URL (https://<API host>/api/v1)");
  }
  if (url.protocol !== "https:" || url.username || url.password || url.search || url.hash || url.pathname !== "/api/v1") {
    throw new Error("Release requires a clean HTTPS NEXT_PUBLIC_API_URL ending in /api/v1");
  }
  return url.href;
}
