"use client";

import { FormEvent, useEffect, useState } from "react";
import Link from "next/link";

import { createMonitor, getMonitors, Monitor } from "../lib/auth-api";

type DashboardLayoutProps = {
  onLogout: () => Promise<void>;
  user: { name: string; email: string; avatarURL?: string };
};

export function DashboardLayout({ onLogout, user }: DashboardLayoutProps) {
  const [isProfileMenuOpen, setIsProfileMenuOpen] = useState(false);
  const [isLoggingOut, setIsLoggingOut] = useState(false);
  const [logoutError, setLogoutError] = useState<string | null>(null);
  const [monitors, setMonitors] = useState<Monitor[]>([]);
  const [isFormOpen, setIsFormOpen] = useState(false);
  const [url, setURL] = useState("");
  const [intervalValue, setIntervalValue] = useState(5);
  const [intervalUnit, setIntervalUnit] = useState<Monitor["interval_unit"]>("seconds");
  const [isCreating, setIsCreating] = useState(false);
  const [monitorError, setMonitorError] = useState<string | null>(null);
  const avatarLabel = user.name.trim().slice(0, 1).toUpperCase() || "П";

  useEffect(() => {
    void getMonitors().then(setMonitors).catch((error) => setMonitorError(error instanceof Error ? error.message : "Не удалось загрузить точки мониторинга."));
  }, []);

  async function handleCreateMonitor(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setIsCreating(true);
    setMonitorError(null);
    try {
      const monitor = await createMonitor(url, intervalValue, intervalUnit);
      setMonitors((current) => [...current, monitor]);
      setURL("");
      setIsFormOpen(false);
    } catch (error) {
      setMonitorError(error instanceof Error ? error.message : "Не удалось создать точку мониторинга.");
    } finally {
      setIsCreating(false);
    }
  }

  function intervalLabel(monitor: Monitor) {
    const unitName = monitor.interval_unit === "seconds" ? ["секунду", "секунды", "секунд"] : monitor.interval_unit === "minutes" ? ["минуту", "минуты", "минут"] : ["час", "часа", "часов"];
    const remainder = monitor.interval_value % 100;
    const unit = remainder >= 11 && remainder <= 14 ? unitName[2] : monitor.interval_value % 10 === 1 ? unitName[0] : monitor.interval_value % 10 >= 2 && monitor.interval_value % 10 <= 4 ? unitName[1] : unitName[2];
    return `Каждые ${monitor.interval_value} ${unit}`;
  }

  async function handleLogout() {
    setIsLoggingOut(true);
    setLogoutError(null);
    try {
      await onLogout();
    } catch (error) {
      setLogoutError(error instanceof Error ? error.message : "Не удалось завершить сессию. Повторите попытку.");
    } finally {
      setIsLoggingOut(false);
    }
  }

  return (
    <main className="dashboard">
      <header className="dashboard__header">
        <p className="dashboard__brand">Uptime Up</p>
        <div className="dashboard__actions">
          <div className="profile-menu">
          <button
            aria-expanded={isProfileMenuOpen}
            aria-haspopup="menu"
            className="profile-menu__trigger"
            onClick={() => setIsProfileMenuOpen((isOpen) => !isOpen)}
            type="button"
          >
            {user.avatarURL ? (
              // eslint-disable-next-line @next/next/no-img-element
              <img className="profile-menu__avatar profile-menu__avatar-image" src={user.avatarURL} alt="" />
            ) : <span aria-hidden="true" className="profile-menu__avatar">{avatarLabel}</span>}
            <span>{user.name}</span>
          </button>
          {isProfileMenuOpen && (
            <div className="profile-menu__panel" role="menu">
              <div className="profile-menu__details">
                <div>
                  <p className="profile-menu__name">{user.name}</p>
                  <p className="profile-menu__email">{user.email}</p>
                </div>
              </div>
              <Link className="profile-menu__edit" href="/profile" onClick={() => setIsProfileMenuOpen(false)} role="menuitem">Редактировать профиль</Link>
              {logoutError && <p className="profile-menu__error" role="alert">{logoutError}</p>}
            </div>
          )}
          </div>
          <button className="toolbar-logout" disabled={isLoggingOut} onClick={() => void handleLogout()} type="button">
            {isLoggingOut ? "Выходим…" : "Выйти"}
          </button>
        </div>
      </header>

      <section className="dashboard__content" aria-labelledby="monitors-heading">
        <div className="dashboard__title-row">
          <div>
            <p className="eyebrow">Мониторинг</p>
            <h1 id="monitors-heading">Ваши сайты</h1>
          </div>
          <button className="submit-button dashboard__add" onClick={() => { setMonitorError(null); setIsFormOpen(true); }} type="button">Добавить сайт</button>
        </div>
        {isFormOpen && (
          <form className="monitor-form" onSubmit={handleCreateMonitor}>
            <label>URL сайта<input type="url" placeholder="https://example.com" value={url} onChange={(event) => setURL(event.target.value)} required /></label>
            <label>Частота опроса<div className="monitor-form__interval"><input max={intervalUnit === "seconds" ? 86400 : intervalUnit === "minutes" ? 1440 : 24} min={intervalUnit === "seconds" ? 5 : 1} type="number" value={intervalValue} onChange={(event) => setIntervalValue(Number(event.target.value))} required /><select value={intervalUnit} onChange={(event) => setIntervalUnit(event.target.value as Monitor["interval_unit"])}><option value="seconds">секунд</option><option value="minutes">минут</option><option value="hours">часов</option></select></div></label>
            <div className="monitor-form__actions"><button className="submit-button" disabled={isCreating} type="submit">{isCreating ? "Создаём…" : "Создать"}</button><button className="toolbar-logout" onClick={() => setIsFormOpen(false)} type="button">Отмена</button></div>
          </form>
        )}
        {monitorError && <p className="message message--error" role="alert">{monitorError}</p>}
        {monitors.length === 0 ? <p className="dashboard__empty">Добавьте первый сайт, чтобы начать мониторинг.</p> : <div className="monitor-list">{monitors.map((monitor) => <article className="monitor-card" key={monitor.id}><div><h2>{monitor.url}</h2><p>{intervalLabel(monitor)}</p></div><span className="monitor-card__status">Ожидает проверки</span></article>)}</div>}
      </section>

    </main>
  );
}
