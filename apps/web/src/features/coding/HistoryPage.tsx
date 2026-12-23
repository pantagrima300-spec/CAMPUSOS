import { LANGUAGE_LABELS, summariseSubmission, type Submission } from "@campusos/api-contracts";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { Button, EmptyState, ErrorBanner } from "../../components/ui";
import { deleteSubmission, getSubmission, keys, listSubmissions } from "./api";
import { SubmissionResult, VerdictBadge } from "./shared";

function Row({ s }: { s: Submission }) {
  const qc = useQueryClient();
  const [open, setOpen] = useState(false);
  const full = useQuery({ queryKey: keys.submission(s.id), queryFn: ({ signal }) => getSubmission(s.id, signal), enabled: open });
  const del = useMutation({ mutationFn: () => deleteSubmission(s.id), onSuccess: () => void qc.invalidateQueries({ queryKey: keys.all }) });
  const title = s.kind === "run" ? "Trial run" : (s.problem_title ?? "Deleted problem");
  return (
    <li className="rounded-card border border-line bg-panel p-4 shadow-card">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="min-w-0 flex-1">
          <p className="flex flex-wrap items-center gap-2 font-semibold">{title} <VerdictBadge verdict={s.verdict} /></p>
          <p className="mt-1 text-xs text-muted">{LANGUAGE_LABELS[s.language]} · {summariseSubmission(s)} · {new Date(s.created_at).toLocaleString()}</p>
        </div>
        <div className="flex gap-2">
          <Button variant="secondary" aria-expanded={open} aria-label={`${open ? "Hide" : "Show"} details: ${title}`} onClick={() => setOpen((o) => !o)}>{open ? "Hide" : "Details"}</Button>
          <Button variant="secondary" aria-label={`Delete submission: ${title}`} disabled={del.isPending || s.status !== "done"}
            onClick={() => { if (window.confirm("Delete this submission?")) del.mutate(); }}>Delete</Button>
        </div>
      </div>
      {del.isError && <div className="mt-2"><ErrorBanner>Could not delete that submission.</ErrorBanner></div>}
      {open && full.data && (
        <div className="mt-3 space-y-3">
          <pre className="max-h-64 overflow-auto whitespace-pre rounded-lg bg-soft p-3 font-mono text-xs">{full.data.source}</pre>
          <SubmissionResult s={full.data} />
        </div>
      )}
      {open && full.isPending && <p role="status" className="mt-2 text-sm text-muted">Loading…</p>}
    </li>
  );
}

export function HistoryPage() {
  const q = useQuery({ queryKey: keys.history(), queryFn: ({ signal }) => listSubmissions(undefined, signal) });
  return (
    <>
      {q.isPending && <p role="status" className="text-ink-muted">Loading…</p>}
      {q.isError && <ErrorBanner>We could not load your submissions. Please try again.</ErrorBanner>}
      {q.data && q.data.items.length === 0 && <EmptyState>Nothing submitted yet. Open a problem and press Submit, or do a trial run.</EmptyState>}
      {q.data && q.data.items.length > 0 && <ul className="space-y-3">{q.data.items.map((s) => <Row key={s.id} s={s} />)}</ul>}
    </>
  );
}
