import { describe, expect, it } from "vitest";
import { optlabExperimentSchema, optlabInputSchema, optlabListSchema, optlabTotalEvaluations } from "./optlab";

const ok = { workload: "medium", instances: 5, repeats: 1, evaluations: 200, algorithms: ["ga"] } as const;
const stat = { n: 5, mean: 0.5, sd: 0.1, ci_low: 0.4, ci_high: 0.6 };

describe("optlab contracts", () => {
  it("accepts a valid input and rejects each bound", () => {
    expect(optlabInputSchema.safeParse(ok).success).toBe(true);
    for (const bad of [
      { ...ok, instances: 4 },
      { ...ok, repeats: 6 },
      { ...ok, evaluations: 199 },
      { ...ok, algorithms: [] },
      { ...ok, algorithms: ["ga", "ga"] },
      { ...ok, algorithms: ["greedy"] },
      { ...ok, workload: "huge" },
      { ...ok, weights_preset: "equal", custom_weights: { coverage: 1, deadline: 1, balance: 1, switching: 1, preference: 1, revision: 1 } },
      { workload: "heavy", instances: 20, repeats: 5, evaluations: 5000, algorithms: ["random", "ga", "pso", "gwo"] },
    ]) {
      expect(optlabInputSchema.safeParse(bad).success).toBe(false);
    }
  });

  it("computes the total evaluation budget", () => {
    expect(optlabTotalEvaluations({ instances: 10, repeats: 2, algorithms: ["ga", "pso"], evaluations: 1000 })).toBe(40000);
  });

  it("parses a finished experiment, with null convergence for baselines", () => {
    const result = {
      algorithm: "greedy", runs: 5, feasible_percent: 100, objective: stat, coverage: stat, deadline: stat, balance: stat, switching: stat,
      preference: stat, revision: stat, unscheduled_tasks: stat, runtime_ms: stat, stability_sd: 0, convergence: null,
    };
    const e = optlabExperimentSchema.parse({
      id: "11111111-1111-4111-8111-111111111111", name: "", status: "done", error: null,
      config: { workload: "light", instances: 5, repeats: 1, evaluations: 200, algorithms: ["ga"], weights: "default" },
      created_at: "2026-01-01T00:00:00Z", started_at: null, finished_at: null,
      report: { config: { workload: "light", instances: 5, repeats: 1, evaluations: 200, algorithms: ["ga"], weights: "default" }, results: [result], paired_vs_baselines: null },
      meta: null,
    });
    expect(e.report?.results[0]?.convergence).toEqual([]);
    expect(e.report?.paired_vs_baselines).toEqual([]);
  });

  it("treats a null history list as empty", () => {
    expect(optlabListSchema.parse({ items: null }).items).toEqual([]);
  });
});
