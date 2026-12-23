import { CONFIDENCE_LABELS, formatClock, secondsLeft, DIFFICULTY_LABELS, KIND_LABELS, SOURCE_LABELS, isSelfGraded, scorePercent, type SessionQuestion, type SessionView } from "@campusos/api-contracts";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useCallback, useEffect, useRef, useState } from "react";
import { Link, useParams } from "react-router-dom";
import { Button, Card, ErrorBanner, Field } from "../../components/ui";
import { describeError } from "../../lib/forms";
import { answer, completeSession, getHint, getSession, keys, reveal } from "./api";

const num = (n: number | null) => (n === null ? "" : String(n));

function Feedback({ q }: { q: SessionQuestion }) {
  const r = q.result!;
  const correctOption = q.options.find((o) => o.id === r.correct_option_id);
  return (
    <div role="status" className={`mt-4 rounded-lg px-4 py-3 text-sm ${r.is_correct ? "bg-ok-bg text-ok" : "bg-danger-bg text-danger"}`}>
      <p className="font-extrabold">{r.is_correct ? "Correct" : isSelfGraded(q.kind) ? "Marked as not yet right" : "Not quite"}</p>
      {correctOption && !r.is_correct && <p className="mt-1">Correct answer: {correctOption.body}</p>}
      {q.kind === "numerical" && r.numeric_answer !== null && (
        <p className="mt-1">Correct answer: {num(r.numeric_answer)}{r.numeric_tolerance ? ` (±${r.numeric_tolerance} accepted)` : ""}</p>
      )}
      {isSelfGraded(q.kind) && r.model_answer && <p className="mt-1 whitespace-pre-wrap">Model answer: {r.model_answer}</p>}
      {r.confidence === 3 && !r.is_correct && <p className="mt-1">You said you were very sure, so the idea behind this one is worth re-checking.</p>}
      {r.confidence === 1 && r.is_correct && <p className="mt-1">Right, but you said you were guessing; it will come back for review sooner.</p>}
      {r.explanation && <p className="mt-2 whitespace-pre-wrap text-ink">Explanation: {r.explanation}</p>}
    </div>
  );
}

function QuestionCard({ session, q, startedAt, onNext, nextLabel, timeUp }: { session: SessionView; q: SessionQuestion; startedAt: number; onNext: () => void; nextLabel: string; timeUp: boolean }) {
  const qc = useQueryClient();
  const [choice, setChoice] = useState("");
  const [numeric, setNumeric] = useState("");
  const [shown, setShown] = useState<{ model_answer: string | null; explanation: string | null } | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [conf, setConf] = useState(0);
  const [hints, setHints] = useState<string[]>([]);
  const done = () => void qc.invalidateQueries({ queryKey: keys.session(session.id) });
  const seconds = () => Math.min(7200, Math.max(0, Math.round((Date.now() - startedAt) / 1000)));
  const send = useMutation({
    mutationFn: (body: { selected_option_id?: string; numeric_response?: number; self_correct?: boolean }) => answer(session.id, { question_id: q.id, seconds: seconds(), ...(conf > 0 ? { confidence: conf } : {}), ...body }),
    onSuccess: () => {
      setError(null);
      done();
    },
    onError: (e) => setError(describeError(e).banner?.includes("time limit") ? "Time is up: this answer was not saved." : describeError(e).fields.numeric_response ?? describeError(e).fields.selected_option_id ?? describeError(e).banner ?? "Could not save your answer."),
  });
  const peek = useMutation({ mutationFn: () => reveal(session.id, q.id), onSuccess: setShown, onError: () => setError("Could not show the model answer.") });
  const nextHint = useMutation({
    mutationFn: () => getHint(session.id, q.id, hints.length + 1),
    onSuccess: (h) => setHints((p) => [...p, h.hint]),
    onError: () => setError("Could not load the hint."),
  });
  const open = session.status === "active" && q.result === null && !timeUp;
  const parsed = Number(numeric);

  return (
    <Card>
      <p className="text-xs font-bold text-muted">
        {q.subject_name}{q.unit ? ` · ${q.unit}` : ""} · {KIND_LABELS[q.kind]} · {DIFFICULTY_LABELS[q.difficulty]}
        {q.marks !== null && ` · ${q.marks} mark${q.marks === 1 ? "" : "s"}`}{q.estimated_minutes !== null && ` · about ${q.estimated_minutes} min`}
        {q.source_kind !== "own" && ` · ${SOURCE_LABELS[q.source_kind]}${q.source_year ? ` ${q.source_year}` : ""}`}
      </p>
      <p className="mt-2 whitespace-pre-wrap break-words text-base font-semibold">{q.prompt}</p>
      {error && <div className="mt-3"><ErrorBanner>{error}</ErrorBanner></div>}
      {q.hint_count > 0 && (
        <div className="mt-3 space-y-2">
          {hints.map((h, i) => <p key={i} className="rounded-lg bg-soft px-3 py-2 text-sm"><span className="font-bold">Hint {i + 1}: </span>{h}</p>)}
          {open && hints.length < q.hint_count && (
            <Button variant="secondary" onClick={() => nextHint.mutate()} disabled={nextHint.isPending}>{hints.length === 0 ? "Show a hint" : "Show another hint"} ({hints.length}/{q.hint_count})</Button>
          )}
        </div>
      )}

      {open && (
        <fieldset className="mt-4">
          <legend className="text-sm font-bold">How sure are you? <span className="font-normal text-muted">(optional, your own rating)</span></legend>
          <div className="mt-1 flex flex-wrap gap-2">
            {([1, 2, 3] as const).map((c) => (
              <label key={c} className={`flex min-h-11 cursor-pointer items-center gap-2 rounded-lg border px-3 py-2 text-sm ${conf === c ? "border-brand bg-tint" : "border-line bg-soft"}`}>
                <input type="radio" name={`conf-${q.id}`} checked={conf === c} onChange={() => setConf(c)} className="size-4" />
                {CONFIDENCE_LABELS[c]}
              </label>
            ))}
          </div>
        </fieldset>
      )}
      {q.kind === "mcq" && (
        <fieldset className="mt-4 space-y-2" disabled={!open}>
          <legend className="sr-only">Choose one answer</legend>
          {q.options.map((o) => {
            const picked = q.result ? q.result.selected_option_id === o.id : choice === o.id;
            const right = q.result?.correct_option_id === o.id;
            return (
              <label key={o.id} className={`flex min-h-11 cursor-pointer items-center gap-3 rounded-lg border px-3 py-2 text-sm ${right ? "border-ok bg-ok-bg" : picked && q.result ? "border-danger bg-danger-bg" : picked ? "border-brand bg-tint" : "border-line bg-soft"}`}>
                <input type="radio" name={`q-${q.id}`} value={o.id} checked={picked} onChange={() => setChoice(o.id)} className="size-4" />
                <span>{o.body}</span>
              </label>
            );
          })}
        </fieldset>
      )}
      {q.kind === "numerical" && (
        <div className="mt-4 max-w-xs">
          <Field label="Your answer" inputMode="decimal" value={q.result ? num(q.result.numeric_response) : numeric} onChange={(e) => setNumeric(e.target.value)} disabled={!open} />
        </div>
      )}
      {isSelfGraded(q.kind) && open && (
        <div className="mt-4 space-y-3">
          <p className="text-sm text-muted">Think of your answer, then reveal the model answer and mark yourself honestly. This is self-assessment, not a grade.</p>
          {!shown ? (
            <Button variant="secondary" onClick={() => peek.mutate()} disabled={peek.isPending}>Show model answer</Button>
          ) : (
            <>
              <div className="rounded-lg bg-soft px-4 py-3 text-sm">
                <p className="whitespace-pre-wrap"><span className="font-bold">Model answer: </span>{shown.model_answer}</p>
                {shown.explanation && <p className="mt-2 whitespace-pre-wrap"><span className="font-bold">Explanation: </span>{shown.explanation}</p>}
              </div>
              <div className="flex gap-2">
                <Button onClick={() => send.mutate({ self_correct: true })} disabled={send.isPending}>I got it right</Button>
                <Button variant="secondary" onClick={() => send.mutate({ self_correct: false })} disabled={send.isPending}>I got it wrong</Button>
              </div>
            </>
          )}
        </div>
      )}

      {open && q.kind === "mcq" && <div className="mt-4"><Button disabled={!choice || send.isPending} onClick={() => send.mutate({ selected_option_id: choice })}>Check answer</Button></div>}
      {open && q.kind === "numerical" && <div className="mt-4"><Button disabled={numeric.trim() === "" || !Number.isFinite(parsed) || send.isPending} onClick={() => send.mutate({ numeric_response: parsed })}>Check answer</Button></div>}

      {q.result && <Feedback q={q} />}
      {(q.result || session.status === "completed") && <div className="mt-4"><Button onClick={onNext}>{nextLabel}</Button></div>}
    </Card>
  );
}

function Summary({ session, onReview }: { session: SessionView; onReview: (i: number) => void }) {
  const pct = scorePercent(session.summary);
  return (
    <Card>
      <h2 className="text-lg font-extrabold">{session.status === "completed" ? "Session complete" : "Session summary"}</h2>
      <p className="mt-2 text-sm">
        {session.summary.answered === 0 ? "You did not answer any questions." : `You got ${session.summary.correct} of ${session.summary.answered} answered right (${pct}%).`}
        {session.summary.answered < session.summary.total && ` ${session.summary.total - session.summary.answered} unanswered.`}
        {session.summary.seconds > 0 && ` About ${Math.max(1, Math.round(session.summary.seconds / 60))} min of answering time, as measured by this device.`}
      </p>
      <ul className="mt-4 space-y-2">
        {session.questions.map((q, i) => (
          <li key={q.id}>
            <button type="button" onClick={() => onReview(i)} className="flex min-h-11 w-full items-center gap-3 rounded-lg border border-line bg-soft px-3 py-2 text-left text-sm hover:bg-tint">
              <span className={`shrink-0 rounded-full px-2 py-0.5 text-xs font-bold ${q.result === null ? "bg-line text-muted" : q.result.is_correct ? "bg-ok-bg text-ok" : "bg-danger-bg text-danger"}`}>
                {q.result === null ? "Skipped" : q.result.is_correct ? "Right" : "Wrong"}
              </span>
              <span className="truncate">{i + 1}. {q.prompt}</span>
            </button>
          </li>
        ))}
      </ul>
      <div className="mt-4 flex gap-2">
        <Link to="/practice" className="inline-flex min-h-10 items-center rounded-lg bg-brand-600 px-4 text-sm font-bold text-white hover:bg-brand-hover">New session</Link>
      </div>
    </Card>
  );
}

/** Countdown from the server's own clock: the device clock only measures how long ago it was read. */
function Timer({ session, onUp }: { session: SessionView; onUp: () => void }) {
  const fetched = useRef(Date.now());
  const [left, setLeft] = useState<number | null>(null);
  useEffect(() => {
    fetched.current = Date.now();
  }, [session.server_time]);
  useEffect(() => {
    if (!session.deadline || session.status !== "active") return;
    const tick = () => {
      const s = secondsLeft(session.deadline!, session.server_time, Date.now() - fetched.current);
      setLeft(s);
      if (s === 0) onUp();
    };
    tick();
    const t = setInterval(tick, 1000);
    return () => clearInterval(t);
  }, [session.deadline, session.server_time, session.status, onUp]);
  if (!session.deadline || session.status !== "active" || left === null) return null;
  return (
    <p className={`text-sm font-extrabold ${left <= 60 ? "text-danger" : ""}`} role="timer" aria-label={`Time left ${formatClock(left)}`}>
      {left === 0 ? "Time is up" : `Time left ${formatClock(left)}`}
    </p>
  );
}

function Runner({ session }: { session: SessionView }) {
  const qc = useQueryClient();
  const first = session.questions.findIndex((q) => q.result === null);
  const [idx, setIdx] = useState(first === -1 || session.status === "completed" ? 0 : first);
  const [summary, setSummary] = useState(session.status === "completed" || first === -1);
  const startedAt = useRef(Date.now());
  const [timeUp, setTimeUp] = useState(session.expired);
  const up = useCallback(() => {
    setTimeUp(true);
    setSummary(true);
  }, []);
  useEffect(() => {
    startedAt.current = Date.now();
  }, [idx]);
  const finish = useMutation({
    mutationFn: () => completeSession(session.id),
    onSuccess: (s) => {
      qc.setQueryData(keys.session(session.id), s);
      void qc.invalidateQueries({ queryKey: keys.all });
      setSummary(true);
    },
  });
  const q = session.questions[idx];
  if (summary || !q)
    return (
      <>
        {timeUp && session.status === "active" && <div role="alert" className="mb-3 rounded-lg bg-danger-bg px-4 py-3 text-sm font-bold text-danger">Time is up. Answers can no longer be saved; finish the session to record it.</div>}
        <Summary session={session} onReview={(i) => { setIdx(i); setSummary(false); }} />
        {session.status === "active" && <div className="mt-4"><Button onClick={() => finish.mutate()} disabled={finish.isPending}>Finish session</Button></div>}
      </>
    );
  const last = idx === session.questions.length - 1;
  return (
    <>
      <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
        <p className="text-sm font-bold" aria-live="polite">Question {idx + 1} of {session.questions.length}</p>
        <Timer session={session} onUp={up} />
        <div className="flex flex-wrap gap-1" role="group" aria-label="Jump to question">
          {session.questions.map((x, i) => (
            <button key={x.id} type="button" aria-label={`Question ${i + 1}${x.result ? (x.result.is_correct ? ", right" : ", wrong") : ""}`} aria-current={i === idx ? "step" : undefined} onClick={() => setIdx(i)}
              className={`size-8 rounded-full text-xs font-bold ${i === idx ? "ring-2 ring-brand" : ""} ${x.result === null ? "bg-soft text-muted" : x.result.is_correct ? "bg-ok-bg text-ok" : "bg-danger-bg text-danger"}`}>{i + 1}</button>
          ))}
        </div>
      </div>
      <QuestionCard key={q.id} session={session} q={q} startedAt={startedAt.current} timeUp={timeUp} nextLabel={last ? "See summary" : "Next question"} onNext={() => (last ? setSummary(true) : setIdx(idx + 1))} />
    </>
  );
}

export function SessionPage() {
  const { id = "" } = useParams();
  const q = useQuery({ queryKey: keys.session(id), queryFn: ({ signal }) => getSession(id, signal) });
  if (q.isPending) return <p role="status" className="text-ink-muted">Loading…</p>;
  if (q.isError) return <ErrorBanner>We could not find this session. <Link to="/practice" className="underline">Back to PracticeLab</Link></ErrorBanner>;
  return <Runner session={q.data} />;
}
