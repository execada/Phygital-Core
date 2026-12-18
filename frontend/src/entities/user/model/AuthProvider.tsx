"use client";

import { createContext, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import { authService } from "../api/authService";
import {
  type AuthUser,
  type ProfilePatch,
  type RegisterPayload,
  type RegistrationResult,
} from "./auth-types";
interface AuthContextValue {
  user: AuthUser | null;
  status: "loading" | "authenticated" | "guest";
  login(email: string, password: string, remember?: boolean): Promise<AuthUser>;
  register(payload: RegisterPayload): Promise<RegistrationResult>;
  verifyEmail(email: string, code: string): Promise<AuthUser>;
  resendCode(email: string, purpose: "verify_email" | "reset_password"): Promise<void>;
  forgotPassword(email: string): Promise<void>;
  resetPassword(email: string, code: string, newPassword: string): Promise<void>;
  logout(): Promise<void>;
  updateProfile(patch: ProfilePatch): Promise<AuthUser>;
  requestEmailChange(newEmail: string, currentPassword: string): Promise<void>;
  confirmEmailChange(newEmail: string, code: string): Promise<void>;
  changePassword(currentPassword: string, nextPassword: string): Promise<void>;
}

const AuthContext = createContext<AuthContextValue | null>(null);

export function AuthProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<AuthUser | null>(null);
  const [status, setStatus] = useState<AuthContextValue["status"]>("loading");

  useEffect(() => {
    // Restore only the public user: demo account credentials stay in the service.
    let active = true;
    void authService
      .getCurrentUser()
      .then((current) => {
        if (!active) return;
        setUser(current);
        setStatus(current ? "authenticated" : "guest");
      })
      .catch(() => {
        if (active) {
          setUser(null);
          setStatus("guest");
        }
      });
    return () => {
      active = false;
    };
  }, []);

  const value = useMemo<AuthContextValue>(
    () => ({
      user,
      status,
      async login(email, password, remember) {
        const current = await authService.login(email, password, remember);
        setUser(current);
        setStatus("authenticated");
        return current;
      },
      async register(payload) {
        const result = await authService.register(payload);
        if (!result.requiresVerification) {
          setUser(result.user);
          setStatus("authenticated");
        }
        return result;
      },
      async verifyEmail(email, code) {
        const current = await authService.verifyEmail(email, code);
        setUser(current);
        setStatus("authenticated");
        return current;
      },
      resendCode(email, purpose) {
        return authService.resendCode(email, purpose);
      },
      forgotPassword(email) {
        return authService.forgotPassword(email);
      },
      async resetPassword(email, code, newPassword) {
        await authService.resetPassword(email, code, newPassword);
        // Resetting this account's password revokes its tokens on the server.
        if (user?.email.toLowerCase() === email.trim().toLowerCase()) {
          authService.clearSession();
          setUser(null);
          setStatus("guest");
        }
      },
      async logout() {
        await authService.logout();
        setUser(null);
        setStatus("guest");
      },
      async updateProfile(patch) {
        if (!user) throw new Error("Требуется авторизация");
        const updated = await authService.updateProfile(user.id, patch);
        setUser(updated);
        return updated;
      },
      requestEmailChange(newEmail, currentPassword) {
        return authService.requestEmailChange(newEmail, currentPassword);
      },
      async confirmEmailChange(newEmail, code) {
        setUser(await authService.confirmEmailChange(newEmail, code));
      },
      async changePassword(currentPassword, nextPassword) {
        if (!user) throw new Error("Требуется авторизация");
        await authService.changePassword(user.id, currentPassword, nextPassword);
      },
    }),
    [status, user],
  );

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth() {
  const value = useContext(AuthContext);
  if (!value) throw new Error("useAuth requires AuthProvider");
  return value;
}
