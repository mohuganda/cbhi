import { clearAuthSession, getJSON } from "./client";

export type AuthUser = {
  user_id: number;
  user_uuid: string;
  username: string;
  roles: string[];
  /** What the user may do, from their roles; the API checks the same privileges on every request. */
  privileges?: string[];
  first_name?: string;
  last_name?: string;
};

export type LoginResult = {
  access_token: string;
  token_type: string;
  expires_in: number;
  user: AuthUser;
};

/** The other device's session, returned with a 409 when the account is already signed in. */
export type ActiveSession = { device: string; signed_in_at: string; last_active_at: string };

export function login(identifier: string, password: string, replaceSession = false) {
  return getJSON<LoginResult>("/api/v1/auth/login", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ identifier, password, ...(replaceSession ? { replace_session: true } : {}) }),
  });
}

export function getCurrentUser() {
  return getJSON<AuthUser>("/api/v1/auth/me");
}

export function changePassword(currentPassword: string, newPassword: string) {
  return getJSON<{ message: string }>("/api/v1/auth/password", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ current_password: currentPassword, new_password: newPassword }),
  });
}

// Ends the session on the server as well. keepalive lets the request finish while the page navigates away.
export async function logout() {
  const token = localStorage.getItem("cbhi_access_token") ?? sessionStorage.getItem("cbhi_access_token");
  clearAuthSession();
  if (!token) return;
  await fetch("/api/v1/auth/logout", { method: "POST", keepalive: true, headers: { Authorization: `Bearer ${token}` } }).catch(() => undefined);
}
