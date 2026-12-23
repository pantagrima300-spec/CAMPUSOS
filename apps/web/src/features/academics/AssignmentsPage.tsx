import { assignmentInputSchema, type Assignment, type Subject } from "@campusos/api-contracts";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState, type FormEvent } from "react";
import { Button, Card, EmptyState, ErrorBanner, Field } from "../../components/ui";
import { describeError, localToIso, validate, type FieldErrors } from "../../lib/forms";
import { createAssignment, deleteAssignment, keys, listAssignments, setAssignmentStatus } from "./api";
import { NeedsSubjects, SubjectDot, SubjectSelect, formatDateTime } from "./shared";

export function AssignmentForm({ subjects }: { subjects: Subject[] }) {
  const qc = useQueryClient();
  const [v, setV] = useState({ subject_id: "", title: "", due: "", notes: "" });
  const [errors, setErrors] = useState<FieldErrors>({});
  const [banner, setBanner] = useState<string | null>(null);
  const add = useMutation({
    mutationFn: createAssignment,
    onSuccess: () => {
      setV({ subject_id: v.subject_id, title: "", due: "", notes: "" });
      setBanner(null);
      void qc.invalidateQueries({ queryKey: ["academics"] });
    },
    onError: (e) => {
      const d = describeError(e);
      setErrors(d.fields);
      setBanner(d.banner);
    },
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    const r = validate(assignmentInputSchema, { subject_id: v.subject_id, title: v.title, notes: v.notes, due_at: localToIso(v.due), status: "todo" });
    setErrors(r.errors ?? {});
    setBanner(null);
    if (r.data) add.mutate(r.data);
  };
  return (
    <Card>
      <form onSubmit={submit} noValidate className="space-y-3" aria-label="Add assignment">
        <h2 className="text-lg font-semibold">Add an assignment</h2>
        {banner && <ErrorBanner>{banner}</ErrorBanner>}
        <SubjectSelect subjects={subjects} value={v.subject_id} onChange={(x) => setV({ ...v, subject_id: x })} error={errors.subject_id} />
        <Field label="Title" value={v.title} onChange={(e) => setV({ ...v, title: e.target.value })} error={errors.title} maxLength={200} />
        <Field label="Due" type="datetime-local" value={v.due} onChange={(e) => setV({ ...v, due: e.target.value })} error={errors.due_at} />
        <Field label="Notes (optional)" value={v.notes} onChange={(e) => setV({ ...v, notes: e.target.value })} error={errors.notes} />
        <Button type="submit" disabled={add.isPending}>Add assignment</Button>
      </form>
    </Card>
  );
}

export function AssignmentRow({ a, subject }: { a: Assignment; subject: Subject | undefined }) {
  const qc = useQueryClient();
  const refresh = () => void qc.invalidateQueries({ queryKey: ["academics"] });
  const toggle = useMutation({ mutationFn: (s: Assignment["status"]) => setAssignmentStatus(a.id, s), onSuccess: refresh });
  const remove = useMutation({ mutationFn: () => deleteAssignment(a.id), onSuccess: refresh });
  const done = a.status === "done";
  const overdue = !done && new Date(a.due_at).getTime() < Date.now();
  return (
    <li className="flex items-start justify-between gap-3 rounded-card border border-line bg-surface px-4 py-3">
      <div className="flex items-start gap-3">
        <input
          type="checkbox"
          className="mt-1 h-4 w-4"
          checked={done}
          aria-label={`Mark "${a.title}" ${done ? "not done" : "done"}`}
          onChange={() => toggle.mutate(done ? "todo" : "done")}
        />
        <div>
          <p className={`font-medium ${done ? "text-ink-muted line-through" : ""}`}>{a.title}</p>
          <p className="flex items-center gap-2 text-sm text-ink-muted">
            <SubjectDot colour={subject?.colour ?? "#94a3b8"} />
            {subject?.name ?? "Subject"} · due {formatDateTime(a.due_at)}
            {overdue && <span className="rounded-full bg-danger-bg px-2 py-0.5 text-xs font-semibold text-danger">Overdue</span>}
          </p>
          {a.notes && <p className="mt-1 text-sm">{a.notes}</p>}
        </div>
      </div>
      <Button variant="secondary" aria-label={`Delete ${a.title}`} onClick={() => remove.mutate()}>Delete</Button>
    </li>
  );
}

export function AssignmentsPage() {
  const q = useQuery({ queryKey: keys.assignments, queryFn: ({ signal }) => listAssignments(signal) });
  return (
    <NeedsSubjects>
      {(subjects) => {
        const byId = new Map(subjects.map((s) => [s.id, s]));
        const open = (q.data ?? []).filter((a) => a.status !== "done");
        const done = (q.data ?? []).filter((a) => a.status === "done");
        return (
          <div className="grid gap-6 md:grid-cols-[1fr_20rem]">
            <section aria-labelledby="asg-h" className="space-y-4">
              <h2 id="asg-h" className="text-lg font-semibold">Assignments</h2>
              {q.isError && <ErrorBanner>We could not load your assignments.</ErrorBanner>}
              {q.data?.length === 0 && <EmptyState>Nothing due. Add an assignment when you get one.</EmptyState>}
              {open.length > 0 && <ul className="space-y-2" aria-label="To do">{open.map((a) => <AssignmentRow key={a.id} a={a} subject={byId.get(a.subject_id)} />)}</ul>}
              {done.length > 0 && (
                <div>
                  <h3 className="text-sm font-semibold text-ink-muted">Done</h3>
                  <ul className="mt-1 space-y-2" aria-label="Done">{done.map((a) => <AssignmentRow key={a.id} a={a} subject={byId.get(a.subject_id)} />)}</ul>
                </div>
              )}
            </section>
            <AssignmentForm subjects={subjects} />
          </div>
        );
      }}
    </NeedsSubjects>
  );
}
