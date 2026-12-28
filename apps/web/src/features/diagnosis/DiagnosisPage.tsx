import {
  CODE_CATEGORIES,
  CODE_CATEGORY_LABELS,
  DIAGNOSIS_CATEGORIES,
  DIAGNOSIS_LABELS,
  type CodeCategory,
  type CodeHint,
} from "@campusos/api-contracts";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { Button, Card, EmptyState, ErrorBanner, PageHeader, Select, pillClass } from "../../components/ui";
import { describeError } from "../../lib/forms";
import { getAttempt, getCode, getCodePatterns, getFollowup, getPatterns, keys, listCodeRecent, listRecent, sendCodeFeedback, sendFeedback } from "./api";

const when = (iso: string) => new Date(iso).toLocaleString(undefined, { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" });
const labelWord = (l: string) => (l === "likely" ? "Likely" : l === "possible" ? "Possible" : "Unclear");
const pct = (a: number, b: number) => (b === 0 ? "–" : `${Math.round((100 * a) / b)}%`);

function Chip({ label, text }: { label: string; text: string }) {
  return <span className="rounded-full bg-brand-50 px-2.5 py-0.5 text-xs font-bold text-brand-700">{labelWord(label)}: {text}</span>;
}

function FeedbackControls<C extends string>({ categories, names, current, onSend, busy }: {
  categories: readonly C[];
  names: Record<C, string>;
  current: { verdict: string; corrected_category: C | null } | null;
  onSend: (v: { verdict: "agree" | "disagree" | "unsure"; corrected_category?: C }) => void;
  busy: boolean;
}) {
  const [correct, setCorrect] = useState<string>("");
  return (
    <div className="mt-3 space-y-2" aria-label="Was this diagnosis right?">
      <p className="text-sm font-semibold">Was this diagnosis right?{current && <span className="ml-2 font-normal text-ink-muted">You answered: {current.verdict}{current.corrected_category ? ` (${names[current.corrected_category]})` : ""}</span>}</p>
      <div className="flex flex-wrap items-end gap-2">
        <Button variant="secondary" disabled={busy} onClick={() => onSend({ verdict: "agree" })}>Agree</Button>
        <Button variant="secondary" disabled={busy} onClick={() => onSend({ verdict: "unsure" })}>Not sure</Button>
        <Select label="What was it really?" value={correct} onChange={(e) => setCorrect(e.target.value)}>
          <option value="">Choose…</option>
          {categories.map((c) => (
            <option key={c} value={c}>{names[c]}</option>
          ))}
        </Select>
        <Button variant="secondary" disabled={busy || !correct} onClick={() => onSend({ verdict: "disagree", corrected_category: correct as C })}>Disagree</Button>
      </div>
    </div>
  );
}

function PracticeDetail({ id }: { id: string }) {
  const qc = useQueryClient();
  const q = useQuery({ queryKey: keys.attempt(id), queryFn: () => getAttempt(id) });
  const fb = useMutation({
    mutationFn: (v: Parameters<typeof sendFeedback>[1]) => sendFeedback(id, v),
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.attempt(id) }),
  });
  if (q.isLoading) return <p role="status">Loading…</p>;
  if (q.error || !q.data) return <ErrorBanner>{describeError(q.error).banner}</ErrorBanner>;
  const { attempt: a, notes, practice } = q.data;
  const d = a.diagnosis;
  return (
    <Card className="space-y-3">
      <h3 className="font-extrabold">{a.prompt}</h3>
      {d && (
        <>
          <Chip label={d.label} text={DIAGNOSIS_LABELS[d.primary]} />
          <p className="text-sm">{d.explanation}</p>
          {d.hypotheses.length > 0 && (
            <ul className="list-disc pl-5 text-sm">
              {d.hypotheses.map((h) => (
                <li key={h.category}>
                  <strong>{labelWord(h.label)}: {DIAGNOSIS_LABELS[h.category]}</strong>
                  <ul className="list-[circle] pl-5 text-ink-muted">{h.evidence.map((e) => <li key={e}>{e}</li>)}</ul>
                </li>
              ))}
            </ul>
          )}
          <p className="text-xs text-ink-muted">{d.limits}</p>
        </>
      )}
      {notes.length > 0 && (
        <div>
          <h4 className="text-sm font-bold">Your notes on this</h4>
          <ul className="list-disc pl-5 text-sm">{notes.map((n) => <li key={n.document_id + n.topic}>{n.title} <span className="text-ink-muted">({n.topic})</span></li>)}</ul>
        </div>
      )}
      {practice.length > 0 && (
        <div>
          <h4 className="text-sm font-bold">Questions worth trying next</h4>
          <ul className="list-disc pl-5 text-sm">{practice.map((p) => <li key={p.question_id}>{p.prompt} <span className="text-ink-muted">— {p.reason}</span></li>)}</ul>
        </div>
      )}
      {fb.error && <ErrorBanner>{describeError(fb.error).banner}</ErrorBanner>}
      {d && <FeedbackControls categories={DIAGNOSIS_CATEGORIES} names={DIAGNOSIS_LABELS} current={a.feedback} busy={fb.isPending} onSend={(v) => fb.mutate(v)} />}
    </Card>
  );
}

function CodeDetail({ id }: { id: string }) {
  const qc = useQueryClient();
  const [level, setLevel] = useState(0);
  const q = useQuery({ queryKey: [...keys.code(id), level], queryFn: () => getCode(id, level || undefined), placeholderData: (prev) => prev });
  const fb = useMutation({
    mutationFn: (v: Parameters<typeof sendCodeFeedback>[1]) => sendCodeFeedback(id, v),
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.code(id) }),
  });
  const [shown, setShown] = useState<CodeHint[]>([]);
  if (q.isLoading && shown.length === 0) return <p role="status">Loading…</p>;
  if (q.error && !q.data) return <ErrorBanner>{describeError(q.error).banner}</ErrorBanner>;
  const s = q.data?.submission;
  if (!s) return null;
  const hint = q.data?.hint;
  const all = hint && !shown.some((h) => h.level === hint.level) ? [...shown, hint] : shown;
  const last = all.length ? all[all.length - 1] : undefined;
  const d = s.diagnosis;
  return (
    <Card className="space-y-3">
      <h3 className="font-extrabold">{s.problem_title} <span className="text-sm font-normal text-ink-muted">{s.language} · {s.verdict} · {s.passed}/{s.total} tests</span></h3>
      {d && (
        <>
          <Chip label={d.label} text={CODE_CATEGORY_LABELS[d.primary]} />
          {d.hypotheses.map((h) => (
            <ul key={h.category} className="list-disc pl-5 text-sm">{h.evidence.map((e) => <li key={e}>{e}</li>)}</ul>
          ))}
          <p className="text-xs text-ink-muted">{d.limits}</p>
        </>
      )}
      {all.map((h) => (
        <div key={h.level} className="rounded-lg border border-line p-3 text-sm">
          <p className="font-bold">Hint {h.level}: {h.title}</p>
          <p>{h.text}</p>
          {h.test && (
            <pre className="mt-2 overflow-x-auto rounded bg-soft p-2 text-xs">{`Input:    ${h.test.input}\nYours:    ${h.test.your_output}\nExpected: ${h.test.expected_output}`}</pre>
          )}
        </div>
      ))}
      {(!last || last.has_next) && (
        <Button
          variant="secondary"
          disabled={q.isFetching}
          onClick={() => {
            setShown(all);
            setLevel((last?.level ?? 0) + 1);
          }}
        >
          {last ? "Show the next hint" : "Show a hint"}
        </Button>
      )}
      {fb.error && <ErrorBanner>{describeError(fb.error).banner}</ErrorBanner>}
      {d && <FeedbackControls<CodeCategory> categories={CODE_CATEGORIES} names={CODE_CATEGORY_LABELS} current={s.feedback} busy={fb.isPending} onSend={(v) => fb.mutate(v as never)} />}
    </Card>
  );
}

function PracticeTab() {
  const [open, setOpen] = useState<string | null>(null);
  const recent = useQuery({ queryKey: keys.recent, queryFn: listRecent });
  const patterns = useQuery({ queryKey: keys.patterns, queryFn: getPatterns });
  const followup = useQuery({ queryKey: keys.followup, queryFn: getFollowup });
  return (
    <div className="space-y-4">
      {recent.error && <ErrorBanner>{describeError(recent.error).banner}</ErrorBanner>}
      {recent.data && recent.data.items.length === 0 && <EmptyState>No wrong answers in the last 90 days — nothing to diagnose.</EmptyState>}
      {recent.data && recent.data.items.length > 0 && (
        <Card>
          <h2 className="text-lg font-extrabold">Recent wrong answers</h2>
          <ul className="mt-2 divide-y divide-line">
            {recent.data.items.map((it) => (
              <li key={it.attempt_id} className="py-2">
                <button type="button" className="w-full text-left" aria-expanded={open === it.attempt_id} onClick={() => setOpen(open === it.attempt_id ? null : it.attempt_id)}>
                  <span className="font-semibold">{it.prompt}</span>
                  <span className="ml-2 text-xs text-ink-muted">{it.subject} · {when(it.answered_at)}</span>
                  {it.diagnosis && <span className="ml-2"><Chip label={it.diagnosis.label} text={DIAGNOSIS_LABELS[it.diagnosis.primary]} /></span>}
                </button>
                {open === it.attempt_id && <div className="mt-2"><PracticeDetail id={it.attempt_id} /></div>}
              </li>
            ))}
          </ul>
          <p className="mt-2 text-xs text-ink-muted">{recent.data.limits}</p>
        </Card>
      )}
      {patterns.data && (
        <Card>
          <h2 className="text-lg font-extrabold">Patterns</h2>
          <p className="text-sm text-ink-muted">{patterns.data.note}</p>
          <ul className="mt-2 text-sm">
            {patterns.data.categories.map((c) => <li key={c.category}>{DIAGNOSIS_LABELS[c.category]}: {c.count}</li>)}
          </ul>
          {patterns.data.repeated_questions.length > 0 && (
            <>
              <h3 className="mt-2 text-sm font-bold">Missed more than once</h3>
              <ul className="list-disc pl-5 text-sm">{patterns.data.repeated_questions.map((r) => <li key={r.question_id}>{r.prompt} ×{r.misses}</li>)}</ul>
            </>
          )}
        </Card>
      )}
      {followup.data && (
        <Card>
          <h2 className="text-lg font-extrabold">What happened next</h2>
          <p className="text-sm">
            Of {followup.data.missed_at_least_a_week_ago} questions you missed a week or more ago, {followup.data.answered_again_later} were answered again
            {followup.data.enough_data ? `, ${followup.data.right_next_time} correctly (${pct(followup.data.right_next_time, followup.data.answered_again_later)}).` : "."}
          </p>
          {followup.data.by_cause.length > 0 && (
            <ul className="mt-1 text-sm">
              {followup.data.by_cause.map((c) => <li key={c.category}>{DIAGNOSIS_LABELS[c.category]}: {c.right_next_time}/{c.followed_up} right next time</li>)}
            </ul>
          )}
          <p className="mt-2 text-xs text-ink-muted">{followup.data.note}</p>
        </Card>
      )}
    </div>
  );
}

function CodingTab() {
  const [open, setOpen] = useState<string | null>(null);
  const recent = useQuery({ queryKey: keys.codeRecent, queryFn: listCodeRecent });
  const patterns = useQuery({ queryKey: keys.codePatterns, queryFn: getCodePatterns });
  return (
    <div className="space-y-4">
      {recent.error && <ErrorBanner>{describeError(recent.error).banner}</ErrorBanner>}
      {recent.data && recent.data.items.length === 0 && <EmptyState>No failed coding submissions in the last 90 days.</EmptyState>}
      {recent.data && recent.data.items.length > 0 && (
        <Card>
          <h2 className="text-lg font-extrabold">Recent failed submissions</h2>
          <ul className="mt-2 divide-y divide-line">
            {recent.data.items.map((it) => (
              <li key={it.submission_id} className="py-2">
                <button type="button" className="w-full text-left" aria-expanded={open === it.submission_id} onClick={() => setOpen(open === it.submission_id ? null : it.submission_id)}>
                  <span className="font-semibold">{it.problem_title}</span>
                  <span className="ml-2 text-xs text-ink-muted">{it.language} · {it.verdict} · {when(it.submitted_at)}</span>
                  {it.diagnosis && <span className="ml-2"><Chip label={it.diagnosis.label} text={CODE_CATEGORY_LABELS[it.diagnosis.primary]} /></span>}
                </button>
                {open === it.submission_id && <div className="mt-2"><CodeDetail id={it.submission_id} /></div>}
              </li>
            ))}
          </ul>
          <p className="mt-2 text-xs text-ink-muted">{recent.data.limits}</p>
        </Card>
      )}
      {patterns.data && (
        <Card>
          <h2 className="text-lg font-extrabold">Patterns</h2>
          <p className="text-sm text-ink-muted">{patterns.data.note}</p>
          <ul className="mt-2 text-sm">{patterns.data.categories.map((c) => <li key={c.category}>{CODE_CATEGORY_LABELS[c.category]}: {c.count}</li>)}</ul>
          {patterns.data.problems_failed_repeatedly.length > 0 && (
            <ul className="mt-2 list-disc pl-5 text-sm">{patterns.data.problems_failed_repeatedly.map((p) => <li key={p.problem_id}>{p.title} — failed {p.failures} times</li>)}</ul>
          )}
        </Card>
      )}
    </div>
  );
}

export function DiagnosisPage() {
  const [tab, setTab] = useState<"practice" | "coding">("practice");
  return (
    <main className="mx-auto max-w-6xl space-y-4 px-4 py-6 sm:px-6 lg:px-7">
      <PageHeader
        eyebrow="CampusOS / Learning"
        title="Mistake Review"
        subtitle="Likely causes of your wrong answers, from rules over your own history. These are hypotheses, not verdicts."
      />
      <div role="tablist" className="flex gap-2">
        {(["practice", "coding"] as const).map((t) => (
          <button key={t} role="tab" type="button" aria-selected={tab === t} className={pillClass(tab === t)} onClick={() => setTab(t)}>
            {t === "practice" ? "Practice" : "Coding"}
          </button>
        ))}
      </div>
      {tab === "practice" ? <PracticeTab /> : <CodingTab />}
    </main>
  );
}
