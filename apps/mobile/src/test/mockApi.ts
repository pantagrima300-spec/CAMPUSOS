export type Route = (req: { body: unknown; auth: string | null }) => { status?: number; body?: unknown };

/** Routes fetch by "METHOD /path" (without /api/v1), records calls and bodies. */
export function mockApi(routes: Record<string, Route>) {
  const calls: { key: string; body: unknown }[] = [];
  global.fetch = jest.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    const key = `${init?.method ?? "GET"} ${new URL(String(input)).pathname.replace("/api/v1", "")}`;
    const raw = init?.body as unknown;
    // Jest's FormData stringifies React Native's {uri, name, type} file part, so file parts are asserted
    // by spying on FormData.append in the test; here we only record that a form was sent and its headers.
    const body =
      typeof raw === "string"
        ? (JSON.parse(raw) as unknown)
        : typeof FormData !== "undefined" && raw instanceof FormData
          ? { multipart: true, contentType: new Headers(init?.headers as HeadersInit).get("Content-Type") }
          : undefined;
    calls.push({ key, body });
    const h = routes[key];
    if (!h) return new Response(JSON.stringify({ error: { code: "not_found", message: `unmocked ${key}` } }), { status: 404 });
    const r = h({ body, auth: new Headers(init?.headers as HeadersInit).get("Authorization") });
    return new Response(r.status === 204 ? null : JSON.stringify(r.body ?? {}), { status: r.status ?? 200 });
  }) as unknown as typeof fetch;
  return { calls, count: (k: string) => calls.filter((c) => c.key === k).length, body: (k: string) => calls.find((c) => c.key === k)?.body };
}
