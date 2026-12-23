import {
  KIND_LABELS,
  QUESTION_KINDS,
  pyqPaperInputSchema,
  pyqPromoteInputSchema,
  topicShare,
  validate,
  type PyqPaper,
  type PyqQuestion,
  type QuestionKind,
  type Subject,
} from "@campusos/api-contracts";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState, type FormEvent } from "react";
import { Button, Card, EmptyState, ErrorBanner, Field, Select } from "../../components/ui";
import { describeError, numOrNull, type FieldErrors } from "../../lib/forms";
import { listDocuments } from "../assistant/api";
import { NeedsSubjects } from "../academics/shared";
import { getGraph } from "../knowledge/api";
import { keys as practiceKeys } from "./api";
import { createPaper, deletePaper, deleteQuestion, editQuestion, getAnalysis, getPaper, getSimilar, listPapers, promoteQuestion, pyqKeys, remapPaper, reviewPaper } from "./pyqApi";

function TextArea({ label, value, onChange, error, rows = 3 }: { label: string; value: string; onChange: (v: string) => void; error?: string | undefined; rows?: number }) {
  const id = `pyq-ta-${label.replace(/\W+/g, "-").toLowerCase()}`;
  return (
    <div>
      <label htmlFor={id} className="block text-sm font-bold">{label}</label>
      <textarea id={id} rows={rows} value={value} onChange={(e) => onChange(e.target.value)} aria-invalid={error ? true : undefined}
        className="mt-1 block w-full rounded-lg border border-line bg-soft px-3 py-2 text-sm text-ink aria-[invalid=true]:border-danger" />
      {error && <p className="mt-1 text-xs font-medium text-danger">{error}</p>}
    </div>
  );
}

function AddPaper({ subject, onCreated, onCancel }: { subject: string; onCreated: (id: string) => void; onCancel: () => void }) {
  const qc = useQueryClient();
  const docs = useQuery({ queryKey: ["assistant", "documents"], queryFn: ({ signal }) => listDocuments(signal) });
  const [v, setV] = useState({ title: "", exam_year: String(new Date().getFullYear()), exam_label: "", source: "text", document_id: "", text: "" });
  const [errors, setErrors] = useState<FieldErrors>({});
  const [banner, setBanner] = useState<string | null>(null);
  const set = (k: keyof typeof v, val: string) => setV((p) => ({ ...p, [k]: val }));
  const save = useMutation({
    mutationFn: createPaper,
    onSuccess: (d) => {
      void qc.invalidateQueries({ queryKey: pyqKeys.all });
      onCreated(d.paper.id);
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
    const r = validate(pyqPaperInputSchema, {
      subject_id: subject, title: v.title, exam_year: numOrNull(v.exam_year) ?? 0, exam_label: v.exam_label,
      document_id: v.source === "document" && v.document_id ? v.document_id : null, text: v.source === "text" ? v.text : "",
    });
    if (r.errors) return setErrors(r.errors);
    setErrors({});
    save.mutate(r.data);
  };
  return (
    <Card>
      <form onSubmit={submit} noValidate aria-label="Add a past paper" className="space-y-4">
        <h2 className="text-lg font-extrabold">Add a past paper</h2>
        <p className="text-sm text-muted">Use a paper you are allowed to keep (your own copy, or one your teacher shared). CampusOS finds the questions with simple rules and shows them to you to check; nothing is counted until you confirm it.</p>
        {banner && <ErrorBanner>{banner}</ErrorBanner>}
        <div className="grid gap-3 sm:grid-cols-3">
          <Field label="Paper title" value={v.title} onChange={(e) => set("title", e.target.value)} error={errors.title} maxLength={160} />
          <Field label="Exam year" inputMode="numeric" value={v.exam_year} onChange={(e) => set("exam_year", e.target.value)} error={errors.exam_year} />
          <Field label="Exam (optional)" value={v.exam_label} onChange={(e) => set("exam_label", e.target.value)} hint="For example: End-sem." maxLength={80} />
        </div>
        <Select label="Where is the text?" value={v.source} onChange={(e) => set("source", e.target.value)}>
          <option value="text">I will paste it</option>
          <option value="document">An uploaded document</option>
        </Select>
        {v.source === "text" ? (
          <TextArea label="Paper text" value={v.text} onChange={(x) => set("text", x)} error={errors.text} rows={10} />
        ) : (
          <Select label="Document" value={v.document_id} onChange={(e) => set("document_id", e.target.value)} error={errors.text ?? errors.document_id}>
            <option value="">Choose a document</option>
            {docs.data?.items.map((d) => <option key={d.id} value={d.id}>{d.title}</option>)}
          </Select>
        )}
        <div className="flex gap-2">
          <Button type="submit" disabled={save.isPending}>Find questions</Button>
          <Button type="button" variant="secondary" onClick={onCancel}>Cancel</Button>
        </div>
      </form>
    </Card>
  );
}

function Similar({ id }: { id: string }) {
  const q = useQuery({ queryKey: pyqKeys.similar(id), queryFn: ({ signal }) => getSimilar(id, signal) });
  if (q.isPending) return <p role="status" className="text-xs text-muted">Looking…</p>;
  if (q.isError) return <p className="text-xs text-danger">Could not load similar questions.</p>;
  return (
    <div className="mt-2 rounded-lg bg-soft px-3 py-2 text-sm">
      <p className="text-xs text-muted">{q.data.statement}</p>
      {q.data.items.length === 0 ? <p className="mt-1">No similar confirmed question in your other papers.</p> : (
        <ul className="mt-1 space-y-1">{q.data.items.map((s) => <li key={s.id}>{s.year} {s.label}: {s.prompt.slice(0, 120)} <span className="text-muted">({Math.round(s.similarity * 100)}% word overlap)</span></li>)}</ul>
      )}
    </div>
  );
}

function Promote({ q, onDone }: { q: PyqQuestion; onDone: () => void }) {
  const qc = useQueryClient();
  const [kind, setKind] = useState<QuestionKind>(q.kind);
  const [v, setV] = useState({ model_answer: "", explanation: "", numeric_answer: "", options: ["", "", "", ""], correct: "0" });
  const [errors, setErrors] = useState<FieldErrors>({});
  const [banner, setBanner] = useState<string | null>(null);
  const add = useMutation({
    mutationFn: (body: Parameters<typeof promoteQuestion>[1]) => promoteQuestion(q.id, body),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: pyqKeys.all });
      void qc.invalidateQueries({ queryKey: practiceKeys.all });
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
    const opts = v.options.map((b, i) => ({ body: b, is_correct: String(i) === v.correct })).filter((o) => o.body.trim() !== "");
    const r = validate(pyqPromoteInputSchema, {
      kind, difficulty: 2, model_answer: ["mcq", "numerical"].includes(kind) ? "" : v.model_answer, explanation: v.explanation,
      numeric_answer: kind === "numerical" ? numOrNull(v.numeric_answer) : null, numeric_tolerance: kind === "numerical" ? 0 : null, options: kind === "mcq" ? opts : [],
    });
    if (r.errors) return setErrors(r.errors);
    setErrors({});
    add.mutate(r.data);
  };
  return (
    <form onSubmit={submit} noValidate aria-label="Add to my question bank" className="mt-3 space-y-3 rounded-lg border border-line p-3">
      <p className="text-sm text-muted">A paper does not contain answers, so you write them. The question is added to your bank as a previous-year question from {q.exam_year}.</p>
      {banner && <ErrorBanner>{banner}</ErrorBanner>}
      <Select label="Question type" value={kind} onChange={(e) => setKind(e.target.value as QuestionKind)}>
        {QUESTION_KINDS.map((k) => <option key={k} value={k}>{KIND_LABELS[k]}</option>)}
      </Select>
      {kind === "mcq" && (
        <fieldset className="space-y-2">
          <legend className="text-sm font-bold">Options (select the correct one)</legend>
          {v.options.map((o, i) => (
            <div key={i} className="flex items-center gap-2">
              <input type="radio" name="pcorrect" aria-label={`Option ${i + 1} is correct`} checked={v.correct === String(i)} onChange={() => setV((p) => ({ ...p, correct: String(i) }))} className="size-4" />
              <input aria-label={`Option ${i + 1}`} value={o} maxLength={500} onChange={(e) => setV((p) => ({ ...p, options: p.options.map((x, j) => (j === i ? e.target.value : x)) }))} className="block w-full rounded-lg border border-line bg-soft px-3 py-2 text-sm text-ink" />
            </div>
          ))}
          {errors.options && <p className="text-xs font-medium text-danger">{errors.options}</p>}
        </fieldset>
      )}
      {kind === "numerical" && <Field label="Correct answer" inputMode="decimal" value={v.numeric_answer} onChange={(e) => setV((p) => ({ ...p, numeric_answer: e.target.value }))} error={errors.numeric_answer} />}
      {kind !== "mcq" && kind !== "numerical" && <TextArea label="Model answer" value={v.model_answer} onChange={(x) => setV((p) => ({ ...p, model_answer: x }))} error={errors.model_answer} rows={4} />}
      <div className="flex gap-2">
        <Button type="submit" disabled={add.isPending}>Add to bank</Button>
        <Button type="button" variant="secondary" onClick={onDone}>Cancel</Button>
      </div>
    </form>
  );
}

function QuestionItem({ q, nodes }: { q: PyqQuestion; nodes: { id: string; title: string }[] }) {
  const qc = useQueryClient();
  const [editing, setEditing] = useState(false);
  const [prompt, setPrompt] = useState(q.prompt);
  const [marks, setMarks] = useState(q.marks === null ? "" : String(q.marks));
  const [panel, setPanel] = useState<"similar" | "promote" | null>(null);
  const [error, setError] = useState<string | null>(null);
  const refresh = () => {
    void qc.invalidateQueries({ queryKey: pyqKeys.all });
  };
  const onError = (e: unknown) => setError(describeError(e).banner ?? Object.values(describeError(e).fields)[0] ?? "Could not save.");
  const edit = useMutation({ mutationFn: (b: Parameters<typeof editQuestion>[1]) => editQuestion(q.id, b), onSuccess: () => { setError(null); setEditing(false); refresh(); }, onError });
  const del = useMutation({ mutationFn: () => deleteQuestion(q.id), onSuccess: refresh, onError });
  const short = q.prompt.slice(0, 40);
  const match = q.node_method === "title_match" ? ` (suggested by word match${q.node_confidence !== null ? `, score ${q.node_confidence.toFixed(1)}` : ""})` : q.node_method === "student" ? " (your choice)" : "";
  const saveEdit = () => {
    const m = marks.trim() === "" ? null : Number(marks);
    edit.mutate({ prompt, ...(m === null ? (q.marks !== null ? { clear_marks: true } : {}) : { marks: m }) });
  };
  return (
    <li className="rounded-card border border-line bg-panel p-4 shadow-card">
      <div className="flex flex-wrap items-center gap-2 text-xs font-bold text-muted">
        <span>{q.label ?? `#${q.position}`}</span>
        <span className={`rounded-full px-2 py-0.5 ${q.status === "confirmed" ? "bg-ok-bg text-ok" : "bg-line text-muted"}`}>{q.status === "confirmed" ? "Confirmed" : "To review"}</span>
        {q.marks !== null && <span>{q.marks} marks</span>}
        <span>{KIND_LABELS[q.kind]}{q.kind_method === "heuristic" ? " (guessed)" : ""}</span>
        {q.question_id && <span className="text-ok">In your bank</span>}
      </div>
      {error && <div className="mt-2"><ErrorBanner>{error}</ErrorBanner></div>}
      {editing ? (
        <div className="mt-2 space-y-2">
          <TextArea label={`Question text ${q.label ?? q.position}`} value={prompt} onChange={setPrompt} rows={4} />
          <Field label="Marks (blank for none)" inputMode="numeric" value={marks} onChange={(e) => setMarks(e.target.value)} />
          <div className="flex gap-2"><Button onClick={saveEdit} disabled={edit.isPending}>Save</Button><Button variant="secondary" onClick={() => setEditing(false)}>Cancel</Button></div>
        </div>
      ) : (
        <p className="mt-2 whitespace-pre-wrap break-words font-semibold">{q.prompt}</p>
      )}
      <div className="mt-3 grid gap-2 sm:grid-cols-2">
        <Select label="Type" value={q.kind} onChange={(e) => edit.mutate({ kind: e.target.value as QuestionKind })}>
          {QUESTION_KINDS.map((k) => <option key={k} value={k}>{KIND_LABELS[k]}</option>)}
        </Select>
        <Select label={`Topic${match}`} value={q.node_id ?? ""} onChange={(e) => edit.mutate({ node_id: e.target.value })}>
          <option value="">Not mapped</option>
          {nodes.map((n) => <option key={n.id} value={n.id}>{n.title}</option>)}
        </Select>
      </div>
      <div className="mt-3 flex flex-wrap gap-2">
        {q.status === "suggested" ? (
          <Button aria-label={`Confirm: ${short}`} onClick={() => edit.mutate({ status: "confirmed" })} disabled={edit.isPending}>Confirm</Button>
        ) : (
          <Button variant="secondary" aria-label={`Unconfirm: ${short}`} onClick={() => edit.mutate({ status: "suggested" })} disabled={edit.isPending}>Unconfirm</Button>
        )}
        <Button variant="secondary" aria-label={`Edit: ${short}`} onClick={() => setEditing(true)}>Edit</Button>
        <Button variant="secondary" aria-label={`Similar to: ${short}`} aria-expanded={panel === "similar"} onClick={() => setPanel(panel === "similar" ? null : "similar")}>Similar</Button>
        {q.status === "confirmed" && !q.question_id && <Button variant="secondary" aria-label={`Add to bank: ${short}`} aria-expanded={panel === "promote"} onClick={() => setPanel(panel === "promote" ? null : "promote")}>Add to bank</Button>}
        <Button variant="secondary" aria-label={`Discard: ${short}`} disabled={del.isPending} onClick={() => { if (window.confirm("Discard this extracted question?")) del.mutate(); }}>Discard</Button>
      </div>
      {panel === "similar" && <Similar id={q.id} />}
      {panel === "promote" && <Promote q={q} onDone={() => setPanel(null)} />}
    </li>
  );
}

function PaperReview({ paper, subject, onClose }: { paper: PyqPaper; subject: string; onClose: () => void }) {
  const qc = useQueryClient();
  const detail = useQuery({ queryKey: pyqKeys.paper(paper.id), queryFn: ({ signal }) => getPaper(paper.id, signal) });
  const graph = useQuery({ queryKey: ["knowledge", "graph", subject], queryFn: ({ signal }) => getGraph(subject, signal) });
  const refresh = () => void qc.invalidateQueries({ queryKey: pyqKeys.all });
  const bulk = useMutation({ mutationFn: (a: "confirm" | "discard") => reviewPaper(paper.id, a), onSuccess: refresh });
  const remap = useMutation({ mutationFn: () => remapPaper(paper.id), onSuccess: refresh });
  const del = useMutation({ mutationFn: () => deletePaper(paper.id), onSuccess: () => { refresh(); onClose(); } });
  const nodes = (graph.data?.nodes ?? []).filter((n) => n.status === "confirmed" && ["topic", "subtopic", "concept"].includes(n.kind)).map((n) => ({ id: n.id, title: n.title }));
  const pending = detail.data?.questions.filter((q) => q.status === "suggested").length ?? 0;
  return (
    <section aria-label={`Review ${paper.title}`} className="mt-3 space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h3 className="text-base font-extrabold">{paper.title} ({paper.exam_year})</h3>
        <div className="flex flex-wrap gap-2">
          <Button variant="secondary" onClick={() => bulk.mutate("confirm")} disabled={bulk.isPending || pending === 0}>Confirm all to-review</Button>
          <Button variant="secondary" onClick={() => { if (window.confirm("Discard every question that is still waiting for review?")) bulk.mutate("discard"); }} disabled={bulk.isPending || pending === 0}>Discard all to-review</Button>
          <Button variant="secondary" onClick={() => remap.mutate()} disabled={remap.isPending}>Re-run topic matching</Button>
          <Button variant="secondary" onClick={() => { if (window.confirm("Delete this paper and its extracted questions? Questions already added to your bank stay.")) del.mutate(); }}>Delete paper</Button>
          <Button variant="secondary" onClick={onClose}>Close</Button>
        </div>
      </div>
      {nodes.length === 0 && <p className="text-sm text-muted">No confirmed topics in your Knowledge Graph for this subject yet, so questions cannot be matched to topics. Add or confirm topics there, then re-run topic matching.</p>}
      {detail.isPending && <p role="status" className="text-ink-muted">Loading…</p>}
      {detail.isError && <ErrorBanner>We could not load this paper.</ErrorBanner>}
      {detail.data && <ul className="space-y-3">{detail.data.questions.map((q) => <QuestionItem key={`${q.id}-${q.status}-${q.node_id}-${q.kind}-${q.marks}-${q.prompt.length}`} q={q} nodes={nodes} />)}</ul>}
    </section>
  );
}

function Analysis({ subject }: { subject: string }) {
  const q = useQuery({ queryKey: pyqKeys.analysis(subject), queryFn: ({ signal }) => getAnalysis(subject, signal) });
  if (q.isPending) return <p role="status" className="text-ink-muted">Loading…</p>;
  if (q.isError) return <ErrorBanner>We could not load the analysis.</ErrorBanner>;
  const { observed: o, recommendations: r } = q.data;
  if (o.confirmed === 0)
    return <EmptyState>Nothing to analyse yet. Add a paper and confirm its questions: only confirmed questions are counted.{o.pending > 0 && ` You have ${o.pending} waiting for review.`}</EmptyState>;
  return (
    <div className="space-y-4">
      <p role="note" className="rounded-lg bg-soft px-4 py-3 text-sm">{q.data.notice}</p>
      <Card>
        <h2 className="text-lg font-extrabold">Observed in your uploaded papers</h2>
        <p className="mt-1 text-sm text-muted">
          {o.confirmed} confirmed question{o.confirmed === 1 ? "" : "s"} from {o.papers} paper{o.papers === 1 ? "" : "s"} ({o.years.join(", ")}).
          {o.pending > 0 && ` ${o.pending} more are waiting for review and are not counted.`} {o.mapped} matched to a topic, {o.unmapped} not matched.
        </p>
        <h3 className="mt-4 text-sm font-extrabold">Questions per topic</h3>
        {o.topics.length === 0 ? <p className="text-sm text-muted">No question is matched to a topic yet.</p> : (
          <table className="mt-2 w-full text-left text-sm">
            <thead><tr className="text-xs text-muted"><th className="py-1">Topic</th><th>Questions</th><th>Share</th><th>Years</th><th>Marks</th></tr></thead>
            <tbody>
              {o.topics.map((t) => (
                <tr key={t.node_id} className="border-t border-line">
                  <td className="py-1 font-semibold">{t.title}</td><td>{t.count}</td><td>{topicShare(t, o.mapped)}%</td>
                  <td>{t.years.map((y) => `${y.year}${y.count > 1 ? ` ×${y.count}` : ""}`).join(", ")}</td><td>{t.marks || "–"}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
        <h3 className="mt-4 text-sm font-extrabold">Similar questions seen in more than one year</h3>
        {o.recurring.length === 0 ? <p className="text-sm text-muted">None found (similarity compares shared words, not meaning).</p> : (
          <ul className="mt-2 space-y-2">
            {o.recurring.map((c, i) => (
              <li key={i} className="rounded-lg bg-soft px-3 py-2 text-sm">
                <p className="text-xs font-bold text-muted">Seen in {c.years.join(", ")}</p>
                {c.items.map((x) => <p key={x.id}>{x.year} {x.label}: {x.prompt.slice(0, 140)}</p>)}
              </li>
            ))}
          </ul>
        )}
      </Card>
      <Card>
        <h2 className="text-lg font-extrabold">Suggestions (not findings)</h2>
        <p className="mt-1 text-sm text-muted">{r.statement}</p>
        <h3 className="mt-3 text-sm font-extrabold">Topics with no question in your papers</h3>
        {r.not_observed.length === 0 ? <p className="text-sm text-muted">Every confirmed topic has at least one question.</p> : (
          <p className="mt-1 text-sm">{r.not_observed.map((n) => n.title).join(", ")}. This may only mean you have not uploaded a paper that covers them: check your syllabus yourself.</p>
        )}
        <h3 className="mt-3 text-sm font-extrabold">Practice set to add to your bank</h3>
        {r.practice_set.length === 0 ? <p className="text-sm text-muted">Nothing left to add.</p> : (
          <ul className="mt-1 space-y-2">{r.practice_set.map((p) => <li key={p.id} className="rounded-lg bg-soft px-3 py-2 text-sm"><p>{p.year} {p.label}: {p.prompt.slice(0, 140)}</p><p className="text-xs text-muted">{p.reason}</p></li>)}</ul>
        )}
        <p className="mt-2 text-xs text-muted">Open the paper under &quot;Papers&quot; and choose &quot;Add to bank&quot; on a question to write its answer and practise it.</p>
      </Card>
    </div>
  );
}

function Pyq({ subjects }: { subjects: Subject[] }) {
  const [subject, setSubject] = useState(subjects[0]?.id ?? "");
  const [view, setView] = useState<"papers" | "analysis">("papers");
  const [adding, setAdding] = useState(false);
  const [open, setOpen] = useState<string | null>(null);
  const papers = useQuery({ queryKey: pyqKeys.papers(subject), queryFn: ({ signal }) => listPapers(subject, signal), enabled: subject !== "" });
  const opened = papers.data?.items.find((p) => p.id === open);
  return (
    <>
      <div className="mb-4 flex flex-wrap items-end gap-3">
        <Select label="Subject" value={subject} onChange={(e) => { setSubject(e.target.value); setOpen(null); }}>
          {subjects.map((s) => <option key={s.id} value={s.id}>{s.name}</option>)}
        </Select>
        <div role="group" aria-label="Past paper views" className="flex gap-2">
          <Button variant={view === "papers" ? "primary" : "secondary"} aria-pressed={view === "papers"} onClick={() => setView("papers")}>Papers</Button>
          <Button variant={view === "analysis" ? "primary" : "secondary"} aria-pressed={view === "analysis"} onClick={() => setView("analysis")}>Analysis</Button>
        </div>
        {view === "papers" && !adding && <Button onClick={() => setAdding(true)}>Add a paper</Button>}
      </div>
      {view === "analysis" ? <Analysis subject={subject} /> : (
        <>
          {adding && <div className="mb-4"><AddPaper subject={subject} onCancel={() => setAdding(false)} onCreated={(id) => { setAdding(false); setOpen(id); }} /></div>}
          {papers.isPending && <p role="status" className="text-ink-muted">Loading…</p>}
          {papers.isError && <ErrorBanner>We could not load your papers.</ErrorBanner>}
          {papers.data && papers.data.items.length === 0 && !adding && <EmptyState>No papers for this subject yet. Add one to see which topics and question types appear in it.</EmptyState>}
          <ul className="space-y-2">
            {papers.data?.items.map((p) => (
              <li key={p.id} className="flex flex-wrap items-center justify-between gap-3 rounded-card border border-line bg-panel p-4 shadow-card">
                <div><p className="font-bold">{p.title} · {p.exam_year}</p><p className="text-sm text-muted">{p.confirmed} of {p.questions} questions confirmed</p></div>
                <Button variant="secondary" aria-label={`Review ${p.title}`} onClick={() => setOpen(open === p.id ? null : p.id)}>{open === p.id ? "Hide" : "Review"}</Button>
              </li>
            ))}
          </ul>
          {opened && <PaperReview key={opened.id} paper={opened} subject={subject} onClose={() => setOpen(null)} />}
        </>
      )}
    </>
  );
}

export function PyqPage() {
  return <NeedsSubjects>{(subjects) => <Pyq subjects={subjects} />}</NeedsSubjects>;
}
