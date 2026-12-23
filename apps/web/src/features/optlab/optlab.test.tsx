import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import App from "../../App";
import { setSession } from "../../lib/session";
import { mockApi, session } from "../../test/mockApi";
import { AuthProvider } from "../auth/AuthProvider";

const EID = "44444444-4444-4444-8444-444444444444";
const profile = { user: session().user, workspace: { university: { id: "u", name: "Graphic Era University" }, department: null, programme: null, semester: 4, academic_year: "2025-26" } };
const w = { coverage: 0.35, deadline: 0.25, balance: 0.15, switching: 0.1, preference: 0.1, revision: 0.05 };
const meta = {
  engine_version: "1.0",
  algorithms: [
    { name: "greedy", kind: "baseline", selectable: false, description: "The shipped scheduler." },
    { name: "ga", kind: "search", selectable: true, description: "Genetic algorithm." },
  ],
  workloads: ["light", "medium", "heavy", "overloaded"],
  weight_presets: { default: w },
  hard_constraints: ["Sessions lie inside your availability and outside classes."],
  objectives: ["Coverage: share placed."],
  dataset: "Synthetic study weeks.",
  limits: { max_stored: 50 },
  statement: "Results compare algorithms on generated weeks under our own objective.",
};
const stat = (m: number) => ({ n: 5, mean: m, sd: 0.01, ci_low: m - 0.02, ci_high: m + 0.02 });
const result = (algorithm: string, m: number, conv: number[] | null) => ({
  algorithm, runs: 5, feasible_percent: 100, objective: stat(m), coverage: stat(0.9), deadline: stat(0.8), balance: stat(0.5), switching: stat(0.4),
  preference: stat(0.3), revision: stat(0.2), unscheduled_tasks: stat(0), runtime_ms: stat(12), stability_sd: 0.01, convergence: conv,
});
const cfg = { workload: "medium", instances: 5, repeats: 1, evaluations: 200, algorithms: ["ga"], weights: "default" };
const done = {
  id: EID, name: "my run", status: "done", error: null, config: cfg, created_at: "2026-03-02T09:00:00Z", started_at: "2026-03-02T09:00:01Z", finished_at: "2026-03-02T09:00:05Z",
  report: {
    config: cfg,
    results: [result("greedy", 0.6, null), result("ga", 0.7, [0.5, 0.6, 0.7])],
    paired_vs_baselines: [{ algorithm: "ga", baseline: "greedy", objective_difference: stat(0.1), wins: 5, losses: 0, ties: 0 }],
  },
  meta: {
    engine_version: "1.0", go_version: "go1.27", config_hash: "a".repeat(64), dataset: "Synthetic study weeks.", instance_seeds: "Instance i uses seed i.", run_seed_rule: "FNV-64a.",
    objective_weights: w, duration_ms: 4000, best_algorithm: "ga", best_mean_objective: 0.7, notes: ["Same config, same numbers."],
  },
};
const summary = { id: EID, name: "my run", status: "done", workload: "medium", algorithms: ["ga"], instances: 5, repeats: 1, evaluations: 200, created_at: "2026-03-02T09:00:00Z", finished_at: null, best_algorithm: "ga" };
const base = {
  "POST /auth/refresh": () => ({ body: session() }),
  "GET /me": () => ({ body: profile }),
  "GET /optlab/meta": () => ({ body: meta }),
};

function renderAt(path: string) {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={client}>
      <MemoryRouter initialEntries={[path]}>
        <AuthProvider>
          <App />
        </AuthProvider>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}
afterEach(() => {
  vi.unstubAllGlobals();
  setSession(null);
});
const T = { timeout: 5000 };

describe("Optimisation Research Lab", () => {
  it("shows the honest statement, an empty history, and the constraints", async () => {
    mockApi({ ...base, "GET /optlab/experiments": () => ({ body: { items: [] } }) });
    renderAt("/optlab");
    expect(await screen.findByRole("heading", { name: "Optimisation Research Lab" }, T)).toBeInTheDocument();
    expect(screen.getByText(/under our own objective/)).toBeInTheDocument();
    expect(screen.getByText(/No experiments yet/)).toBeInTheDocument();
    expect(screen.getByText("Sessions lie inside your availability and outside classes.")).toBeInTheDocument();
  });

  it("validates before sending and then submits the configured experiment", async () => {
    const user = userEvent.setup();
    const api = mockApi({
      ...base,
      "GET /optlab/experiments": () => ({ body: { items: [] } }),
      "POST /optlab/experiments": () => ({ status: 202, body: { ...done, status: "running", report: null, meta: null } }),
      [`GET /optlab/experiments/${EID}`]: () => ({ body: { ...done, status: "running", report: null, meta: null } }),
    });
    renderAt("/optlab");
    await screen.findByRole("heading", { name: "Optimisation Research Lab" }, T);
    const instances = screen.getByLabelText("Instances");
    await user.clear(instances);
    await user.type(instances, "3");
    await user.click(screen.getByRole("button", { name: "Run experiment" }));
    expect(await screen.findByText(/at least 5|expected number to be >=5|Too small|>=5/i)).toBeInTheDocument();
    expect(api.count("POST /optlab/experiments")).toBe(0);

    await user.clear(instances);
    await user.type(instances, "5");
    await user.click(screen.getByLabelText("pso"));
    await user.click(screen.getByRole("button", { name: "Run experiment" }));
    await waitFor(() => expect(api.count("POST /optlab/experiments")).toBe(1), T);
    const body = api.calls.find((c) => c.key === "POST /optlab/experiments")?.body as Record<string, unknown>;
    expect(body).toMatchObject({ workload: "medium", instances: 5, repeats: 2, evaluations: 1000, algorithms: ["ga", "gwo", "pso"], weights_preset: "default" });
    expect(await screen.findByText(/this page refreshes by itself/, undefined, T)).toBeInTheDocument();
  });

  it("refuses an over-large budget on the client", async () => {
    const user = userEvent.setup();
    const api = mockApi({ ...base, "GET /optlab/experiments": () => ({ body: { items: [] } }) });
    renderAt("/optlab");
    await screen.findByRole("heading", { name: "Optimisation Research Lab" }, T);
    for (const [label, v] of [["Instances", "20"], ["Repeats per instance", "5"], ["Evaluations per run", "5000"]] as const) {
      const f = screen.getByLabelText(new RegExp(`^${label}`));
      await user.clear(f);
      await user.type(f, v);
    }
    await user.click(screen.getByLabelText("pso")); // 3 algorithms: 20 x 5 x 3 x 5000 > 1,000,000
    await user.click(screen.getByRole("button", { name: "Run experiment" }));
    expect(await screen.findByText(/Too large/)).toBeInTheDocument();
    expect(api.count("POST /optlab/experiments")).toBe(0);
  });

  it("opens a finished experiment: results, charts with data tables, reproducibility, and exports", async () => {
    const user = userEvent.setup();
    const api = mockApi({
      ...base,
      "GET /optlab/experiments": () => ({ body: { items: [summary] } }),
      [`GET /optlab/experiments/${EID}`]: () => ({ body: done }),
      [`DELETE /optlab/experiments/${EID}`]: () => ({ status: 204 }),
    });
    renderAt("/optlab");
    await user.click(await screen.findByRole("button", { name: "Open" }, T));
    expect(await screen.findByRole("heading", { name: "Results" }, T)).toBeInTheDocument();
    const table = screen.getByRole("table", { name: "Results per algorithm" });
    expect(within(table).getByText("ga")).toBeInTheDocument();
    expect(within(table).getByText("0.700")).toBeInTheDocument();
    expect(screen.getByRole("img", { name: /Convergence/ })).toBeInTheDocument();
    expect(screen.getByRole("img", { name: /Mean objective per algorithm/ })).toBeInTheDocument();
    expect(screen.getByText(/axis does not start at zero/)).toBeInTheDocument();
    expect(screen.getByRole("table", { name: "Paired comparisons" })).toBeInTheDocument();
    expect(screen.getByText("a".repeat(64))).toBeInTheDocument();
    expect(screen.getByText("go1.27")).toBeInTheDocument();
    for (const name of ["Full result (JSON)", "Results (CSV)", "Paired comparisons (CSV)", "Convergence (CSV)"]) {
      expect(screen.getByRole("button", { name })).toBeInTheDocument();
    }
    await user.click(screen.getByRole("button", { name: "Delete" }));
    await waitFor(() => expect(api.count(`DELETE /optlab/experiments/${EID}`)).toBe(1), T);
  });

  it("shows a failed experiment's reason", async () => {
    const user = userEvent.setup();
    mockApi({
      ...base,
      "GET /optlab/experiments": () => ({ body: { items: [{ ...summary, status: "failed", best_algorithm: null }] } }),
      [`GET /optlab/experiments/${EID}`]: () => ({ body: { ...done, status: "failed", error: "The server stopped before this experiment finished. Run it again.", report: null, meta: null } }),
    });
    renderAt("/optlab");
    await user.click(await screen.findByRole("button", { name: "Open" }, T));
    expect(await screen.findByText(/server stopped before this experiment finished/, undefined, T)).toBeInTheDocument();
  });
});
