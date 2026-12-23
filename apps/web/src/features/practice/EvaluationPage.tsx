import { CONFIDENCE_LABELS } from "@campusos/api-contracts";
import { useQuery } from "@tanstack/react-query";
import { Card, EmptyState, ErrorBanner } from "../../components/ui";
import { getEvaluation, keys } from "./api";

const pct = (v: number | null) => (v === null ? "no answers" : `${Math.round(v * 100)}%`);
const num = (v: number | null) => (v === null ? "none" : v.toFixed(3));

export function EvaluationPage() {
  const q = useQuery({ queryKey: keys.evaluation, queryFn: ({ signal }) => getEvaluation(signal) });
  if (q.isPending) return <p role="status" className="text-sm text-muted">Loading…</p>;
  if (q.isError) return <ErrorBanner>Could not load the evaluation.</ErrorBanner>;
  const e = q.data;
  if (e.coverage.attempts === 0) return <EmptyState>No practice answers yet, so there is nothing to evaluate. Answer some questions first.</EmptyState>;
  return (
    <div className="space-y-4">
      <Card>
        <h2 className="text-lg font-extrabold">How well are the signals holding up?</h2>
        <p className="mt-1 text-sm text-muted">{e.statement}</p>
      </Card>

      <Card>
        <h3 className="font-extrabold">Is your confidence a useful signal?</h3>
        <ul className="mt-2 space-y-1 text-sm">
          {e.calibration.map((b) => (
            <li key={b.confidence}>
              {CONFIDENCE_LABELS[b.confidence as 1 | 2 | 3]}: {b.n === 0 ? "no answers" : `${b.correct} of ${b.n} right (${pct(b.accuracy)}, range ${pct(b.low)} to ${pct(b.high)})`}
            </li>
          ))}
        </ul>
        <p className="mt-2 text-sm">{e.calibration_note}</p>
      </Card>

      <Card>
        <h3 className="font-extrabold">Would the topic estimate have predicted your answers?</h3>
        <p className="mt-2 text-sm">
          {e.forecast.n} answer{e.forecast.n === 1 ? "" : "s"} scored, each predicted only from your earlier answers. Error of the topic estimate: {num(e.forecast.brier)}; error of your overall accuracy alone: {num(e.forecast.baseline_brier)} (lower is better).
        </p>
        <p className="mt-1 text-sm font-bold">{e.forecast.verdict}</p>
      </Card>

      <Card>
        <h3 className="font-extrabold">Review timing</h3>
        <p className="mt-2 text-sm">
          {e.reviews.repeats} repeat answer{e.reviews.repeats === 1 ? "" : "s"}. Before the review date: {e.reviews.before_due_n} ({pct(e.reviews.before_due_accuracy)} right). At or after it: {e.reviews.at_or_after_due_n} ({pct(e.reviews.at_or_after_due_accuracy)} right).
        </p>
        <p className="mt-1 text-xs text-muted">{e.reviews.note}</p>
      </Card>

      <Card>
        <h3 className="font-extrabold">Coverage and use</h3>
        <ul className="mt-2 space-y-1 text-sm">
          <li>{e.coverage.attempted} of {e.coverage.questions} questions attempted; {e.coverage.linked_to_topic} linked to a topic.</li>
          <li>{e.coverage.topics_with_evidence} of {e.coverage.topics} topics have enough answers for an estimate.</li>
          <li>{e.coverage.attempts_with_confidence} of {e.coverage.attempts} answers have a confidence rating.</li>
          <li>{e.engagement.sessions} session{e.engagement.sessions === 1 ? "" : "s"} ({e.engagement.adaptive_sessions} started from suggestions) over {e.engagement.active_days} day{e.engagement.active_days === 1 ? "" : "s"}.</li>
          <li>First half of your answers: {e.trend.first_half_n} ({pct(e.trend.first_half_accuracy)} right); second half: {e.trend.second_half_n} ({pct(e.trend.second_half_accuracy)} right). This is a description, not proof the suggestions caused any change.</li>
        </ul>
      </Card>

      <Card>
        <h3 className="font-extrabold">What this does not measure</h3>
        <ul className="mt-2 list-disc space-y-1 pl-5 text-sm">{e.not_measured.map((n) => <li key={n}>{n}</li>)}</ul>
      </Card>
    </div>
  );
}
