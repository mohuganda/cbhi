let redirectingToLogin = false;

export function clearAuthSession() {
  for (const storage of [localStorage, sessionStorage]) {
    storage.removeItem("cbhi_access_token");
    storage.removeItem("cbhi_user");
    storage.removeItem("cbhi_token_expires_at");
  }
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
      | { error?: string }
      | null;
    throw new Error(payload?.error ?? `API returned ${response.status}`);
  }

  return { data: await response.json() as T, status: response.status };
}

export async function getJSON<T>(path: string, init?: RequestInit): Promise<T> {
  return (await requestJSON<T>(path, init)).data;
}
