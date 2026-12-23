import { fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import * as SecureStore from "expo-secure-store";
import { AuthProvider } from "../features/auth/AuthProvider";
import { RootNavigator } from "../navigation/RootNavigator";
import { mockApi, type Route } from "./mockApi";

const user = { id: "u1", email: "sam@example.com", display_name: "Sam" };
const session = { user, access_token: "acc", expires_in: 900, refresh_token: "ref-2" };
const profile = { user, workspace: { university: { id: "u", name: "Graphic Era University" }, department: null, programme: null, semester: 4, academic_year: "2025-26" } };
const EID = "44444444-4444-4444-8444-444444444444";
const w = { coverage: 0.35, deadline: 0.25, balance: 0.15, switching: 0.1, preference: 0.1, revision: 0.05 };
const meta = {
  engine_version: "1.0",
  algorithms: [{ name: "ga", kind: "search", selectable: true, description: "Genetic algorithm." }],
  workloads: ["light", "medium", "heavy", "overloaded"],
  weight_presets: { default: w },
  hard_constraints: ["Sessions lie inside your availability and outside classes."],
  objectives: ["Coverage: share placed."],
  dataset: "Synthetic study weeks.",
  limits: { max_stored: 50 },
  statement: "Results compare algorithms on generated weeks under our own objective.",
};
const stat = (m: number) => ({ n: 5, mean: m, sd: 0.01, ci_low: m - 0.02, ci_high: m + 0.02 });
const res = (algorithm: string, m: number, conv: number[] | null) => ({
  algorithm, runs: 5, feasible_percent: 100, objective: stat(m), coverage: stat(0.9), deadline: stat(0.8), balance: stat(0.5), switching: stat(0.4),
  preference: stat(0.3), revision: stat(0.2), unscheduled_tasks: stat(0), runtime_ms: stat(12), stability_sd: 0.01, convergence: conv,
});
const cfg = { workload: "medium", instances: 5, repeats: 1, evaluations: 200, algorithms: ["ga"], weights: "default" };
const done = {
  id: EID, name: "my run", status: "done", error: null, config: cfg, created_at: "2026-03-02T09:00:00Z", started_at: null, finished_at: null,
  report: { config: cfg, results: [res("greedy", 0.6, null), res("ga", 0.7, [0.5, 0.6, 0.65, 0.7])], paired_vs_baselines: [{ algorithm: "ga", baseline: "greedy", objective_difference: stat(0.1), wins: 5, losses: 0, ties: 0 }] },
  meta: { engine_version: "1.0", go_version: "go1.27", config_hash: "a".repeat(64), dataset: "Synthetic.", instance_seeds: "Seeds 1..5.", run_seed_rule: "FNV-64a.", objective_weights: w, duration_ms: 4000, best_algorithm: "ga", best_mean_objective: 0.7, notes: ["Same config, same numbers."] },
};
const summary = { id: EID, name: "my run", status: "done", workload: "medium", algorithms: ["ga"], instances: 5, repeats: 1, evaluations: 200, created_at: "2026-03-02T09:00:00Z", finished_at: null, best_algorithm: "ga" };
const base: Record<string, Route> = {
  "POST /auth/refresh": () => ({ body: session }),
  "GET /me": () => ({ body: profile }),
  "GET /health": () => ({ body: { status: "ok", version: "t" } }),
  "GET /optlab/meta": () => ({ body: meta }),
};

async function open(routes: Record<string, Route> = {}) {
  await SecureStore.setItemAsync("campusos.refresh_token", "ref-1");
  const api = mockApi({ ...base, ...routes });
  await render(
    <AuthProvider>
      <RootNavigator />
    </AuthProvider>,
  );
  await fireEvent.press(await screen.findByRole("button", { name: "Open Optimisation Lab" }));
  return api;
}

describe("Optimisation Research Lab (mobile)", () => {
  it("shows the statement, constraints and an empty history", async () => {
    await open({ "GET /optlab/experiments": () => ({ body: { items: [] } }) });
    expect(await screen.findByText(/under our own objective/)).toBeTruthy();
    expect(screen.getByText(/Sessions lie inside your availability/)).toBeTruthy();
    expect(screen.getByText(/No experiments yet/)).toBeTruthy();
  });

  it("validates, then submits the configured experiment and shows its progress", async () => {
    const running = { ...done, status: "running", report: null, meta: null };
    const api = await open({
      "GET /optlab/experiments": () => ({ body: { items: [] } }),
      "POST /optlab/experiments": () => ({ status: 202, body: running }),
      [`GET /optlab/experiments/${EID}`]: () => ({ body: running }),
    });
    const instances = await screen.findByLabelText("Instances");
    await fireEvent.changeText(instances, "3");
    await fireEvent.press(screen.getByRole("button", { name: "Run experiment" }));
    expect(api.count("POST /optlab/experiments")).toBe(0);

    await fireEvent.changeText(instances, "5");
    await fireEvent.press(screen.getByRole("checkbox", { name: "pso" }));
    await fireEvent.press(screen.getByRole("button", { name: "Run experiment" }));
    await waitFor(() => expect(api.count("POST /optlab/experiments")).toBe(1));
    expect(api.body("POST /optlab/experiments")).toMatchObject({ workload: "medium", instances: 5, repeats: 2, evaluations: 1000, algorithms: ["ga", "gwo", "pso"], weights_preset: "default" });
    expect(await screen.findByText(/refreshes by itself/)).toBeTruthy();
  });

  it("refuses an over-large budget before sending", async () => {
    const api = await open({ "GET /optlab/experiments": () => ({ body: { items: [] } }) });
    await fireEvent.changeText(await screen.findByLabelText("Instances"), "20");
    await fireEvent.changeText(screen.getByLabelText("Repeats per instance"), "5");
    await fireEvent.changeText(screen.getByLabelText("Evaluations per run"), "5000");
    await fireEvent.press(screen.getByRole("checkbox", { name: "pso" }));
    await fireEvent.press(screen.getByRole("button", { name: "Run experiment" }));
    expect(await screen.findByText(/Too large/)).toBeTruthy();
    expect(api.count("POST /optlab/experiments")).toBe(0);
  });

  it("opens a finished experiment with results, convergence, reproducibility, and deletes it", async () => {
    const api = await open({
      "GET /optlab/experiments": () => ({ body: { items: [summary] } }),
      [`GET /optlab/experiments/${EID}`]: () => ({ body: done }),
      [`DELETE /optlab/experiments/${EID}`]: () => ({ status: 204 }),
    });
    await fireEvent.press(await screen.findByRole("link", { name: "Open" }));
    expect(await screen.findByText(/Every schedule passed the independent constraint validator/)).toBeTruthy();
    expect(screen.getByLabelText(/ga: mean objective 0.700/)).toBeTruthy();
    expect(screen.getByText(/does not start at zero/)).toBeTruthy();
    expect(screen.getByText(/25% 0.500/)).toBeTruthy();
    expect(screen.getByText("a".repeat(64))).toBeTruthy();
    expect(screen.getByText(/ga vs greedy/)).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Delete" }));
    await waitFor(() => expect(api.count(`DELETE /optlab/experiments/${EID}`)).toBe(1));
  });

  it("shows why an experiment failed", async () => {
    await open({
      "GET /optlab/experiments": () => ({ body: { items: [{ ...summary, status: "failed", best_algorithm: null }] } }),
      [`GET /optlab/experiments/${EID}`]: () => ({ body: { ...done, status: "failed", error: "The server stopped before this experiment finished. Run it again.", report: null, meta: null } }),
    });
    await fireEvent.press(await screen.findByRole("link", { name: "Open" }));
    expect(await screen.findByText(/server stopped before this experiment finished/)).toBeTruthy();
  });
});
