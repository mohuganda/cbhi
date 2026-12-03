import { getJSON } from "./client";

export type AuthUser = {
  user_id: number;
  user_uuid: string;
  username: string;
  roles: string[];
  first_name?: string;
  last_name?: string;
  // Active privilege codes, from login, refresh and /auth/me. Optional because
  // a session saved before the API returned them will not have it.
  privileges?: string[];
};

export type LoginResult = {
  access_token: string;
  token_type: string;
  expires_in: number;
  user: AuthUser;
};

export function login(identifier: string, password: string) {
  return getJSON<LoginResult>("/api/v1/auth/login", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ identifier, password }),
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
