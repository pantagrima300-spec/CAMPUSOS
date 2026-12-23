import { z } from "zod";

const guid = z.string().uuid();

export const OPTLAB_ALGORITHMS = ["random", "ga", "pso", "gwo"] as const;
export const OPTLAB_WORKLOADS = ["light", "medium", "heavy", "overloaded"] as const;
export const OPTLAB_PRESETS = ["default", "coverage_first", "deadline_first", "equal"] as const;
export const OPTLAB_LIMITS = { minInstances: 5, maxInstances: 20, maxRepeats: 5, minEvaluations: 200, maxEvaluations: 5000, maxTotalEvaluations: 1_000_000 } as const;

export const optlabWeightsSchema = z.object({
  coverage: z.number(),
  deadline: z.number(),
  balance: z.number(),
  switching: z.number(),
  preference: z.number(),
  revision: z.number(),
});
export type OptlabWeights = z.infer<typeof optlabWeightsSchema>;

export const optlabMetaSchema = z.object({
  engine_version: z.string(),
  algorithms: z.array(z.object({ name: z.string(), kind: z.string(), selectable: z.boolean(), description: z.string() })),
  workloads: z.array(z.string()),
  weight_presets: z.record(z.string(), optlabWeightsSchema),
  hard_constraints: z.array(z.string()),
  objectives: z.array(z.string()),
  dataset: z.string(),
  limits: z.record(z.string(), z.number()),
  statement: z.string(),
});
export type OptlabMeta = z.infer<typeof optlabMetaSchema>;

/** Mirrors the server's validation so the form can explain a problem before sending. */
export const optlabInputSchema = z
  .object({
    name: z.string().max(80).optional(),
    workload: z.enum(OPTLAB_WORKLOADS),
    instances: z.number().int().min(OPTLAB_LIMITS.minInstances).max(OPTLAB_LIMITS.maxInstances),
    repeats: z.number().int().min(1).max(OPTLAB_LIMITS.maxRepeats),
    evaluations: z.number().int().min(OPTLAB_LIMITS.minEvaluations).max(OPTLAB_LIMITS.maxEvaluations),
    algorithms: z.array(z.enum(OPTLAB_ALGORITHMS)).min(1),
    weights_preset: z.enum(OPTLAB_PRESETS).optional(),
    custom_weights: optlabWeightsSchema.optional(),
  })
  .refine((v) => new Set(v.algorithms).size === v.algorithms.length, { message: "Each algorithm at most once", path: ["algorithms"] })
  .refine((v) => !(v.weights_preset && v.custom_weights), { message: "Use a preset or custom weights, not both", path: ["weights_preset"] })
  .refine((v) => v.instances * v.repeats * v.algorithms.length * v.evaluations <= OPTLAB_LIMITS.maxTotalEvaluations, {
    message: "Too large: instances × repeats × algorithms × evaluations must be at most 1,000,000",
    path: ["evaluations"],
  });
export type OptlabInput = z.infer<typeof optlabInputSchema>;

export function optlabTotalEvaluations(v: Pick<OptlabInput, "instances" | "repeats" | "algorithms" | "evaluations">): number {
  return v.instances * v.repeats * v.algorithms.length * v.evaluations;
}

export const optlabStatSchema = z.object({ n: z.number(), mean: z.number(), sd: z.number(), ci_low: z.number(), ci_high: z.number() });
export type OptlabStat = z.infer<typeof optlabStatSchema>;

export const optlabResultSchema = z.object({
  algorithm: z.string(),
  runs: z.number(),
  feasible_percent: z.number(),
  objective: optlabStatSchema,
  coverage: optlabStatSchema,
  deadline: optlabStatSchema,
  balance: optlabStatSchema,
  switching: optlabStatSchema,
  preference: optlabStatSchema,
  revision: optlabStatSchema,
  unscheduled_tasks: optlabStatSchema,
  runtime_ms: optlabStatSchema,
  stability_sd: z.number(),
  convergence: z.array(z.number()).nullable().transform((v) => v ?? []),
});
export type OptlabResult = z.infer<typeof optlabResultSchema>;

export const optlabPairedSchema = z.object({
  algorithm: z.string(),
  baseline: z.string(),
  objective_difference: optlabStatSchema,
  wins: z.number(),
  losses: z.number(),
  ties: z.number(),
});
export type OptlabPaired = z.infer<typeof optlabPairedSchema>;

export const optlabConfigSchema = z.object({
  workload: z.string(),
  instances: z.number(),
  repeats: z.number(),
  evaluations: z.number(),
  algorithms: z.array(z.string()),
  weights: z.string(),
  custom_weights: optlabWeightsSchema.nullish(),
});

export const optlabReportSchema = z.object({
  config: optlabConfigSchema,
  results: z.array(optlabResultSchema),
  paired_vs_baselines: z.array(optlabPairedSchema).nullable().transform((v) => v ?? []),
});
export type OptlabReport = z.infer<typeof optlabReportSchema>;

export const optlabRunMetaSchema = z.object({
  engine_version: z.string(),
  go_version: z.string(),
  config_hash: z.string(),
  dataset: z.string(),
  instance_seeds: z.string(),
  run_seed_rule: z.string(),
  objective_weights: optlabWeightsSchema,
  duration_ms: z.number(),
  best_algorithm: z.string(),
  best_mean_objective: z.number(),
  notes: z.array(z.string()),
});
export type OptlabRunMeta = z.infer<typeof optlabRunMetaSchema>;

export const optlabStatusSchema = z.enum(["queued", "running", "done", "failed"]);
export type OptlabStatus = z.infer<typeof optlabStatusSchema>;

export const optlabExperimentSchema = z.object({
  id: guid,
  name: z.string(),
  status: optlabStatusSchema,
  error: z.string().nullable(),
  config: optlabConfigSchema,
  created_at: z.string(),
  started_at: z.string().nullable(),
  finished_at: z.string().nullable(),
  report: optlabReportSchema.nullable(),
  meta: optlabRunMetaSchema.nullable(),
});
export type OptlabExperiment = z.infer<typeof optlabExperimentSchema>;

export const optlabSummarySchema = z.object({
  id: guid,
  name: z.string(),
  status: optlabStatusSchema,
  workload: z.string(),
  algorithms: z.array(z.string()),
  instances: z.number(),
  repeats: z.number(),
  evaluations: z.number(),
  created_at: z.string(),
  finished_at: z.string().nullable(),
  best_algorithm: z.string().nullable(),
});
export type OptlabSummary = z.infer<typeof optlabSummarySchema>;

export const optlabListSchema = z.object({ items: z.array(optlabSummarySchema).nullable().transform((v) => v ?? []) });
