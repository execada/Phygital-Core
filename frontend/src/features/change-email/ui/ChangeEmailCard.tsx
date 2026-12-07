"use client";
import { useId, useState, type FormEvent } from "react";
import { Mail } from "lucide-react";
import { useAuth } from "@/entities/user";
import { Button } from "@/shared/ui/Button";
import { Modal, ModalFooter } from "@/shared/ui/Modal";

export function ChangeEmailCard() {
  const { user, requestEmailChange, confirmEmailChange } = useAuth();
  const formId = useId();
  const [open, setOpen] = useState(false);
  const [newEmail, setNewEmail] = useState("");
  const [password, setPassword] = useState("");
  const [code, setCode] = useState("");
  const [sent, setSent] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  if (!user) return null;

  const close = () => {
    setOpen(false);
    setNewEmail("");
    setPassword("");
    setCode("");
    setSent(false);
    setError("");
  };
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy) return;
    setBusy(true);
    setError("");
    try {
      if (sent) {
        await confirmEmailChange(newEmail.trim(), code.trim());
        close();
        setNotice("Новая электронная почта подтверждена.");
      } else {
        await requestEmailChange(newEmail.trim(), password);
        setPassword("");
        setSent(true);
      }
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Не удалось изменить почту");
    } finally {
      setBusy(false);
    }
  }
  return (
    <>
      <section className="profile-form glass profile-email-settings">
        <p className="eyebrow">БЕЗОПАСНОСТЬ</p>
        <h2>Электронная почта</h2>
        <label>
          Email <small>(не будет отражаться в профиле)</small>
          <input type="email" value={user.email} readOnly />
        </label>
        <p>Адрес используется для входа, восстановления доступа и писем о событиях.</p>
        {notice && <p role="status">{notice}</p>}
        <div className="form-actions">
          <Button
            type="button"
            onClick={() => {
              setNotice("");
              setOpen(true);
            }}
          >
            <Mail aria-hidden="true" />
            Изменить почту
          </Button>
        </div>
      </section>
      {open && (
        <Modal
          title="Смена электронной почты"
          subtitle="Новый адрес нужно подтвердить кодом из письма."
          onClose={close}
          busy={busy}
          footer={
            <ModalFooter>
              <Button type="button" onClick={close} disabled={busy}>
                Закрыть
              </Button>
              <Button type="submit" form={formId} variant="primary" disabled={busy}>
                {busy ? "Подождите…" : sent ? "Подтвердить почту" : "Отправить код"}
              </Button>
            </ModalFooter>
          }
        >
          <form id={formId} className="email-change-fields" onSubmit={submit} aria-busy={busy}>
            <label>
              Текущий email
              <input type="email" value={user.email} readOnly />
            </label>
            <label>
              Новый email
              <input
                type="email"
                autoComplete="email"
                required
                readOnly={sent || busy}
                value={newEmail}
                onChange={(event) => setNewEmail(event.target.value)}
              />
            </label>
            {sent ? (
              <>
                <p role="status">Код отправлен на новый адрес. Он действует 15 минут.</p>
                <label>
                  Код из письма
                  <input
                    inputMode="numeric"
                    autoComplete="one-time-code"
                    required
                    pattern="[0-9]{6}"
                    maxLength={6}
                    value={code}
                    onChange={(event) => setCode(event.target.value)}
                  />
                </label>
                <Button
                  type="button"
                  disabled={busy}
                  onClick={() => {
                    setSent(false);
                    setCode("");
                    setError("");
                  }}
                >
                  Запросить новый код или изменить адрес
                </Button>
              </>
            ) : (
              <label>
                Текущий пароль
                <input
                  type="password"
                  autoComplete="current-password"
                  required
                  value={password}
                  onChange={(event) => setPassword(event.target.value)}
                />
              </label>
            )}
            {error && (
              <p className="form-error" role="alert">
                {error}
              </p>
            )}
          </form>
        </Modal>
      )}
    </>
  );
}
