"use client";

import { useId, useRef, useState, type FormEvent, type ReactNode } from "react";
import { UsersRound, Plus, ArrowRight } from "lucide-react";
import { type Tournament } from "@/entities/tournament";
import { usePlatformStore } from "@/entities/platform";
import { useAuth } from "@/entities/user";
import { useApp } from "@/shared/providers";
import { Button } from "@/shared/ui/Button";
import { Modal, ModalFooter } from "@/shared/ui/Modal";
import { SelectField } from "@/shared/ui/Select";

export function RegisterTeamModal({
  tournament,
  close,
  success,
  onLogin,
  renderCreateTeam,
  submitApplication,
}: {
  tournament: Tournament;
  close: () => void;
  success: () => void;
  onLogin: () => void;
  renderCreateTeam: (
    close: () => void,
    create: (name: string, discipline: string) => Promise<void>,
    preferred?: string,
  ) => ReactNode;
  submitApplication?: (teamId: string, tournamentId: string, info: string) => Promise<void>;
}) {
  const { user } = useAuth(),
    store = usePlatformStore(),
    { notify } = useApp();
  const available = user
    ? store.state.teams.filter((team) =>
        team.members.some((member) => member.id === user.id && member.captain),
      )
    : [];
  const [selected, setSelected] = useState(
      available.find((t) => t.discipline === tournament.discipline)?.id ?? available[0]?.id ?? "",
    ),
    [info, setInfo] = useState(""),
    [busy, setBusy] = useState(false),
    [error, setError] = useState(""),
    [creating, setCreating] = useState(false);
  const formId = useId(),
    teamLabelId = useId(),
    messageId = useId(),
    locked = useRef(false);
  const selectedId = available.some((item) => item.id === selected)
    ? selected
    : (available[0]?.id ?? "");
  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (locked.current) return;
    locked.current = true;
    setBusy(true);
    setError("");
    try {
      await (submitApplication ?? store.submitTournamentApplication)(
        selectedId,
        tournament.id,
        info,
      );
      notify(
        "Заявка отправлена. Состав команды на момент подачи сохранён в заявке. Место подтверждается после одобрения.",
      );
      success();
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "Не удалось отправить заявку");
    } finally {
      locked.current = false;
      setBusy(false);
    }
  };
  if (creating && user)
    return renderCreateTeam(
      () => setCreating(false),
      async (name, discipline) => {
        const team = await store.createCaptainTeam(name, discipline);
        setSelected(team.id);
        setCreating(false);
        notify("Команда создана. Теперь можно подать заявку");
      },
      tournament.discipline,
    );
  return (
    <Modal
      title="Заявка на турнир"
      subtitle={tournament.name}
      className="tournament-application-modal"
      onClose={close}
      busy={busy}
      footer={
        <ModalFooter>
          <Button type="button" onClick={close} disabled={busy}>
            Отмена
          </Button>
          {!user ? (
            <Button
              type="button"
              variant="primary"
              onClick={() => {
                close();
                onLogin();
              }}
            >
              Войти
            </Button>
          ) : (
            available.length > 0 && (
              <Button variant="primary" type="submit" form={formId} loading={busy}>
                Отправить заявку <ArrowRight />
              </Button>
            )
          )}
        </ModalFooter>
      }
    >
      {!user ? (
        <div className="application-empty">
          <UsersRound aria-hidden="true" />
          <h3>Требуется авторизация</h3>
          <p>Войдите в аккаунт, чтобы система проверила право подачи заявки.</p>
        </div>
      ) : !available.length ? (
        <div className="application-empty">
          <UsersRound aria-hidden="true" />
          <h3>У вас нет команд для подачи заявки</h3>
          <p>Подать заявку на турнир может только капитан команды.</p>
          <Button type="button" variant="primary" onClick={() => setCreating(true)}>
            <Plus />
            Создать команду
          </Button>
        </div>
      ) : (
        <form id={formId} className="application-form" onSubmit={submit} aria-busy={busy}>
          <p className="team-lock-notice">
            После подачи заявки название, состав и капитан команды будут заблокированы до завершения
            турнира или отклонения заявки.
          </p>
          <div className="application-field">
            <label id={teamLabelId}>
              Команда <b className="required">*</b>
            </label>
            <SelectField
              labelId={teamLabelId}
              name="teamId"
              required
              value={selectedId}
              disabled={busy}
              onChange={setSelected}
              options={available.map((item) => ({
                value: item.id,
                label: [item.name, item.discipline].filter(Boolean).join(" · "),
              }))}
            />
          </div>
          <Button type="button" disabled={busy} onClick={() => setCreating(true)}>
            <Plus /> Создать другую команду
          </Button>
          <div className="application-field">
            <label htmlFor={messageId}>
              Дополнительная информация<span className="field-hint">Необязательно</span>
            </label>
            <textarea
              id={messageId}
              aria-describedby={`${messageId}-count`}
              name="additionalInfo"
              maxLength={500}
              disabled={busy}
              value={info}
              onChange={(event) => setInfo(event.target.value)}
              placeholder="Сообщение организатору"
            />
            <small className="field-count" id={`${messageId}-count`}>
              {info.length}/500
            </small>
          </div>
          {error && (
            <p className="form-error" role="alert">
              {error}
            </p>
          )}
        </form>
      )}
    </Modal>
  );
}
