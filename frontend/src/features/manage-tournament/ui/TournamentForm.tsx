"use client";
/* eslint-disable @next/next/no-img-element */
import { Button } from "@/shared/ui/Button";
import { useRef, useState, type ChangeEvent, type FormEvent } from "react";
import { ImageIcon, Plus, Upload, X } from "lucide-react";
import { type Tournament } from "@/entities/tournament";
import { type TournamentDraft } from "@/entities/platform";
import { Modal } from "@/shared/ui/Modal";
import { SecondaryButton } from "@/shared/ui/Button";
import { ActionError } from "@/shared/ui/ActionError";
import { uploadFile } from "@/shared/api";

export function TournamentForm({
  tournament,
  close,
  save,
  busy,
  destination = "PHYGITAL",
  venue: initialVenue,
  saveError = "",
}: {
  tournament: Tournament | null;
  close: () => void;
  save: (draft: TournamentDraft, destination: "PHYGITAL" | "PARTNER", venue?: string) => void;
  busy: boolean;
  destination?: "PHYGITAL" | "PARTNER";
  venue?: string;
  saveError?: string;
}) {
  const [page, setPage] = useState(destination);
  const initialStart = tournament?.startAt ?? "",
    initialEnd = tournament?.endAt ?? "";
  const [name, setName] = useState(tournament?.name ?? ""),
    [shortDescription, setShortDescription] = useState(tournament?.shortDescription ?? ""),
    [fullDescription, setFullDescription] = useState(tournament?.description ?? ""),
    [city, setCity] = useState(tournament?.city ?? ""),
    [venue, setVenue] = useState(
      initialVenue ?? (tournament?.venue?.trim() || "Площадка уточняется"),
    ),
    [startDate, setStartDate] = useState(initialStart.slice(0, 10)),
    [startTime, setStartTime] = useState(initialStart.slice(11, 16)),
    [endDate, setEndDate] = useState(initialEnd.slice(0, 10)),
    [endTime, setEndTime] = useState(initialEnd.slice(11, 16)),
    [teamSize, setTeamSize] = useState(String(tournament?.teamSize ?? 5)),
    [maxTeams, setMaxTeams] = useState(String(tournament?.maxTeams ?? 16)),
    [showStartTime, setShowStartTime] = useState(true),
    [showEndDate, setShowEndDate] = useState(true),
    [showEndTime, setShowEndTime] = useState(true),
    [imageName, setImageName] = useState(tournament?.imageName ?? ""),
    [preview, setPreview] = useState(tournament?.imageUrl ?? ""),
    [reading, setReading] = useState(false),
    [error, setError] = useState("");
  const inputRef = useRef<HTMLInputElement>(null);

  const selectImage = (event: ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0];
    if (!file) return;
    if (
      file.size > 5 * 1024 * 1024 ||
      !["image/png", "image/jpeg", "image/webp", "image/avif"].includes(file.type)
    ) {
      setError("Выберите PNG, JPG, WebP или AVIF размером до 5 МБ");
      event.target.value = "";
      return;
    }
    setError("");
    setReading(true);
    void uploadFile(file)
      .then((uploaded) => {
        setImageName(uploaded.name);
        setPreview(uploaded.url);
      })
      .catch((reason: unknown) => {
        setError(reason instanceof Error ? reason.message : "Не удалось загрузить изображение");
        if (inputRef.current) inputRef.current.value = "";
      })
      .finally(() => setReading(false));
  };

  const removeImage = () => {
    setPreview("");
    setImageName("");
    if (inputRef.current) inputRef.current.value = "";
  };

  const submit = (event: FormEvent) => {
    event.preventDefault();
    if (busy || reading) return;
    if (tournament && !venue.trim()) {
      setError("Укажите место проведения");
      return;
    }

    // Обязательна только дата начала. Если время не указано, ставим 00:00
    if (!startDate) {
      setError("Укажите дату начала");
      return;
    }
    const startAt = `${startDate}T${startTime || "00:00"}`;

    // Дата окончания необязательна. Если указана, склеиваем с временем (или 23:59)
    const endAt = endDate ? `${endDate}T${endTime || "23:59"}` : null;

    // Проверка на хронологию, только если endAt указан
    if (endAt && new Date(endAt) <= new Date(startAt)) {
      setError("Дата и время окончания должны быть позднее начала");
      return;
    }

    setError("");
    if (reading) {
      setError("Дождитесь загрузки изображения");
      return;
    }

    save(
      {
        name,
        shortDescription,
        fullDescription,
        city,
        startAt,
        endAt: endAt ?? undefined,
        imageName,
        imageUrl: preview,
        teamSize: Number(teamSize) || 5,
        maxTeams: Number(maxTeams) || 16,
      },
      page,
      tournament ? venue.trim() : undefined,
    );
  };

  return (
    <Modal
      title={tournament ? "Редактирование турнира" : "Создание турнира"}
      subtitle="Статус рассчитывается автоматически по указанным датам."
      onClose={close}
      busy={busy}
    >
      <form onSubmit={submit} className="tournament-editor">
        <label>
          <span>
            Страница турнира <b className="required">*</b>
          </span>
          <select
            value={page}
            onChange={(event) => setPage(event.target.value as "PHYGITAL" | "PARTNER")}
            disabled={busy || Boolean(tournament)}
            required
          >
            <option value="PHYGITAL">ФИДЖИТАЛ</option>
            <option value="PARTNER">ОТ ПАРТНЕРОВ</option>
          </select>
          {page === "PARTNER" && (
            <small>Событие и заявки сохраняются локально в этом браузере.</small>
          )}
        </label>
        <label>
          <span>
            Название турнира <b className="required">*</b>
          </span>
          <input value={name} onChange={(event) => setName(event.target.value)} required />
        </label>
        <label>
          <span>
            Краткое описание <b className="required">*</b>
          </span>
          <textarea
            value={shortDescription}
            onChange={(event) => setShortDescription(event.target.value)}
            required
            maxLength={500}
          />
          <small>{shortDescription.length}/500</small>
        </label>
        <label>
          <span>
            Полное описание <small>необязательно</small>
          </span>
          <textarea
            value={fullDescription}
            onChange={(event) => setFullDescription(event.target.value)}
            maxLength={4000}
          />
        </label>
        <label>
          <span>
            Город <b className="required">*</b>
          </span>
          <input value={city} onChange={(event) => setCity(event.target.value)} required />
        </label>
        <div className="form-split">
          <label>
            <span>
              Игроков в команде <b className="required">*</b>
            </span>
            <input
              type="number"
              min={1}
              max={20}
              value={teamSize}
              onChange={(event) => setTeamSize(event.target.value)}
              disabled={busy}
              required
            />
          </label>
          <label>
            <span>
              Команд максимум <b className="required">*</b>
            </span>
            <input
              type="number"
              min={1}
              max={256}
              value={maxTeams}
              onChange={(event) => setMaxTeams(event.target.value)}
              disabled={busy}
              required
            />
          </label>
        </div>
        {tournament && (
          <label>
            <span>
              Место проведения <b className="required">*</b>
            </span>
            <input
              value={venue}
              onChange={(event) => setVenue(event.target.value)}
              placeholder="Название площадки и адрес"
              disabled={busy || reading}
              required
            />
            <small>
              Площадка сохраняется локально в этом браузере и отображается на странице турнира.
            </small>
          </label>
        )}
        <div className="file-picker">
          <input
            ref={inputRef}
            hidden
            type="file"
            accept="image/png,image/jpeg,image/webp,image/avif"
            onChange={selectImage}
          />
          {preview ? <img src={preview} alt="Предпросмотр изображения турнира" /> : <ImageIcon />}
          <div>
            <b>{imageName || "Изображение турнира"}</b>
            <small>PNG, JPG, WebP или AVIF, до 5 МБ</small>
          </div>
          <Button
            variant="secondary"
            type="button"
            className="secondary"
            onClick={() => inputRef.current?.click()}
          >
            <Upload /> {imageName ? "Заменить" : "Выбрать"}
          </Button>
          {imageName && (
            <button
              type="button"
              className="icon-button"
              aria-label="Удалить изображение"
              onClick={removeImage}
            >
              <X />
            </button>
          )}
        </div>
        <div className="date-builder">
          <label>
            <span>
              Дата начала <b className="required">*</b>
            </span>
            <input
              type="date"
              value={startDate}
              onChange={(event) => setStartDate(event.target.value)}
              required
            />
          </label>
          {showStartTime ? (
            <label className="optional-field">
              <span>
                Время начала{" "}
                <button
                  type="button"
                  onClick={() => {
                    setShowStartTime(false);
                    setStartTime("");
                  }}
                  aria-label="Удалить время начала"
                >
                  <X />
                </button>
              </span>
              {/* Убрали required */}
              <input
                type="time"
                value={startTime}
                onChange={(event) => setStartTime(event.target.value)}
              />
            </label>
          ) : (
            <button
              type="button"
              className="secondary add-optional"
              onClick={() => setShowStartTime(true)}
            >
              <Plus /> Добавить время начала
            </button>
          )}
          {showEndDate ? (
            <label className="optional-field">
              <span>
                Дата окончания{" "}
                <button
                  type="button"
                  onClick={() => {
                    setShowEndDate(false);
                    setShowEndTime(false);
                    setEndDate("");
                    setEndTime("");
                  }}
                  aria-label="Удалить дату окончания"
                >
                  <X />
                </button>
              </span>
              {/* Убрали required */}
              <input
                type="date"
                value={endDate}
                onChange={(event) => setEndDate(event.target.value)}
              />
            </label>
          ) : (
            <button
              type="button"
              className="secondary add-optional"
              onClick={() => setShowEndDate(true)}
            >
              <Plus /> Добавить дату окончания
            </button>
          )}
          {showEndDate &&
            (showEndTime ? (
              <label className="optional-field">
                <span>
                  Время окончания{" "}
                  <button
                    type="button"
                    onClick={() => {
                      setShowEndTime(false);
                      setEndTime("");
                    }}
                    aria-label="Удалить время окончания"
                  >
                    <X />
                  </button>
                </span>
                {/* Убрали required */}
                <input
                  type="time"
                  value={endTime}
                  onChange={(event) => setEndTime(event.target.value)}
                />
              </label>
            ) : (
              <button
                type="button"
                className="secondary add-optional"
                onClick={() => setShowEndTime(true)}
              >
                <Plus /> Добавить время окончания
              </button>
            ))}
        </div>
        <ActionError message={error || saveError} />
        <div className="form-actions">
          <SecondaryButton type="button" onClick={close}>
            Отмена
          </SecondaryButton>
          <Button variant="primary" className="primary" disabled={busy || reading}>
            {busy ? "Сохранение…" : tournament ? "Сохранить" : "Создать турнир"}
          </Button>
        </div>
      </form>
    </Modal>
  );
}
