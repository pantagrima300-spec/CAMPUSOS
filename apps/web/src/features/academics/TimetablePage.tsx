import { SLOT_KINDS, WEEKDAYS, slotInputSchema, type Subject } from "@campusos/api-contracts";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState, type FormEvent } from "react";
import { Button, Card, ErrorBanner, Field, Select } from "../../components/ui";
import { describeError, validate, type FieldErrors } from "../../lib/forms";
import { createSlot, deleteSlot, keys, listSlots } from "./api";
import { NeedsSubjects, SubjectDot, SubjectSelect } from "./shared";

const kindLabel = (k: string) => `${k[0]?.toUpperCase() ?? ""}${k.slice(1)}`;

function SlotForm({ subjects }: { subjects: Subject[] }) {
  const qc = useQueryClient();
  const [v, setV] = useState({ subject_id: "", day: "1", start: "09:00", end: "09:50", room: "", kind: "lecture" });
  const [errors, setErrors] = useState<FieldErrors>({});
  const [banner, setBanner] = useState<string | null>(null);
  const add = useMutation({
    mutationFn: createSlot,
    onSuccess: () => {
      setErrors({});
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
    const r = validate(slotInputSchema, { subject_id: v.subject_id, day_of_week: Number(v.day), start_time: v.start, end_time: v.end, room: v.room, kind: v.kind });
    setErrors(r.errors ?? {});
    setBanner(null);
    if (r.data) add.mutate(r.data);
  };
  return (
    <Card>
      <form onSubmit={submit} noValidate className="space-y-3" aria-label="Add class">
        <h2 className="text-lg font-semibold">Add a class</h2>
        {banner && <ErrorBanner>{banner}</ErrorBanner>}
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
        <Button type="submit" disabled={add.isPending}>Add class</Button>
      </form>
    </Card>
  );
}

export function TimetablePage() {
  const qc = useQueryClient();
  const slots = useQuery({ queryKey: keys.slots, queryFn: ({ signal }) => listSlots(signal) });
  const [removeError, setRemoveError] = useState<string | null>(null);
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
                              <Button
                                variant="secondary"
                                aria-label={`Remove ${sub?.name ?? "class"} on ${day} at ${s.start_time}`}
                                onClick={() => {
                                  if (window.confirm(`Remove ${sub?.name ?? "this class"} on ${day} at ${s.start_time}?`)) remove.mutate(s.id);
                                }}
                              >
                                Remove
                              </Button>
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
            <SlotForm subjects={subjects} />
          </div>
        );
      }}
    </NeedsSubjects>
  );
}
