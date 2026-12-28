import { SLOT_KINDS, WEEKDAYS, slotInputSchema, type Slot, type SlotInput, type Subject } from "@campusos/api-contracts";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState, type FormEvent } from "react";
import { Button, Card, ErrorBanner, Field, Select } from "../../components/ui";
import { describeError, validate, type FieldErrors } from "../../lib/forms";
import { createSlot, deleteSlot, keys, listSlots, updateSlot } from "./api";
import { NeedsSubjects, SubjectDot, SubjectSelect } from "./shared";

const kindLabel = (k: string) => `${k[0]?.toUpperCase() ?? ""}${k.slice(1)}`;

const BLANK = { subject_id: "", day: "1", start: "09:00", end: "09:50", room: "", kind: "lecture" };

function SlotForm({ subjects, editing, onDone }: { subjects: Subject[]; editing: Slot | null; onDone: () => void }) {
  const qc = useQueryClient();
  const [v, setV] = useState(
    editing
      ? { subject_id: editing.subject_id, day: String(editing.day_of_week), start: editing.start_time, end: editing.end_time, room: editing.room ?? "", kind: editing.kind }
      : BLANK,
  );
  const [errors, setErrors] = useState<FieldErrors>({});
  const [banner, setBanner] = useState<string | null>(null);
  const [added, setAdded] = useState<string | null>(null);
  const add = useMutation({
    mutationFn: (b: SlotInput) => (editing ? updateSlot(editing.id, b) : createSlot(b)),
    onSuccess: () => {
      setErrors({});
      setBanner(null);
      void qc.invalidateQueries({ queryKey: ["academics"] });
      if (editing) onDone();
      else {
        setV({ ...BLANK, subject_id: v.subject_id });
        setAdded("Class added to your timetable.");
      }
    },
    onError: (e) => {
      const d = describeError(e);
      setErrors(d.fields);
      setBanner(d.banner);
    },
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    const r = validate(slotInputSchema, { subject_id: v.subject_id, day_of_week: Number(v.day), start_time: v.start, end_time: v.end, room: v.room, kind: v.kind });
    setErrors(r.errors ?? {});
    setBanner(null);
    setAdded(null);
    if (r.data) add.mutate(r.data);
  };
  return (
    <Card>
      <form onSubmit={submit} noValidate className="space-y-3" aria-label={editing ? "Edit class" : "Add class"}>
        <h2 className="text-lg font-semibold">{editing ? "Edit class" : "Add a class"}</h2>
        {banner && <ErrorBanner>{banner}</ErrorBanner>}
        {added && <p role="status" className="rounded-lg bg-ok-bg px-3 py-2 text-sm font-medium text-ok">{added}</p>}
        <SubjectSelect subjects={subjects} value={v.subject_id} onChange={(x) => setV({ ...v, subject_id: x })} error={errors.subject_id} />
        <Select label="Day" value={v.day} onChange={(e) => setV({ ...v, day: e.target.value })} error={errors.day_of_week}>
          {WEEKDAYS.map((d, i) => (
            <option key={d} value={i + 1}>{d}</option>
          ))}
        </Select>
        <div className="grid grid-cols-2 gap-3">
          <Field label="Starts" type="time" value={v.start} onChange={(e) => setV({ ...v, start: e.target.value })} error={errors.start_time} />
          <Field label="Ends" type="time" value={v.end} onChange={(e) => setV({ ...v, end: e.target.value })} error={errors.end_time} />
        </div>
        <Field label="Room (optional)" value={v.room} onChange={(e) => setV({ ...v, room: e.target.value })} error={errors.room} maxLength={60} />
        <Select label="Type" value={v.kind} onChange={(e) => setV({ ...v, kind: e.target.value })} error={errors.kind}>
          {SLOT_KINDS.map((k) => (
            <option key={k} value={k}>{kindLabel(k)}</option>
          ))}
        </Select>
        <div className="flex gap-2">
          <Button type="submit" disabled={add.isPending}>{editing ? "Save changes" : "Add class"}</Button>
          {editing && <Button type="button" variant="secondary" onClick={onDone}>Cancel</Button>}
        </div>
      </form>
    </Card>
  );
}

export function TimetablePage() {
  const qc = useQueryClient();
  const slots = useQuery({ queryKey: keys.slots, queryFn: ({ signal }) => listSlots(signal) });
  const [removeError, setRemoveError] = useState<string | null>(null);
  const [editing, setEditing] = useState<Slot | null>(null);
  const remove = useMutation({
    mutationFn: deleteSlot,
    onSuccess: () => {
      setRemoveError(null);
      void qc.invalidateQueries({ queryKey: ["academics"] });
    },
    onError: () => setRemoveError("We could not remove that class. Please try again."),
  });

  return (
    <NeedsSubjects>
      {(subjects) => {
        const byId = new Map(subjects.map((s) => [s.id, s]));
        return (
          <div className="grid gap-6 md:grid-cols-[1fr_20rem]">
            <section aria-labelledby="week-h">
              <h2 id="week-h" className="text-lg font-semibold">Your week</h2>
              {slots.isError && <ErrorBanner>We could not load your timetable.</ErrorBanner>}
              {removeError && <ErrorBanner>{removeError}</ErrorBanner>}
              <div className="mt-3 space-y-4">
                {WEEKDAYS.map((day, i) => {
                  const items = (slots.data ?? []).filter((s) => s.day_of_week === i + 1);
                  if (items.length === 0) return null;
                  return (
                    <div key={day}>
                      <h3 className="text-sm font-semibold text-ink-muted">{day}</h3>
                      <ul className="mt-1 space-y-2">
                        {items.map((s) => {
                          const sub = byId.get(s.subject_id);
                          return (
                            <li key={s.id} className="flex items-center justify-between gap-3 rounded-card border border-line bg-surface px-4 py-3">
                              <div>
                                <p className="flex items-center gap-2 font-medium">
                                  <SubjectDot colour={sub?.colour ?? "#94a3b8"} />
                                  {sub?.name ?? "Subject"}
                                </p>
                                <p className="text-sm text-ink-muted">
                                  {s.start_time}–{s.end_time} · {kindLabel(s.kind)}
                                  {s.room ? ` · ${s.room}` : ""}
                                </p>
                              </div>
                              <div className="flex gap-2">
                              <Button variant="secondary" aria-label={`Edit ${sub?.name ?? "class"} on ${day} at ${s.start_time}`} onClick={() => setEditing(s)}>
                                Edit
                              </Button>
                              <Button
                                variant="secondary"
                                aria-label={`Remove ${sub?.name ?? "class"} on ${day} at ${s.start_time}`}
                                onClick={() => {
                                  if (window.confirm(`Remove ${sub?.name ?? "this class"} on ${day} at ${s.start_time}?`)) remove.mutate(s.id);
                                }}
                              >
                                Remove
                              </Button>
                              </div>
                            </li>
                          );
                        })}
                      </ul>
                    </div>
                  );
                })}
                {slots.data?.length === 0 && <p className="rounded-card border border-dashed border-line bg-surface px-4 py-6 text-center text-sm text-ink-muted">No classes yet. Add your weekly classes so Today knows what you have.</p>}
              </div>
            </section>
            <SlotForm key={editing?.id ?? "new"} subjects={subjects} editing={editing} onDone={() => setEditing(null)} />
          </div>
        );
      }}
    </NeedsSubjects>
  );
}
