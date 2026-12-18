"use client";

import { useEffect, useRef, useState, type FormEvent } from "react";
import { useRouter } from "next/navigation";
import Link from "next/link";
import { ArrowRight, Eye, EyeOff } from "lucide-react";
import { Button } from "@/shared/ui/Button";
import { Modal } from "@/shared/ui/Modal";
import { useApp } from "@/shared/providers";
import { useAuth } from "@/entities/user";
import { type AuthUser } from "@/entities/user";

type Mode = "login" | "register" | "verify" | "forgot" | "reset";

const COPY: Record<Mode, { title: string; subtitle: string; submit: string }> = {
  login: {
    title: "Вход в Phygital Core",
    subtitle: "Продолжите путь своей команды.",
    submit: "Войти",
  },
  register: {
    title: "Создать аккаунт",
    subtitle: "Присоединяйтесь к фиджитал-сообществу.",
    submit: "Зарегистрироваться",
  },
  verify: {
    title: "Подтвердите e-mail",
    subtitle: "Мы отправили код из 6 цифр на почту.",
    submit: "Подтвердить",
  },
  forgot: {
    title: "Восстановление пароля",
    subtitle: "Укажите e-mail — пришлём код для сброса.",
    submit: "Отправить код",
  },
  reset: {
    title: "Новый пароль",
    subtitle: "Введите код из письма и придумайте новый пароль.",
    submit: "Сохранить пароль",
  },
};

const EMAIL_PATTERN = /^\S+@\S+\.\S+$/;
const CODE_PATTERN = /^\d{6}$/;

export function AuthModal({
  initialMode,
  next,
  onClose,
}: {
  initialMode: "login" | "register" | "forgot";
  next?: string;
  onClose: () => void;
}) {
  const { user, login, register, verifyEmail, resendCode, forgotPassword, resetPassword } =
    useAuth();
  const [mode, setMode] = useState<Mode>(initialMode);
  const [email, setEmail] = useState(initialMode === "forgot" ? (user?.email ?? "") : "");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [visible, setVisible] = useState(false);
  const [cooldown, setCooldown] = useState(0);
  const requestLock = useRef(false);
  const { notify } = useApp();
  const router = useRouter();

  useEffect(() => {
    if (cooldown <= 0) return;
    const timer = setTimeout(() => setCooldown((value) => value - 1), 1000);
    return () => clearTimeout(timer);
  }, [cooldown]);

  const switchMode = (value: Mode) => {
    setError("");
    setVisible(false);
    setMode(value);
  };

  const finish = (current: AuthUser) => {
    notify("Вход выполнен");
    onClose();
    router.push(
      next && next.startsWith("/") ? next : current.role === "ADMIN" ? "/admin" : "/profile",
    );
  };

  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (requestLock.current) return;
    const data = new FormData(event.currentTarget);
    const formEmail = String(data.get("email") ?? email)
      .trim()
      .toLowerCase();
    const password = String(data.get("password") ?? "");
    const confirmation = String(data.get("confirmation") ?? "");
    const code = String(data.get("code") ?? "").trim();
    setError("");

    if (mode === "login" || mode === "register" || mode === "forgot") {
      if (!EMAIL_PATTERN.test(formEmail)) return setError("Введите корректный email");
    }
    if ((mode === "login" || mode === "register" || mode === "reset") && password.length < 8) {
      return setError("Пароль должен содержать не менее 8 символов");
    }
    if ((mode === "register" || mode === "reset") && password !== confirmation)
      return setError("Пароли не совпадают");
    if (mode === "register" && data.get("privacyAccepted") !== "on") {
      return setError("Подтвердите согласие с политикой конфиденциальности");
    }
    if ((mode === "verify" || mode === "reset") && !CODE_PATTERN.test(code)) {
      return setError("Код состоит из 6 цифр");
    }

    requestLock.current = true;
    setBusy(true);
    try {
      if (mode === "login") {
        finish(await login(formEmail, password, data.get("remember") === "on"));
      } else if (mode === "register") {
        const created = await register({
          firstName: String(data.get("firstName") ?? "").trim(),
          lastName: String(data.get("lastName") ?? "").trim(),
          email: formEmail,
          password,
        });
        if (!created.requiresVerification) {
          finish(created.user);
        } else {
          setEmail(created.user.email || formEmail);
          setMode("verify");
          setCooldown(created.verificationDelivery === "sent" ? 60 : 0);
          if (created.verificationDelivery === "sent") notify("Код отправлен на почту");
          else if (created.verificationDelivery === "failed")
            setError("Не удалось отправить письмо. Запросите новый код через минуту.");
        }
      } else if (mode === "verify") {
        finish(await verifyEmail(email || formEmail, code));
      } else if (mode === "forgot") {
        await forgotPassword(formEmail);
        setEmail(formEmail);
        setMode("reset");
        setCooldown(60);
        notify("Код отправлен на почту");
      } else {
        await resetPassword(email || formEmail, code, password);
        notify("Пароль изменён — войдите с новым паролем");
        switchMode("login");
      }
    } catch (reason) {
      const failure = reason as { code?: string; message?: string };
      if (mode === "login" && failure.code === "EMAIL_NOT_VERIFIED") {
        setEmail(formEmail);
        setMode("verify");
        setCooldown(60);
        setError("Подтвердите e-mail: введите код из письма");
      } else {
        setError(failure.message || "Не удалось выполнить действие");
      }
    } finally {
      requestLock.current = false;
      setBusy(false);
    }
  };

  const resend = async () => {
    if (requestLock.current || cooldown > 0 || !email) return;
    requestLock.current = true;
    setBusy(true);
    setError("");
    try {
      await resendCode(email, mode === "reset" ? "reset_password" : "verify_email");
      setCooldown(60);
      notify("Код отправлен повторно");
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "Не удалось отправить код");
    } finally {
      requestLock.current = false;
      setBusy(false);
    }
  };

  const copy = COPY[mode];
  const showPassword = mode === "login" || mode === "register" || mode === "reset";
  const showCode = mode === "verify" || mode === "reset";

  return (
    <Modal title={copy.title} subtitle={copy.subtitle} onClose={onClose} busy={busy}>
      <div className="auth-modal-view" key={mode}>
        <form onSubmit={submit} aria-busy={busy}>
          {mode === "register" && (
            <div className="form-split">
              <label>
                <span>
                  Имя <b className="required">*</b>
                </span>
                <input name="firstName" autoComplete="given-name" minLength={2} required />
              </label>
              <label>
                <span>
                  Фамилия <b className="required">*</b>
                </span>
                <input name="lastName" autoComplete="family-name" minLength={2} required />
              </label>
            </div>
          )}
          {mode !== "verify" && mode !== "reset" && (
            <label>
              <span>
                Email <b className="required">*</b>
              </span>
              <input
                name="email"
                type="email"
                autoComplete="email"
                placeholder="name@example.ru"
                value={email}
                disabled={busy}
                onChange={(event) => setEmail(event.target.value)}
                required
              />
            </label>
          )}
          {showCode && (
            <label>
              <span>
                Код из письма <b className="required">*</b>
              </span>
              <input
                name="code"
                inputMode="numeric"
                autoComplete="one-time-code"
                pattern="\d{6}"
                maxLength={6}
                placeholder="000000"
                required
              />
            </label>
          )}
          {showPassword && (
            <label>
              <span>
                {mode === "reset" ? "Новый пароль" : "Пароль"} <b className="required">*</b>
              </span>
              <span className="password-control">
                <input
                  name="password"
                  type={visible ? "text" : "password"}
                  autoComplete={mode === "login" ? "current-password" : "new-password"}
                  minLength={8}
                  required
                />
                <button
                  type="button"
                  onClick={() => setVisible((value) => !value)}
                  aria-label={visible ? "Скрыть пароль" : "Показать пароль"}
                >
                  {visible ? <EyeOff /> : <Eye />}
                </button>
              </span>
            </label>
          )}
          {(mode === "register" || mode === "reset") && (
            <label>
              <span>
                Подтвердите пароль <b className="required">*</b>
              </span>
              <input
                name="confirmation"
                type="password"
                autoComplete="new-password"
                minLength={8}
                required
              />
            </label>
          )}
          {mode === "login" && (
            <label className="auth-remember">
              <input name="remember" type="checkbox" /> <span>Запомнить меня</span>
            </label>
          )}
          {mode === "register" && (
            <label className="auth-remember auth-privacy">
              <input name="privacyAccepted" type="checkbox" required disabled={busy} />
              <span>
                Я согласен с{" "}
                <Link href="/privacy" target="_blank" rel="noopener noreferrer">
                  политикой конфиденциальности
                </Link>
              </span>
            </label>
          )}
          {(mode === "verify" || mode === "reset") && (
            <p className="auth-modal-hint">
              Письмо отправлено на <strong>{email}</strong>.{" "}
              <button type="button" onClick={resend} disabled={busy || cooldown > 0}>
                {cooldown > 0 ? `Отправить ещё раз через ${cooldown} с` : "Отправить код ещё раз"}
              </button>
            </p>
          )}
          {error && (
            <p className="form-error" role="alert">
              {error}
            </p>
          )}
          <Button variant="primary" className="auth-modal-submit" loading={busy} type="submit">
            {copy.submit}
            <ArrowRight />
          </Button>
        </form>
        <p className="auth-modal-switch">
          {mode === "login" && (
            <>
              <button type="button" disabled={busy} onClick={() => switchMode("forgot")}>
                Забыли пароль?
              </button>
              <span> · </span>
              Нет аккаунта?{" "}
              <button type="button" disabled={busy} onClick={() => switchMode("register")}>
                Зарегистрироваться
              </button>
            </>
          )}
          {mode === "register" && (
            <>
              Уже есть аккаунт?{" "}
              <button type="button" disabled={busy} onClick={() => switchMode("login")}>
                Войти
              </button>
            </>
          )}
          {mode === "verify" && (
            <button type="button" disabled={busy} onClick={() => switchMode("login")}>
              Вернуться ко входу
            </button>
          )}
          {(mode === "forgot" || mode === "reset") && (
            <button type="button" disabled={busy} onClick={() => switchMode("login")}>
              Вернуться ко входу
            </button>
          )}
        </p>
      </div>
    </Modal>
  );
}
