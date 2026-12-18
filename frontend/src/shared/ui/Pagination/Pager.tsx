"use client";

export function Pager({
  page,
  pages,
  onChange,
}: {
  page: number;
  pages: number;
  onChange: (page: number) => void;
}) {
  if (pages <= 1) return null;
  const start = Math.max(1, Math.min(page - 1, pages - 2));
  const visible = Array.from(new Set([1, start, start + 1, Math.min(start + 2, pages), pages]));
  return (
    <div className="pagination">
      <button
        type="button"
        aria-label="Предыдущая страница"
        disabled={page === 1}
        onClick={() => onChange(page - 1)}
      >
        ‹
      </button>
      {visible.map((value) => (
        <button
          type="button"
          className={value === page ? "active" : ""}
          onClick={() => onChange(value)}
          key={value}
        >
          {value}
        </button>
      ))}
      <button
        type="button"
        aria-label="Следующая страница"
        disabled={page >= pages}
        onClick={() => onChange(page + 1)}
      >
        ›
      </button>
    </div>
  );
}
