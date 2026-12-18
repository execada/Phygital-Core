// datetime-local values are wall times in the browser's zone.
export function editorDateTime(value?: string | null, end = false) {
  if (!value) return "";
  if (/^\d{4}-\d{2}-\d{2}$/.test(value)) return value + "T" + (end ? "23:59" : "00:00");
  const date = new Date(value);
  if (!Number.isFinite(date.getTime())) return "";
  const pad = (n: number) => String(n).padStart(2, "0");
  return (
    [date.getFullYear(), pad(date.getMonth() + 1), pad(date.getDate())].join("-") +
    "T" +
    pad(date.getHours()) +
    ":" +
    pad(date.getMinutes())
  );
}

export function toInstant(value: string, end = false) {
  const input = value.length === 10 ? editorDateTime(value, end) : value;
  const date = new Date(input);
  if (
    !Number.isFinite(date.getTime()) ||
    (input.length === 16 && editorDateTime(input) !== input)
  ) {
    throw new Error("Проверьте дату и время в выбранном часовом поясе");
  }
  return date.toISOString();
}
