"use client";

import { FormEvent, useEffect, useState } from "react";

import { authenticate, AuthMode, getAvatar, getProfile, logout, refreshSession } from "../lib/auth-api";
import { DashboardLayout } from "./DashboardLayout";

type FormValues = {
  identity: string;
  email: string;
  username: string;
  password: string;
};

const emptyValues: FormValues = { identity: "", email: "", username: "", password: "" };
const defaultProfile = { name: "Пользователь", email: "Email недоступен", avatarURL: undefined as string | undefined };

export function AuthForm() {
  const [mode, setMode] = useState<AuthMode>("login");
  const [values, setValues] = useState<FormValues>(emptyValues);
  const [isSubmitting, setIsSubmitting] = useState(false);
  const [message, setMessage] = useState<string | null>(null);
  const [isAuthenticated, setIsAuthenticated] = useState(false);
  const [profile, setProfile] = useState(defaultProfile);

  async function loadProfile() {
    const currentProfile = await getProfile();
    const avatarURL = currentProfile.avatar_url ? URL.createObjectURL(await getAvatar()) : undefined;
    setProfile({ name: currentProfile.username, email: currentProfile.email, avatarURL });
  }

  useEffect(() => {
    async function restoreSession() {
      try {
        await refreshSession();
        await loadProfile();
        setIsAuthenticated(true);
        setMessage("Сессия восстановлена через защищённую cookie.");
      } catch {
        // A missing or expired refresh cookie is expected for a new visitor.
      }
    }

    void restoreSession();
  }, []);

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setIsSubmitting(true);
    setMessage(null);

    try {
      await authenticate(mode, values);
      await loadProfile();
      setIsAuthenticated(true);
      setMessage(mode === "register" ? "Аккаунт создан. Сессия защищена HttpOnly cookie." : "Вход выполнен. Сессия защищена HttpOnly cookie.");
      setValues(emptyValues);
    } catch (error) {
      setIsAuthenticated(false);
      setMessage(error instanceof Error ? error.message : "Не удалось выполнить запрос. Повторите попытку.");
    } finally {
      setIsSubmitting(false);
    }
  }

  function switchMode(nextMode: AuthMode) {
    setMode(nextMode);
    setMessage(null);
    setValues(emptyValues);
  }

  function updateValue(name: keyof FormValues, value: string) {
    setValues((currentValues) => ({ ...currentValues, [name]: value }));
    setMessage(null);
  }

  async function handleLogout() {
    await logout();
    setIsAuthenticated(false);
    setMessage(null);
    setMode("login");
    setValues(emptyValues);
  }

  if (isAuthenticated) {
    return <DashboardLayout onLogout={handleLogout} user={profile} />;
  }

  return (
    <main>
      <section className="auth-card" aria-labelledby="auth-heading">
        <div className="auth-card__intro">
        <p className="eyebrow">Uptime Up</p>
        <h1 id="auth-heading">Войдите в аккаунт</h1>
        <p>Создайте аккаунт или войдите, чтобы управлять проверками доступности.</p>
      </div>

        <div className="auth-tabs" role="tablist" aria-label="Действие с аккаунтом">
        <button className={mode === "login" ? "is-active" : ""} type="button" role="tab" aria-selected={mode === "login"} onClick={() => switchMode("login")}>
          Вход
        </button>
        <button className={mode === "register" ? "is-active" : ""} type="button" role="tab" aria-selected={mode === "register"} onClick={() => switchMode("register")}>
          Регистрация
        </button>
        </div>

        <form className="auth-form" onSubmit={handleSubmit}>
        {mode === "login" ? (
          <label>
            Email или имя пользователя
            <input
              autoComplete="username"
              value={values.identity}
              onChange={(event) => updateValue("identity", event.target.value)}
              required
            />
          </label>
        ) : (
          <>
            <label>
              Email
              <input
                autoComplete="email"
                type="email"
                value={values.email}
                onChange={(event) => updateValue("email", event.target.value)}
                required
              />
            </label>

            <label>
              Имя пользователя
              <input
                autoComplete="username"
                minLength={3}
                maxLength={32}
                pattern="[a-zA-Z0-9_.-]+"
                value={values.username}
                onChange={(event) => updateValue("username", event.target.value)}
                required
              />
            </label>
          </>
        )}

        <label>
          Пароль
          <input
            autoComplete={mode === "register" ? "new-password" : "current-password"}
            minLength={8}
            type="password"
            value={values.password}
            onChange={(event) => updateValue("password", event.target.value)}
            required
          />
        </label>

        <button className="submit-button" type="submit" disabled={isSubmitting}>
          {isSubmitting ? "Отправляем…" : mode === "register" ? "Создать аккаунт" : "Войти"}
        </button>
        </form>

        {message && <p className="message message--error" role="status">{message}</p>}
        <p className="security-note">Refresh-токен хранится только в защищённой HttpOnly cookie. Приложение не записывает токены в браузерное хранилище.</p>
      </section>
    </main>
  );
}
