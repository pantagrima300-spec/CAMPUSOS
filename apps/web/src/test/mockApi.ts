import { vi } from "vitest";

/** `sse` answers with a text/event-stream whose chunks arrive one at a time; `hold` then keeps it open until the request is aborted. */
type Handler = (req: { method: string; body: unknown; auth: string | null }) => { status?: number; body?: unknown; sse?: string[]; hold?: boolean };

/** Routes fetch calls by "METHOD /path" (no /api/v1 prefix) and records them. */
export function mockApi(routes: Record<string, Handler>) {
  const calls: { key: string; body: unknown; auth: string | null }[] = [];
  const fn = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = new URL(String(input), "http://localhost");
    const method = init?.method ?? "GET";
    const key = `${method} ${url.pathname.replace("/api/v1", "")}`;
    const headers = new Headers(init?.headers);
    const body =
      typeof init?.body === "string"
        ? (JSON.parse(init.body) as unknown)
        : init?.body instanceof FormData
          ? { form: Object.fromEntries(init.body.entries()), contentType: headers.get("Content-Type") }
          : undefined;
    const auth = headers.get("Authorization");
    calls.push({ key, body, auth });
    const h = routes[key];
    if (!h) return new Response(JSON.stringify({ error: { code: "not_found", message: `unmocked ${key}` } }), { status: 404 });
    const r = h({ method, body, auth });
    if (r.sse) {
      const chunks = r.sse;
      const enc = new TextEncoder();
      const stream = new ReadableStream<Uint8Array>({
        async start(c) {
          for (const ch of chunks) {
            c.enqueue(enc.encode(ch));
            await new Promise((res) => setTimeout(res, 0));
          }
          if (r.hold) {
            init?.signal?.addEventListener("abort", () => c.error(new DOMException("Aborted", "AbortError")));
            return;
          }
          c.close();
        },
      });
      return new Response(stream, { status: r.status ?? 200, headers: { "Content-Type": "text/event-stream" } });
    }
    return new Response(r.status === 204 ? null : JSON.stringify(r.body ?? {}), { status: r.status ?? 200 });
  });
  vi.stubGlobal("fetch", fn);
  return { calls, count: (key: string) => calls.filter((c) => c.key === key).length };
}

export const session = (token = "tok-1") => ({
  user: { id: "u1", email: "sam@example.com", display_name: "Sam" },
  access_token: token,
  expires_in: 900,
});

export const unauthorized = { status: 401, body: { error: { code: "unauthorized", message: "invalid session" } } };
