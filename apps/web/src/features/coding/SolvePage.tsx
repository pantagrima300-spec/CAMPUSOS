import { CODE_LANGUAGES, LANGUAGE_LABELS, STARTERS, runInputSchema, submitInputSchema, validate, type CodeLanguage } from "@campusos/api-contracts";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState, type KeyboardEvent } from "react";
import { Link, useParams } from "react-router-dom";
import { Button, ErrorBanner, Select } from "../../components/ui";
import { describeError } from "../../lib/forms";
import { getProblem, getStatus, getSubmission, keys, run, submit } from "./api";
import { SubmissionResult } from "./shared";

const LEVEL = ["", "Easy", "Medium", "Hard"];

/** Poll a queued/running submission until the worker has finished it. */
function useLive(id: string | null) {
  return useQuery({
    queryKey: keys.submission(id ?? "none"),
    queryFn: ({ signal }) => getSubmission(id!, signal),
    enabled: id !== null,
    refetchInterval: (q) => (q.state.data?.status === "done" ? false : 1000),
  });
}

export function SolvePage() {
  const { id = "" } = useParams();
  const qc = useQueryClient();
  const problem = useQuery({ queryKey: keys.problem(id), queryFn: ({ signal }) => getProblem(id, signal) });
  const status = useQuery({ queryKey: keys.status, queryFn: ({ signal }) => getStatus(signal) });
  const [language, setLanguage] = useState<CodeLanguage>("python");
  const [sources, setSources] = useState<Partial<Record<CodeLanguage, string>>>({});
  const [stdin, setStdin] = useState("");
  const [subId, setSubId] = useState<string | null>(null);
  const [banner, setBanner] = useState<string | null>(null);
  const live = useLive(subId);

  const source = sources[language] ?? STARTERS[language];
  const enabled = status.data?.enabled ?? false;
  const inFlight = subId !== null && live.data?.status !== "done";

  const start = useMutation({
    mutationFn: (kind: "run" | "submit") => {
      const base = { language, source };
      if (kind === "run") {
        const r = validate(runInputSchema, { ...base, stdin });
        if (r.errors) throw new Error(Object.values(r.errors)[0]);
        return run(r.data);
      }
      const r = validate(submitInputSchema, base);
      if (r.errors) throw new Error(Object.values(r.errors)[0]);
      return submit(id, r.data);
    },
    onSuccess: (s) => {
      setBanner(null);
      setSubId(s.id);
      qc.setQueryData(keys.submission(s.id), s);
      void qc.invalidateQueries({ queryKey: ["coding", "history"] });
    },
    onError: (e) => setBanner(e instanceof Error && !("fields" in e) ? e.message : describeError(e).banner),
  });
  // Refresh the problem's solved/attempt counters once a judged run finishes.
  if (live.data?.status === "done" && live.data.kind === "submit") void qc.invalidateQueries({ queryKey: keys.problems });

  const onKey = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (e.key !== "Tab" || e.shiftKey || e.ctrlKey || e.metaKey || e.altKey) return;
    e.preventDefault(); // keep focus in the editor and insert two spaces; Escape then Tab leaves it
    const t = e.currentTarget;
    const { selectionStart: a, selectionEnd: b } = t;
    setSources((p) => ({ ...p, [language]: source.slice(0, a) + "  " + source.slice(b) }));
    requestAnimationFrame(() => t.setSelectionRange(a + 2, a + 2));
  };

  if (problem.isPending) return <p role="status" className="text-ink-muted">Loading…</p>;
  if (problem.isError || !problem.data) return <ErrorBanner>We could not find that problem.</ErrorBanner>;
  const p = problem.data;

  return (
    <div className="grid gap-6 lg:grid-cols-2">
      <section aria-label="Problem">
        <Link to="/coding" className="text-sm font-bold text-brand-600">← All problems</Link>
        <h2 className="mt-2 text-xl font-extrabold">{p.title}</h2>
        <p className="mt-1 text-xs text-muted">{LEVEL[p.difficulty]} · {p.time_limit_ms} ms · {p.memory_mb} MB · {p.tests.length} tests</p>
        <p className="mt-3 whitespace-pre-wrap break-words text-sm">{p.statement}</p>
        <h3 className="mt-5 text-sm font-bold">Your test cases</h3>
        <ul className="mt-2 space-y-2">
          {p.tests.map((t) => (
            <li key={t.id} className="rounded-lg border border-line p-2 text-xs">
              <span className="font-bold">Test {t.position}</span>
              <pre className="mt-1 whitespace-pre-wrap break-words font-mono">{t.input === "" ? "(no input)" : t.input}</pre>
              <pre className="whitespace-pre-wrap break-words font-mono text-muted">→ {t.expected_output}</pre>
            </li>
          ))}
        </ul>
      </section>

      <section aria-label="Editor" className="min-w-0 space-y-3">
        <div className="flex flex-wrap items-end gap-3">
          <Select label="Language" value={language} onChange={(e) => setLanguage(e.target.value as CodeLanguage)}>
            {CODE_LANGUAGES.map((l) => <option key={l} value={l}>{LANGUAGE_LABELS[l]}</option>)}
          </Select>
        </div>
        <div>
          <label htmlFor="code" className="block text-sm font-bold">Code</label>
          <textarea id="code" value={source} onChange={(e) => setSources((s) => ({ ...s, [language]: e.target.value }))} onKeyDown={onKey}
            spellCheck={false} autoCapitalize="off" autoCorrect="off" rows={16} aria-describedby="code-hint"
            className="mt-1 block w-full rounded-lg border border-line bg-soft px-3 py-2 font-mono text-sm text-ink" />
          <p id="code-hint" className="mt-1 text-xs text-muted">Read from standard input and print to standard output. Tab inserts spaces; press Escape then Tab to move on. Up to 16 KB.</p>
        </div>
        <div>
          <label htmlFor="stdin" className="block text-sm font-bold">Custom input for a trial run</label>
          <textarea id="stdin" value={stdin} onChange={(e) => setStdin(e.target.value)} rows={3} spellCheck={false}
            className="mt-1 block w-full rounded-lg border border-line bg-soft px-3 py-2 font-mono text-sm text-ink" />
        </div>
        {banner && <ErrorBanner>{banner}</ErrorBanner>}
        {!enabled && status.data && <p className="text-sm text-warn">Running code is unavailable right now.</p>}
        <div className="flex flex-wrap gap-2">
          <Button variant="secondary" disabled={!enabled || start.isPending || inFlight} onClick={() => start.mutate("run")}>Run with my input</Button>
          <Button disabled={!enabled || start.isPending || inFlight} onClick={() => start.mutate("submit")}>Submit against all tests</Button>
        </div>
        {live.isError && <ErrorBanner>We lost contact while waiting for the result. Open Submissions to see it.</ErrorBanner>}
        {live.data && <SubmissionResult s={live.data} />}
      </section>
    </div>
  );
}
