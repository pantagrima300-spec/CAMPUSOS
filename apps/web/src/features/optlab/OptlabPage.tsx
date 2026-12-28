import {
  OPTLAB_ALGORITHMS,
  OPTLAB_LIMITS,
  OPTLAB_PRESETS,
  OPTLAB_WORKLOADS,
  optlabInputSchema,
  optlabTotalEvaluations,
  type OptlabExperiment,
  type OptlabMeta,
  type OptlabWeights,
} from "@campusos/api-contracts";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useState, type FormEvent } from "react";
import { Button, Card, EmptyState, ErrorBanner, Field, PageHeader, Select } from "../../components/ui";
import { describeError, validate, type FieldErrors } from "../../lib/forms";
import { ConvergenceChart, ObjectiveBars } from "./charts";
import { createExperiment, deleteExperiment, downloadExport, getExperiment, getMeta, keys, listExperiments, type ExportKind } from "./api";

const f3 = (v: number) => v.toFixed(3);
const when = (iso: string) => new Date(iso).toLocaleString(undefined, { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" });
const WEIGHT_KEYS: (keyof OptlabWeights)[] = ["coverage", "deadline", "balance", "switching", "preference", "revision"];

function ConfigForm({ meta, busy, onSubmit, banner, serverErrors }: { meta: OptlabMeta; busy: boolean; onSubmit: (v: unknown) => FieldErrors; banner: string | null; serverErrors: FieldErrors }) {
  const [v, setV] = useState({ name: "", workload: "medium", instances: "10", repeats: "2", evaluations: "1000", preset: "default" });
  const [algos, setAlgos] = useState<string[]>(["ga", "gwo"]);
  const [custom, setCustom] = useState<Record<string, string>>({ coverage: "1", deadline: "1", balance: "0", switching: "0", preference: "0", revision: "0" });
  const [localErrors, setLocalErrors] = useState<FieldErrors>({});
  const errors = { ...serverErrors, ...localErrors };
  const set = (k: keyof typeof v, val: string) => setV((p) => ({ ...p, [k]: val }));
  const isCustom = v.preset === "custom";
  const total = optlabTotalEvaluations({ instances: Number(v.instances) || 0, repeats: Number(v.repeats) || 0, algorithms: algos as never[], evaluations: Number(v.evaluations) || 0 });

  const submit = (e: FormEvent) => {
    e.preventDefault();
    const input = {
      ...(v.name.trim() ? { name: v.name.trim() } : {}),
      workload: v.workload,
      instances: Number(v.instances),
      repeats: Number(v.repeats),
      evaluations: Number(v.evaluations),
      algorithms: algos,
      ...(isCustom ? { custom_weights: Object.fromEntries(WEIGHT_KEYS.map((k) => [k, Number(custom[k])])) } : { weights_preset: v.preset }),
    };
    setLocalErrors(onSubmit(input));
  };

  return (
    <Card>
      <h2 className="text-lg font-extrabold">Configure an experiment</h2>
      <form onSubmit={submit} className="mt-3 space-y-4" noValidate>
        {banner && <ErrorBanner>{banner}</ErrorBanner>}
        <div className="grid gap-3 sm:grid-cols-2">
          <Field label="Name (optional)" value={v.name} maxLength={80} onChange={(e) => set("name", e.target.value)} error={errors.name} />
          <Select label="Dataset (generated study weeks)" value={v.workload} onChange={(e) => set("workload", e.target.value)} error={errors.workload}>
            {OPTLAB_WORKLOADS.map((w) => (
              <option key={w} value={w}>{w}</option>
            ))}
          </Select>
          <Field label="Instances" type="number" min={OPTLAB_LIMITS.minInstances} max={OPTLAB_LIMITS.maxInstances} value={v.instances} onChange={(e) => set("instances", e.target.value)} error={errors.instances} hint="Different generated weeks (5–20)" />
          <Field label="Repeats per instance" type="number" min={1} max={OPTLAB_LIMITS.maxRepeats} value={v.repeats} onChange={(e) => set("repeats", e.target.value)} error={errors.repeats} hint="Different random seeds (1–5)" />
          <Field label="Evaluations per run" type="number" min={OPTLAB_LIMITS.minEvaluations} max={OPTLAB_LIMITS.maxEvaluations} value={v.evaluations} onChange={(e) => set("evaluations", e.target.value)} error={errors.evaluations} hint="Equal budget for every search algorithm (200–5000)" />
          <Select label="Objective weights" value={v.preset} onChange={(e) => set("preset", e.target.value)} error={errors.weights_preset}>
            {OPTLAB_PRESETS.map((p) => (
              <option key={p} value={p}>{p.replace("_", " ")}</option>
            ))}
            <option value="custom">custom…</option>
          </Select>
        </div>

        <fieldset>
          <legend className="text-sm font-bold">Search algorithms</legend>
          <div className="mt-1 flex flex-wrap gap-3">
            {OPTLAB_ALGORITHMS.map((a) => (
              <label key={a} className="flex items-center gap-2 text-sm">
                <input type="checkbox" checked={algos.includes(a)} onChange={(e) => setAlgos((p) => (e.target.checked ? [...p, a] : p.filter((x) => x !== a)))} />
                {a}
              </label>
            ))}
          </div>
          <p className="mt-1 text-xs text-muted">The shipped greedy scheduler and a deadline-aware greedy rule always run as baselines.</p>
          {errors.algorithms && <p className="mt-1 text-xs font-medium text-danger">{errors.algorithms}</p>}
        </fieldset>

        {isCustom && (
          <fieldset>
            <legend className="text-sm font-bold">Custom objective weights (0–10; they are normalised by their sum)</legend>
            <div className="mt-1 grid gap-3 sm:grid-cols-3">
              {WEIGHT_KEYS.map((k) => (
                <Field key={k} label={k} type="number" step="0.05" min={0} max={10} value={custom[k] ?? ""} onChange={(e) => setCustom((p) => ({ ...p, [k]: e.target.value }))} />
              ))}
            </div>
            {errors.custom_weights && <p className="mt-1 text-xs font-medium text-danger">{errors.custom_weights}</p>}
          </fieldset>
        )}

        <details className="text-sm">
          <summary className="cursor-pointer font-bold">Constraints and objectives</summary>
          <p className="mt-2 font-bold">Hard constraints (never violated; every result is re-checked by an independent validator)</p>
          <ul className="list-disc pl-5">{meta.hard_constraints.map((c) => <li key={c}>{c}</li>)}</ul>
          <p className="mt-2 font-bold">Objective terms (weighted sum)</p>
          <ul className="list-disc pl-5">{meta.objectives.map((c) => <li key={c}>{c}</li>)}</ul>
          <p className="mt-2 font-bold">Algorithms</p>
          <ul className="list-disc pl-5">{meta.algorithms.map((a) => <li key={a.name}><strong>{a.name}</strong>: {a.description}</li>)}</ul>
          <p className="mt-2">{meta.dataset}</p>
        </details>

        <div className="flex flex-wrap items-center gap-3">
          <Button type="submit" disabled={busy}>{busy ? "Starting…" : "Run experiment"}</Button>
          <span className="text-xs text-muted">Budget: {total.toLocaleString()} of {OPTLAB_LIMITS.maxTotalEvaluations.toLocaleString()} evaluations</span>
        </div>
      </form>
    </Card>
  );
}

function Table({ caption, head, rows }: { caption: string; head: string[]; rows: (string | number)[][] }) {
  return (
    <div className="overflow-x-auto">
      <table className="w-full text-left text-sm">
        <caption className="sr-only">{caption}</caption>
        <thead>
          <tr>{head.map((h) => <th key={h} scope="col" className="whitespace-nowrap pr-4 pb-1">{h}</th>)}</tr>
        </thead>
        <tbody>
          {rows.map((r) => (
            <tr key={String(r[0]) + String(r[1])} className="border-t border-line">
              {r.map((c, i) => (i === 0 ? <th key={i} scope="row" className="whitespace-nowrap pr-4 py-1 font-bold">{c}</th> : <td key={i} className="whitespace-nowrap pr-4 py-1">{c}</td>))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function ExperimentView({ id, onDeleted }: { id: string; onDeleted: () => void }) {
  const qc = useQueryClient();
  const q = useQuery({
    queryKey: keys.one(id),
    queryFn: ({ signal }) => getExperiment(id, signal),
    refetchInterval: (query) => (query.state.data && (query.state.data.status === "queued" || query.state.data.status === "running") ? 1500 : false),
  });
  const [exportError, setExportError] = useState<string | null>(null);
  const del = useMutation({
    mutationFn: () => deleteExperiment(id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: keys.list });
      onDeleted();
    },
  });
  const status = q.data?.status;
  useEffect(() => {
    if (status === "done" || status === "failed") void qc.invalidateQueries({ queryKey: keys.list });
  }, [status, qc]);
  if (q.isPending) return <p role="status" className="text-sm text-muted">Loading…</p>;
  if (q.isError) return <ErrorBanner>Could not load this experiment.</ErrorBanner>;
  const e: OptlabExperiment = q.data;
  const exp = async (k: ExportKind) => {
    setExportError(null);
    try {
      await downloadExport(id, k);
    } catch {
      setExportError("The export could not be downloaded. Try again.");
    }
  };
  return (
    <div className="space-y-4">
      <Card>
        <div className="flex flex-wrap items-start justify-between gap-2">
          <div>
            <h2 className="text-lg font-extrabold">{e.name || `${e.config.workload} workload`}</h2>
            <p role="status" className="text-sm text-muted">
              Status: <strong>{e.status}</strong>
              {e.status === "running" && " (this page refreshes by itself)"} · started {when(e.created_at)}
            </p>
          </div>
          <Button variant="secondary" disabled={del.isPending} onClick={() => del.mutate()}>{e.status === "running" || e.status === "queued" ? "Cancel and delete" : "Delete"}</Button>
        </div>
        {e.error && <ErrorBanner>{e.error}</ErrorBanner>}
      </Card>

      {e.report && e.meta && (
        <>
          <Card>
            <h3 className="font-extrabold">Results</h3>
            <p className="mt-1 text-sm">
              Highest mean objective: <strong>{e.meta.best_algorithm}</strong> ({f3(e.meta.best_mean_objective)}). Every schedule from every run passed the independent constraint validator in{" "}
              {e.report.results.every((r) => r.feasible_percent === 100) ? "all runs" : "only some runs — see the Feasible column"}.
            </p>
            <div className="mt-3">
              <Table
                caption="Results per algorithm"
                head={["Algorithm", "Runs", "Feasible %", "Objective (mean)", "95% interval", "Coverage", "Deadline", "Unscheduled tasks", "Stability SD", "Runtime ms"]}
                rows={e.report.results.map((r) => [r.algorithm, r.runs, r.feasible_percent, f3(r.objective.mean), `${f3(r.objective.ci_low)} to ${f3(r.objective.ci_high)}`, f3(r.coverage.mean), f3(r.deadline.mean), f3(r.unscheduled_tasks.mean), f3(r.stability_sd), r.runtime_ms.mean.toFixed(1)])}
              />
            </div>
          </Card>

          <Card>
            <h3 className="font-extrabold">Comparison</h3>
            <div className="mt-2"><ObjectiveBars results={e.report.results} /></div>
          </Card>

          <Card>
            <h3 className="font-extrabold">Convergence</h3>
            <div className="mt-2"><ConvergenceChart results={e.report.results} /></div>
          </Card>

          <Card>
            <h3 className="font-extrabold">Paired comparisons</h3>
            <p className="mt-1 text-xs text-muted">Difference in objective, first minus second, paired by generated instance. If the interval contains 0, the data do not separate them.</p>
            <div className="mt-2">
              <Table
                caption="Paired comparisons"
                head={["First", "Second", "Mean difference", "95% interval", "First better", "First worse", "Equal"]}
                rows={e.report.paired_vs_baselines.map((p) => [p.algorithm, p.baseline, f3(p.objective_difference.mean), `${f3(p.objective_difference.ci_low)} to ${f3(p.objective_difference.ci_high)}`, p.wins, p.losses, p.ties])}
              />
            </div>
          </Card>

          <Card>
            <h3 className="font-extrabold">Reproducibility</h3>
            <dl className="mt-2 grid gap-x-4 gap-y-1 text-sm sm:grid-cols-[12rem_1fr]">
              <dt className="font-bold">Engine version</dt><dd>{e.meta.engine_version}</dd>
              <dt className="font-bold">Go version</dt><dd>{e.meta.go_version}</dd>
              <dt className="font-bold">Configuration hash</dt><dd className="break-all font-mono text-xs">{e.meta.config_hash}</dd>
              <dt className="font-bold">Dataset</dt><dd>{e.meta.dataset}</dd>
              <dt className="font-bold">Instance seeds</dt><dd>{e.meta.instance_seeds}</dd>
              <dt className="font-bold">Run seeds</dt><dd>{e.meta.run_seed_rule}</dd>
              <dt className="font-bold">Objective weights</dt>
              <dd>{WEIGHT_KEYS.map((k) => `${k} ${e.meta?.objective_weights[k]}`).join(" · ")}</dd>
              <dt className="font-bold">Duration</dt><dd>{(e.meta.duration_ms / 1000).toFixed(1)} s</dd>
            </dl>
            <ul className="mt-2 list-disc pl-5 text-xs text-muted">{e.meta.notes.map((n) => <li key={n}>{n}</li>)}</ul>
          </Card>

          <Card>
            <h3 className="font-extrabold">Export</h3>
            <div className="mt-2 flex flex-wrap gap-2">
              <Button variant="secondary" onClick={() => void exp({ format: "json" })}>Full result (JSON)</Button>
              <Button variant="secondary" onClick={() => void exp({ format: "csv", table: "results" })}>Results (CSV)</Button>
              <Button variant="secondary" onClick={() => void exp({ format: "csv", table: "paired" })}>Paired comparisons (CSV)</Button>
              <Button variant="secondary" onClick={() => void exp({ format: "csv", table: "convergence" })}>Convergence (CSV)</Button>
            </div>
            {exportError && <ErrorBanner>{exportError}</ErrorBanner>}
          </Card>
        </>
      )}
    </div>
  );
}

export function OptlabPage() {
  const qc = useQueryClient();
  const meta = useQuery({ queryKey: keys.meta, queryFn: ({ signal }) => getMeta(signal) });
  const history = useQuery({ queryKey: keys.list, queryFn: ({ signal }) => listExperiments(signal) });
  const [selected, setSelected] = useState<string | null>(null);
  const [banner, setBanner] = useState<string | null>(null);
  const [serverErrors, setServerErrors] = useState<FieldErrors>({});
  const create = useMutation({
    mutationFn: createExperiment,
    onSuccess: (e) => {
      setSelected(e.id);
      void qc.invalidateQueries({ queryKey: keys.list });
    },
    onError: (err) => {
      const d = describeError(err);
      setServerErrors(d.fields);
      setBanner(d.banner);
    },
  });

  const onSubmit = (raw: unknown): FieldErrors => {
    setBanner(null);
    setServerErrors({});
    const r = validate(optlabInputSchema, raw);
    if (r.errors) return r.errors;
    create.mutate(r.data);
    return {};
  };

  if (meta.isPending) return <p role="status" className="text-sm text-muted">Loading…</p>;
  if (meta.isError) return <ErrorBanner>Could not load the Optimisation Research Lab.</ErrorBanner>;
  const items = history.data?.items ?? [];

  return (
    <main className="mx-auto max-w-6xl space-y-4 px-4 py-6 sm:px-6 lg:px-7">
      <PageHeader eyebrow="CampusOS / Learning" title="Optimisation Research Lab" subtitle="Compare scheduling algorithms on generated study weeks. This is an experiment bench, not advice about your own plan." />
      <Card>
        <p className="text-sm">{meta.data.statement}</p>
        <p className="mt-1 text-xs text-muted">Engine version {meta.data.engine_version}. No real student data is used.</p>
      </Card>
      <ConfigForm meta={meta.data} busy={create.isPending} onSubmit={onSubmit} banner={banner} serverErrors={serverErrors} />

      <Card>
        <h2 className="text-lg font-extrabold">Experiment history</h2>
        {history.isError && <ErrorBanner>Could not load your experiments.</ErrorBanner>}
        {items.length === 0 ? (
          <div className="mt-2"><EmptyState>No experiments yet. Configure one above.</EmptyState></div>
        ) : (
          <ul className="mt-2 divide-y divide-line">
            {items.map((s) => (
              <li key={s.id} className="flex flex-wrap items-center justify-between gap-2 py-2 text-sm">
                <span>
                  <strong>{s.name || `${s.workload} workload`}</strong> · {s.algorithms.join(", ")} · {s.instances}×{s.repeats} @ {s.evaluations} · {s.status}
                  {s.best_algorithm ? ` · best ${s.best_algorithm}` : ""} · {when(s.created_at)}
                </span>
                <Button variant="secondary" aria-pressed={selected === s.id} onClick={() => setSelected(s.id)}>{selected === s.id ? "Showing" : "Open"}</Button>
              </li>
            ))}
          </ul>
        )}
      </Card>

      {selected && <ExperimentView key={selected} id={selected} onDeleted={() => setSelected(null)} />}
    </main>
  );
}
