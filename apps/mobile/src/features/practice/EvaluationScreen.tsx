import { CONFIDENCE_LABELS } from "@campusos/api-contracts";
import type { NativeStackScreenProps } from "@react-navigation/native-stack";
import { Text } from "react-native";
import { Card, LinkButton } from "../../components/ui";
import type { AppStackParams } from "../../navigation/types";
import { makeStyles } from "../../theme";
import { useLoad } from "../academics/hooks";
import { Empty, LoadState, SubScreen } from "../academics/shared";
import { getEvaluation } from "./api";

const pct = (v: number | null) => (v === null ? "no answers" : `${Math.round(v * 100)}%`);
const num = (v: number | null) => (v === null ? "none" : v.toFixed(3));

export function EvaluationScreen({ navigation }: NativeStackScreenProps<AppStackParams, "PracticeEvaluation">) {
  const styles = useStyles();
  const load = useLoad(getEvaluation);
  const e = load.data;
  return (
    <SubScreen title="Evaluation" subtitle="How well the suggestions' signals hold up on your own answers." onBack={navigation.goBack}>
      <LoadState loading={load.loading && !e} error={load.error} onRetry={load.reload}>
        {e && e.coverage.attempts === 0 && <Empty>No practice answers yet, so there is nothing to evaluate. Answer some questions first.</Empty>}
        {e && e.coverage.attempts > 0 && (
          <>
            <Card><Text style={styles.body}>{e.statement}</Text></Card>
            <Card>
              <Text accessibilityRole="header" style={styles.title}>Is your confidence a useful signal?</Text>
              {e.calibration.map((b) => (
                <Text key={b.confidence} style={styles.body}>
                  {CONFIDENCE_LABELS[b.confidence as 1 | 2 | 3]}: {b.n === 0 ? "no answers" : `${b.correct} of ${b.n} right (${pct(b.accuracy)}, range ${pct(b.low)} to ${pct(b.high)})`}
                </Text>
              ))}
              <Text style={styles.strong}>{e.calibration_note}</Text>
            </Card>
            <Card>
              <Text accessibilityRole="header" style={styles.title}>Would the topic estimate have predicted your answers?</Text>
              <Text style={styles.body}>{e.forecast.n} answer{e.forecast.n === 1 ? "" : "s"} scored, each predicted only from your earlier answers. Error of the topic estimate: {num(e.forecast.brier)}; error of your overall accuracy alone: {num(e.forecast.baseline_brier)} (lower is better).</Text>
              <Text style={styles.strong}>{e.forecast.verdict}</Text>
            </Card>
            <Card>
              <Text accessibilityRole="header" style={styles.title}>Review timing</Text>
              <Text style={styles.body}>{e.reviews.repeats} repeat answer{e.reviews.repeats === 1 ? "" : "s"}. Before the review date: {e.reviews.before_due_n} ({pct(e.reviews.before_due_accuracy)} right). At or after it: {e.reviews.at_or_after_due_n} ({pct(e.reviews.at_or_after_due_accuracy)} right).</Text>
              <Text style={styles.muted}>{e.reviews.note}</Text>
            </Card>
            <Card>
              <Text accessibilityRole="header" style={styles.title}>Coverage and use</Text>
              <Text style={styles.body}>{e.coverage.attempted} of {e.coverage.questions} questions attempted; {e.coverage.linked_to_topic} linked to a topic.</Text>
              <Text style={styles.body}>{e.coverage.topics_with_evidence} of {e.coverage.topics} topics have enough answers for an estimate.</Text>
              <Text style={styles.body}>{e.coverage.attempts_with_confidence} of {e.coverage.attempts} answers have a confidence rating.</Text>
              <Text style={styles.body}>{e.engagement.sessions} session{e.engagement.sessions === 1 ? "" : "s"} ({e.engagement.adaptive_sessions} started from suggestions) over {e.engagement.active_days} day{e.engagement.active_days === 1 ? "" : "s"}.</Text>
              <Text style={styles.body}>First half of your answers: {e.trend.first_half_n} ({pct(e.trend.first_half_accuracy)} right); second half: {e.trend.second_half_n} ({pct(e.trend.second_half_accuracy)} right). This is a description, not proof the suggestions caused any change.</Text>
            </Card>
            <Card>
              <Text accessibilityRole="header" style={styles.title}>What this does not measure</Text>
              {e.not_measured.map((n) => <Text key={n} style={styles.body}>• {n}</Text>)}
            </Card>
          </>
        )}
      </LoadState>
      <LinkButton title="‹ Back" onPress={navigation.goBack} />
    </SubScreen>
  );
}

const useStyles = makeStyles((colors) => ({
  title: { color: colors.ink, fontWeight: "700", fontSize: 17 },
  body: { color: colors.ink, fontSize: 15 },
  strong: { color: colors.ink, fontWeight: "700", fontSize: 15 },
  muted: { color: colors.inkMuted, fontSize: 13 },
}));
