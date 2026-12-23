import { WEEKDAYS, settingsSchema, validate, type Settings } from "@campusos/api-contracts";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useState, type FormEvent } from "react";
import { Button, Card, ErrorBanner, Field, Select } from "../../components/ui";
import { describeError, type FieldErrors } from "../../lib/forms";
import { getSettings, keys, putSettings } from "./api";

export function AvailabilityPage() {
  const qc = useQueryClient();
  const q = useQuery({ queryKey: keys.settings, queryFn: ({ signal }) => getSettings(signal) });
  const [limits, setLimits] = useState({ max: "240", session: "50", brk: "10" });
  const [windows, setWindows] = useState<Settings["windows"]>([]);
  const [draft, setDraft] = useState({ day: "1", start: "17:00", end: "19:00" });
  const [errors, setErrors] = useState<FieldErrors>({});
  const [banner, setBanner] = useState<string | null>(null);
  const [saved, setSaved] = useState(false);

  useEffect(() => {
    if (q.data) {
      setLimits({ max: String(q.data.max_minutes_per_day), session: String(q.data.session_minutes), brk: String(q.data.break_minutes) });
      setWindows(q.data.windows);
    }
  }, [q.data]);

  const save = useMutation({
    mutationFn: putSettings,
    onSuccess: () => {
      setBanner(null);
      setSaved(true);
      void qc.invalidateQueries({ queryKey: ["planner"] });
    },
    onError: (e) => {
      const d = describeError(e);
      setErrors(d.fields);
      setBanner(d.banner);
    },
  });

  const addWindow = () => {
    const r = validate(settingsSchema, { max_minutes_per_day: 240, session_minutes: 50, break_minutes: 10, windows: [...windows, { day_of_week: Number(draft.day), start_time: draft.start, end_time: draft.end }] });
    if (r.errors) {
      setErrors({ window: r.errors.end_time ?? r.errors.windows ?? r.errors.start_time ?? "Check the window" });
      return;
    }
    setErrors({});
    setSaved(false);
    setWindows(r.data.windows);
  };

  const submit = (e: FormEvent) => {
    e.preventDefault();
    setSaved(false);
    const r = validate(settingsSchema, { max_minutes_per_day: Number(limits.max), session_minutes: Number(limits.session), break_minutes: Number(limits.brk), windows });
    setErrors(r.errors ?? {});
    setBanner(null);
    if (r.data) save.mutate(r.data);
  };

  if (q.isPending) return <p role="status" className="text-ink-muted">Loading…</p>;
  if (q.isError) return <ErrorBanner>We could not load your availability.</ErrorBanner>;

  return (
    <form onSubmit={submit} noValidate className="grid gap-6 md:grid-cols-2" aria-label="Availability">
      <Card>
        <h2 className="text-lg font-semibold">When can you study?</h2>
        <p className="mt-1 text-sm text-ink-muted">The planner only schedules inside these windows, and never over your timetable classes.</p>
        <ul className="mt-3 space-y-2">
          {windows.length === 0 && <li className="text-sm text-ink-muted">No windows yet.</li>}
          {[...windows].sort((a, b) => a.day_of_week - b.day_of_week || a.start_time.localeCompare(b.start_time)).map((w) => (
            <li key={`${w.day_of_week}-${w.start_time}`} className="flex items-center justify-between rounded-lg border border-line px-3 py-2 text-sm">
              <span>{WEEKDAYS[w.day_of_week - 1]} {w.start_time}–{w.end_time}</span>
              <Button type="button" variant="secondary" aria-label={`Remove ${WEEKDAYS[w.day_of_week - 1]} ${w.start_time}`} onClick={() => { setWindows(windows.filter((x) => x !== w)); setSaved(false); }}>Remove</Button>
            </li>
          ))}
        </ul>
        <div className="mt-4 grid grid-cols-3 gap-2">
          <Select label="Day" value={draft.day} onChange={(e) => setDraft({ ...draft, day: e.target.value })}>
            {WEEKDAYS.map((d, i) => <option key={d} value={i + 1}>{d}</option>)}
          </Select>
          <Field label="From" type="time" value={draft.start} onChange={(e) => setDraft({ ...draft, start: e.target.value })} />
          <Field label="To" type="time" value={draft.end} onChange={(e) => setDraft({ ...draft, end: e.target.value })} />
        </div>
        {errors.window && <p role="alert" className="mt-2 text-xs font-medium text-danger">{errors.window}</p>}
        <div className="mt-3"><Button type="button" variant="secondary" onClick={addWindow}>Add window</Button></div>
      </Card>

      <Card>
        <h2 className="text-lg font-semibold">Limits</h2>
        {banner && <div className="mt-2"><ErrorBanner>{banner}</ErrorBanner></div>}
        <div className="mt-3 space-y-3">
          <Field label="Most minutes to study per day" type="number" value={limits.max} onChange={(e) => setLimits({ ...limits, max: e.target.value })} error={errors.max_minutes_per_day} />
          <Field label="Longest single session (minutes)" type="number" value={limits.session} onChange={(e) => setLimits({ ...limits, session: e.target.value })} error={errors.session_minutes} />
          <Field label="Break after each session (minutes)" type="number" value={limits.brk} onChange={(e) => setLimits({ ...limits, brk: e.target.value })} error={errors.break_minutes} />
          {errors.windows && <p role="alert" className="text-xs font-medium text-danger">{errors.windows}</p>}
          {saved && <p role="status" className="rounded-lg bg-ok-bg px-3 py-2 text-sm font-medium text-ok">Saved. Generate your plan to use it.</p>}
          <Button type="submit" disabled={save.isPending}>Save availability</Button>
        </div>
      </Card>
    </form>
  );
}
