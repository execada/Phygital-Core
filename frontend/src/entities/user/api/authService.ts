import { getToken, setToken, removeToken } from "@/shared/session";
import type {
  AuthUser,
  RegisterPayload,
  ProfilePatch,
  RegistrationResult,
} from "../model/auth-types";

import { API_BASE_URL } from "@/shared/config";

const BASE_URL = API_BASE_URL;

/** Ошибка API с кодом из тела ответа (`EMAIL_NOT_VERIFIED`, `VALIDATION_ERROR`, ...). */
export interface AuthError extends Error {
  code?: string;
  fields?: Record<string, string>;
  status?: number;
}

async function fail(response: Response, fallback: string): Promise<never> {
  const text = await response.text().catch(() => "");
  let body: { message?: string; code?: string; fields?: Record<string, string> } | null = null;
  try {
    body = text ? JSON.parse(text) : null;
  } catch {
    body = null;
  }
  const error = new Error(body?.message || `${fallback} (${response.status})`) as AuthError;
  error.code = body?.code;
  error.fields = body?.fields;
  error.status = response.status;
  throw error;
}

const jsonHeaders = (withAuth = false): Record<string, string> => ({
  "Content-Type": "application/json",
  ...(withAuth ? { Authorization: `Bearer ${getToken()}` } : {}),
});

export const authService = {
  async login(email: string, password: string, remember = false): Promise<AuthUser> {
    const response = await fetch(`${BASE_URL}/auth/login`, {
      method: "POST",
      headers: jsonHeaders(),
      body: JSON.stringify({ email, password }),
    });
    if (!response.ok) await fail(response, "Неверный email или пароль");

    const data = (await response.json()) as { token: string; user: AuthUser };
    setToken(data.token, remember);
    return data.user;
  },

  async register(payload: RegisterPayload): Promise<RegistrationResult> {
    const response = await fetch(`${BASE_URL}/auth/register`, {
      method: "POST",
      headers: jsonHeaders(),
      body: JSON.stringify(payload),
    });
    if (!response.ok) await fail(response, "Ошибка регистрации");

    const data = (await response.json()) as RegistrationResult & { token?: string };
    const requiresVerification = data.requiresVerification || !data.token;
    if (!requiresVerification && data.token) setToken(data.token, false);
    return {
      user: data.user,
      requiresVerification,
      verificationDelivery: data.verificationDelivery,
    };
  },

  async verifyEmail(email: string, code: string): Promise<AuthUser> {
    const response = await fetch(`${BASE_URL}/auth/verify-email`, {
      method: "POST",
      headers: jsonHeaders(),
      body: JSON.stringify({ email, code }),
    });
    if (!response.ok) await fail(response, "Неверный или просроченный код");

    const data = (await response.json()) as { token: string; user: AuthUser };
    setToken(data.token, false);
    return data.user;
  },

  async resendCode(email: string, purpose: "verify_email" | "reset_password"): Promise<void> {
    const response = await fetch(`${BASE_URL}/auth/resend-code`, {
      method: "POST",
      headers: jsonHeaders(),
      body: JSON.stringify({ email, purpose }),
    });
    if (!response.ok) await fail(response, "Не удалось отправить код");
  },

  async forgotPassword(email: string): Promise<void> {
    const response = await fetch(`${BASE_URL}/auth/forgot-password`, {
      method: "POST",
      headers: jsonHeaders(),
      body: JSON.stringify({ email }),
    });
    if (!response.ok) await fail(response, "Не удалось отправить код");
  },

  async resetPassword(email: string, code: string, newPassword: string): Promise<void> {
    const response = await fetch(`${BASE_URL}/auth/reset-password`, {
      method: "POST",
      headers: jsonHeaders(),
      body: JSON.stringify({ email, code, newPassword }),
    });
    if (!response.ok) await fail(response, "Не удалось сменить пароль");
  },

  clearSession(): void {
    removeToken();
  },

  async getCurrentUser(): Promise<AuthUser | null> {
    const token = getToken();
    if (!token) return null;

    const response = await fetch(`${BASE_URL}/auth/me`, { headers: jsonHeaders(true) });
    if (!response.ok) {
      if (response.status === 401 || response.status === 403) removeToken();
      return null;
    }
    return (await response.json()) as AuthUser;
  },

  async logout(): Promise<void> {
    const token = getToken();
    if (token) {
      // Отзываем все сессии пользователя на сервере; сбой сети не мешает выйти локально.
      await fetch(`${BASE_URL}/auth/logout`, {
        method: "POST",
        headers: jsonHeaders(true),
      }).catch(() => undefined);
    }
    removeToken();
  },

  // Заглушки для админских методов: реальная логика в userActions.ts.
  async adminCreateAccount(_payload: RegisterPayload): Promise<AuthUser> {
    throw new Error("Используйте панель администратора");
  },
  async adminUpdateAccount(_userId: string, _patch: Partial<AuthUser>): Promise<AuthUser> {
    throw new Error("Используйте панель администратора");
  },
  async adminResetPassword(_user: AuthUser): Promise<void> {
    throw new Error("Используйте панель администратора");
  },
  async adminDeleteAccount(_userId: string): Promise<void> {
    throw new Error("Используйте панель администратора");
  },

  async updateProfile(_userId: string, patch: ProfilePatch): Promise<AuthUser> {
    const response = await fetch(`${BASE_URL}/auth/me`, {
      method: "PATCH",
      headers: jsonHeaders(true),
      body: JSON.stringify(patch),
    });
    if (!response.ok) await fail(response, "Ошибка сохранения профиля");
    return (await response.json()) as AuthUser;
  },

  async requestEmailChange(newEmail: string, currentPassword: string): Promise<void> {
    const response = await fetch(`${BASE_URL}/auth/change-email/request`, {
      method: "POST",
      headers: jsonHeaders(true),
      body: JSON.stringify({ newEmail, currentPassword }),
    });
    if (!response.ok) await fail(response, "Не удалось отправить код");
  },

  async confirmEmailChange(newEmail: string, code: string): Promise<AuthUser> {
    const response = await fetch(`${BASE_URL}/auth/change-email/confirm`, {
      method: "POST",
      headers: jsonHeaders(true),
      body: JSON.stringify({ newEmail, code }),
    });
    if (!response.ok) await fail(response, "Не удалось изменить почту");
    const data = (await response.json()) as { token: string; user: AuthUser };
    setToken(data.token);
    return data.user;
  },

  async changePassword(
    _userId: string,
    currentPassword: string,
    nextPassword: string,
  ): Promise<void> {
    const response = await fetch(`${BASE_URL}/auth/change-password`, {
      method: "POST",
      headers: jsonHeaders(true),
      body: JSON.stringify({ currentPassword, newPassword: nextPassword }),
    });
    if (!response.ok) await fail(response, "Ошибка смены пароля");

    // Смена пароля отзывает старые сессии, сервер возвращает новый токен.
    const data = (await response.json().catch(() => null)) as { token?: string } | null;
    if (data?.token) setToken(data.token);
  },
};
