import { afterEach, describe, expect, it, vi } from "vitest";
import { z } from "zod";
import { mockApi, session, unauthorized } from "../test/mockApi";
import { authedHttp, setSession } from "./session";

const schema = z.object({ ok: z.boolean() });

afterEach(() => {
  vi.unstubAllGlobals();
  setSession(null);
});

describe("authedHttp", () => {
  it("refreshes once on 401, then retries with the new token", async () => {
    let first = true;
    const api = mockApi({
      "GET /thing": ({ auth }) => (first && ((first = false), true) ? unauthorized : auth === "Bearer fresh" ? { body: { ok: true } } : unauthorized),
      "POST /auth/refresh": () => ({ body: session("fresh") }),
    });
    await expect(authedHttp("/thing", schema)).resolves.toEqual({ ok: true });
    expect(api.count("POST /auth/refresh")).toBe(1);
    expect(api.count("GET /thing")).toBe(2);
  });

  it("shares one refresh between concurrent 401s", async () => {
    const api = mockApi({
      "GET /a": ({ auth }) => (auth === "Bearer fresh" ? { body: { ok: true } } : unauthorized),
      "GET /b": ({ auth }) => (auth === "Bearer fresh" ? { body: { ok: true } } : unauthorized),
      "POST /auth/refresh": () => ({ body: session("fresh") }),
    });
    await Promise.all([authedHttp("/a", schema), authedHttp("/b", schema)]);
    expect(api.count("POST /auth/refresh")).toBe(1);
  });

  it("gives up and surfaces the 401 when the refresh is rejected", async () => {
    const api = mockApi({ "GET /thing": () => unauthorized, "POST /auth/refresh": () => unauthorized });
    await expect(authedHttp("/thing", schema)).rejects.toMatchObject({ status: 401 });
    expect(api.count("GET /thing")).toBe(1); // no retry without a new token
  });

  it("does not retry non-401 failures", async () => {
    const api = mockApi({ "GET /thing": () => ({ status: 500, body: { error: { code: "internal", message: "internal server error" } } }) });
    await expect(authedHttp("/thing", schema)).rejects.toMatchObject({ status: 500 });
    expect(api.count("POST /auth/refresh")).toBe(0);
  });

  it("rejects responses that do not match the contract", async () => {
    mockApi({ "GET /thing": () => ({ body: { ok: "yes" } }) });
    await expect(authedHttp("/thing", schema)).rejects.toMatchObject({ code: "bad_response" });
  });
});
