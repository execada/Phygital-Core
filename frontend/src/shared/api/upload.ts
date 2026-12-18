import { getToken } from "@/shared/session";
import { API_BASE_URL, API_ORIGIN } from "@/shared/config";

export interface UploadResult {
  /** Абсолютный URL готовый для <img src>. */
  url: string;
  name: string;
}

/** Относительные пути бэкенда (`/uploads/x.webp`) превращаем в абсолютные. */
export function toAbsoluteUrl(url: string): string {
  if (!url) return "";
  if (/^(https?:)?\/\//i.test(url) || url.startsWith("data:")) return url;
  return `${API_ORIGIN}${url.startsWith("/") ? "" : "/"}${url}`;
}

/** POST /uploads — изображение до 10 МБ (JPEG/PNG/WebP/GIF). */
export async function uploadFile(file: File): Promise<UploadResult> {
  const token = getToken();
  const form = new FormData();
  form.append("file", file);

  const response = await fetch(`${API_BASE_URL}/uploads`, {
    method: "POST",
    headers: token ? { Authorization: `Bearer ${token}` } : undefined,
    body: form,
  });

  if (!response.ok) {
    const data = (await response.json().catch(() => null)) as { message?: string } | null;
    throw new Error(data?.message || "Не удалось загрузить изображение");
  }

  const data = (await response.json()) as { url?: string; name?: string };
  return {
    url: toAbsoluteUrl(data.url ?? ""),
    name: data.name ?? file.name,
  };
}
