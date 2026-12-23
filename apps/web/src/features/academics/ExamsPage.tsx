import { EXAM_KINDS, examInputSchema, type Subject } from "@campusos/api-contracts";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState, type FormEvent } from "react";
import { Button, Card, EmptyState, ErrorBanner, Field, Select } from "../../components/ui";
import { describeError, localToIso, numOrNull, validate, type FieldErrors } from "../../lib/forms";
import { createExam, deleteExam, keys, listExams } from "./api";
import { NeedsSubjects, SubjectDot, SubjectSelect, formatDateTime } from "./shared";

function ExamForm({ subjects }: { subjects: Subject[] }) {
  const qc = useQueryClient();
  const blank = { subject_id: "", title: "", kind: "midterm", at: "", duration: "", location: "", max: "", got: "", notes: "" };
  const [v, setV] = useState(blank);
  const [errors, setErrors] = useState<FieldErrors>({});
  const [banner, setBanner] = useState<string | null>(null);
  const add = useMutation({
    mutationFn: createExam,
    onSuccess: () => {
      setV(blank);
      setBanner(null);
      void qc.invalidateQueries({ queryKey: ["academics"] });
    },
    onError: (e) => {
      const d = describeError(e);
      setErrors(d.fields);
      setBanner(d.banner);
    },
  });
  const set = (k: keyof typeof blank) => (e: React.ChangeEvent<HTMLInputElement>) => setV((p) => ({ ...p, [k]: e.target.value }));
  const submit = (e: FormEvent) => {
    e.preventDefault();
    const r = validate(examInputSchema, {
      subject_id: v.subject_id, title: v.title, kind: v.kind, starts_at: localToIso(v.at),
      duration_minutes: numOrNull(v.duration), location: v.location, syllabus_notes: v.notes,
      max_marks: numOrNull(v.max), marks_obtained: numOrNull(v.got),
    });
    setErrors(r.errors ?? {});
    setBanner(null);
    if (r.data) add.mutate(r.data);
  };
  return (
    <Card>
      <form onSubmit={submit} noValidate className="space-y-3" aria-label="Add exam">
        <h2 className="text-lg font-semibold">Add an exam</h2>
        {banner && <ErrorBanner>{banner}</ErrorBanner>}
        <SubjectSelect subjects={subjects} value={v.subject_id} onChange={(x) => setV({ ...v, subject_id: x })} error={errors.subject_id} />
        <Field label="Title" value={v.title} onChange={set("title")} error={errors.title} maxLength={200} />
        <Select label="Type" value={v.kind} onChange={(e) => setV({ ...v, kind: e.target.value })} error={errors.kind}>
          {EXAM_KINDS.map((k) => <option key={k} value={k}>{k[0]?.toUpperCase()}{k.slice(1)}</option>)}
        </Select>
        <Field label="Starts" type="datetime-local" value={v.at} onChange={set("at")} error={errors.starts_at} />
        <div className="grid grid-cols-2 gap-3">
          <Field label="Minutes" type="number" value={v.duration} onChange={set("duration")} error={errors.duration_minutes} />
          <Field label="Location" value={v.location} onChange={set("location")} error={errors.location} />
        </div>
        <div className="grid grid-cols-2 gap-3">
          <Field label="Max marks" type="number" step="any" value={v.max} onChange={set("max")} error={errors.max_marks} />
          <Field label="Marks obtained" type="number" step="any" value={v.got} onChange={set("got")} error={errors.marks_obtained} />
        </div>
        <Field label="Syllabus notes (optional)" value={v.notes} onChange={set("notes")} error={errors.syllabus_notes} />
        <Button type="submit" disabled={add.isPending}>Add exam</Button>
      </form>
    </Card>
  );
}

export function ExamsPage() {
  const qc = useQueryClient();
  const q = useQuery({ queryKey: keys.exams, queryFn: ({ signal }) => listExams(signal) });
  const remove = useMutation({ mutationFn: deleteExam, onSuccess: () => void qc.invalidateQueries({ queryKey: ["academics"] }) });
  return (
    <NeedsSubjects>
      {(subjects) => {
        const byId = new Map(subjects.map((s) => [s.id, s]));
        return (
          <div className="grid gap-6 md:grid-cols-[1fr_20rem]">
            <section aria-labelledby="exam-h">
              <h2 id="exam-h" className="text-lg font-semibold">Exams</h2>
              {q.isError && <ErrorBanner>We could not load your exams.</ErrorBanner>}
              {q.data?.length === 0 && <div className="mt-3"><EmptyState>No exams yet.</EmptyState></div>}
              <ul className="mt-3 space-y-2">
                {q.data?.map((x) => {
                  const sub = byId.get(x.subject_id);
                  return (
                    <li key={x.id} className="flex items-start justify-between gap-3 rounded-card border border-line bg-surface px-4 py-3">
                      <div>
                        <p className="font-medium">{x.title} <span className="text-sm font-normal text-ink-muted">({x.kind})</span></p>
                        <p className="flex items-center gap-2 text-sm text-ink-muted">
                          <SubjectDot colour={sub?.colour ?? "#94a3b8"} />
                          {sub?.name ?? "Subject"} · {formatDateTime(x.starts_at)}
                          {x.duration_minutes ? ` · ${x.duration_minutes} min` : ""}
                          {x.location ? ` · ${x.location}` : ""}
                        </p>
                        {x.marks_obtained !== null && x.max_marks !== null && (
                          <p className="mt-1 text-sm">Your marks: {x.marks_obtained}/{x.max_marks} ({Math.round((x.marks_obtained / x.max_marks) * 1000) / 10}%)</p>
                        )}
                      </div>
                      <Button variant="secondary" aria-label={`Delete ${x.title}`} onClick={() => remove.mutate(x.id)}>Delete</Button>
                    </li>
                  );
                })}
              </ul>
            </section>
            <ExamForm subjects={subjects} />
          </div>
        );
      }}
    </NeedsSubjects>
  );
}
