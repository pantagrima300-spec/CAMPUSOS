import { render, screen } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiStatus } from "./ApiStatus";

function renderStatus() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={client}>
      <ApiStatus />
    </QueryClientProvider>,
  );
}

function mockFetch(body: unknown, status = 200) {
  vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response(JSON.stringify(body), { status })));
}

afterEach(() => vi.unstubAllGlobals());

describe("ApiStatus", () => {
  it("shows connected when the API is healthy", async () => {
    mockFetch({ status: "ok", version: "1.2.3", checks: { database: "ok" } });
    renderStatus();
    expect(await screen.findByText("API connected")).toBeInTheDocument();
    expect(screen.getByText("Version 1.2.3")).toBeInTheDocument();
  });

  it("shows a degraded state when the database is down (HTTP 503)", async () => {
    mockFetch({ status: "degraded", version: "1.2.3", checks: { database: "unavailable" } }, 503);
    renderStatus();
    expect(await screen.findByText("API reachable, database unavailable")).toBeInTheDocument();
  });

  it("shows unreachable on network failure", async () => {
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new TypeError("failed")));
    renderStatus();
    expect(await screen.findByText("API unreachable")).toBeInTheDocument();
    expect(screen.getByText("Cannot reach the CampusOS API. Check your connection and try again.")).toBeInTheDocument();
  });

  it("surfaces the API error envelope for non-health failures", async () => {
    mockFetch({ error: { code: "rate_limited", message: "too many requests" } }, 429);
    renderStatus();
    expect(await screen.findByText("API unreachable")).toBeInTheDocument();
    expect(screen.getByText("too many requests")).toBeInTheDocument();
  });

  it("rejects malformed bodies instead of trusting them", async () => {
    mockFetch({ unexpected: true });
    renderStatus();
    expect(await screen.findByText("Unexpected response from the API.")).toBeInTheDocument();
  });
});
