"use client";

import { useState } from "react";
import Link from "next/link";

type DashboardLayoutProps = {
  onLogout: () => Promise<void>;
  user: { name: string; email: string; avatarURL?: string };
};

export function DashboardLayout({ onLogout, user }: DashboardLayoutProps) {
  const [isProfileMenuOpen, setIsProfileMenuOpen] = useState(false);
  const [isLoggingOut, setIsLoggingOut] = useState(false);
  const [logoutError, setLogoutError] = useState<string | null>(null);
  const avatarLabel = user.name.trim().slice(0, 1).toUpperCase() || "П";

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

    </main>
  );
}
