import type { Problem } from "@campusos/api-contracts";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { Link } from "react-router-dom";
import { Button, EmptyState, ErrorBanner } from "../../components/ui";
import { deleteProblem, getProblem, keys, listProblems } from "./api";
import { ProblemForm } from "./ProblemForm";

const LEVEL = ["", "Easy", "Medium", "Hard"];

function Row({ p, onEdit }: { p: Problem; onEdit: (p: Problem) => void }) {
  const qc = useQueryClient();
  const del = useMutation({ mutationFn: () => deleteProblem(p.id), onSuccess: () => void qc.invalidateQueries({ queryKey: keys.all }) });
  const edit = useMutation({ mutationFn: () => getProblem(p.id), onSuccess: onEdit });
  return (
    <li className="rounded-card border border-line bg-panel p-4 shadow-card">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0 flex-1">
          <p className="font-semibold">{p.title}</p>
          <p className="mt-1 text-xs text-muted">
            {LEVEL[p.difficulty]} · {p.test_count} test{p.test_count === 1 ? "" : "s"} · {p.time_limit_ms} ms · {p.memory_mb} MB ·{" "}
            {p.attempts === 0 ? "Not attempted" : p.solved ? "Solved" : `${p.attempts} attempt${p.attempts === 1 ? "" : "s"}, not solved yet`}
          </p>
        </div>
        <div className="flex flex-wrap gap-2">
          <Link to={`/coding/problem/${p.id}`} className="inline-flex min-h-10 items-center rounded-lg bg-brand-600 px-4 text-sm font-bold text-white hover:bg-brand-hover" aria-label={`Solve: ${p.title}`}>Solve</Link>
          <Button variant="secondary" aria-label={`Edit: ${p.title}`} disabled={edit.isPending} onClick={() => edit.mutate()}>Edit</Button>
          <Button variant="secondary" aria-label={`Delete: ${p.title}`} disabled={del.isPending}
            onClick={() => { if (window.confirm("Delete this problem and its tests? Your past submissions stay in your history.")) del.mutate(); }}>Delete</Button>
        </div>
      </div>
      {(del.isError || edit.isError) && <div className="mt-2"><ErrorBanner>That did not work. Please try again.</ErrorBanner></div>}
    </li>
  );
}

export function ProblemsPage() {
  const [editing, setEditing] = useState<Problem | "new" | null>(null);
  const q = useQuery({ queryKey: keys.problems, queryFn: ({ signal }) => listProblems(signal) });
  return (
    <>
      {editing === null && <div className="mb-4"><Button onClick={() => setEditing("new")}>Add a problem</Button></div>}
      {editing !== null && (
        <div className="mb-4">
          <ProblemForm key={editing === "new" ? "new" : editing.id} existing={editing === "new" ? undefined : editing} onDone={() => setEditing(null)} />
        </div>
      )}
      {q.isPending && <p role="status" className="text-ink-muted">Loading…</p>}
      {q.isError && <ErrorBanner>We could not load your problems. Please try again.</ErrorBanner>}
      {q.data && q.data.items.length === 0 && <EmptyState>No problems yet. CampusOS ships none: add one from a textbook, a lab sheet or your own idea, with test cases whose answers you have checked.</EmptyState>}
      {q.data && q.data.items.length > 0 && <ul className="space-y-3">{q.data.items.map((p) => <Row key={p.id} p={p} onEdit={setEditing} />)}</ul>}
    </>
  );
}
