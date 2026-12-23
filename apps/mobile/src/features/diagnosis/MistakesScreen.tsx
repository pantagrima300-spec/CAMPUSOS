import {
  CODE_CATEGORIES,
  CODE_CATEGORY_LABELS,
  DIAGNOSIS_CATEGORIES,
  DIAGNOSIS_LABELS,
  type CodeHint,
  type DiagnosisFeedbackInput,
} from "@campusos/api-contracts";
import type { NativeStackScreenProps } from "@react-navigation/native-stack";
import { useState } from "react";
import { Pressable, Text, View } from "react-native";
import { Button, Card, ErrorBanner, OptionList } from "../../components/ui";
import type { AppStackParams } from "../../navigation/types";
import { makeStyles, spacing } from "../../theme";
import { useLoad, useSubmit } from "../academics/hooks";
import { Empty, formatWhen, LoadState, SubScreen } from "../academics/shared";
import { getAttempt, getCode, getCodePatterns, getFollowup, getPatterns, listCodeRecent, listRecent, sendCodeFeedback, sendFeedback } from "./api";

const word = (l: string) => (l === "likely" ? "Likely" : l === "possible" ? "Possible" : "Unclear");
const pct = (a: number, b: number) => (b === 0 ? "–" : `${Math.round((100 * a) / b)}%`);

function Feedback({ categories, names, send, current }: {
  categories: readonly string[];
  names: Record<string, string>;
  send: (v: DiagnosisFeedbackInput) => Promise<unknown>;
  current: { verdict: string; corrected_category: string | null } | null;
}) {
  const styles = useStyles();
  const [corrected, setCorrected] = useState("");
  const sub = useSubmit();
  const go = (v: DiagnosisFeedbackInput) => void sub.run(() => send(v));
  return (
    <View style={{ gap: spacing.xs }}>
      <Text style={styles.strong}>Was this diagnosis right?</Text>
      {current && <Text style={styles.muted}>You answered: {current.verdict}{current.corrected_category ? ` (${names[current.corrected_category]})` : ""}</Text>}
      <Button title="Agree" variant="secondary" loading={sub.pending} onPress={() => go({ verdict: "agree" })} />
      <Button title="Not sure" variant="secondary" loading={sub.pending} onPress={() => go({ verdict: "unsure" })} />
      <OptionList label="What was it really?" options={categories.map((c) => ({ id: c, name: names[c] ?? c }))} value={corrected} onChange={setCorrected} emptyText="" />
      <Button title="Disagree" variant="secondary" disabled={!corrected} loading={sub.pending} onPress={() => go({ verdict: "disagree", corrected_category: corrected as never })} />
      {sub.banner && <ErrorBanner message={sub.banner} />}
    </View>
  );
}

function PracticeDetail({ id }: { id: string }) {
  const styles = useStyles();
  const load = useLoad((s) => getAttempt(id, s), [id]);
  return (
    <LoadState loading={load.loading && !load.data} error={load.error} onRetry={load.reload}>
      {load.data && (
        <View style={{ gap: spacing.xs }}>
          {load.data.attempt.diagnosis && (
            <>
              <Text style={styles.body}>{load.data.attempt.diagnosis.explanation}</Text>
              {load.data.attempt.diagnosis.hypotheses.map((h) => (
                <View key={h.category}>
                  <Text style={styles.strong}>{word(h.label)}: {DIAGNOSIS_LABELS[h.category]}</Text>
                  {h.evidence.map((e) => <Text key={e} style={styles.muted}>• {e}</Text>)}
                </View>
              ))}
              <Text style={styles.muted}>{load.data.attempt.diagnosis.limits}</Text>
            </>
          )}
          {load.data.notes.length > 0 && <Text style={styles.strong}>Your notes on this</Text>}
          {load.data.notes.map((n) => <Text key={n.document_id + n.topic} style={styles.body}>{n.title} ({n.topic})</Text>)}
          {load.data.practice.length > 0 && <Text style={styles.strong}>Questions worth trying next</Text>}
          {load.data.practice.map((p) => <Text key={p.question_id} style={styles.body}>{p.prompt} — {p.reason}</Text>)}
          {load.data.attempt.diagnosis && (
            <Feedback categories={DIAGNOSIS_CATEGORIES} names={DIAGNOSIS_LABELS} send={(v) => sendFeedback(id, v)} current={load.data.attempt.feedback} />
          )}
        </View>
      )}
    </LoadState>
  );
}

function CodeDetail({ id }: { id: string }) {
  const styles = useStyles();
  const load = useLoad(() => getCode(id), [id]);
  const [hints, setHints] = useState<CodeHint[]>([]);
  const next = useSubmit();
  const last = hints[hints.length - 1];
  const s = load.data?.submission;
  return (
    <LoadState loading={load.loading && !s} error={load.error} onRetry={load.reload}>
      {s && (
        <View style={{ gap: spacing.xs }}>
          <Text style={styles.muted}>{s.language} · {s.verdict} · {s.passed}/{s.total} tests</Text>
          {s.diagnosis && (
            <>
              {s.diagnosis.hypotheses.map((h) => h.evidence.map((e) => <Text key={h.category + e} style={styles.muted}>• {e}</Text>))}
              <Text style={styles.muted}>{s.diagnosis.limits}</Text>
            </>
          )}
          {hints.map((h) => (
            <View key={h.level} style={styles.hint}>
              <Text style={styles.strong}>Hint {h.level}: {h.title}</Text>
              <Text style={styles.body}>{h.text}</Text>
              {h.test && <Text style={styles.mono}>{`Input: ${h.test.input}\nYours: ${h.test.your_output}\nExpected: ${h.test.expected_output}`}</Text>}
            </View>
          ))}
          {(!last || last.has_next) && (
            <Button
              title={last ? "Show the next hint" : "Show a hint"}
              variant="secondary"
              loading={next.pending}
              onPress={() => void next.run(async () => { const r = await getCode(id, (last?.level ?? 0) + 1); if (r.hint) setHints((p) => [...p, r.hint as CodeHint]); })}
            />
          )}
          {next.banner && <ErrorBanner message={next.banner} />}
          {s.diagnosis && <Feedback categories={CODE_CATEGORIES} names={CODE_CATEGORY_LABELS} send={(v) => sendCodeFeedback(id, v)} current={s.feedback} />}
        </View>
      )}
    </LoadState>
  );
}

function Practice() {
  const styles = useStyles();
  const [open, setOpen] = useState("");
  const recent = useLoad((s) => listRecent(s));
  const patterns = useLoad((s) => getPatterns(s));
  const followup = useLoad((s) => getFollowup(s));
  return (
    <>
      <LoadState loading={recent.loading && !recent.data} error={recent.error} onRetry={recent.reload}>
        {recent.data && recent.data.items.length === 0 && <Empty>No wrong answers in the last 90 days — nothing to diagnose.</Empty>}
        {recent.data?.items.map((it) => (
          <Card key={it.attempt_id}>
            <Pressable accessibilityRole="button" accessibilityLabel={it.prompt} accessibilityState={{ expanded: open === it.attempt_id }} onPress={() => setOpen(open === it.attempt_id ? "" : it.attempt_id)}>
              <Text style={styles.strong}>{it.prompt}</Text>
              <Text style={styles.muted}>{it.subject} · {formatWhen(it.answered_at)}</Text>
              {it.diagnosis && <Text style={styles.chip}>{word(it.diagnosis.label)}: {DIAGNOSIS_LABELS[it.diagnosis.primary]}</Text>}
            </Pressable>
            {open === it.attempt_id && <PracticeDetail id={it.attempt_id} />}
          </Card>
        ))}
        {recent.data && <Text style={styles.muted}>{recent.data.limits}</Text>}
      </LoadState>
      {patterns.data && (
        <Card>
          <Text accessibilityRole="header" style={styles.title}>Patterns</Text>
          <Text style={styles.muted}>{patterns.data.note}</Text>
          {patterns.data.categories.map((c) => <Text key={c.category} style={styles.body}>{DIAGNOSIS_LABELS[c.category]}: {c.count}</Text>)}
          {patterns.data.repeated_questions.map((r) => <Text key={r.question_id} style={styles.body}>Missed {r.misses}×: {r.prompt}</Text>)}
        </Card>
      )}
      {followup.data && (
        <Card>
          <Text accessibilityRole="header" style={styles.title}>What happened next</Text>
          <Text style={styles.body}>
            Of {followup.data.missed_at_least_a_week_ago} questions you missed a week or more ago, {followup.data.answered_again_later} were answered again
            {followup.data.enough_data ? `, ${followup.data.right_next_time} correctly (${pct(followup.data.right_next_time, followup.data.answered_again_later)}).` : "."}
          </Text>
          {followup.data.by_cause.map((c) => <Text key={c.category} style={styles.body}>{DIAGNOSIS_LABELS[c.category]}: {c.right_next_time}/{c.followed_up} right next time</Text>)}
          <Text style={styles.muted}>{followup.data.note}</Text>
        </Card>
      )}
    </>
  );
}

function Coding() {
  const styles = useStyles();
  const [open, setOpen] = useState("");
  const recent = useLoad((s) => listCodeRecent(s));
  const patterns = useLoad((s) => getCodePatterns(s));
  return (
    <>
      <LoadState loading={recent.loading && !recent.data} error={recent.error} onRetry={recent.reload}>
        {recent.data && recent.data.items.length === 0 && <Empty>No failed coding submissions in the last 90 days.</Empty>}
        {recent.data?.items.map((it) => (
          <Card key={it.submission_id}>
            <Pressable accessibilityRole="button" accessibilityLabel={it.problem_title} accessibilityState={{ expanded: open === it.submission_id }} onPress={() => setOpen(open === it.submission_id ? "" : it.submission_id)}>
              <Text style={styles.strong}>{it.problem_title}</Text>
              <Text style={styles.muted}>{it.language} · {it.verdict} · {formatWhen(it.submitted_at)}</Text>
              {it.diagnosis && <Text style={styles.chip}>{word(it.diagnosis.label)}: {CODE_CATEGORY_LABELS[it.diagnosis.primary]}</Text>}
            </Pressable>
            {open === it.submission_id && <CodeDetail id={it.submission_id} />}
          </Card>
        ))}
        {recent.data && <Text style={styles.muted}>{recent.data.limits}</Text>}
      </LoadState>
      {patterns.data && (
        <Card>
          <Text accessibilityRole="header" style={styles.title}>Patterns</Text>
          <Text style={styles.muted}>{patterns.data.note}</Text>
          {patterns.data.categories.map((c) => <Text key={c.category} style={styles.body}>{CODE_CATEGORY_LABELS[c.category]}: {c.count}</Text>)}
          {patterns.data.problems_failed_repeatedly.map((p) => <Text key={p.problem_id} style={styles.body}>{p.title} — failed {p.failures} times</Text>)}
        </Card>
      )}
    </>
  );
}

export function MistakesScreen({ navigation }: NativeStackScreenProps<AppStackParams, "Mistakes">) {
  const [tab, setTab] = useState<"practice" | "coding">("practice");
  return (
    <SubScreen title="Mistake Review" subtitle="Likely causes of wrong answers, from rules over your own history. Hypotheses, not verdicts." onBack={navigation.goBack}>
      <Button title="Practice mistakes" variant={tab === "practice" ? "primary" : "secondary"} onPress={() => setTab("practice")} />
      <Button title="Coding mistakes" variant={tab === "coding" ? "primary" : "secondary"} onPress={() => setTab("coding")} />
      {tab === "practice" ? <Practice /> : <Coding />}
    </SubScreen>
  );
}

const useStyles = makeStyles((colors) => ({
  title: { color: colors.ink, fontWeight: "700", fontSize: 17 },
  body: { color: colors.ink, fontSize: 14, lineHeight: 20 },
  strong: { color: colors.ink, fontWeight: "700", fontSize: 14 },
  muted: { color: colors.inkMuted, fontSize: 13, lineHeight: 18 },
  mono: { color: colors.ink, fontFamily: "monospace", fontSize: 12 },
  chip: { color: colors.brand600, fontWeight: "700", fontSize: 13, marginTop: 2 },
  hint: { borderWidth: 1, borderColor: colors.line, borderRadius: 8, padding: spacing.sm, gap: 2 },
}));
