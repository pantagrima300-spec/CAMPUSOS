import { DIFFICULTY_LABELS, KIND_LABELS, QUESTION_KINDS, SOURCE_KINDS, SOURCE_LABELS, scorePercent, sessionInputSchema, validate } from "@campusos/api-contracts";
import { useMutation, useQuery } from "@tanstack/react-query";
import { useState, type FormEvent } from "react";
import { Link, useNavigate } from "react-router-dom";
import { Button, Card, EmptyState, ErrorBanner, Field, Select } from "../../components/ui";
import { describeError, type FieldErrors } from "../../lib/forms";
import { createSession, getFacets, getSuggestions, getTopicEstimates, keys, listCollections, listSessions, startSuggested } from "./api";

const when = (iso: string) => new Date(iso).toLocaleString(undefined, { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" });

function StartForm() {
  const nav = useNavigate();
  const facets = useQuery({ queryKey: keys.facets, queryFn: ({ signal }) => getFacets(signal) });
  const collections = useQuery({ queryKey: keys.collections, queryFn: ({ signal }) => listCollections(signal) });
  const [v, setV] = useState({ collection_id: "", subject_id: "", unit: "", kind: "", difficulty: "0", source_kind: "", source_year: "0", tag: "", bookmarked: false, needs_revision: false, time_limit_minutes: "0", count: "10", order: "random" });
  const [errors, setErrors] = useState<FieldErrors>({});
  const [banner, setBanner] = useState<string | null>(null);
  const set = (k: keyof typeof v, val: string | boolean) => setV((p) => ({ ...p, [k]: val }));
  const start = useMutation({
    mutationFn: createSession,
    onSuccess: (s) => nav(`/practice/session/${s.id}`),
    onError: (e) => {
      const d = describeError(e);
      setErrors(d.fields);
      setBanner(d.fields.filters ?? d.banner);
    },
  });
  const subject = facets.data?.subjects.find((s) => s.subject_id === v.subject_id);

  const submit = (e: FormEvent) => {
    e.preventDefault();
    setBanner(null);
    const r = validate(sessionInputSchema, {
      ...v,
      difficulty: Number(v.difficulty),
      source_year: Number(v.source_year),
      count: Number(v.count),
      time_limit_minutes: Number(v.time_limit_minutes),
    });
    if (r.errors) return setErrors(r.errors);
    setErrors({});
    start.mutate(r.data);
  };

  if (facets.isPending) return <p role="status" className="text-ink-muted">Loading…</p>;
  if (facets.isError) return <ErrorBanner>We could not load your question bank. Please refresh the page.</ErrorBanner>;
  if (facets.data.total === 0)
    return (
      <EmptyState>
        Your question bank is empty, so there is nothing to practise yet.{" "}
        <Link to="/practice/questions" className="font-bold text-brand underline">Add your first question</Link>
      </EmptyState>
    );

  return (
    <Card>
      <form onSubmit={submit} noValidate aria-label="Start a practice session" className="space-y-4">
        <h2 className="text-lg font-extrabold">Start a practice session</h2>
        <p className="text-sm text-muted">{facets.data.total} question{facets.data.total === 1 ? "" : "s"} in your bank. Choose what to draw from; leave a filter on &quot;Any&quot; to include everything.</p>
        {banner && <ErrorBanner>{banner}</ErrorBanner>}
        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
          {(collections.data?.items.length ?? 0) > 0 && (
            <Select label="Collection" value={v.collection_id} onChange={(e) => set("collection_id", e.target.value)}>
              <option value="">Any collection</option>
              {collections.data?.items.map((c) => <option key={c.id} value={c.id}>{c.name} ({c.questions})</option>)}
            </Select>
          )}
          <Select label="Subject" value={v.subject_id} onChange={(e) => setV((p) => ({ ...p, subject_id: e.target.value, unit: "" }))}>
            <option value="">Any subject</option>
            {facets.data.subjects.map((s) => <option key={s.subject_id} value={s.subject_id}>{s.name} ({s.total})</option>)}
          </Select>
          <Select label="Unit" value={v.unit} onChange={(e) => set("unit", e.target.value)} disabled={!subject || subject.units.length === 0}>
            <option value="">Any unit</option>
            {subject?.units.map((u) => <option key={u.name} value={u.name}>{u.name} ({u.count})</option>)}
          </Select>
          <Select label="Type" value={v.kind} onChange={(e) => set("kind", e.target.value)}>
            <option value="">Any type</option>
            {QUESTION_KINDS.map((k) => <option key={k} value={k}>{KIND_LABELS[k]}</option>)}
          </Select>
          <Select label="Difficulty" value={v.difficulty} onChange={(e) => set("difficulty", e.target.value)}>
            <option value="0">Any difficulty</option>
            {[1, 2, 3].map((d) => <option key={d} value={d}>{DIFFICULTY_LABELS[d]}</option>)}
          </Select>
          <Select label="Source" value={v.source_kind} onChange={(e) => set("source_kind", e.target.value)}>
            <option value="">Any source</option>
            {SOURCE_KINDS.map((k) => <option key={k} value={k}>{SOURCE_LABELS[k]}</option>)}
          </Select>
          <Select label="Exam year" value={v.source_year} onChange={(e) => set("source_year", e.target.value)}>
            <option value="0">Any year</option>
            {facets.data.years.map((y) => <option key={y} value={y}>{y}</option>)}
          </Select>
          <Select label="Tag" value={v.tag} onChange={(e) => set("tag", e.target.value)}>
            <option value="">Any tag</option>
            {facets.data.tags.map((t) => <option key={t.tag} value={t.tag}>{t.tag} ({t.count})</option>)}
          </Select>
          <Field label="How many questions" type="number" min={1} max={50} value={v.count} onChange={(e) => set("count", e.target.value)} error={errors.count} />
          <Field label="Time limit in minutes (0 = none)" type="number" min={0} max={180} value={v.time_limit_minutes} onChange={(e) => set("time_limit_minutes", e.target.value)} error={errors.time_limit_minutes} hint="The clock starts when the session starts and keeps running if you leave." />
          <Select label="Order" value={v.order} onChange={(e) => set("order", e.target.value)}>
            <option value="random">Random</option>
            <option value="needs_work">Needs work first</option>
          </Select>
        </div>
        <label className="flex min-h-10 items-center gap-2 text-sm font-semibold">
          <input type="checkbox" checked={v.bookmarked} onChange={(e) => set("bookmarked", e.target.checked)} className="size-4" />
          Bookmarked questions only
        </label>
        <label className="flex min-h-10 items-center gap-2 text-sm font-semibold">
          <input type="checkbox" checked={v.needs_revision} onChange={(e) => set("needs_revision", e.target.checked)} className="size-4" />
          Only questions I last got wrong ({facets.data.needs_revision})
        </label>
        <p className="text-xs text-muted">&quot;Needs work first&quot; puts questions you last got wrong first, then ones you have not tried, then ones you last got right.</p>
        <Button type="submit" disabled={start.isPending}>Start practising</Button>
      </form>
    </Card>
  );
}

function History() {
  const q = useQuery({ queryKey: keys.sessions, queryFn: ({ signal }) => listSessions(signal) });
  if (q.isPending || q.isError || q.data.items.length === 0) return null;
  return (
    <section aria-labelledby="history-h" className="mt-8">
      <h2 id="history-h" className="text-lg font-extrabold">Recent sessions</h2>
      <ul className="mt-3 space-y-2">
        {q.data.items.map((s) => {
          const pct = scorePercent(s.summary);
          return (
            <li key={s.id} className="flex flex-wrap items-center justify-between gap-3 rounded-card border border-line bg-panel p-4 shadow-card">
              <div>
                <p className="font-bold">{when(s.created_at)} · {s.summary.total} questions</p>
                <p className="text-sm text-muted">
                  {s.status === "completed" ? "Completed" : "In progress"} · {s.summary.answered}/{s.summary.total} answered
                  {pct !== null && ` · ${s.summary.correct} correct (${pct}%)`}
                </p>
              </div>
              <Link to={`/practice/session/${s.id}`} className="text-sm font-bold text-brand underline">{s.status === "completed" ? "Review" : "Resume"}</Link>
            </li>
          );
        })}
      </ul>
    </section>
  );
}

function Suggested() {
  const nav = useNavigate();
  const [error, setError] = useState<string | null>(null);
  const q = useQuery({ queryKey: keys.adaptive(""), queryFn: ({ signal }) => getSuggestions("", signal) });
  const start = useMutation({
    mutationFn: () => startSuggested(""),
    onSuccess: (r) => nav(`/practice/session/${r.session_id}`),
    onError: (e) => setError(describeError(e).banner ?? "Could not start the session."),
  });
  if (q.isPending || q.isError || q.data.considered === 0) return null;
  return (
    <section aria-labelledby="next-h" className="mb-6">
      <Card>
        <h2 id="next-h" className="text-lg font-extrabold">Suggested next</h2>
        <p className="mt-1 text-sm text-muted">{q.data.statement}</p>
        {q.data.due_for_review > 0 && <p className="mt-2 text-sm font-bold">{q.data.due_for_review} question{q.data.due_for_review === 1 ? " is" : "s are"} due for review on your spaced-repetition schedule.</p>}
        {error && <div className="mt-3"><ErrorBanner>{error}</ErrorBanner></div>}
        {q.data.items.length === 0 ? (
          <p className="mt-3 text-sm">Nothing stands out right now: everything you have answered recently was right and nothing else is waiting. Add questions or start a session above.</p>
        ) : (
          <>
            <ol className="mt-3 space-y-3">
              {q.data.items.map((it) => (
                <li key={it.question_id} className="rounded-lg bg-soft px-4 py-3">
                  <p className="font-semibold">{it.prompt}</p>
                  <p className="text-xs font-bold text-muted">{it.subject_name}{it.topics.length > 0 && ` · ${it.topics.join(", ")}`}</p>
                  <ul className="mt-1 list-disc pl-5 text-sm">
                    {it.reasons.map((r) => <li key={r.code}>{r.text}</li>)}
                  </ul>
                </li>
              ))}
            </ol>
            <div className="mt-4"><Button onClick={() => start.mutate()} disabled={start.isPending}>Practise these {q.data.items.length}</Button></div>
          </>
        )}
      </Card>
    </section>
  );
}

function TopicEstimates() {
  const q = useQuery({ queryKey: keys.topicEstimates, queryFn: ({ signal }) => getTopicEstimates(signal) });
  if (q.isPending || q.isError || q.data.items.length === 0) return null;
  return (
    <section aria-labelledby="est-h" className="mb-6">
      <Card>
        <h2 id="est-h" className="text-lg font-extrabold">Topic estimates</h2>
        <p className="mt-1 text-sm text-muted">{q.data.statement}</p>
        <ul className="mt-3 space-y-2">
          {q.data.items.map((t) => (
            <li key={t.node_id} className="rounded-lg bg-soft px-4 py-3 text-sm">
              <p className="font-bold">{t.title}</p>
              {t.enough_evidence && t.estimate !== null ? (
                <p>Roughly {t.estimate}% right recently; the range is {t.low}% to {t.high}% from {t.attempts} answer{t.attempts === 1 ? "" : "s"}.</p>
              ) : (
                <p>Not enough answers yet for an estimate (needs {q.data.min_evidence}; you have {t.attempts}).</p>
              )}
              {t.confident_errors > 0 && <p>{t.confident_errors} wrong while very sure: worth re-checking.</p>}
              {t.guessed_right > 0 && <p>{t.guessed_right} right while guessing.</p>}
              {t.due_now > 0 && <p>{t.due_now} linked question{t.due_now === 1 ? " is" : "s are"} due for review.</p>}
            </li>
          ))}
        </ul>
      </Card>
    </section>
  );
}

export function PracticeHome() {
  return (
    <>
      <Suggested />
      <TopicEstimates />
      <StartForm />
      <History />
    </>
  );
}
