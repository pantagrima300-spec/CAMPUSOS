import type { GoalKind, ShareableMetric } from "@campusos/api-contracts";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { Link } from "react-router-dom";
import { Button, Card, EmptyState, ErrorBanner, Field, PageHeader, Select } from "../../components/ui";
import { listSubjects } from "../academics/api";
import { describeError } from "../../lib/forms";
import { createGoal, deleteGoal, getProfile, getRevision, getSharing, keys, listGoals, setSharing } from "./api";

const weekLabel = (iso: string) => new Date(iso + "T00:00:00Z").toLocaleDateString(undefined, { day: "numeric", month: "short", timeZone: "UTC" });

function Section({ title, children, how }: { title: string; children: React.ReactNode; how?: { definition: string; source: string; min_evidence: string }[] }) {
  return (
    <Card className="space-y-3">
      <h2 className="text-lg font-extrabold">{title}</h2>
      {children}
      {how && how.length > 0 && (
        <details className="text-sm">
          <summary className="cursor-pointer font-semibold text-brand-700">How this is calculated</summary>
          <ul className="mt-2 space-y-2 text-ink-muted">
            {how.map((m) => (
              <li key={m.definition}>
                {m.definition}
                <br />
                <span className="text-xs">Source: {m.source}. Needs: {m.min_evidence}.</span>
              </li>
            ))}
          </ul>
        </details>
      )}
    </Card>
  );
}

function Suggestions({ how }: { how: { definition: string; source: string; min_evidence: string }[] }) {
  const q = useQuery({ queryKey: keys.revision, queryFn: getRevision });
  if (q.isLoading) return <p role="status">Loading suggestions…</p>;
  if (q.error || !q.data) return <ErrorBanner>{describeError(q.error).banner}</ErrorBanner>;
  const r = q.data;
  return (
    <Section title="Worth revising" how={how}>
      {r.items.length === 0 ? (
        <EmptyState>
          Nothing to suggest right now. Suggestions appear when a topic you practised looks weak (at least 3 answers) or has questions past their review date.
          {r.considered === 0 && " Link practice questions to confirmed Knowledge Graph topics so your answers can be matched to topics."}
        </EmptyState>
      ) : (
        <ul className="space-y-2">
          {r.items.map((s) => (
            <li key={s.topic_id} className="rounded-xl border border-line p-3">
              <p className="font-bold">
                {s.topic} <span className="text-sm font-normal text-ink-muted">· {s.subject}</span>
              </p>
              <p className="text-sm">{s.text}</p>
              <p className="mt-1 text-xs text-ink-muted">
                {s.reason === "weak" ? "Based on recent answers" : "Based on review dates"} ·{" "}
                <Link className="font-semibold text-brand-700 underline" to="/planner">Add a session in the planner</Link>
              </p>
            </li>
          ))}
        </ul>
      )}
      {(r.not_linked > 0 || r.already_planned > 0) && (
        <p className="text-xs text-ink-muted">
          {r.already_planned > 0 && `${r.already_planned} more weak or due topic(s) already have a planned session. `}
          {r.not_linked > 0 && `${r.not_linked} more are not linked to a planner topic, so they cannot be planned from here.`}
        </p>
      )}
      <p className="text-xs text-ink-muted">{r.statement}</p>
    </Section>
  );
}

const STATUS_TEXT = { upcoming: "Not started yet", active: "In progress", met: "Reached", missed: "Date passed, not reached" } as const;

function Goals() {
  const qc = useQueryClient();
  const q = useQuery({ queryKey: keys.goals, queryFn: listGoals });
  const subjects = useQuery({ queryKey: ["academics", "subjects"], queryFn: () => listSubjects() });
  const [kind, setKind] = useState<GoalKind>("study_minutes");
  const [subject, setSubject] = useState("");
  const [target, setTarget] = useState("");
  const [due, setDue] = useState("");
  const [title, setTitle] = useState("");
  const add = useMutation({
    mutationFn: () => createGoal({ kind, target: Number(target), due_date: due, ...(title.trim() ? { title: title.trim() } : {}), ...(kind === "topics_done" ? { subject_id: subject } : {}) }),
    onSuccess: () => {
      setTarget("");
      setDue("");
      setTitle("");
      void qc.invalidateQueries({ queryKey: keys.goals });
    },
  });
  const remove = useMutation({ mutationFn: (id: string) => deleteGoal(id), onSuccess: () => qc.invalidateQueries({ queryKey: keys.goals }) });
  if (q.isLoading) return <p role="status">Loading goals…</p>;
  if (q.error || !q.data) return <ErrorBanner>{describeError(q.error).banner}</ErrorBanner>;
  const data = q.data;
  const kinfo = data.kinds.find((k) => k.key === kind);
  const fe = describeError(add.error).fields;
  return (
    <Section title="Goals">
      <p className="text-sm">{data.statement}</p>
      {data.items.length === 0 ? (
        <EmptyState>No goals yet. Set one below, for example "study 300 minutes by Friday".</EmptyState>
      ) : (
        <ul className="space-y-2">
          {data.items.map((g) => {
            const unit = data.kinds.find((k) => k.key === g.kind)?.unit ?? "";
            const name = g.title || data.kinds.find((k) => k.key === g.kind)?.label || g.kind;
            return (
              <li key={g.id} className="rounded-xl border border-line p-3">
                <div className="flex items-start justify-between gap-2">
                  <p className="font-bold">
                    {name}
                    {g.subject_name && <span className="text-sm font-normal text-ink-muted"> · {g.subject_name}</span>}
                  </p>
                  <Button variant="secondary" disabled={remove.isPending} aria-label={`Delete goal ${name}`} onClick={() => remove.mutate(g.id)}>Delete</Button>
                </div>
                <div className="mt-2 h-2 overflow-hidden rounded-full bg-soft" role="progressbar" aria-label={`${name} progress`} aria-valuemin={0} aria-valuemax={100} aria-valuenow={g.percent}>
                  <div className="h-full bg-brand-600" style={{ width: `${g.percent}%` }} />
                </div>
                <p className="mt-1 text-sm">
                  {g.progress} of {g.target} {unit} · {STATUS_TEXT[g.status]}
                  {g.status === "active" && ` · ${g.remaining} to go, ${g.days_left} day(s) left including ${g.due_date}`}
                  {g.status !== "active" && ` · ${g.start_date} to ${g.due_date}`}
                </p>
              </li>
            );
          })}
        </ul>
      )}
      {data.items.length < data.limit ? (
        <form
          className="space-y-2 rounded-xl border border-line p-3"
          onSubmit={(e) => {
            e.preventDefault();
            add.mutate();
          }}
        >
          <h3 className="text-sm font-bold">New goal</h3>
          <Select label="What to count" value={kind} onChange={(e) => setKind(e.target.value as GoalKind)}>
            {data.kinds.map((k) => (
              <option key={k.key} value={k.key}>{k.label}</option>
            ))}
          </Select>
          {kinfo && <p className="text-xs text-ink-muted">{kinfo.definition}</p>}
          {kind === "topics_done" && (
            <Select label="Subject" value={subject} error={fe.subject_id} onChange={(e) => setSubject(e.target.value)}>
              <option value="">Choose…</option>
              {(subjects.data ?? []).map((s) => (
                <option key={s.id} value={s.id}>{s.name}</option>
              ))}
            </Select>
          )}
          <Field label={`Target (${kinfo?.unit ?? ""})`} type="number" min={1} value={target} error={fe.target} onChange={(e) => setTarget(e.target.value)} />
          <Field label="Due date" type="date" value={due} error={fe.due_date} onChange={(e) => setDue(e.target.value)} />
          <Field label="Name (optional)" value={title} error={fe.title} maxLength={80} onChange={(e) => setTitle(e.target.value)} />
          {add.error && !Object.keys(fe).length && <ErrorBanner>{describeError(add.error).banner}</ErrorBanner>}
          {fe.goals && <ErrorBanner>{fe.goals}</ErrorBanner>}
          <Button type="submit" disabled={add.isPending}>Add goal</Button>
        </form>
      ) : (
        <p className="text-sm text-ink-muted">You have {data.limit} goals, the most you can keep. Delete one to add another.</p>
      )}
      {remove.error && <ErrorBanner>{describeError(remove.error).banner}</ErrorBanner>}
    </Section>
  );
}

function Sharing() {
  const qc = useQueryClient();
  const q = useQuery({ queryKey: keys.sharing, queryFn: getSharing });
  const save = useMutation({
    mutationFn: (v: { room: string; metrics: ShareableMetric[] }) => setSharing(v.room, v.metrics),
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.sharing }),
  });
  if (q.isLoading) return <p role="status">Loading sharing settings…</p>;
  if (q.error || !q.data) return <ErrorBanner>{describeError(q.error).banner}</ErrorBanner>;
  const s = q.data;
  return (
    <Section title="What study rooms can see">
      <p className="text-sm">{s.statement}</p>
      {s.rooms.length === 0 ? (
        <EmptyState>You are not in any study room, so nothing is shared.</EmptyState>
      ) : (
        s.rooms.map((room) => (
          <fieldset key={room.room_id} className="space-y-1 rounded-xl border border-line p-3">
            <legend className="px-1 text-sm font-bold">{room.title}</legend>
            {s.metrics.map((m) => {
              const on = room.metrics.includes(m.key);
              return (
                <label key={m.key} className="flex items-start gap-2 text-sm">
                  <input
                    type="checkbox"
                    className="mt-1"
                    checked={on}
                    disabled={save.isPending}
                    onChange={() => save.mutate({ room: room.room_id, metrics: on ? room.metrics.filter((k) => k !== m.key) : [...room.metrics, m.key] })}
                  />
                  <span>
                    <strong>{m.label}</strong>
                    <br />
                    <span className="text-ink-muted">{m.description}</span>
                  </span>
                </label>
              );
            })}
          </fieldset>
        ))
      )}
      {save.error && <ErrorBanner>{describeError(save.error).banner}</ErrorBanner>}
    </Section>
  );
}

export function LearningPage() {
  const q = useQuery({ queryKey: keys.profile, queryFn: getProfile });
  if (q.isLoading) return <p role="status">Loading your learning profile…</p>;
  if (q.error || !q.data) return <ErrorBanner>{describeError(q.error).banner}</ErrorBanner>;
  const p = q.data;
  const how = (...keysWanted: string[]) => p.metrics.filter((m) => keysWanted.includes(m.key));
  return (
    <main className="mx-auto max-w-6xl space-y-4 px-4 py-6 sm:px-6 lg:px-7">
      <PageHeader eyebrow="CampusOS / Learning" title="Learning profile" subtitle={`Your last ${p.window_days} days, from what you entered in CampusOS. Not official, and not a prediction.`} />
      <Card><p className="text-sm">{p.statement}</p></Card>

      <Suggestions how={how("revision.suggestions")} />

      <Goals />

      <Section title="Subjects" how={how("planner_done_percent", "practice_accuracy_percent")}>
        {p.subjects.length === 0 ? (
          <EmptyState>No subjects yet. Add subjects and topics in Academics and the Planner.</EmptyState>
        ) : (
          <ul className="space-y-2">
            {p.subjects.map((s) => (
              <li key={s.subject_id} className="rounded-xl border border-line p-3 text-sm">
                <p className="font-bold">{s.name}</p>
                <p>
                  Planner: {s.planner_done_percent === null ? "no topics yet" : `${s.planner_done_percent}% of ${s.topics_total} topics marked done`}
                  {" "}({s.topics_in_progress} in progress, {s.topics_not_started} not started)
                </p>
                <p>
                  Practice:{" "}
                  {s.practice_accuracy_percent === null
                    ? s.accuracy_withheld_reason ?? "not enough answers yet"
                    : `${s.practice_accuracy_percent}% correct (range ${s.accuracy_low}%–${s.accuracy_high}%, ${s.practice_answers} answers)`}
                </p>
              </li>
            ))}
          </ul>
        )}
        <p className="text-xs text-ink-muted">Planner progress is what you marked; practice accuracy is what you answered. They are shown separately on purpose and are not combined.</p>
      </Section>

      <Section title="Topic estimates" how={how("mastery.estimate")}>
        {p.mastery.length === 0 ? (
          <EmptyState>No estimates yet. They appear when practice questions are linked to confirmed Knowledge Graph topics.</EmptyState>
        ) : (
          <ul className="space-y-1 text-sm">
            {p.mastery.map((m) => (
              <li key={m.node_id}>
                <strong>{m.title}</strong>:{" "}
                {m.enough_evidence && m.estimate !== null ? `${m.estimate}% (range ${m.low}%–${m.high}%)` : "not enough answers yet"}
                <span className="text-ink-muted"> · {m.attempts} answer(s){m.due_now > 0 ? ` · ${m.due_now} due for review` : ""}</span>
              </li>
            ))}
          </ul>
        )}
        <p className="text-xs text-ink-muted">An estimate summarises how your recent practice went. It is not a measure of what you know.</p>
      </Section>

      <Section title="Practice consistency" how={how("consistency.active_days", "consistency.longest_gap_days")}>
        {!p.consistency.sufficient ? (
          <EmptyState>{p.consistency.note ?? "Not enough practice days yet to show a pattern."}</EmptyState>
        ) : (
          <>
            <p className="text-sm">
              {p.consistency.active_days} active day(s) in the last 8 weeks
              {p.consistency.longest_gap_days !== null && `; longest gap between practice days: ${p.consistency.longest_gap_days} day(s)`}.
            </p>
            <ul className="grid grid-cols-2 gap-1 text-xs sm:grid-cols-4">
              {p.consistency.weeks.map((w) => (
                <li key={w.week_start} className="rounded-lg bg-soft p-2">
                  Week of {weekLabel(w.week_start)}
                  <br />
                  {w.active_days} day(s), {w.answers} answer(s)
                </li>
              ))}
            </ul>
          </>
        )}
      </Section>

      <Section title="Study sessions" how={how("workload.minutes", "workload.completion_percent")}>
        {p.workload.completion_percent === null ? (
          <EmptyState>{p.workload.note ?? "Not enough finished sessions yet."}</EmptyState>
        ) : (
          <p className="text-sm">{p.workload.completion_percent}% of {p.workload.finished_sessions} finished sessions were done (the rest skipped). You set the status yourself.</p>
        )}
      </Section>

      <Section title="Repeated mistakes">
        <p className="text-sm">{p.mistakes.note}</p>
        {p.mistakes.repeated_questions.length > 0 && (
          <ul className="list-disc pl-5 text-sm">
            {p.mistakes.repeated_questions.map((r) => (
              <li key={r.question_id}>{r.prompt} <span className="text-ink-muted">({r.subject}, missed {r.misses} times)</span></li>
            ))}
          </ul>
        )}
        <Link className="text-sm font-semibold text-brand-700 underline" to="/mistakes">Open Mistake Review</Link>
      </Section>

      <Sharing />
    </main>
  );
}
