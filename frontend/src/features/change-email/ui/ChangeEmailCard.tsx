"use client";
import { useState } from "react";
import { Mail } from "lucide-react";
import { useAuth } from "@/entities/user";
import { Button } from "@/shared/ui/Button";
import { Modal, ModalFooter } from "@/shared/ui/Modal";

export function ChangeEmailCard() {
  const { user } = useAuth();
  const [open, setOpen] = useState(false);
  const [newEmail, setNewEmail] = useState("");
  if (!user) return null;
  const close = () => {
    setOpen(false);
    setNewEmail("");
  };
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
        <div className="form-actions">
          <Button type="button" onClick={() => setOpen(true)}>
            <Mail aria-hidden="true" />
            Изменить почту
          </Button>
        </div>
      </section>
      {open && (
        <Modal
          title="Смена электронной почты"
          subtitle="Новый адрес нужно будет подтвердить кодом из письма."
          onClose={close}
          footer={
            <ModalFooter>
              <Button type="button" onClick={close}>
                Закрыть
              </Button>
              <Button
                type="button"
                variant="primary"
                disabled
                aria-describedby="email-change-unavailable"
              >
                Отправить код
              </Button>
            </ModalFooter>
          }
        >
          <div className="email-change-fields">
            <label>
              Текущий email
              <input type="email" value={user.email} readOnly />
            </label>
            <label>
              Новый email
              <input
                type="email"
                autoComplete="email"
                value={newEmail}
                onChange={(event) => setNewEmail(event.target.value)}
                placeholder="name@example.ru"
                aria-describedby="email-change-unavailable"
              />
            </label>
            <p id="email-change-unavailable" className="email-change-notice" role="status">
              Смена почты пока недоступна. Отправка кода появится позже; текущий адрес останется без
              изменений.
            </p>
          </div>
        </Modal>
      )}
    </>
  );
}
