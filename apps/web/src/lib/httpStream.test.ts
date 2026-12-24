import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiRequestError, httpStream, type SseEvent } from "./http";

function stubStream(chunks: string[], init: ResponseInit = { status: 200 }) {
  const enc = new TextEncoder();
  const body = new ReadableStream<Uint8Array>({
    start(c) {
      for (const ch of chunks) c.enqueue(enc.encode(ch));
      c.close();
    },
  });
  vi.stubGlobal("fetch", vi.fn(async () => new Response(body, init)));
}
afterEach(() => vi.unstubAllGlobals());

async function collect(): Promise<SseEvent[]> {
  const out: SseEvent[] = [];
  await httpStream("/x", {}, {}, (e) => out.push(e));
  return out;
}

describe("httpStream", () => {
  it("reassembles events split across chunks, including inside a multi-byte character and CRLF line ends", async () => {
    const bytes = new TextEncoder().encode('event: delta\r\ndata: {"text":"नमस्ते"}\r\n\r\n');
    const enc = new TextEncoder();
    const cut = 30; // lands inside the Devanagari text
    const body = new ReadableStream<Uint8Array>({
      start(c) {
        c.enqueue(bytes.slice(0, cut));
        c.enqueue(bytes.slice(cut));
        c.enqueue(enc.encode('event: done\ndata: {"ok":'));
        c.enqueue(enc.encode("true}\n\n"));
        c.close();
      },
    });
    vi.stubGlobal("fetch", vi.fn(async () => new Response(body, { status: 200 })));
    expect(await collect()).toEqual([
      { event: "delta", data: { text: "नमस्ते" } },
      { event: "done", data: { ok: true } },
    ]);
  });

  it("flushes a final event that has no blank line after it", async () => {
    stubStream(['event: done\ndata: {"a":1}']);
    expect(await collect()).toEqual([{ event: "done", data: { a: 1 } }]);
  });

  it("turns a non-2xx JSON reply into an ApiRequestError before reading any event", async () => {
    stubStream(['{"error":{"code":"daily_limit","message":"limit reached"}}'], { status: 429 });
    await expect(collect()).rejects.toMatchObject({ status: 429, code: "daily_limit", message: "limit reached" });
  });

  it("rejects on unreadable event data", async () => {
    stubStream(["event: delta\ndata: not json\n\n"]);
    await expect(collect()).rejects.toBeInstanceOf(ApiRequestError);
  });

  it("reports a network failure as an ApiRequestError", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => Promise.reject(new TypeError("fail"))));
    await expect(collect()).rejects.toMatchObject({ code: "network_error" });
  });
});
