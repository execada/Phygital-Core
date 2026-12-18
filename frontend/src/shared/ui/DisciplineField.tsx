"use client";

import { useEffect, useState } from "react";
import { API_BASE_URL } from "@/shared/config";

export function DisciplineField({ preferred }: { preferred?: string }) {
  const [items, setItems] = useState<string[]>([]);
  const [failed, setFailed] = useState(false);
  const [attempt, retry] = useState(0);
  useEffect(() => {
    const controller = new AbortController();
    void fetch(`${API_BASE_URL}/disciplines`, { signal: controller.signal })
      .then(async (response) => {
        if (!response.ok) throw new Error();
        const { items } = (await response.json()) as { items?: unknown };
        if (
          !Array.isArray(items) ||
          !items.length ||
          items.some((item) => typeof item !== "string")
        )
          throw new Error();
        if (!controller.signal.aborted) setItems(items);
      })
      .catch(() => {
        if (!controller.signal.aborted) setFailed(true);
      });
    return () => controller.abort();
  }, [attempt]);
  return (
    <>
      <label>
        <span>
          Дисциплина <b className="required">*</b>
        </span>
        <select
          name="discipline"
          required
          key={items.length}
          defaultValue={preferred && items.includes(preferred) ? preferred : ""}
        >
          <option value="" disabled>
            {failed ? "Список недоступен" : items.length ? "Выберите дисциплину" : "Загрузка…"}
          </option>
          {items.map((item) => (
            <option key={item} value={item}>
              {item}
            </option>
          ))}
        </select>
      </label>
      {failed && (
        <button
          type="button"
          onClick={() => {
            setFailed(false);
            retry((i) => i + 1);
          }}
        >
          Загрузить дисциплины ещё раз
        </button>
      )}
    </>
  );
}
