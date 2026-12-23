import { VERDICT_HELP, VERDICT_LABELS, isPass, summariseSubmission, type CodeResult, type Submission } from "@campusos/api-contracts";

export function VerdictBadge({ verdict }: { verdict: string | null }) {
  const label = verdict && verdict in VERDICT_LABELS ? VERDICT_LABELS[verdict as keyof typeof VERDICT_LABELS] : "Pending";
  const tone = isPass(verdict) ? "bg-ok-bg text-ok" : verdict === null || verdict === "skipped" ? "bg-soft text-ink-muted" : "bg-danger-bg text-danger";
  return <span className={`inline-block rounded-full px-2.5 py-0.5 text-xs font-bold ${tone}`}>{label}</span>;
}

function Block({ title, text }: { title: string; text: string }) {
  return (
    <div className="min-w-0">
      <p className="text-xs font-bold text-muted">{title}</p>
      <pre className="mt-1 max-h-40 overflow-auto whitespace-pre-wrap break-words rounded-lg bg-soft p-2 font-mono text-xs">{text === "" ? " " : text}</pre>
    </div>
  );
}

function ResultRow({ r, kind }: { r: CodeResult; kind: Submission["kind"] }) {
  if (kind === "run") {
    return (
      <div className="space-y-2">
        {r.stdout !== "" && <Block title="Output" text={r.stdout} />}
        {r.stderr !== "" && <Block title="Error output" text={r.stderr} />}
        {r.stdout === "" && r.stderr === "" && <p className="text-sm text-muted">The program printed nothing.</p>}
      </div>
    );
  }
  return (
    <li className="rounded-lg border border-line p-3">
      <p className="flex flex-wrap items-center gap-2 text-sm font-bold">
        Test {r.position} <VerdictBadge verdict={r.verdict} />
        {r.verdict !== "skipped" && <span className="text-xs font-normal text-muted">{r.time_ms} ms</span>}
      </p>
      {r.verdict === "skipped" ? (
        <p className="mt-1 text-xs text-muted">Not run: judging stops at the first failing test.</p>
      ) : r.verdict !== "accepted" ? (
        <div className="mt-2 grid gap-2 sm:grid-cols-3">
          <Block title="Input" text={r.input} />
          <Block title="Expected" text={r.expected} />
          <Block title="Your output" text={r.stdout} />
          {r.stderr !== "" && <div className="sm:col-span-3"><Block title="Error output" text={r.stderr} /></div>}
        </div>
      ) : null}
    </li>
  );
}

/** A finished (or in-flight) submission: headline, hint, then per-test detail. */
export function SubmissionResult({ s }: { s: Submission }) {
  const done = s.status === "done";
  const help = s.verdict ? VERDICT_HELP[s.verdict] : undefined;
  return (
    <section aria-label="Result" aria-live="polite" className="rounded-card border border-line bg-panel p-4 shadow-card">
      <p className="flex flex-wrap items-center gap-2 font-bold">
        <VerdictBadge verdict={s.verdict} />
        <span className="text-sm text-muted">{summariseSubmission(s)}</span>
      </p>
      {help && <p className="mt-2 text-sm text-ink-muted">{help}</p>}
      {s.error && <p className="mt-2 text-sm text-danger">{s.error}</p>}
      {done && s.results.length > 0 && (
        s.kind === "run" ? (
          <div className="mt-3">{s.results.map((r) => <ResultRow key={r.position} r={r} kind="run" />)}</div>
        ) : (
          <ul className="mt-3 space-y-2">{s.results.map((r) => <ResultRow key={r.position} r={r} kind="submit" />)}</ul>
        )
      )}
    </section>
  );
}
