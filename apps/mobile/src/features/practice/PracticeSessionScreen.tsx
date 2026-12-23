import { CONFIDENCE_LABELS, DIFFICULTY_LABELS, KIND_LABELS, formatClock, isSelfGraded, scorePercent, secondsLeft, type SessionQuestion, type SessionView } from "@campusos/api-contracts";
import type { NativeStackScreenProps } from "@react-navigation/native-stack";
import { useCallback, useEffect, useRef, useState } from "react";
import { Text, View } from "react-native";
import { Button, Card, ErrorBanner, LinkButton, OptionList, TextField } from "../../components/ui";
import type { AppStackParams } from "../../navigation/types";
import { makeStyles, spacing } from "../../theme";
import { useLoad, useSubmit } from "../academics/hooks";
import { LoadState, SubScreen } from "../academics/shared";
import { answer, completeSession, getHint, getSession, reveal } from "./api";

function Feedback({ q }: { q: SessionQuestion }) {
  const styles = useStyles();
  const r = q.result!;
  const correct = q.options.find((o) => o.id === r.correct_option_id);
  return (
    <View accessibilityLiveRegion="polite" style={[styles.feedback, r.is_correct ? styles.good : styles.bad]}>
      <Text style={styles.strong}>{r.is_correct ? "Correct" : isSelfGraded(q.kind) ? "Marked as not yet right" : "Not quite"}</Text>
      {correct && !r.is_correct && <Text style={styles.body}>Correct answer: {correct.body}</Text>}
      {q.kind === "numerical" && r.numeric_answer !== null && <Text style={styles.body}>Correct answer: {r.numeric_answer}{r.numeric_tolerance ? ` (±${r.numeric_tolerance} accepted)` : ""}</Text>}
      {isSelfGraded(q.kind) && !!r.model_answer && <Text style={styles.body}>Model answer: {r.model_answer}</Text>}
      {!!r.explanation && <Text style={styles.body}>Explanation: {r.explanation}</Text>}
      {r.confidence === 3 && !r.is_correct && <Text style={styles.body}>You said you were very sure, so the idea behind this one is worth re-checking.</Text>}
      {r.confidence === 1 && r.is_correct && <Text style={styles.body}>Right, but you said you were guessing; it will come back for review sooner.</Text>}
    </View>
  );
}

function QuestionCard({ session, q, onChanged, onNext, nextLabel, timeUp }: { session: SessionView; q: SessionQuestion; onChanged: () => void; onNext: () => void; nextLabel: string; timeUp: boolean }) {
  const styles = useStyles();
  const send = useSubmit();
  const [choice, setChoice] = useState("");
  const [numeric, setNumeric] = useState("");
  const [shown, setShown] = useState<{ model_answer: string | null; explanation: string | null } | null>(null);
  const [hints, setHints] = useState<string[]>([]);
  const [conf, setConf] = useState("");
  const started = useRef(Date.now());
  useEffect(() => {
    started.current = Date.now();
    setConf("");
  }, [q.id]);
  const open = session.status === "active" && q.result === null && !timeUp;
  const submit = (body: { selected_option_id?: string; numeric_response?: number; self_correct?: boolean }) =>
    send.run(() => answer(session.id, { question_id: q.id, seconds: Math.min(7200, Math.round((Date.now() - started.current) / 1000)), ...(conf ? { confidence: Number(conf) } : {}), ...body }), onChanged);
  const parsed = Number(numeric);

  return (
    <Card>
      <Text style={styles.muted}>{q.subject_name}{q.unit ? ` · ${q.unit}` : ""} · {KIND_LABELS[q.kind]} · {DIFFICULTY_LABELS[q.difficulty]}{q.marks !== null ? ` · ${q.marks} mark${q.marks === 1 ? "" : "s"}` : ""}{q.estimated_minutes !== null ? ` · about ${q.estimated_minutes} min` : ""}</Text>
      <Text style={styles.prompt}>{q.prompt}</Text>
      {(send.banner || send.errors.selected_option_id || send.errors.numeric_response) && <ErrorBanner message={send.errors.selected_option_id ?? send.errors.numeric_response ?? send.banner ?? ""} />}

      {hints.map((h, i) => <Text key={i} style={styles.body}>Hint {i + 1}: {h}</Text>)}
      {open && hints.length < q.hint_count && (
        <Button title={`${hints.length === 0 ? "Show a hint" : "Show another hint"} (${hints.length}/${q.hint_count})`} variant="secondary"
          onPress={() => void send.run(async () => { const h = await getHint(session.id, q.id, hints.length + 1); setHints((p) => [...p, h.hint]); })} disabled={send.pending} />
      )}
      {open && (
        <OptionList label="How sure are you? (optional, your own rating)" options={([1, 2, 3] as const).map((c) => ({ id: String(c), name: CONFIDENCE_LABELS[c] }))} value={conf} onChange={setConf} emptyText="" />
      )}
      {q.kind === "mcq" && (
        <OptionList label="Choose one answer" options={q.options.map((o) => ({ id: o.id, name: o.body }))} value={q.result ? (q.result.selected_option_id ?? "") : choice} onChange={(id) => open && setChoice(id)} emptyText="" />
      )}
      {q.kind === "numerical" && <TextField label="Your answer" value={q.result ? String(q.result.numeric_response ?? "") : numeric} onChangeText={setNumeric} keyboardType="numbers-and-punctuation" editable={open} />}
      {isSelfGraded(q.kind) && open && (
        <View style={{ gap: spacing.sm }}>
          <Text style={styles.muted}>Think of your answer, reveal the model answer, then mark yourself honestly. This is self-assessment, not a grade.</Text>
          {!shown ? (
            <Button title="Show model answer" variant="secondary" onPress={() => void send.run(async () => setShown(await reveal(session.id, q.id)))} loading={send.pending} />
          ) : (
            <>
              <Text style={styles.body}>Model answer: {shown.model_answer}</Text>
              {!!shown.explanation && <Text style={styles.body}>Explanation: {shown.explanation}</Text>}
              <Button title="I got it right" onPress={() => void submit({ self_correct: true })} loading={send.pending} />
              <Button title="I got it wrong" variant="secondary" onPress={() => void submit({ self_correct: false })} disabled={send.pending} />
            </>
          )}
        </View>
      )}
      {open && q.kind === "mcq" && <Button title="Check answer" onPress={() => void submit({ selected_option_id: choice })} disabled={!choice} loading={send.pending} />}
      {open && q.kind === "numerical" && <Button title="Check answer" onPress={() => void submit({ numeric_response: parsed })} disabled={numeric.trim() === "" || !Number.isFinite(parsed)} loading={send.pending} />}
      {q.result && <Feedback q={q} />}
      {(q.result || session.status === "completed") && <Button title={nextLabel} onPress={onNext} />}
    </Card>
  );
}

function Summary({ session, onReview, onFinish, finishing }: { session: SessionView; onReview: (i: number) => void; onFinish: () => void; finishing: boolean }) {
  const styles = useStyles();
  const pct = scorePercent(session.summary);
  return (
    <Card>
      <Text style={styles.title}>{session.status === "completed" ? "Session complete" : "Session summary"}</Text>
      <Text style={styles.body}>
        {session.summary.answered === 0 ? "You did not answer any questions." : `You got ${session.summary.correct} of ${session.summary.answered} answered right (${pct}%).`}
        {session.summary.answered < session.summary.total ? ` ${session.summary.total - session.summary.answered} unanswered.` : ""}
      </Text>
      {session.questions.map((q, i) => (
        <LinkButton key={q.id} title={`${q.result === null ? "Skipped" : q.result.is_correct ? "Right" : "Wrong"} · ${i + 1}. ${q.prompt.slice(0, 50)}`} onPress={() => onReview(i)} />
      ))}
      {session.status === "active" && <Button title="Finish session" onPress={onFinish} loading={finishing} />}
    </Card>
  );
}

/** Countdown from the server's clock: the device clock only measures how long ago that reading was taken. */
function Timer({ session, onUp }: { session: SessionView; onUp: () => void }) {
  const styles = useStyles();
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
    <Text accessibilityRole="timer" accessibilityLabel={`Time left ${formatClock(left)}`} style={[styles.strong, left <= 60 && { color: "#b91c1c" }]}>
      {left === 0 ? "Time is up" : `Time left ${formatClock(left)}`}
    </Text>
  );
}

export function PracticeSessionScreen({ navigation, route }: NativeStackScreenProps<AppStackParams, "PracticeSession">) {
  const load = useLoad((signal) => getSession(route.params.id, signal), [route.params.id]);
  const [idx, setIdx] = useState<number | null>(null);
  const [view, setView] = useState<SessionView | null>(null);
  const finish = useSubmit();
  const session = view ?? load.data;
  const [timeUp, setTimeUp] = useState(false);
  const up = useCallback(() => {
    setTimeUp(true);
    setIdx(-1);
  }, []);
  // keep the loaded copy fresh without losing the question the student is on
  useEffect(() => {
    if (load.data) setView(load.data);
  }, [load.data]);

  const refresh = async () => setView(await getSession(route.params.id));
  // Where to start is decided once, from the first load; otherwise answering a question would jump ahead before its feedback is read.
  const start = useRef<number | null>(null);
  if (start.current === null && load.data) {
    const d = load.data;
    start.current = d.status === "completed" || d.questions.every((x) => x.result) ? -1 : d.questions.findIndex((x) => x.result === null);
  }
  const current = idx ?? start.current ?? -1;
  const q = session && current >= 0 ? session.questions[current] : undefined;

  return (
    <SubScreen title="Practice session" onBack={navigation.goBack}>
      <LoadState loading={load.loading && !session} error={load.error} onRetry={load.reload}>
        {session && timeUp && session.status === "active" && <ErrorBanner message="Time is up. Answers can no longer be saved; finish the session to record it." />}
        {session && (!q ? (
          <Summary session={session} onReview={setIdx} finishing={finish.pending}
            onFinish={() => void finish.run(async () => setView(await completeSession(session.id)))} />
        ) : (
          <>
            <Text accessibilityLiveRegion="polite" style={{ fontWeight: "700" }}>Question {current + 1} of {session.questions.length}</Text>
            <Timer session={session} onUp={up} />
            <QuestionCard key={q.id} session={session} q={q} onChanged={() => void refresh()} timeUp={timeUp || session.expired} nextLabel={current === session.questions.length - 1 ? "See summary" : "Next question"}
              onNext={() => setIdx(current === session.questions.length - 1 ? -1 : current + 1)} />
          </>
        ))}
        {finish.banner && <ErrorBanner message={finish.banner} />}
      </LoadState>
    </SubScreen>
  );
}

const useStyles = makeStyles((colors) => ({
  title: { color: colors.ink, fontWeight: "700", fontSize: 18 },
  prompt: { color: colors.ink, fontWeight: "600", fontSize: 17 },
  body: { color: colors.ink, fontSize: 15 },
  strong: { color: colors.ink, fontWeight: "800", fontSize: 15 },
  muted: { color: colors.inkMuted, fontSize: 13 },
  feedback: { borderRadius: 12, padding: spacing.md, gap: spacing.xs },
  good: { backgroundColor: colors.okBg },
  bad: { backgroundColor: colors.dangerBg },
}));
