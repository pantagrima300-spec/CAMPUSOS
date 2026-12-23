import { VERDICT_LABELS, formatAccuracy, type InsightsReport, type Verdict } from "@campusos/api-contracts";
import { useQuery } from "@tanstack/react-query";
import { Card, EmptyState, ErrorBanner, PageHeader } from "../../components/ui";
import { getOverview, keys } from "./api";
import { ExplainPanel } from "./ExplainPanel";
import { PathPanel } from "./PathPanel";
import { ActionButton, LevelBadge, SkillRow } from "./shared";

function Stat({ label, value, hint }: { label: string; value: string; hint?: string }) {
  return (
    <Card>
      <p className="text-xs font-bold uppercase tracking-wide text-muted">{label}</p>
      <p className="mt-1 text-2xl font-extrabold">{value}</p>
      {hint && <p className="text-xs text-muted">{hint}</p>}
    </Card>
  );
}

function Body({ r }: { r: InsightsReport }) {
  const c = r.coding;
  return (
    <div className="space-y-6">
      <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
        <Stat label="Questions answered" value={String(r.totals.attempts)} hint={`${r.totals.questions} in your bank`} />
        <Stat label="Overall accuracy" value={formatAccuracy(r.totals.accuracy)} hint={r.totals.attempts < 5 ? "Too few answers to rely on" : `${r.totals.correct} correct`} />
        <Stat label="Coding problems solved" value={`${c.solved} / ${c.problems}`} hint={c.submissions ? `${c.accepted} of ${c.submissions} submissions accepted` : "No submissions yet"} />
        <Stat label="Study plan, last 14 days" value={r.study.consistency === null ? "n/a" : formatAccuracy(r.study.consistency)} hint={r.study.consistency === null ? "Needs 3 planned sessions" : `${r.study.done} done, ${r.study.skipped} skipped, ${r.study.missed} missed`} />
      </div>

      {r.notes.length > 0 && (
        <ul className="space-y-1 text-sm text-ink-muted">{r.notes.map((n) => <li key={n}>{n}</li>)}</ul>
      )}

      <section aria-labelledby="recs">
        <h2 id="recs" className="mb-2 text-lg font-extrabold">What to do next</h2>
        {r.recommendations.length === 0 ? (
          <EmptyState>Nothing needs attention right now.</EmptyState>
        ) : (
          <ul className="space-y-3">
            {r.recommendations.map((x) => (
              <li key={x.id} className="flex flex-wrap items-center justify-between gap-3 rounded-card border border-line bg-panel p-4 shadow-card">
                <div className="min-w-0 flex-1">
                  <p className="font-semibold">{x.title}</p>
                  <p className="mt-1 text-sm text-muted">{x.reason}</p>
                </div>
                <ActionButton action={x.action} label={x.title} />
              </li>
            ))}
          </ul>
        )}
      </section>

      {r.subjects.length > 0 && (
        <section aria-labelledby="subj" className="space-y-4">
          <h2 id="subj" className="text-lg font-extrabold">Strengths and weaknesses</h2>
          {r.subjects.map((s) => (
            <Card key={s.id}>
              <div className="flex flex-wrap items-center justify-between gap-2">
                <h3 className="font-extrabold">{s.name}</h3>
                <p className="flex items-center gap-2 text-sm text-muted">
                  {s.next_exam && <span>{s.next_exam.title} in {s.next_exam.days_left} day{s.next_exam.days_left === 1 ? "" : "s"}</span>}
                  <span>{formatAccuracy(s.accuracy)} over {s.attempts}</span>
                  <LevelBadge level={s.level} />
                </p>
              </div>
              <ul className="mt-3 space-y-2">{s.skills.map((k) => <SkillRow key={k.topic_id || k.name} s={k} />)}</ul>
            </Card>
          ))}
        </section>
      )}

      {r.subjects.length > 0 && <PathPanel subjects={r.subjects.map((s) => ({ id: s.id, name: s.name }))} />}

      {(r.past_exams.length > 0 || c.submissions > 0) && (
        <div className="grid gap-4 lg:grid-cols-2">
          {r.past_exams.length > 0 && (
            <Card>
              <h2 className="text-lg font-extrabold">Your exam marks</h2>
              <p className="text-xs text-muted">As you entered them.</p>
              <ul className="mt-2 space-y-1 text-sm">{r.past_exams.map((e) => <li key={e.title + e.date}>{e.subject}: {e.title}, {e.percent}%</li>)}</ul>
            </Card>
          )}
          {c.submissions > 0 && (
            <Card>
              <h2 className="text-lg font-extrabold">Coding verdicts</h2>
              <ul className="mt-2 space-y-1 text-sm">
                {Object.entries(c.failures).sort(([, a], [, b]) => b - a).map(([v, n]) => <li key={v}>{VERDICT_LABELS[v as Verdict] ?? v}: {n}</li>)}
                {c.accepted > 0 && <li>Accepted: {c.accepted}</li>}
              </ul>
            </Card>
          )}
        </div>
      )}

      <ExplainPanel hasData={r.totals.attempts > 0} />
    </div>
  );
}

export function InsightsPage() {
  const q = useQuery({ queryKey: keys.overview, queryFn: ({ signal }) => getOverview(signal) });
  return (
    <main className="mx-auto max-w-6xl px-4 py-6 sm:px-6 lg:px-7">
      <PageHeader
        eyebrow="CampusOS / Learning"
        title="Insights"
        subtitle="What your own practice says about your strengths and gaps. Computed from questions and results you entered, never from official records, and never a prediction of exam marks."
      />
      {q.isPending && <p role="status" className="text-ink-muted">Loading…</p>}
      {q.isError && <ErrorBanner>We could not load your insights. Please try again.</ErrorBanner>}
      {q.data && <Body r={q.data} />}
    </main>
  );
}
