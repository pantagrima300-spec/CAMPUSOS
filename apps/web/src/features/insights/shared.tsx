import { LEVEL_LABELS, TREND_LABELS, describeSkill, practiceFilters, sessionInputSchema, validate, type Action, type Level, type Skill } from "@campusos/api-contracts";
import { useMutation } from "@tanstack/react-query";
import { Link, useNavigate } from "react-router-dom";
import { Button, ErrorBanner } from "../../components/ui";
import { describeError } from "../../lib/forms";
import { createSession } from "../practice/api";

const TONE: Record<Level, string> = {
  strong: "bg-ok-bg text-ok",
  developing: "bg-warn-bg text-warn",
  weak: "bg-danger-bg text-danger",
  not_enough_data: "bg-soft text-ink-muted",
};

export function LevelBadge({ level }: { level: Level }) {
  return <span className={`inline-block rounded-full px-2.5 py-0.5 text-xs font-bold ${TONE[level]}`}>{LEVEL_LABELS[level]}</span>;
}

const linkClass = "inline-flex min-h-10 items-center rounded-lg border border-line bg-panel px-4 text-sm font-bold text-ink hover:bg-soft";

/** Turns a recommendation's action into the right button: a link, or one that starts a practice session. */
export function ActionButton({ action, label }: { action: Action; label: string }) {
  const nav = useNavigate();
  const start = useMutation({
    mutationFn: () => {
      const r = validate(sessionInputSchema, { ...practiceFilters(action), count: 10, order: "needs_work" });
      if (r.errors) throw new Error("Could not build a session");
      return createSession(r.data);
    },
    onSuccess: (s) => nav(`/practice/session/${s.id}`),
  });
  switch (action.type) {
    case "practice":
      return (
        <>
          <Button variant="secondary" disabled={start.isPending} onClick={() => start.mutate()} aria-label={label}>{start.isPending ? "Starting…" : "Start practice"}</Button>
          {start.isError && <ErrorBanner>{describeError(start.error).banner ?? "No questions match this yet."}</ErrorBanner>}
        </>
      );
    case "topic":
    case "planner":
      return <Link to="/planner/topics" className={linkClass} aria-label={label}>Open planner</Link>;
    case "coding":
      return <Link to={`/coding/problem/${action.problem_id}`} className={linkClass} aria-label={label}>Open problem</Link>;
    case "question_bank":
      return <Link to="/practice/questions" className={linkClass} aria-label={label}>Add questions</Link>;
    default:
      return <Link to="/academics/exams" className={linkClass} aria-label={label}>Open exams</Link>;
  }
}

/** One skill: name, level, a bar for accuracy, and the sample size in words. */
export function SkillRow({ s }: { s: Skill }) {
  const pct = s.accuracy === null ? 0 : Math.round(s.accuracy * 100);
  const bar = s.level === "strong" ? "bg-ok" : s.level === "weak" ? "bg-danger" : s.level === "developing" ? "bg-warn" : "bg-ink-muted";
  return (
    <li className="rounded-lg border border-line p-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <p className="font-semibold">{s.name}</p>
        <p className="flex items-center gap-2">
          {s.trend !== "unknown" && <span className="text-xs text-muted">{TREND_LABELS[s.trend]}</span>}
          {s.review_due && <span className="text-xs font-bold text-warn">Review due</span>}
          <LevelBadge level={s.level} />
        </p>
      </div>
      <div className="mt-2 h-2 overflow-hidden rounded-full bg-soft" role="img" aria-label={`${s.name}: ${pct}% correct`}>
        <div className={`h-full ${bar}`} style={{ width: `${pct}%` }} />
      </div>
      <p className="mt-1 text-xs text-muted">{describeSkill(s)} · {s.questions} question{s.questions === 1 ? "" : "s"} in your bank</p>
    </li>
  );
}
