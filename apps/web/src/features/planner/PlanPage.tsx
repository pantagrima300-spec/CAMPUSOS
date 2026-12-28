import { WEEKDAYS, minutesLabel, mondayOf, localDate, addDays, type StudySession } from "@campusos/api-contracts";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { Link } from "react-router-dom";
import { Button, Card, EmptyState, ErrorBanner } from "../../components/ui";
import { describeError } from "../../lib/forms";
import { SubjectDot } from "../academics/shared";
import { generatePlan, getPlan, keys, setSessionStatus } from "./api";

const shortDate = (d: string) => new Date(`${d}T00:00:00`).toLocaleDateString(undefined, { day: "numeric", month: "short" });

function SessionRow({ s, week }: { s: StudySession; week: string }) {
  const qc = useQueryClient();
  const set = useMutation({ mutationFn: (st: StudySession["status"]) => setSessionStatus(s.id, st), onSuccess: () => void qc.invalidateQueries({ queryKey: ["planner"] }) });
  const muted = s.status !== "planned";
  const later = s.on_date > localDate();
  return (
    <li className="flex flex-wrap items-center justify-between gap-3 rounded-card border border-line bg-surface px-4 py-3" data-week={week}>
      <div className={muted ? "text-ink-muted" : ""}>
        <p className={`flex items-center gap-2 font-medium ${s.status === "skipped" ? "line-through" : ""}`}><SubjectDot colour={s.subject_colour} />{s.topic_title}</p>
        <p className="text-sm text-ink-muted">{s.start_time}–{s.end_time} · {minutesLabel(s.minutes)} · {s.subject_name}{s.status !== "planned" ? ` · ${s.status}` : ""}</p>
      </div>
      <div className="flex gap-2">
        {s.status !== "done" && <Button variant="secondary" disabled={set.isPending || later} title={later ? "You can mark a session done on its day" : undefined} onClick={() => set.mutate("done")} aria-label={`Mark ${s.topic_title} session done`}>Done</Button>}
        {s.status === "planned" && <Button variant="secondary" disabled={set.isPending} onClick={() => set.mutate("skipped")} aria-label={`Skip ${s.topic_title} session`}>Skip</Button>}
        {s.status !== "planned" && <Button variant="secondary" disabled={set.isPending} onClick={() => set.mutate("planned")} aria-label={`Undo ${s.topic_title} session`}>Undo</Button>}
      </div>
    </li>
  );
}

export function PlanPage() {
  const qc = useQueryClient();
  const [week, setWeek] = useState(() => mondayOf(localDate()));
  const [banner, setBanner] = useState<string | null>(null);
  const q = useQuery({ queryKey: keys.plan(week), queryFn: ({ signal }) => getPlan(week, signal) });
  const gen = useMutation({
    mutationFn: () => generatePlan(week),
    onSuccess: (v) => {
      setBanner(null);
      qc.setQueryData(keys.plan(week), v);
      void qc.invalidateQueries({ queryKey: ["planner", "topics"] });
    },
    onError: (e) => setBanner(describeError(e).banner ?? "Could not generate the plan."),
  });

  const thisMonday = mondayOf(localDate());
  const plan = q.data;
  const end = addDays(week, 6);

  return (
    <section aria-labelledby="plan-h" className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 id="plan-h" className="text-lg font-semibold">Week of {shortDate(week)} <span className="text-sm font-normal text-ink-muted">to {shortDate(end)}</span></h2>
          <p className="text-sm text-ink-muted">Sessions fit around your classes and availability. Anything that does not fit is listed below.</p>
        </div>
        <div className="flex gap-2">
          <Button variant="secondary" onClick={() => setWeek(addDays(week, -7))} disabled={week <= addDays(thisMonday, -7)} aria-label="Previous week">‹</Button>
          <Button variant="secondary" onClick={() => setWeek(thisMonday)} disabled={week === thisMonday}>This week</Button>
          <Button variant="secondary" onClick={() => setWeek(addDays(week, 7))} aria-label="Next week">›</Button>
        </div>
      </div>

      {banner && <ErrorBanner>{banner}</ErrorBanner>}
      {q.isError && <ErrorBanner>We could not load your plan.</ErrorBanner>}

      {plan?.needs_availability && (
        <EmptyState>
          Tell the planner when you can study first.{" "}
          <Link to="/planner/availability" className="font-medium text-brand-700 underline">Set availability</Link>
        </EmptyState>
      )}

      <div><Button onClick={() => gen.mutate()} disabled={gen.isPending || !!plan?.needs_availability}>{plan?.sessions.length ? "Regenerate plan" : "Generate plan"}</Button>
        <span className="ml-3 text-xs text-ink-muted">Regenerating replaces planned sessions in this week. Sessions you completed stay.</span></div>

      {plan && plan.sessions.length === 0 && !plan.needs_availability && (
        <EmptyState>{plan.unscheduled.length > 0 ? "Nothing fits in this week's free time yet. The topics that did not fit are listed below." : "No sessions this week yet. Add topics, then generate a plan."}</EmptyState>
      )}

      {WEEKDAYS.map((name, i) => {
        const date = addDays(week, i);
        const items = (plan?.sessions ?? []).filter((s) => s.on_date === date);
        if (items.length === 0) return null;
        const total = items.filter((s) => s.status !== "skipped").reduce((n, s) => n + s.minutes, 0);
        return (
          <div key={date}>
            <h3 className="text-sm font-semibold text-ink-muted">{name} {shortDate(date)} <span className="font-normal">· {minutesLabel(total)}</span></h3>
            <ul className="mt-1 space-y-2">{items.map((s) => <SessionRow key={s.id} s={s} week={week} />)}</ul>
          </div>
        );
      })}

      {plan && plan.unscheduled.length > 0 && !plan.needs_availability && (
        <Card>
          <h3 className="font-semibold">Not scheduled</h3>
          <p className="text-sm text-ink-muted">This work did not fit. Nothing is dropped silently: free more time, raise your daily limit, or reduce estimates.</p>
          <ul className="mt-2 space-y-2 text-sm">
            {plan.unscheduled.map((u) => (
              <li key={u.topic_id}><span className="font-medium">{u.title}</span> <span className="text-ink-muted">({u.subject_name}) · {minutesLabel(u.remaining_minutes)} left</span><br /><span className="text-ink-muted">{u.reason}</span></li>
            ))}
          </ul>
        </Card>
      )}
    </section>
  );
}
