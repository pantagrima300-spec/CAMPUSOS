import { explainPriority, importInputSchema, minutesLabel, topicInputSchema, topicUpdateSchema, validate, type Subject, type Topic } from "@campusos/api-contracts";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState, type FormEvent } from "react";
import { Button, Card, EmptyState, ErrorBanner, Field, Select } from "../../components/ui";
import { describeError, type FieldErrors } from "../../lib/forms";
import { NeedsSubjects, SubjectDot } from "../academics/shared";
import { createTopic, deleteTopic, importTopics, keys, listTopics, setTopicStatus, updateTopic } from "./api";

const STATUS_LABEL: Record<Topic["status"], string> = { not_started: "Not started", in_progress: "In progress", done: "Done" };

function ImportForm({ subjects }: { subjects: Subject[] }) {
  const qc = useQueryClient();
  const [subject, setSubject] = useState("");
  const [text, setText] = useState("");
  const [errors, setErrors] = useState<FieldErrors>({});
  const [banner, setBanner] = useState<string | null>(null);
  const [result, setResult] = useState<string | null>(null);
  const run = useMutation({
    mutationFn: () => importTopics(subject, text),
    onSuccess: (r) => {
      setText("");
      setBanner(null);
      setResult(`Added ${r.created} topic${r.created === 1 ? "" : "s"}${r.skipped ? `; skipped ${r.skipped} (duplicates, very long lines or over the limit of 200)` : ""}. Review them below.`);
      void qc.invalidateQueries({ queryKey: ["planner"] });
    },
    onError: (e) => {
      const d = describeError(e);
      setErrors(d.fields);
      setBanner(d.banner);
    },
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    setResult(null);
    const e1: FieldErrors = {};
    if (!subject) e1.subject = "Choose a subject";
    const v = validate(importInputSchema, { text });
    if (v.errors) e1.text = v.errors.text ?? "Check the text";
    setErrors(e1);
    if (Object.keys(e1).length === 0) run.mutate();
  };
  return (
    <Card>
      <form onSubmit={submit} noValidate className="space-y-3" aria-label="Import syllabus">
        <h2 className="text-lg font-semibold">Paste a syllabus</h2>
        <p className="text-sm text-ink-muted">One topic per line (or separated by semicolons). Numbering, bullets and headings like &quot;Unit 2:&quot; are removed. You can edit everything afterwards.</p>
        {banner && <ErrorBanner>{banner}</ErrorBanner>}
        {result && <p role="status" className="rounded-lg bg-ok-bg px-3 py-2 text-sm font-medium text-ok">{result}</p>}
        <Select label="Subject" value={subject} onChange={(e) => setSubject(e.target.value)} error={errors.subject_id ?? errors.subject}>
          <option value="">Choose a subject…</option>
          {subjects.map((s) => <option key={s.id} value={s.id}>{s.name} (sem {s.semester})</option>)}
        </Select>
        <div>
          <label htmlFor="syllabus-text" className="block text-sm font-medium">Syllabus text</label>
          <textarea id="syllabus-text" rows={8} value={text} onChange={(e) => setText(e.target.value)} aria-invalid={errors.text ? true : undefined}
            className="mt-1 block w-full rounded-lg border border-line bg-surface px-3 py-2 text-sm aria-[invalid=true]:border-danger" />
          {errors.text && <p className="mt-1 text-xs font-medium text-danger">{errors.text}</p>}
        </div>
        <Button type="submit" disabled={run.isPending}>Import topics</Button>
      </form>
    </Card>
  );
}

function AddTopicForm({ subjects }: { subjects: Subject[] }) {
  const qc = useQueryClient();
  const [v, setV] = useState({ subject_id: "", title: "", difficulty: "3", minutes: "60" });
  const [errors, setErrors] = useState<FieldErrors>({});
  const [banner, setBanner] = useState<string | null>(null);
  const add = useMutation({
    mutationFn: createTopic,
    onSuccess: () => {
      setV((p) => ({ ...p, title: "" }));
      setBanner(null);
      void qc.invalidateQueries({ queryKey: ["planner"] });
    },
    onError: (e) => {
      const d = describeError(e);
      setErrors(d.fields);
      setBanner(d.banner);
    },
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    const r = validate(topicInputSchema, { subject_id: v.subject_id, title: v.title, difficulty: Number(v.difficulty), estimated_minutes: Number(v.minutes) });
    setErrors(r.errors ?? {});
    setBanner(null);
    if (r.data) add.mutate(r.data);
  };
  return (
    <Card>
      <form onSubmit={submit} noValidate className="space-y-3" aria-label="Add topic">
        <h2 className="text-lg font-semibold">Add a topic</h2>
        {banner && <ErrorBanner>{banner}</ErrorBanner>}
        <Select label="Subject" value={v.subject_id} onChange={(e) => setV({ ...v, subject_id: e.target.value })} error={errors.subject_id}>
          <option value="">Choose a subject…</option>
          {subjects.map((s) => <option key={s.id} value={s.id}>{s.name} (sem {s.semester})</option>)}
        </Select>
        <Field label="Title" value={v.title} onChange={(e) => setV({ ...v, title: e.target.value })} error={errors.title} maxLength={200} />
        <div className="grid grid-cols-2 gap-3">
          <Select label="Difficulty" value={v.difficulty} onChange={(e) => setV({ ...v, difficulty: e.target.value })} error={errors.difficulty}>
            {[1, 2, 3, 4, 5].map((n) => <option key={n} value={n}>{n}{n === 1 ? " (easy)" : n === 5 ? " (hard)" : ""}</option>)}
          </Select>
          <Field label="Minutes needed" type="number" value={v.minutes} onChange={(e) => setV({ ...v, minutes: e.target.value })} error={errors.estimated_minutes} />
        </div>
        <Button type="submit" disabled={add.isPending}>Add topic</Button>
      </form>
    </Card>
  );
}

function TopicRow({ t }: { t: Topic }) {
  const qc = useQueryClient();
  const [editing, setEditing] = useState(false);
  const [diff, setDiff] = useState(String(t.difficulty));
  const [mins, setMins] = useState(String(t.estimated_minutes));
  const [title, setTitle] = useState(t.title);
  const [errors, setErrors] = useState<FieldErrors>({});
  const refresh = () => void qc.invalidateQueries({ queryKey: ["planner"] });
  const status = useMutation({ mutationFn: (s: Topic["status"]) => setTopicStatus(t.id, s), onSuccess: refresh });
  const remove = useMutation({ mutationFn: () => deleteTopic(t.id), onSuccess: refresh });
  const save = useMutation({
    mutationFn: () => {
      const r = validate(topicUpdateSchema, { title, difficulty: Number(diff), estimated_minutes: Number(mins) });
      if (r.errors) {
        setErrors(r.errors);
        return Promise.reject(new Error("invalid"));
      }
      setErrors({});
      return updateTopic(t.id, r.data);
    },
    onSuccess: () => {
      setEditing(false);
      refresh();
    },
    onError: (e) => {
      if (!(e instanceof Error && e.message === "invalid")) setErrors(describeError(e).fields);
    },
  });
  const done = t.status === "done";

  return (
    <li className="rounded-card border border-line bg-surface px-4 py-3">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0">
          <p className={`font-medium ${done ? "text-ink-muted line-through" : ""}`}>{t.title}</p>
          <p className="text-sm text-ink-muted">
            {STATUS_LABEL[t.status]} · difficulty {t.difficulty}/5 · {minutesLabel(t.estimated_minutes)} needed
            {t.studied_minutes > 0 ? ` · ${minutesLabel(t.studied_minutes)} studied` : ""}
          </p>
          {t.priority && (
            <details className="mt-1 text-sm">
              <summary className="cursor-pointer font-medium text-brand-700">Priority {t.priority.score.toFixed(1)} / 100: why?</summary>
              <p className="mt-1">{explainPriority(t.priority)}</p>
              <p className="text-xs text-ink-muted">
                Deadline {t.priority.deadline.toFixed(0)} · Exam {t.priority.exam.toFixed(0)} · Difficulty {t.priority.difficulty.toFixed(0)} · Incompletion {t.priority.incompletion.toFixed(0)} · Revision {t.priority.revision.toFixed(0)} (each 0 to 100)
              </p>
            </details>
          )}
        </div>
        <div className="flex flex-wrap gap-2">
          {t.status !== "in_progress" && !done && <Button variant="secondary" onClick={() => status.mutate("in_progress")} aria-label={`Start ${t.title}`}>Start</Button>}
          {!done && <Button variant="secondary" onClick={() => status.mutate("done")} aria-label={`Mark ${t.title} done`}>Done</Button>}
          {done && <Button variant="secondary" onClick={() => status.mutate("in_progress")} aria-label={`Reopen ${t.title}`}>Reopen</Button>}
          <Button variant="secondary" onClick={() => setEditing(!editing)} aria-label={`Edit ${t.title}`}>Edit</Button>
          <Button variant="secondary" onClick={() => { if (window.confirm(`Delete "${t.title}" and its study sessions?`)) remove.mutate(); }} aria-label={`Delete ${t.title}`}>Delete</Button>
        </div>
      </div>
      {editing && (
        <form className="mt-3 grid gap-3 sm:grid-cols-3" onSubmit={(e) => { e.preventDefault(); save.mutate(); }} noValidate aria-label={`Edit ${t.title}`}>
          <div className="sm:col-span-3"><Field label="Title" value={title} onChange={(e) => setTitle(e.target.value)} error={errors.title} /></div>
          <Select label="Difficulty" value={diff} onChange={(e) => setDiff(e.target.value)} error={errors.difficulty}>
            {[1, 2, 3, 4, 5].map((n) => <option key={n} value={n}>{n}</option>)}
          </Select>
          <Field label="Minutes needed" type="number" value={mins} onChange={(e) => setMins(e.target.value)} error={errors.estimated_minutes} />
          <div className="flex items-end"><Button type="submit" disabled={save.isPending}>Save</Button></div>
        </form>
      )}
    </li>
  );
}

export function TopicsPage() {
  const q = useQuery({ queryKey: keys.topics, queryFn: ({ signal }) => listTopics(signal) });
  return (
    <NeedsSubjects>
      {(subjects) => {
        const byId = new Map(subjects.map((s) => [s.id, s]));
        const groups = subjects.map((s) => ({ s, items: (q.data?.items ?? []).filter((t) => t.subject_id === s.id) })).filter((g) => g.items.length > 0);
        return (
          <div className="grid gap-6 md:grid-cols-[1fr_22rem]">
            <section aria-labelledby="topics-h" className="space-y-5">
              <h2 id="topics-h" className="text-lg font-semibold">Topics</h2>
              {q.isError && <ErrorBanner>We could not load your topics.</ErrorBanner>}
              {q.data?.items.length === 0 && <EmptyState>No topics yet. Paste a syllabus or add topics one by one.</EmptyState>}
              {groups.map(({ s, items }) => (
                <div key={s.id}>
                  <h3 className="flex items-center gap-2 text-sm font-semibold text-ink-muted"><SubjectDot colour={byId.get(s.id)?.colour ?? "#94a3b8"} />{s.name}</h3>
                  <ul className="mt-2 space-y-2">{items.map((t) => <TopicRow key={t.id} t={t} />)}</ul>
                </div>
              ))}
            </section>
            <div className="space-y-4">
              <ImportForm subjects={subjects} />
              <AddTopicForm subjects={subjects} />
            </div>
          </div>
        );
      }}
    </NeedsSubjects>
  );
}
