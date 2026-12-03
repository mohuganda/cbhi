let redirectingToLogin = false;

/** An API error response; `fields` maps request field names to messages when the API names them. */
export class ApiError extends Error {
  constructor(message: string, readonly status: number, readonly fields?: Record<string, string>) {
    super(message);
    this.name = "ApiError";
  }
}

export const apiErrorFields = (cause: unknown) => (cause instanceof ApiError ? cause.fields : undefined);

export function clearAuthSession() {
  for (const storage of [localStorage, sessionStorage]) {
    storage.removeItem("cbhi_access_token");
    storage.removeItem("cbhi_user");
    storage.removeItem("cbhi_token_expires_at");
  }
}

// Sessions use short-lived access tokens. While the user is active the token is
// renewed (at most once per interval), so the session only ends after a full
// token lifetime without any user activity.
const RENEWAL_INTERVAL_MS = 60_000;
let lastRenewalAt = 0;
let renewal: Promise<void> | null = null;

function tokenStorage(): Storage | null {
  if (localStorage.getItem("cbhi_access_token")) return localStorage;
  if (sessionStorage.getItem("cbhi_access_token")) return sessionStorage;
  return null;
}

export function tokenExpiresAt(): number {
  const value = Number(tokenStorage()?.getItem("cbhi_token_expires_at"));
  return Number.isFinite(value) && value > 0 ? value : 0;
}

export function pendingSessionRenewal(): Promise<void> | null {
  return renewal;
}

export function renewSessionOnActivity(): void {
  const storage = tokenStorage();
  const token = storage?.getItem("cbhi_access_token");
  const now = Date.now();
  if (!storage || !token || renewal || now - lastRenewalAt < RENEWAL_INTERVAL_MS) return;
  const expiresAt = tokenExpiresAt();
  if (expiresAt && expiresAt <= now) return;
  lastRenewalAt = now;
  renewal = fetch("/api/v1/auth/refresh", {
    method: "POST",
    headers: { Accept: "application/json", Authorization: `Bearer ${token}` },
  }).then(async (response) => {
    if (response.status === 401) { returnToLogin(); return; }
    if (!response.ok) return;
    const result = await response.json() as { access_token: string; expires_in: number; user: unknown };
    // Ignore the result if the user signed out or signed in again meanwhile.
    if (storage.getItem("cbhi_access_token") !== token) return;
    storage.setItem("cbhi_access_token", result.access_token);
    storage.setItem("cbhi_token_expires_at", String(Date.now() + result.expires_in * 1000));
    storage.setItem("cbhi_user", JSON.stringify(result.user));
  }).catch(() => undefined).finally(() => { renewal = null; });
}

function returnToLogin() {
  if (redirectingToLogin) return;
  redirectingToLogin = true;
  clearAuthSession();
  window.location.replace("/");
}

const IDEMPOTENCY_KEY_HEADER = "Idempotency-Key";
const UNSAFE_METHODS = new Set(["POST", "PUT", "PATCH", "DELETE"]);
const MAX_ATTEMPTS = 3;
// Statuses after which a request sent with an Idempotency-Key is safe to resend:
// the server either did not run it, or will replay the original response.
const RETRYABLE_STATUSES = new Set([409, 502, 503, 504]);

// crypto.randomUUID is only available on HTTPS and localhost, so fall back to
// getRandomValues when the app is served over plain HTTP.
export function newIdempotencyKey(): string {
  if (typeof crypto.randomUUID === "function") return crypto.randomUUID();
  const bytes = crypto.getRandomValues(new Uint8Array(16));
  bytes[6] = (bytes[6] & 0x0f) | 0x40;
  bytes[8] = (bytes[8] & 0x3f) | 0x80;
  const hex = Array.from(bytes, (byte) => byte.toString(16).padStart(2, "0")).join("");
  return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}`;
}

function retryDelay(response: Response | null, attempt: number): number {
  const seconds = Number(response?.headers.get("Retry-After"));
  if (Number.isFinite(seconds) && seconds > 0) return Math.min(seconds, 5) * 1000;
  return 300 * 2 ** (attempt - 1);
}

// Sends the request, resending it with the same Idempotency-Key after a
// network failure or a retryable status so that it runs at most once.
async function sendWithRetries(path: string, init: RequestInit, headers: Headers): Promise<Response> {
  const idempotent = headers.has(IDEMPOTENCY_KEY_HEADER);
  for (let attempt = 1; ; attempt++) {
    let response: Response | null = null;
    try {
      response = await fetch(path, { ...init, headers });
    } catch (error) {
      if (!idempotent || attempt >= MAX_ATTEMPTS || init.signal?.aborted) throw error;
    }
    if (response && (!idempotent || attempt >= MAX_ATTEMPTS || !RETRYABLE_STATUSES.has(response.status))) return response;
    // A 409 is only retried when the server says the first attempt is still running.
    if (response?.status === 409 && !response.headers.has("Retry-After")) return response;
    await new Promise((resolve) => setTimeout(resolve, retryDelay(response, attempt)));
  }
}

export async function requestJSON<T>(path: string, init?: RequestInit): Promise<{ data: T; status: number }> {
  const accessToken = localStorage.getItem("cbhi_access_token") ?? sessionStorage.getItem("cbhi_access_token");
  const headers = new Headers({ Accept: "application/json" });
  if (accessToken) headers.set("Authorization", `Bearer ${accessToken}`);
  new Headers(init?.headers).forEach((value, name) => headers.set(name, value));
  const method = (init?.method ?? "GET").toUpperCase();
  if (UNSAFE_METHODS.has(method) && accessToken && !headers.has(IDEMPOTENCY_KEY_HEADER)) {
    headers.set(IDEMPOTENCY_KEY_HEADER, newIdempotencyKey());
  }
  const response = await sendWithRetries(path, init ?? {}, headers);

  if (response.status === 401 && accessToken && path !== "/api/v1/auth/login") {
    returnToLogin();
    throw new Error("Your session has expired. Please sign in again.");
  }

  if (!response.ok) {
    const payload = (await response.json().catch(() => null)) as
      | { error?: string; fields?: Record<string, string> }
      | null;
    throw new ApiError(payload?.error ?? `API returned ${response.status}`, response.status, payload?.fields);
  }

  return { data: await response.json() as T, status: response.status };
}

export async function getJSON<T>(path: string, init?: RequestInit): Promise<T> {
  return (await requestJSON<T>(path, init)).data;
}
