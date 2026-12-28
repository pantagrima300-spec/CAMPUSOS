import { describeStanding } from "@campusos/api-contracts";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link } from "react-router-dom";
import { Button, Card, EmptyState, ErrorBanner } from "../../components/ui";
import { fetchOverview, keys, markAttendance } from "./api";
import { SubjectDot, formatDateTime } from "./shared";

export function OverviewPage() {
  const qc = useQueryClient();
  const q = useQuery({ queryKey: keys.overview, queryFn: ({ signal }) => fetchOverview(signal) });
  const mark = useMutation({
    mutationFn: markAttendance,
    onSuccess: () => void qc.invalidateQueries({ queryKey: ["academics"] }),
  });
  if (q.isPending) return <p role="status" className="text-ink-muted">Loading…</p>;
  if (q.isError) return <ErrorBanner>We could not load your overview. Please refresh the page.</ErrorBanner>;
  const o = q.data;

  if (o.subject_count === 0)
    return (
      <EmptyState>
        Start by adding your subjects.{" "}
        <Link to="/academics/subjects" className="font-medium text-brand-700 underline">Add subjects</Link>
      </EmptyState>
    );

  const overdue = o.assignments.filter((a) => new Date(a.due_at).getTime() < Date.now());
  const attention = o.attendance.filter((s) => s.status === "below" || s.status === "at_edge");

  return (
    <div className="grid gap-4 md:grid-cols-2">
      <Card>
        <h2 className="font-semibold">Today&apos;s classes</h2>
        {o.today_classes.length === 0 ? (
          <p className="mt-2 text-sm text-ink-muted">No classes on your timetable today.</p>
        ) : (
          <ul className="mt-2 space-y-2">
            {o.today_classes.map((c) => (
              <li key={c.id} className="flex flex-wrap items-center justify-between gap-2 text-sm">
                <span className="flex items-center gap-2"><SubjectDot colour={c.subject_colour} />{c.start_time} {c.subject_name}{c.room ? ` · ${c.room}` : ""}</span>
                <span className="flex items-center gap-1" role="group" aria-label={`Mark ${c.subject_name} at ${c.start_time}`}>
                  {(["present", "absent"] as const).map((st) => (
                    <Button
                      key={st}
                      variant="secondary"
                      className="!px-2.5 !py-1 text-xs"
                      aria-pressed={c.marked === st}
                      aria-label={`${st[0]?.toUpperCase()}${st.slice(1)}: ${c.subject_name} at ${c.start_time}`}
                      disabled={mark.isPending}
                      onClick={() => mark.mutate({ subject_id: c.subject_id, on_date: o.date, status: st, slot_id: c.id })}
                    >
                      {st[0]?.toUpperCase()}{st.slice(1)}
                    </Button>
                  ))}
                  {!c.marked && <span className="ml-1 text-xs text-ink-muted">not marked</span>}
                </span>
              </li>
            ))}
          </ul>
        )}
      </Card>

      <Card>
        <h2 className="font-semibold">Deadlines <span className="text-sm font-normal text-ink-muted">(next 14 days)</span></h2>
        {overdue.length > 0 && <p className="mt-2 text-sm font-medium text-danger">{overdue.length} overdue</p>}
        {o.assignments.length === 0 ? (
          <p className="mt-2 text-sm text-ink-muted">Nothing due soon.</p>
        ) : (
          <ul className="mt-2 space-y-1 text-sm">
            {o.assignments.slice(0, 6).map((a) => (
              <li key={a.id}>{a.title} <span className="text-ink-muted">· {formatDateTime(a.due_at)}</span></li>
            ))}
          </ul>
        )}
        <Link to="/academics/assignments" className="mt-2 inline-block text-sm font-medium text-brand-700 underline">All assignments</Link>
      </Card>

      <Card>
        <h2 className="font-semibold">Upcoming exams <span className="text-sm font-normal text-ink-muted">(next 30 days)</span></h2>
        {o.exams.length === 0 ? (
          <p className="mt-2 text-sm text-ink-muted">No exams in the next 30 days.</p>
        ) : (
          <ul className="mt-2 space-y-1 text-sm">
            {o.exams.map((x) => (
              <li key={x.id}>{x.title} <span className="text-ink-muted">· {formatDateTime(x.starts_at)}</span></li>
            ))}
          </ul>
        )}
      </Card>

      <Card>
        <h2 className="font-semibold">Attendance needs attention</h2>
        {attention.length === 0 ? (
          <p className="mt-2 text-sm text-ink-muted">Nothing at or below your targets.</p>
        ) : (
          <ul className="mt-2 space-y-2 text-sm">
            {attention.map((s) => (
              <li key={s.subject_id}><span className="font-medium">{s.name}</span> {s.percent !== null && `(${(Math.round(s.percent * 10) / 10).toFixed(1)}%)`}<br /><span className="text-ink-muted">{describeStanding(s)}</span></li>
            ))}
          </ul>
        )}
        <Link to="/academics/attendance" className="mt-2 inline-block text-sm font-medium text-brand-700 underline">Mark attendance</Link>
      </Card>
    </div>
  );
}
