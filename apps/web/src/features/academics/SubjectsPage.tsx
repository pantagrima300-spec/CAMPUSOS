import { subjectInputSchema, type Subject } from "@campusos/api-contracts";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState, type FormEvent } from "react";
import { Button, Card, EmptyState, ErrorBanner, Field } from "../../components/ui";
import { describeError, numOrNull, validate, type FieldErrors } from "../../lib/forms";
import { createSubject, deleteSubject, updateSubject } from "./api";
import { SubjectDot, useSubjects } from "./shared";

const PALETTE = ["#4f46e5", "#0891b2", "#059669", "#d97706", "#db2777", "#7c3aed", "#dc2626", "#0d9488"];
const blank = { name: "", code: "", semester: "1", credits: "", colour: "#4f46e5", target: "75" };

export function SubjectsPage({ defaultSemester }: { defaultSemester: number }) {
  const qc = useQueryClient();
  const subjects = useSubjects();
  const [editing, setEditing] = useState<Subject | null>(null);
  const [v, setV] = useState({ ...blank, semester: String(defaultSemester) });
  const [picked, setPicked] = useState(false);
  const [errors, setErrors] = useState<FieldErrors>({});
  const [banner, setBanner] = useState<string | null>(null);

  const nextColour = () => {
    const used = new Set((subjects.data ?? []).map((s) => s.colour.toLowerCase()));
    return PALETTE.find((c) => !used.has(c)) ?? PALETTE[(subjects.data?.length ?? 0) % PALETTE.length] ?? blank.colour;
  };
  const colour = editing || picked ? v.colour : nextColour();
  const reset = () => {
    setEditing(null);
    setPicked(false);
    setV({ ...blank, semester: String(defaultSemester) });
    setErrors({});
  };
  const done = () => {
    reset();
    setBanner(null);
    void qc.invalidateQueries({ queryKey: ["academics"] });
  };
  const fail = (e: unknown) => {
    const d = describeError(e);
    setErrors(d.fields);
    setBanner(d.banner);
  };
  const save = useMutation({
    mutationFn: (input: Parameters<typeof createSubject>[0]) => (editing ? updateSubject(editing.id, input) : createSubject(input)),
    onSuccess: done,
    onError: fail,
  });
  const remove = useMutation({ mutationFn: deleteSubject, onSuccess: done, onError: fail });

  const submit = (e: FormEvent) => {
    e.preventDefault();
    const r = validate(subjectInputSchema, {
      name: v.name,
      code: v.code,
      semester: Number(v.semester),
      credits: numOrNull(v.credits),
      colour,
      attendance_target: Number(v.target),
    });
    setErrors(r.errors ?? {});
    setBanner(null);
    if (r.data) save.mutate(r.data);
  };

  const startEdit = (s: Subject) => {
    setEditing(s);
    setV({ name: s.name, code: s.code ?? "", semester: String(s.semester), credits: s.credits === null ? "" : String(s.credits), colour: s.colour, target: String(s.attendance_target) });
    setErrors({});
  };
  const set = (k: keyof typeof blank) => (e: React.ChangeEvent<HTMLInputElement>) => setV((p) => ({ ...p, [k]: e.target.value }));

  return (
    <div className="grid gap-6 md:grid-cols-[1fr_20rem]">
      <section aria-labelledby="subjects-h">
        <h2 id="subjects-h" className="text-lg font-semibold">Your subjects</h2>
        <div className="mt-3 space-y-2">
          {subjects.isPending && <p role="status" className="text-ink-muted">Loading…</p>}
          {subjects.isError && <ErrorBanner>We could not load your subjects.</ErrorBanner>}
          {subjects.data?.length === 0 && <EmptyState>No subjects yet. Add the ones you are taking this semester.</EmptyState>}
          {subjects.data?.map((s) => (
            <Card key={s.id} className="flex items-start justify-between gap-3 !p-4">
              <div>
                <p className="flex items-center gap-2 font-semibold">
                  <SubjectDot colour={s.colour} />
                  {s.name}
                </p>
                <p className="text-sm text-ink-muted">
                  {[s.code, `Semester ${s.semester}`, s.credits !== null ? `${s.credits} credits` : null, `target ${s.attendance_target}% attendance`].filter(Boolean).join(" · ")}
                </p>
              </div>
              <div className="flex shrink-0 gap-2">
                <Button variant="secondary" onClick={() => startEdit(s)} aria-label={`Edit ${s.name}`}>Edit</Button>
                <Button
                  variant="secondary"
                  aria-label={`Delete ${s.name}`}
                  onClick={() => {
                    if (window.confirm(`Delete ${s.name}? This also deletes its timetable slots, assignments, exams and attendance. This cannot be undone.`)) remove.mutate(s.id);
                  }}
                >
                  Delete
                </Button>
              </div>
            </Card>
          ))}
        </div>
      </section>

      <Card>
        <form onSubmit={submit} noValidate className="space-y-3" aria-label={editing ? "Edit subject" : "Add subject"}>
          <h2 className="text-lg font-semibold">{editing ? "Edit subject" : "Add a subject"}</h2>
          {banner && <ErrorBanner>{banner}</ErrorBanner>}
          <Field label="Name" value={v.name} onChange={set("name")} error={errors.name} maxLength={120} />
          <Field label="Code (optional)" value={v.code} onChange={set("code")} error={errors.code} maxLength={24} />
          <div className="grid grid-cols-2 gap-3">
            <Field label="Semester" type="number" inputMode="numeric" value={v.semester} onChange={set("semester")} error={errors.semester} />
            <Field label="Credits" type="number" step="0.5" value={v.credits} onChange={set("credits")} error={errors.credits} />
          </div>
          <Field label="Attendance target (%)" type="number" inputMode="numeric" value={v.target} onChange={set("target")} error={errors.attendance_target} hint="Your own goal. Many courses ask for 75%; check your handbook." />
          <Field label="Colour" type="color" value={colour} onChange={(e) => { setPicked(true); set("colour")(e); }} error={errors.colour} className="mt-1 block h-10 w-full cursor-pointer rounded-lg border border-line bg-surface p-1" />
          <div className="flex gap-2">
            <Button type="submit" disabled={save.isPending}>{editing ? "Save changes" : "Add subject"}</Button>
            {editing && <Button type="button" variant="secondary" onClick={reset}>Cancel</Button>}
          </div>
        </form>
      </Card>
    </div>
  );
}
