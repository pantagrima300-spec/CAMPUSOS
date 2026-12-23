import { problemInputSchema, validate, type Problem, type ProblemInput } from "@campusos/api-contracts";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState, type FormEvent } from "react";
import { Button, Card, ErrorBanner, Field, Select } from "../../components/ui";
import { describeError, type FieldErrors } from "../../lib/forms";
import { createProblem, keys, updateProblem } from "./api";

function Area({ label, value, onChange, rows = 3, error, mono }: { label: string; value: string; onChange: (v: string) => void; rows?: number; error?: string | undefined; mono?: boolean }) {
  const id = `pa-${label.replace(/\W+/g, "-").toLowerCase()}`;
  return (
    <div>
      <label htmlFor={id} className="block text-sm font-bold">{label}</label>
      <textarea id={id} rows={rows} value={value} onChange={(e) => onChange(e.target.value)} aria-invalid={error ? true : undefined} spellCheck={false}
        className={`mt-1 block w-full rounded-lg border border-line bg-soft px-3 py-2 text-sm text-ink aria-[invalid=true]:border-danger ${mono ? "font-mono" : ""}`} />
      {error && <p className="mt-1 text-xs font-medium text-danger">{error}</p>}
    </div>
  );
}

interface TestDraft { input: string; expected_output: string }

/** Add or edit one of your own problems. You write every test, so you can see all of them while solving. */
export function ProblemForm({ existing, onDone }: { existing?: Problem | undefined; onDone: () => void }) {
  const qc = useQueryClient();
  const [v, setV] = useState({
    title: existing?.title ?? "",
    statement: existing?.statement ?? "",
    difficulty: String(existing?.difficulty ?? 2),
    time_limit_ms: String(existing?.time_limit_ms ?? 2000),
    memory_mb: String(existing?.memory_mb ?? 128),
  });
  const [tests, setTests] = useState<TestDraft[]>(existing?.tests.length ? existing.tests.map((t) => ({ input: t.input, expected_output: t.expected_output })) : [{ input: "", expected_output: "" }]);
  const [errors, setErrors] = useState<FieldErrors>({});
  const [banner, setBanner] = useState<string | null>(null);
  const [testError, setTestError] = useState<string | null>(null);

  const save = useMutation({
    mutationFn: (body: ProblemInput) => (existing ? updateProblem(existing.id, body) : createProblem(body)),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: keys.all });
      onDone();
    },
    onError: (e) => {
      const d = describeError(e);
      setErrors(d.fields);
      setBanner(d.banner);
    },
  });

  const submit = (e: FormEvent) => {
    e.preventDefault();
    setBanner(null);
    setTestError(null);
    const r = validate(problemInputSchema, { ...v, difficulty: Number(v.difficulty), time_limit_ms: Number(v.time_limit_ms), memory_mb: Number(v.memory_mb), tests });
    if (r.errors) {
      setErrors(r.errors);
      if (r.errors.tests) setTestError(r.errors.tests);
      return;
    }
    setErrors({});
    save.mutate(r.data);
  };
  const set = (k: keyof typeof v, val: string) => setV((p) => ({ ...p, [k]: val }));
  const setTest = (i: number, patch: Partial<TestDraft>) => setTests((p) => p.map((t, j) => (j === i ? { ...t, ...patch } : t)));

  return (
    <Card>
      <form onSubmit={submit} noValidate aria-label={existing ? "Edit problem" : "Add a problem"} className="space-y-4">
        <h2 className="text-lg font-extrabold">{existing ? "Edit problem" : "Add a problem"}</h2>
        {banner && <ErrorBanner>{banner}</ErrorBanner>}
        <Field label="Title" value={v.title} onChange={(e) => set("title", e.target.value)} error={errors.title} maxLength={120} />
        <Area label="Problem statement" value={v.statement} onChange={(x) => set("statement", x)} rows={5} error={errors.statement} />
        <div className="grid gap-3 sm:grid-cols-3">
          <Select label="Difficulty" value={v.difficulty} onChange={(e) => set("difficulty", e.target.value)}>
            <option value="1">Easy</option>
            <option value="2">Medium</option>
            <option value="3">Hard</option>
          </Select>
          <Field label="Time limit (ms)" type="number" inputMode="numeric" value={v.time_limit_ms} onChange={(e) => set("time_limit_ms", e.target.value)} error={errors.time_limit_ms} hint="500 to 10000" />
          <Field label="Memory limit (MB)" type="number" inputMode="numeric" value={v.memory_mb} onChange={(e) => set("memory_mb", e.target.value)} error={errors.memory_mb} hint="32 to 256" />
        </div>
        <fieldset className="space-y-3">
          <legend className="text-sm font-bold">Test cases</legend>
          <p className="text-xs text-muted">Output is compared exactly, except that trailing spaces and trailing blank lines are ignored. Only add outputs you have verified yourself.</p>
          {testError && <p role="alert" className="text-xs font-medium text-danger">{testError}</p>}
          {tests.map((t, i) => (
            <div key={i} className="rounded-lg border border-line p-3">
              <div className="grid gap-3 sm:grid-cols-2">
                <Area label={`Test ${i + 1} input`} value={t.input} onChange={(x) => setTest(i, { input: x })} rows={3} mono />
                <Area label={`Test ${i + 1} expected output`} value={t.expected_output} onChange={(x) => setTest(i, { expected_output: x })} rows={3} mono />
              </div>
              {tests.length > 1 && (
                <Button type="button" variant="secondary" className="mt-2" aria-label={`Remove test ${i + 1}`} onClick={() => setTests((p) => p.filter((_, j) => j !== i))}>Remove test</Button>
              )}
            </div>
          ))}
          {tests.length < 30 && <Button type="button" variant="secondary" onClick={() => setTests((p) => [...p, { input: "", expected_output: "" }])}>Add a test</Button>}
        </fieldset>
        <div className="flex gap-2">
          <Button type="submit" disabled={save.isPending}>{save.isPending ? "Saving…" : "Save problem"}</Button>
          <Button type="button" variant="secondary" onClick={onDone}>Cancel</Button>
        </div>
      </form>
    </Card>
  );
}
