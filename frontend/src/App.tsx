import { useEffect, useState } from "react";
import { LoginPage } from "./pages/LoginPage";
import { AdminUsersPage } from "./pages/AdminUsersPage";
import type { AuthUser } from "./api/auth";
import { getCurrentUser, logout as endSession } from "./api/auth";
import { AccountPasswordModal } from "./components/admin/AccountPasswordModal";
import { clearAuthSession, pendingSessionRenewal, renewSessionOnActivity, tokenExpiresAt } from "./api/client";

function storedUser(): AuthUser | null {
  const value = localStorage.getItem("cbhi_user") ?? sessionStorage.getItem("cbhi_user");
  if (!value) return null;
  try { return JSON.parse(value) as AuthUser; } catch { return null; }
}

export function App() {
  const [path, setPath] = useState(window.location.pathname);
  const [currentUser, setCurrentUser] = useState<AuthUser | null>(storedUser);

  useEffect(() => {
    const updatePath = () => setPath(window.location.pathname);
    window.addEventListener("popstate", updatePath);
    return () => window.removeEventListener("popstate", updatePath);
  }, []);

  useEffect(() => {
    const token = localStorage.getItem("cbhi_access_token") ?? sessionStorage.getItem("cbhi_access_token");
    if (!currentUser && token) {
      getCurrentUser().then((user) => {
        setCurrentUser(user);
        const storage = localStorage.getItem("cbhi_access_token") ? localStorage : sessionStorage;
        storage.setItem("cbhi_user", JSON.stringify(user));
      }).catch(() => {
        localStorage.removeItem("cbhi_access_token"); sessionStorage.removeItem("cbhi_access_token");
      });
    }
  }, [currentUser]);

  useEffect(() => {
    if (!currentUser) return;
    const logout = () => { clearAuthSession(); setCurrentUser(null); window.history.replaceState({}, "", "/"); setPath("/"); };
    let timer: number | undefined;
    let cancelled = false;
    // Re-read the stored expiry each time the timer fires: activity renewals
    // (in this tab or another tab sharing localStorage) move it forward.
    const schedule = () => {
      if (cancelled) return;
      const expiresAt = tokenExpiresAt();
      if (!expiresAt) return;
      const remaining = expiresAt - Date.now();
      if (remaining > 0) { timer = window.setTimeout(schedule, remaining); return; }
      const pending = pendingSessionRenewal();
      if (pending) { void pending.then(schedule); return; }
      logout();
    };
    schedule();
    const events = ["pointerdown", "keydown", "scroll", "touchstart"] as const;
    for (const event of events) window.addEventListener(event, renewSessionOnActivity, { capture: true, passive: true });
    return () => {
      cancelled = true;
      window.clearTimeout(timer);
      for (const event of events) window.removeEventListener(event, renewSessionOnActivity, { capture: true });
    };
  }, [currentUser]);

  function handleLogin(user: AuthUser) {
    setCurrentUser(user);
    window.history.pushState({}, "", "/dashboard");
    setPath("/dashboard");
  }

  if (currentUser?.must_change_password) {
    const logout = () => { void endSession().finally(() => { setCurrentUser(null); window.history.replaceState({}, "", "/"); setPath("/"); }); };
    const changed = () => {
      const user = { ...currentUser, must_change_password: false };
      const storage = localStorage.getItem("cbhi_access_token") ? localStorage : sessionStorage;
      storage.setItem("cbhi_user", JSON.stringify(user));
      setCurrentUser(user);
    };
    return <AccountPasswordModal required onClose={logout} onChanged={changed} />;
  }
  if (path === "/dashboard" && currentUser) return <AdminUsersPage currentUser={currentUser} />;
  if (path === "/administrative-costs" && currentUser) return <AdminUsersPage currentUser={currentUser} initialSection="Administrative costs" />;
  const memberMatch = path.match(/^\/members\/([^/]+)$/);
  if (memberMatch && currentUser) return <AdminUsersPage currentUser={currentUser} initialSection="Members" initialMemberNumber={decodeURIComponent(memberMatch[1])} />;
  if ((path === "/groups" || path === "/dashboard/groups/new") && currentUser) return <AdminUsersPage currentUser={currentUser} initialSection="Groups" />;
  return <LoginPage onLogin={handleLogin} />;
}
