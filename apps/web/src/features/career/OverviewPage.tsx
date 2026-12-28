import { DSA_TARGET_PER_TOPIC, OPP_STATUS_LABELS, checklistLabel, daysLeftText, topicLabel, type CareerOverview, type CareerRec, type OppStatus } from "@campusos/api-contracts";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link } from "react-router-dom";
import { Card, EmptyState, ErrorBanner } from "../../components/ui";
import { describeError } from "../../lib/forms";
import { getOverview, keys, setChecklist } from "./api";
import { dateText } from "./shared";

function Stat({ label, value, hint }: { label: string; value: string; hint?: string }) {
  return (
    <Card>
      <p className="text-xs font-bold uppercase tracking-wide text-muted">{label}</p>
      <p className="mt-1 text-2xl font-extrabold">{value}</p>
      {hint && <p className="text-xs text-muted">{hint}</p>}
    </Card>
  );
}

function target(a: CareerRec["action"]): string {
  switch (a.type) {
    case "dsa": return a.topic ? `/career/dsa?topic=${a.topic}` : "/career/dsa";
    case "project": return "/career/projects";
    case "opportunity": return `/career/opportunities?open=${a.id}`;
    case "opportunities": return "/career/opportunities";
    default: return "/career";
  }
}

function Body({ r }: { r: CareerOverview }) {
  const qc = useQueryClient();
  const toggle = useMutation({ mutationFn: ({ key, done }: { key: string; done: boolean }) => setChecklist(key, done), onSuccess: () => qc.invalidateQueries({ queryKey: keys.all }) });
  const doneCount = r.checklist.filter((c) => c.done).length;
  return (
    <div className="space-y-6">
      <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
        <Stat label="DSA solved" value={`${r.dsa.solved} / ${r.dsa.total}`} hint={`${r.dsa.covered_topics} of ${r.dsa.topics.length} topics started`} />
        <Stat label="Projects" value={String(r.projects.total)} hint={`${r.projects.shipped} shipped, ${r.projects.with_gaps} with gaps to fix`} />
        <Stat label="Open applications" value={String(r.opportunities.open)} hint={`${r.opportunities.total} tracked in all`} />
        <Stat label="Checklist" value={`${doneCount} / ${r.checklist.length}`} hint="Ticked by you; nothing verifies it" />
      </div>

      {r.notes.length > 0 && <ul className="space-y-1 text-sm text-ink-muted">{r.notes.map((n) => <li key={n}>{n}</li>)}</ul>}

      <section aria-labelledby="recs">
        <h2 id="recs" className="mb-2 text-lg font-extrabold">What to do next</h2>
        {r.recommendations.length === 0 ? <EmptyState>Nothing needs attention right now.</EmptyState> : (
          <ul className="space-y-3">
            {r.recommendations.map((x) => (
              <li key={x.id} className="flex flex-wrap items-center justify-between gap-3 rounded-card border border-line bg-panel p-4 shadow-card">
                <div className="min-w-0 flex-1">
                  <p className="font-semibold">{x.title}</p>
                  <p className="mt-1 text-sm text-muted">{x.reason}</p>
                </div>
                {x.action.type !== "checklist" && (
                  <Link to={target(x.action)} aria-label={x.title} className="inline-flex min-h-10 items-center rounded-lg border border-line bg-panel px-4 text-sm font-bold hover:bg-soft">Open</Link>
                )}
              </li>
            ))}
          </ul>
        )}
      </section>

      <section aria-labelledby="dates" className="grid gap-4 md:grid-cols-2">
        <Card>
          <h2 id="dates" className="font-extrabold">Coming up</h2>
          {r.opportunities.events.length + r.opportunities.deadlines.length === 0 ? <p className="mt-2 text-sm text-muted">No deadlines in the next 30 days and no scheduled assessments or interviews.</p> : (
            <ul className="mt-2 space-y-2 text-sm">
              {r.opportunities.events.map((e) => <li key={`${e.opportunity_id}${e.at}`}><span className="font-semibold">{e.kind === "interview" ? "Interview" : "Assessment"}: {e.title}</span> <span className="text-muted">{dateText(e.at)} ({daysLeftText(e.days_left)})</span></li>)}
              {r.opportunities.deadlines.map((d) => <li key={d.id}><span className="font-semibold">Deadline: {d.title}</span> <span className="text-muted">{OPP_STATUS_LABELS[d.status as OppStatus] ?? d.status}, {daysLeftText(d.days_left)}</span></li>)}
            </ul>
          )}
          {r.opportunities.overdue.length > 0 && (
            <>
              <h3 className="mt-4 text-sm font-extrabold">Past deadline, still open</h3>
              <ul className="mt-1 space-y-1 text-sm">{r.opportunities.overdue.map((d) => <li key={d.id}>{d.title} <span className="text-muted">{daysLeftText(d.days_left)}</span></li>)}</ul>
            </>
          )}
          {r.opportunities.follow_ups.length > 0 && (
            <>
              <h3 className="mt-4 text-sm font-extrabold">Waiting to hear back</h3>
              <ul className="mt-1 space-y-1 text-sm">{r.opportunities.follow_ups.map((f) => <li key={f.id}>{f.title} <span className="text-muted">applied, no update for {f.days_since} days</span></li>)}</ul>
            </>
          )}
        </Card>

        <Card>
          <h2 className="font-extrabold">Readiness checklist</h2>
          <p className="text-xs text-muted">Your own list. Ticking items changes nothing else.</p>
          <ul className="mt-2 space-y-1">
            {r.checklist.map((c) => (
              <li key={c.key}>
                <label className="flex min-h-9 items-center gap-2 text-sm">
                  <input type="checkbox" checked={c.done} disabled={toggle.isPending} onChange={(e) => toggle.mutate({ key: c.key, done: e.target.checked })} />
                  {checklistLabel(c.key)}
                </label>
              </li>
            ))}
          </ul>
          {toggle.isError && <ErrorBanner>{describeError(toggle.error).banner ?? "Could not save."}</ErrorBanner>}
        </Card>
      </section>

      <section aria-labelledby="cov">
        <h2 id="cov" className="mb-1 text-lg font-extrabold">DSA topic coverage</h2>
        <p className="mb-2 text-sm text-muted">Solved problems per topic against a target of {DSA_TARGET_PER_TOPIC}. The target is a rule of thumb, not a standard.</p>
        <Card>
          <ul className="grid gap-x-6 gap-y-2 sm:grid-cols-2">
            {r.dsa.topics.map((t) => (
              <li key={t.topic} className="text-sm">
                <div className="flex justify-between"><Link className="font-semibold hover:underline" to={`/career/dsa?topic=${t.topic}`}>{topicLabel(t.topic)}</Link><span className="text-muted">{t.solved} of {DSA_TARGET_PER_TOPIC} solved{t.total > t.solved ? ` · ${t.total} tracked` : ""}</span></div>
                <div className="mt-1 h-1.5 rounded-full bg-soft" aria-hidden="true"><div className="h-1.5 rounded-full bg-brand-600" style={{ width: `${Math.min(100, (t.solved / DSA_TARGET_PER_TOPIC) * 100)}%` }} /></div>
              </li>
            ))}
          </ul>
        </Card>
      </section>
    </div>
  );
}

export function OverviewPage() {
  const q = useQuery({ queryKey: keys.overview, queryFn: ({ signal }) => getOverview(signal) });
  if (q.isPending) return <p className="text-sm text-muted">Loading your career overview…</p>;
  if (q.isError) return <ErrorBanner>{describeError(q.error).banner ?? "Could not load."}</ErrorBanner>;
  return <Body r={q.data} />;
}
