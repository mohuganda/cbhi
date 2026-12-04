import { test } from "node:test";
import assert from "node:assert/strict";
import { getJSON, newIdempotencyKey } from "../src/api/client";

type Call = { method: string; key: string | null };
type Step = Response | Error;

// Replaces fetch and browser storage for one test, recording the key each call sent.
async function withFetch(steps: Step[], token: string | null, run: (calls: Call[]) => Promise<void>) {
  const calls: Call[] = [];
  const store = new Map<string, string>(token ? [["cbhi_access_token", token]] : []);
  const storage = { getItem: (name: string) => store.get(name) ?? null, removeItem: (name: string) => { store.delete(name); } };
  const saved = { fetch: globalThis.fetch, localStorage: (globalThis as Record<string, unknown>).localStorage, sessionStorage: (globalThis as Record<string, unknown>).sessionStorage };
  Object.assign(globalThis, { localStorage: storage, sessionStorage: storage });
  globalThis.fetch = (async (_path: string, init?: RequestInit) => {
    const headers = new Headers(init?.headers);
    calls.push({ method: init?.method ?? "GET", key: headers.get("Idempotency-Key") });
    const step = steps.shift();
    if (!step) throw new Error("unexpected request");
    if (step instanceof Error) throw step;
    return step;
  }) as typeof fetch;
  try {
    await run(calls);
  } finally {
    Object.assign(globalThis, saved);
  }
}

const json = (status: number, body: unknown, headers: Record<string, string> = {}) =>
  new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json", ...headers } });
const post = { method: "POST", body: "{}" };

test("idempotency keys are UUID v4 strings and unique", () => {
  const keys = new Set(Array.from({ length: 50 }, newIdempotencyKey));
  assert.equal(keys.size, 50);
  for (const key of keys) assert.match(key, /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/);
});

test("unsafe requests resend the same key after a network failure", async () => {
  await withFetch([new TypeError("network down"), json(201, { id: 1 })], "token", async (calls) => {
    assert.deepEqual(await getJSON("/api/v1/members", post), { id: 1 });
    assert.equal(calls.length, 2);
    assert.ok(calls[0].key);
    assert.equal(calls[1].key, calls[0].key);
  });
});

test("unsafe requests retry gateway errors with the same key", async () => {
  await withFetch([json(503, {}), json(502, {}), json(201, { id: 2 })], "token", async (calls) => {
    assert.deepEqual(await getJSON("/api/v1/members", post), { id: 2 });
    assert.equal(new Set(calls.map((call) => call.key)).size, 1);
  });
});

test("a 409 is retried only while the first attempt is still running", async () => {
  await withFetch([json(409, { error: "running" }, { "Retry-After": "0" }), json(201, { id: 3 })], "token", async (calls) => {
    assert.deepEqual(await getJSON("/api/v1/policy-members", post), { id: 3 });
    assert.equal(calls.length, 2);
  });
  await withFetch([json(409, { error: "member is already enrolled" })], "token", async (calls) => {
    await assert.rejects(getJSON("/api/v1/policy-members", post), /already enrolled/);
    assert.equal(calls.length, 1);
  });
});

test("retries stop after three attempts", async () => {
  await withFetch([json(503, { error: "down" }), json(503, { error: "down" }), json(503, { error: "still down" })], "token", async (calls) => {
    await assert.rejects(getJSON("/api/v1/members", post), /still down/);
    assert.equal(calls.length, 3);
  });
  await withFetch([new TypeError("a"), new TypeError("b"), new TypeError("c")], "token", async (calls) => {
    await assert.rejects(getJSON("/api/v1/members", post), /c/);
    assert.equal(calls.length, 3);
  });
});

test("client errors are not retried", async () => {
  await withFetch([json(400, { error: "invalid" })], "token", async (calls) => {
    await assert.rejects(getJSON("/api/v1/members", post), /invalid/);
    assert.equal(calls.length, 1);
  });
});

test("a caller-supplied key is kept", async () => {
  await withFetch([json(200, {})], "token", async (calls) => {
    await getJSON("/api/v1/members/1", { method: "PUT", body: "{}", headers: { "Idempotency-Key": "form-submission-1" } });
    assert.equal(calls[0].key, "form-submission-1");
  });
});

test("safe and anonymous requests carry no key and are not retried", async () => {
  await withFetch([json(503, { error: "down" })], "token", async (calls) => {
    await assert.rejects(getJSON("/api/v1/members"), /down/);
    assert.deepEqual(calls, [{ method: "GET", key: null }]);
  });
  await withFetch([new TypeError("network down")], null, async (calls) => {
    await assert.rejects(getJSON("/api/v1/auth/login", post), /network down/);
    assert.equal(calls[0].key, null);
  });
});
