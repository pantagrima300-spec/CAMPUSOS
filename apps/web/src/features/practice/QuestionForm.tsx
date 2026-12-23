import { DIFFICULTY_LABELS, KIND_LABELS, MAX_HINTS, isSelfGraded, QUESTION_KINDS, SOURCE_KINDS, SOURCE_LABELS, parseTags, questionInputSchema, validate, type Question, type QuestionInput, type Subject } from "@campusos/api-contracts";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState, type FormEvent } from "react";
import { Button, Card, ErrorBanner, Field, Select } from "../../components/ui";
import { describeError, numOrNull, type FieldErrors } from "../../lib/forms";
import { listTopics } from "../planner/api";
import { createQuestion, keys, updateQuestion } from "./api";

interface OptionDraft {
  body: string;
  is_correct: boolean;
}

const emptyOptions = (): OptionDraft[] => [
  { body: "", is_correct: true },
  { body: "", is_correct: false },
];

function TextArea({ label, value, onChange, error, rows = 3 }: { label: string; value: string; onChange: (v: string) => void; error?: string | undefined; rows?: number }) {
  const id = `ta-${label.replace(/\W+/g, "-").toLowerCase()}`;
  return (
    <div>
      <label htmlFor={id} className="block text-sm font-bold">{label}</label>
      <textarea id={id} rows={rows} value={value} onChange={(e) => onChange(e.target.value)} aria-invalid={error ? true : undefined}
        className="mt-1 block w-full rounded-lg border border-line bg-soft px-3 py-2 text-sm text-ink aria-[invalid=true]:border-danger" />
      {error && <p className="mt-1 text-xs font-medium text-danger">{error}</p>}
    </div>
  );
}

/** Add or edit a question. The correct answer is a field on the form: this is the student's own bank. */
export function QuestionForm({ subjects, existing, onDone }: { subjects: Subject[]; existing?: Question | undefined; onDone: () => void }) {
  const qc = useQueryClient();
  const topics = useQuery({ queryKey: ["planner", "topics"], queryFn: ({ signal }) => listTopics(signal) });
  const [v, setV] = useState({
    subject_id: existing?.subject_id ?? subjects[0]?.id ?? "",
    topic_id: existing?.topic_id ?? "",
    unit: existing?.unit ?? "",
    kind: existing?.kind ?? "mcq",
    prompt: existing?.prompt ?? "",
    difficulty: String(existing?.difficulty ?? 2),
    source_kind: existing?.source_kind ?? "own",
    source_year: existing?.source_year ? String(existing.source_year) : "",
    source_label: existing?.source_label ?? "",
    explanation: existing?.explanation ?? "",
    model_answer: existing?.model_answer ?? "",
    numeric_answer: existing?.numeric_answer != null ? String(existing.numeric_answer) : "",
    numeric_tolerance: existing?.numeric_tolerance != null ? String(existing.numeric_tolerance) : "0",
    tags: existing?.tags.join(", ") ?? "",
    marks: existing?.marks != null ? String(existing.marks) : "",
    estimated_minutes: existing?.estimated_minutes != null ? String(existing.estimated_minutes) : "",
  });
  const [hints, setHints] = useState<string[]>(existing?.hints ?? []);
  const [options, setOptions] = useState<OptionDraft[]>(existing && existing.options.length ? existing.options.map((o) => ({ body: o.body, is_correct: o.is_correct })) : emptyOptions());
  const [errors, setErrors] = useState<FieldErrors>({});
  const [banner, setBanner] = useState<string | null>(null);
  const set = (k: keyof typeof v, val: string) => setV((p) => ({ ...p, [k]: val }));

  const save = useMutation({
    mutationFn: (body: QuestionInput) => (existing ? updateQuestion(existing.id, body) : createQuestion(body)),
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
    const mcq = v.kind === "mcq";
    const r = validate(questionInputSchema, {
      subject_id: v.subject_id,
      topic_id: v.topic_id || null,
      unit: v.unit,
      kind: v.kind,
      prompt: v.prompt,
      difficulty: Number(v.difficulty),
      source_kind: v.source_kind,
      source_year: v.source_kind === "pyq" ? numOrNull(v.source_year) : null,
      source_label: v.source_label,
      explanation: v.explanation,
      model_answer: isSelfGraded(v.kind) ? v.model_answer : "",
      numeric_answer: v.kind === "numerical" ? numOrNull(v.numeric_answer) : null,
      numeric_tolerance: v.kind === "numerical" ? (numOrNull(v.numeric_tolerance) ?? 0) : null,
      tags: parseTags(v.tags),
      marks: numOrNull(v.marks),
      estimated_minutes: numOrNull(v.estimated_minutes),
      hints: hints.map((h) => h.trim()).filter(Boolean),
      options: mcq ? options : [],
    });
    if (r.errors) return setErrors(r.errors);
    setErrors({});
    save.mutate(r.data);
  };

  const subjectTopics = (topics.data?.items ?? []).filter((t) => t.subject_id === v.subject_id);

  return (
    <Card>
      <form onSubmit={submit} noValidate aria-label={existing ? "Edit question" : "Add a question"} className="space-y-4">
        <h2 className="text-lg font-extrabold">{existing ? "Edit question" : "Add a question"}</h2>
        {banner && <ErrorBanner>{banner}</ErrorBanner>}
        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
          <Select label="Subject" value={v.subject_id} onChange={(e) => setV((p) => ({ ...p, subject_id: e.target.value, topic_id: "" }))} error={errors.subject_id}>
            {subjects.map((s) => <option key={s.id} value={s.id}>{s.name} (sem {s.semester})</option>)}
          </Select>
          <Field label="Unit or chapter (optional)" value={v.unit} onChange={(e) => set("unit", e.target.value)} error={errors.unit} maxLength={120} />
          <Select label="Planner topic (optional)" value={v.topic_id} onChange={(e) => set("topic_id", e.target.value)}>
            <option value="">None</option>
            {subjectTopics.map((t) => <option key={t.id} value={t.id}>{t.title}</option>)}
          </Select>
          <Select label="Question type" value={v.kind} onChange={(e) => set("kind", e.target.value)} error={errors.kind}>
            {QUESTION_KINDS.map((k) => <option key={k} value={k}>{KIND_LABELS[k]}</option>)}
          </Select>
          <Select label="Difficulty" value={v.difficulty} onChange={(e) => set("difficulty", e.target.value)}>
            {[1, 2, 3].map((d) => <option key={d} value={d}>{DIFFICULTY_LABELS[d]}</option>)}
          </Select>
          <Field label="Tags (comma separated)" value={v.tags} onChange={(e) => set("tags", e.target.value)} error={errors.tags} />
        </div>
        <TextArea label="Question" value={v.prompt} onChange={(x) => set("prompt", x)} error={errors.prompt} rows={4} />

        {v.kind === "mcq" && (
          <fieldset className="space-y-2">
            <legend className="text-sm font-bold">Options (select the correct one)</legend>
            {options.map((o, i) => (
              <div key={i} className="flex items-center gap-2">
                <input type="radio" name="correct" aria-label={`Option ${i + 1} is correct`} checked={o.is_correct} onChange={() => setOptions((p) => p.map((x, j) => ({ ...x, is_correct: j === i })))} className="size-4" />
                <input aria-label={`Option ${i + 1}`} value={o.body} maxLength={500} onChange={(e) => setOptions((p) => p.map((x, j) => (j === i ? { ...x, body: e.target.value } : x)))}
                  className="block w-full rounded-lg border border-line bg-soft px-3 py-2 text-sm text-ink" />
                {options.length > 2 && (
                  <Button type="button" variant="secondary" aria-label={`Remove option ${i + 1}`} onClick={() => setOptions((p) => { const n = p.filter((_, j) => j !== i); return n.some((x) => x.is_correct) ? n : n.map((x, j) => ({ ...x, is_correct: j === 0 })); })}>Remove</Button>
                )}
              </div>
            ))}
            {errors.options && <p className="text-xs font-medium text-danger">{errors.options}</p>}
            {options.length < 6 && <Button type="button" variant="secondary" onClick={() => setOptions((p) => [...p, { body: "", is_correct: false }])}>Add option</Button>}
          </fieldset>
        )}
        {v.kind === "numerical" && (
          <div className="grid gap-3 sm:grid-cols-2">
            <Field label="Correct answer" inputMode="decimal" value={v.numeric_answer} onChange={(e) => set("numeric_answer", e.target.value)} error={errors.numeric_answer} />
            <Field label="Accepted error (±)" inputMode="decimal" value={v.numeric_tolerance} onChange={(e) => set("numeric_tolerance", e.target.value)} error={errors.numeric_tolerance} hint="0 means the number must match exactly." />
          </div>
        )}
        {isSelfGraded(v.kind) && <TextArea label="Model answer" value={v.model_answer} onChange={(x) => set("model_answer", x)} error={errors.model_answer} rows={v.kind === "short" ? 3 : 6} />}
        <div className="grid gap-3 sm:grid-cols-2">
          <Field label="Marks (optional)" inputMode="numeric" value={v.marks} onChange={(e) => set("marks", e.target.value)} error={errors.marks} hint="1 to 100, as set in the paper." />
          <Field label="Estimated minutes (optional)" inputMode="numeric" value={v.estimated_minutes} onChange={(e) => set("estimated_minutes", e.target.value)} error={errors.estimated_minutes} hint="Your own estimate of the solving time." />
        </div>
        <fieldset className="space-y-2">
          <legend className="text-sm font-bold">Hints (optional, up to {MAX_HINTS})</legend>
          {hints.map((h, i) => (
            <div key={i} className="flex items-center gap-2">
              <input aria-label={`Hint ${i + 1}`} value={h} maxLength={500} onChange={(e) => setHints((p) => p.map((x, j) => (j === i ? e.target.value : x)))}
                className="block w-full rounded-lg border border-line bg-soft px-3 py-2 text-sm text-ink" />
              <Button type="button" variant="secondary" aria-label={`Remove hint ${i + 1}`} onClick={() => setHints((p) => p.filter((_, j) => j !== i))}>Remove</Button>
            </div>
          ))}
          {errors.hints && <p className="text-xs font-medium text-danger">{errors.hints}</p>}
          {hints.length < MAX_HINTS && <Button type="button" variant="secondary" onClick={() => setHints((p) => [...p, ""])}>Add hint</Button>}
          <p className="text-xs text-muted">Hints nudge without giving the answer away. They are shown one at a time during practice.</p>
        </fieldset>
        <TextArea label="Explanation (optional)" value={v.explanation} onChange={(x) => set("explanation", x)} error={errors.explanation} />

        <div className="grid gap-3 sm:grid-cols-3">
          <Select label="Where is it from?" value={v.source_kind} onChange={(e) => set("source_kind", e.target.value)}>
            {SOURCE_KINDS.map((k) => <option key={k} value={k}>{SOURCE_LABELS[k]}</option>)}
          </Select>
          {v.source_kind === "pyq" && <Field label="Exam year" inputMode="numeric" value={v.source_year} onChange={(e) => set("source_year", e.target.value)} error={errors.source_year} />}
          <Field label="Source note (optional)" value={v.source_label} onChange={(e) => set("source_label", e.target.value)} error={errors.source_label} hint="For example: End-sem, Unit 3." maxLength={120} />
        </div>
        <div className="flex gap-2">
          <Button type="submit" disabled={save.isPending}>{existing ? "Save changes" : "Add question"}</Button>
          <Button type="button" variant="secondary" onClick={onDone}>Cancel</Button>
        </div>
      </form>
    </Card>
  );
}
