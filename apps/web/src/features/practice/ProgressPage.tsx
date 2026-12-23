import { KIND_LABELS, type Progress, type QuestionKind } from "@campusos/api-contracts";
import { useMutation, useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { useNavigate } from "react-router-dom";
import { Button, Card, EmptyState, ErrorBanner, Select } from "../../components/ui";
import { describeError } from "../../lib/forms";
import { NeedsSubjects } from "../academics/shared";
import { createSession, getProgress, keys } from "./api";

const pct = (n: number | null) => (n === null ? "–" : `${n}%`);

function Tile({ label, value, note }: { label: string; value: string; note?: string }) {
  return (
    <div className="rounded-card border border-line bg-panel p-4 shadow-card">
      <p className="text-xs font-bold text-muted">{label}</p>
      <p className="mt-1 text-2xl font-extrabold">{value}</p>
      {note && <p className="mt-1 text-xs text-muted">{note}</p>}
    </div>
  );
}

function Days({ daily }: { daily: Progress["daily"] }) {
  const max = Math.max(1, ...daily.map((d) => d.attempts));
  return (
    <figure aria-label="Answers per day, last 30 days (UTC days)">
      <div className="flex h-24 items-end gap-0.5" role="img" aria-label={`Answers per day over the last ${daily.length} days: ${daily.reduce((s, d) => s + d.attempts, 0)} in total`}>
        {daily.map((d) => (
          <div key={d.date} title={`${d.date}: ${d.attempts} answered, ${d.correct} right`} className="flex-1 rounded-t bg-brand-600/70" style={{ height: `${d.attempts === 0 ? 2 : Math.max(8, (d.attempts / max) * 100)}%`, opacity: d.attempts === 0 ? 0.25 : 1 }} />
        ))}
      </div>
      <figcaption className="mt-1 text-xs text-muted">Answers per day, last {daily.length} days (days are counted in UTC).</figcaption>
    </figure>
  );
}

function View({ subject }: { subject: string }) {
  const nav = useNavigate();
  const q = useQuery({ queryKey: keys.progress(subject), queryFn: ({ signal }) => getProgress(subject, signal) });
  const [error, setError] = useState<string | null>(null);
  const revise = useMutation({
    mutationFn: () => createSession({ subject_id: subject, topic_id: "", unit: "", kind: "", difficulty: 0, source_kind: "", source_year: 0, tag: "", bookmarked: false, collection_id: "", needs_revision: true, time_limit_minutes: 0, count: 10, order: "random" }),
    onSuccess: (s) => nav(`/practice/session/${s.id}`),
    onError: (e) => setError(describeError(e).fields.filters ?? describeError(e).banner ?? "Could not start a revision session."),
  });
  if (q.isPending) return <p role="status" className="text-ink-muted">Loading…</p>;
  if (q.isError) return <ErrorBanner>We could not load your progress.</ErrorBanner>;
  const p = q.data;
  if (p.overall.attempts === 0) return <EmptyState>No practice answers yet. Start a session and your progress will appear here.</EmptyState>;
  const o = p.overall;
  return (
    <div className="space-y-4">
      <p role="note" className="rounded-lg bg-soft px-4 py-3 text-sm">{p.statement}</p>
      <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
        <Tile label="Answers given" value={String(o.attempts)} note={`${o.questions_attempted} different questions`} />
        <Tile label="Right across all answers" value={pct(o.accuracy)} note={`${o.correct} of ${o.attempts}`} />
        <Tile label="Right last time" value={`${o.currently_right} of ${o.questions_attempted}`} note="by each question's most recent answer" />
        <Tile label="Days practised (last 30)" value={String(o.active_days)} note={o.avg_seconds !== null ? `about ${o.avg_seconds}s per answer (device-reported)` : undefined} />
      </div>
      <Card>
        <Days daily={p.daily} />
      </Card>
      <Card>
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h2 className="text-lg font-extrabold">To revise</h2>
            <p className="text-sm text-muted">{o.needs_revision === 0 ? "Every question you have tried was right last time." : `${o.needs_revision} question${o.needs_revision === 1 ? "" : "s"} you got wrong last time.`}</p>
          </div>
          <Button onClick={() => revise.mutate()} disabled={o.needs_revision === 0 || revise.isPending}>Practise what I got wrong</Button>
        </div>
        {error && <div className="mt-3"><ErrorBanner>{error}</ErrorBanner></div>}
      </Card>
      <Card>
        <h2 className="text-lg font-extrabold">By subject</h2>
        <table className="mt-2 w-full text-left text-sm">
          <thead><tr className="text-xs text-muted"><th className="py-1">Subject</th><th>In bank</th><th>Tried</th><th>Right</th><th>To revise</th></tr></thead>
          <tbody>
            {p.subjects.map((s) => (
              <tr key={s.subject_id} className="border-t border-line"><td className="py-1 font-semibold">{s.name}</td><td>{s.bank}</td><td>{s.attempted}</td><td>{pct(s.accuracy)} ({s.attempts} answers)</td><td>{s.needs_revision}</td></tr>
            ))}
          </tbody>
        </table>
        <h3 className="mt-4 text-sm font-extrabold">By question type</h3>
        <ul className="mt-1 text-sm">{p.kinds.map((k) => <li key={k.kind}>{KIND_LABELS[k.kind as QuestionKind] ?? k.kind}: {pct(k.accuracy)} of {k.attempts} answers</li>)}</ul>
        <h3 className="mt-4 text-sm font-extrabold">Units to look at</h3>
        {p.weak_units.length === 0 ? <p className="text-sm text-muted">No unit has 3 or more answers yet, so none can be compared fairly.</p> : (
          <ul className="mt-1 text-sm">{p.weak_units.map((u) => <li key={`${u.subject_id}-${u.unit}`}>{u.subject_name} · {u.unit}: {u.accuracy}% right over {u.attempts} answers</li>)}</ul>
        )}
      </Card>
    </div>
  );
}

function Inner({ subjects }: { subjects: { id: string; name: string }[] }) {
  const [subject, setSubject] = useState("");
  return (
    <>
      <div className="mb-4 max-w-xs">
        <Select label="Subject" value={subject} onChange={(e) => setSubject(e.target.value)}>
          <option value="">All subjects</option>
          {subjects.map((s) => <option key={s.id} value={s.id}>{s.name}</option>)}
        </Select>
      </div>
      <View subject={subject} />
    </>
  );
}

export function ProgressPage() {
  return <NeedsSubjects>{(subjects) => <Inner subjects={subjects} />}</NeedsSubjects>;
}
