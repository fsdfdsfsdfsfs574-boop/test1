"use client";

import { ChangeEvent, FormEvent, useEffect, useState } from "react";
import Link from "next/link";
import { getAvatar, getProfile, uploadAvatar, updateProfile } from "../lib/auth-api";

export function ProfilePage() {
  const [email, setEmail] = useState("");
  const [username, setUsername] = useState("");
  const [message, setMessage] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [avatarURL, setAvatarURL] = useState<string | null>(null);
  const [avatarError, setAvatarError] = useState<string | null>(null);
  const [uploading, setUploading] = useState(false);

  function displayAuthError(reason: unknown, fallback: string) {
    const message = reason instanceof Error ? reason.message : fallback;
    return message === "invalid credentials or token" ? "Сессия истекла. Вернитесь на главную и войдите снова." : message;
  }

  useEffect(() => {
    void (async () => {
      try {
        const profile = await getProfile();
        setEmail(profile.email);
        setUsername(profile.username);
        if (profile.avatar_url) {
          const blob = await getAvatar();
          setAvatarURL(URL.createObjectURL(blob));
        }
      } catch (reason) {
        setError(displayAuthError(reason, "Не удалось загрузить профиль."));
      }
    })();
  }, []);

  useEffect(() => () => { if (avatarURL) URL.revokeObjectURL(avatarURL); }, [avatarURL]);

  async function handleAvatarChange(event: ChangeEvent<HTMLInputElement>) {
    const file = event.target.files?.[0];
    if (!file) return;
    setUploading(true); setAvatarError(null); setMessage(null);
    try {
      const profile = await uploadAvatar(file);
      const blob = await getAvatar();
      setAvatarURL((current) => { if (current) URL.revokeObjectURL(current); return URL.createObjectURL(blob); });
      setMessage(profile.avatar_url ? "Аватар обновлён." : "Аватар сохранён.");
    } catch (reason) {
      setAvatarError(reason instanceof Error ? reason.message : "Не удалось загрузить аватар.");
    } finally { setUploading(false); event.target.value = ""; }
  }

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); setSaving(true); setMessage(null); setError(null);
    try { const profile = await updateProfile(username); setUsername(profile.username); setMessage("Профиль сохранён."); }
    catch (reason) {
      setError(displayAuthError(reason, "Не удалось сохранить профиль."));
    }
    finally { setSaving(false); }
  }

  return <main><section className="profile-card" aria-labelledby="profile-heading">
    <Link className="profile-card__back" href="/">← На главную</Link>
    <p className="eyebrow">Uptime Up</p><h1 id="profile-heading">Профиль</h1>
    <p className="profile-card__intro">Просмотрите данные аккаунта и измените имя пользователя.</p>
    <div className="avatar-editor">
      {avatarURL ? (
        // eslint-disable-next-line @next/next/no-img-element
        <img className="avatar-editor__image" src={avatarURL} alt="Ваш аватар" />
      ) : <span className="avatar-editor__placeholder" aria-hidden="true">{username.slice(0, 1).toUpperCase() || "П"}</span>}
      <label className="avatar-editor__label">Аватар
        <input accept="image/jpeg,image/png,image/gif" disabled={uploading} onChange={handleAvatarChange} type="file" />
        <small>JPEG, PNG или GIF, до 5 МБ.</small>
      </label>
    </div>
    {avatarError && <p className="message message--error" role="alert">{avatarError}</p>}
    <form className="auth-form" onSubmit={handleSubmit}>
      <label>Email<input value={email} readOnly /></label>
      <label>Имя пользователя<input autoComplete="name" minLength={2} maxLength={64} value={username} onChange={(event) => setUsername(event.target.value)} required /></label>
      <button className="submit-button" disabled={saving || !username} type="submit">{saving ? "Сохраняем…" : "Сохранить"}</button>
    </form>
    {message && <p className="message message--success" role="status">{message}</p>}
    {error && <p className="message message--error" role="alert">{error}</p>}
  </section></main>;
}
