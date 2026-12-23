import { KIND_LABELS, type QuestionKind } from "@campusos/api-contracts";
import type { NativeStackScreenProps } from "@react-navigation/native-stack";
import { useState } from "react";
import { Text, View } from "react-native";
import { Button, Card, ErrorBanner, LinkButton, OptionList } from "../../components/ui";
import type { AppStackParams } from "../../navigation/types";
import { makeStyles } from "../../theme";
import { listSubjects } from "../academics/api";
import { useLoad, useSubmit } from "../academics/hooks";
import { Empty, LoadState, SubScreen } from "../academics/shared";
import { createSession, getProgress } from "./api";

const pct = (n: number | null) => (n === null ? "–" : `${n}%`);

export function ProgressScreen({ navigation }: NativeStackScreenProps<AppStackParams, "PracticeProgress">) {
  const styles = useStyles();
  const subjects = useLoad(listSubjects);
  const [subject, setSubject] = useState("");
  const load = useLoad((signal) => getProgress(subject, signal), [subject]);
  const revise = useSubmit();

  const start = async () => {
    let id = "";
    await revise.run(
      async () => {
        id = (await createSession({ subject_id: subject, topic_id: "", unit: "", kind: "", difficulty: 0, source_kind: "", source_year: 0, tag: "", bookmarked: false, collection_id: "", needs_revision: true, time_limit_minutes: 0, count: 10, order: "random" })).id;
      },
      () => navigation.navigate("PracticeSession", { id }),
    );
  };

  const p = load.data;
  const o = p?.overall;
  return (
    <SubScreen title="My progress" subtitle="Estimated from your own practice answers." onBack={navigation.goBack}>
      <OptionList label="Subject (all if none chosen)" options={(subjects.data ?? []).map((s) => ({ id: s.id, name: s.name }))} value={subject} onChange={setSubject} emptyText="" />
      <LoadState loading={load.loading && !p} error={load.error} onRetry={load.reload}>
        {p && o && o.attempts === 0 && <Empty>No practice answers yet. Start a session and your progress will appear here.</Empty>}
        {p && o && o.attempts > 0 && (
          <>
            <Card>
              <Text accessibilityRole="summary" style={styles.muted}>{p.statement}</Text>
            </Card>
            <Card>
              <Text style={styles.title}>Overview</Text>
              <Text style={styles.body}>Answers given: {o.attempts} ({o.questions_attempted} different questions)</Text>
              <Text style={styles.body}>Right across all answers: {pct(o.accuracy)} ({o.correct} of {o.attempts})</Text>
              <Text style={styles.body}>Right last time: {o.currently_right} of {o.questions_attempted}</Text>
              <Text style={styles.body}>Days practised (last {p.window_days}): {o.active_days}</Text>
              {o.avg_seconds !== null && <Text style={styles.muted}>About {o.avg_seconds}s per answer (reported by your device).</Text>}
            </Card>
            <Card>
              <Text style={styles.title}>To revise</Text>
              <Text style={styles.body}>{o.needs_revision === 0 ? "Every question you have tried was right last time." : `${o.needs_revision} question${o.needs_revision === 1 ? "" : "s"} you got wrong last time.`}</Text>
              {revise.banner && <ErrorBanner message={revise.errors.filters ?? revise.banner} />}
              <Button title="Practise what I got wrong" onPress={() => void start()} disabled={o.needs_revision === 0} loading={revise.pending} />
            </Card>
            <Card>
              <Text style={styles.title}>By subject</Text>
              {p.subjects.map((s) => (
                <View key={s.subject_id}>
                  <Text style={styles.body}>{s.name}: {pct(s.accuracy)} right · tried {s.attempted} of {s.bank} · {s.needs_revision} to revise</Text>
                </View>
              ))}
              <Text style={styles.title}>By question type</Text>
              {p.kinds.map((k) => <Text key={k.kind} style={styles.body}>{KIND_LABELS[k.kind as QuestionKind] ?? k.kind}: {pct(k.accuracy)} of {k.attempts} answers</Text>)}
              <Text style={styles.title}>Units to look at</Text>
              {p.weak_units.length === 0 ? (
                <Text style={styles.muted}>No unit has 3 or more answers yet, so none can be compared fairly.</Text>
              ) : (
                p.weak_units.map((u) => <Text key={`${u.subject_id}-${u.unit}`} style={styles.body}>{u.subject_name} · {u.unit}: {u.accuracy}% right over {u.attempts} answers</Text>)
              )}
            </Card>
            <Card>
              <Text style={styles.title}>Last {p.window_days} days</Text>
              <Text style={styles.muted}>Answers per day (UTC days): {p.daily.filter((d) => d.attempts > 0).map((d) => `${d.date.slice(5)}: ${d.attempts}`).join(", ") || "none"}</Text>
            </Card>
          </>
        )}
      </LoadState>
      <LinkButton title="‹ Back" onPress={navigation.goBack} />
    </SubScreen>
  );
}

const useStyles = makeStyles((colors) => ({
  title: { color: colors.ink, fontWeight: "700", fontSize: 18 },
  body: { color: colors.ink, fontSize: 15 },
  muted: { color: colors.inkMuted, fontSize: 13 },
}));
