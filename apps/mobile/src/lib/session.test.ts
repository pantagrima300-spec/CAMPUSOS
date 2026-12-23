import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { z } from "zod";

// In-memory stand-in for the OS keystore.
const store = vi.hoisted(() => ({ value: null as string | null, sets: [] as string[] }));
vi.mock("./tokenStore", () => ({
  tokenStore: {
    get: async () => store.value,
    set: async (v: string) => {
      store.value = v;
      store.sets.push(v);
    },
    clear: async () => {
      store.value = null;
    },
  },
}));

import { login, logout } from "../features/auth/auth";
import { authedHttp, endSession, getAccessToken, refreshSession, startSession } from "./session";

type Route = (req: { body: unknown; auth: string | null }) => { status?: number; body?: unknown } | "network-error";

function mockApi(routes: Record<string, Route>) {
  const calls: string[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const key = `${init?.method ?? "GET"} ${new URL(String(input)).pathname.replace("/api/v1", "")}`;
      calls.push(key);
      const h = routes[key];
      if (!h) return new Response(JSON.stringify({ error: { code: "not_found", message: "unmocked" } }), { status: 404 });
      const body = typeof init?.body === "string" ? (JSON.parse(init.body) as unknown) : undefined;
      const r = h({ body, auth: new Headers(init?.headers).get("Authorization") });
      if (r === "network-error") throw new TypeError("Network request failed");
      return new Response(r.status === 204 ? null : JSON.stringify(r.body ?? {}), { status: r.status ?? 200 });
    }),
  );
  return { count: (k: string) => calls.filter((c) => c === k).length };
}

const sess = (access: string, refresh?: string) => ({
  user: { id: "u1", email: "a@b.co", display_name: "A" },
  access_token: access,
  expires_in: 900,
  ...(refresh ? { refresh_token: refresh } : {}),
});
const unauthorized = { status: 401, body: { error: { code: "unauthorized", message: "invalid session" } } };
const schema = z.object({ ok: z.boolean() });

beforeEach(async () => {
  store.value = null;
  store.sets.length = 0;
  await endSession();
});
afterEach(() => vi.unstubAllGlobals());

describe("startSession", () => {
  it("persists the refresh token and keeps the access token in memory only", async () => {
    await startSession(sess("acc", "ref-1"));
    expect(store.value).toBe("ref-1");
    expect(getAccessToken()).toBe("acc");
  });

  it("rejects a session that has no refresh token (mobile must receive one)", async () => {
    await expect(startSession(sess("acc"))).rejects.toMatchObject({ code: "bad_response" });
    expect(getAccessToken()).toBeNull();
  });
});

describe("refreshSession (restoring the session on launch)", () => {
  it("returns null without any network call when nothing is stored", async () => {
    const api = mockApi({});
    expect(await refreshSession()).toBeNull();
    expect(api.count("POST /auth/refresh")).toBe(0);
  });

  it("sends the stored token and saves the rotated one", async () => {
    store.value = "ref-1";
    mockApi({ "POST /auth/refresh": ({ body }) => ((body as { refresh_token: string }).refresh_token === "ref-1" ? { body: sess("acc-2", "ref-2") } : unauthorized) });
    const s = await refreshSession();
    expect(s?.access_token).toBe("acc-2");
    expect(store.value).toBe("ref-2");
  });

  it("clears the stored token when the server rejects it", async () => {
    store.value = "revoked";
    mockApi({ "POST /auth/refresh": () => unauthorized });
    expect(await refreshSession()).toBeNull();
    expect(store.value).toBeNull();
  });

  it("keeps the stored token when the network is down, so offline never signs the student out", async () => {
    store.value = "ref-1";
    mockApi({ "POST /auth/refresh": () => "network-error" });
    await expect(refreshSession()).rejects.toMatchObject({ code: "network_error" });
    expect(store.value).toBe("ref-1");
  });

  it("keeps the stored token on a server error (500)", async () => {
    store.value = "ref-1";
    mockApi({ "POST /auth/refresh": () => ({ status: 500, body: { error: { code: "internal", message: "internal server error" } } }) });
    await expect(refreshSession()).rejects.toMatchObject({ status: 500 });
    expect(store.value).toBe("ref-1");
  });

  it("shares one refresh between concurrent callers (rotation would otherwise trip reuse detection)", async () => {
    store.value = "ref-1";
    const api = mockApi({ "POST /auth/refresh": () => ({ body: sess("acc-2", "ref-2") }) });
    await Promise.all([refreshSession(), refreshSession(), refreshSession()]);
    expect(api.count("POST /auth/refresh")).toBe(1);
  });
});

describe("authedHttp", () => {
  it("refreshes once on 401 and retries with the new access token", async () => {
    store.value = "ref-1";
    await startSession(sess("stale", "ref-1"));
    const api = mockApi({
      "GET /thing": ({ auth }) => (auth === "Bearer fresh" ? { body: { ok: true } } : unauthorized),
      "POST /auth/refresh": () => ({ body: sess("fresh", "ref-2") }),
    });
    await expect(authedHttp("/thing", schema)).resolves.toEqual({ ok: true });
    expect(api.count("POST /auth/refresh")).toBe(1);
    expect(store.value).toBe("ref-2");
  });

  it("surfaces the 401 and signs out locally when refresh is rejected", async () => {
    await startSession(sess("stale", "ref-1"));
    mockApi({ "GET /thing": () => unauthorized, "POST /auth/refresh": () => unauthorized });
    await expect(authedHttp("/thing", schema)).rejects.toMatchObject({ status: 401 });
    expect(store.value).toBeNull();
  });
});

describe("login / logout", () => {
  it("login stores the refresh token", async () => {
    mockApi({ "POST /auth/login": () => ({ body: sess("acc", "ref-1") }) });
    await login({ email: "a@b.co", password: "x" });
    expect(store.value).toBe("ref-1");
  });

  it("a failed login stores nothing", async () => {
    mockApi({ "POST /auth/login": () => ({ status: 401, body: { error: { code: "unauthorized", message: "invalid email or password" } } }) });
    await expect(login({ email: "a@b.co", password: "x" })).rejects.toMatchObject({ status: 401 });
    expect(store.value).toBeNull();
  });

  it("logout revokes on the server and clears local credentials", async () => {
    await startSession(sess("acc", "ref-1"));
    const api = mockApi({ "POST /auth/logout": ({ body }) => ((body as { refresh_token: string }).refresh_token === "ref-1" ? { status: 204 } : unauthorized) });
    await logout();
    expect(api.count("POST /auth/logout")).toBe(1);
    expect(store.value).toBeNull();
    expect(getAccessToken()).toBeNull();
  });

  it("logout still clears local credentials when the server is unreachable", async () => {
    await startSession(sess("acc", "ref-1"));
    mockApi({ "POST /auth/logout": () => "network-error" });
    await logout();
    expect(store.value).toBeNull();
    expect(getAccessToken()).toBeNull();
  });
});
