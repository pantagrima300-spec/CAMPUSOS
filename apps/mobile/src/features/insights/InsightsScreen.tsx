import { LEVEL_LABELS, TREND_LABELS, describeSkill, formatAccuracy, practiceFilters, sessionInputSchema, validate, type Action, type Explanation, type Level, type Skill } from "@campusos/api-contracts";
import type { NativeStackScreenProps } from "@react-navigation/native-stack";
import { useState } from "react";
import { Text, View } from "react-native";
import { Button, Card, ErrorBanner, LinkButton, OptionList } from "../../components/ui";
import type { AppStackParams } from "../../navigation/types";
import { makeStyles, useTheme } from "../../theme";
import { useLoad, useSubmit } from "../academics/hooks";
import { Empty, LoadState, SubScreen } from "../academics/shared";
import { createSession } from "../practice/api";
import { explain, getOverview, getPath, getStatus } from "./api";

type Nav = NativeStackScreenProps<AppStackParams, "Insights">["navigation"];

function useLevelColour() {
  const { colors } = useTheme();
  return (l: Level) => (l === "strong" ? colors.ok : l === "weak" ? colors.danger : l === "developing" ? colors.warn : colors.inkMuted);
}

/** One recommendation or path step. Practice actions start a targeted session; others open the right screen. */
function ActionButton({ action, label, navigation }: { action: Action; label: string; navigation: Nav }) {
  const start = useSubmit();
  switch (action.type) {
    case "practice":
      return (
        <>
          {start.banner && <ErrorBanner message={start.banner} />}
          <Button title={`Start practice: ${label}`} variant="secondary" loading={start.pending} onPress={() => {
            const r = validate(sessionInputSchema, { ...practiceFilters(action), count: 10, order: "needs_work" });
            if (!r.data) return;
            const input = r.data;
            let id = "";
            void start.run(async () => { id = (await createSession(input)).id; }, () => navigation.navigate("PracticeSession", { id }));
          }} />
        </>
      );
    case "topic":
    case "planner":
      return <Button title={`Open planner: ${label}`} variant="secondary" onPress={() => navigation.navigate("PlannerTopics")} />;
    case "coding":
      return <Button title={`Open problem: ${label}`} variant="secondary" onPress={() => navigation.navigate("CodingProblem", { id: action.problem_id })} />;
    case "question_bank":
      return <Button title={`Add questions: ${label}`} variant="secondary" onPress={() => navigation.navigate("PracticeBank")} />;
    default:
      return <Button title={`Open exams: ${label}`} variant="secondary" onPress={() => navigation.navigate("Exams")} />;
  }
}

function SkillLine({ s }: { s: Skill }) {
  const styles = useStyles();
  const colour = useLevelColour();
  return (
    <View style={styles.skill}>
      <Text style={styles.bold}>{s.name} <Text style={{ color: colour(s.level) }}>{LEVEL_LABELS[s.level]}</Text></Text>
      <Text style={styles.muted}>
        {describeSkill(s)}
        {s.trend !== "unknown" ? ` · ${TREND_LABELS[s.trend]}` : ""}
        {s.review_due ? " · Review due" : ""}
      </Text>
    </View>
  );
}

function PathCard({ subjects, navigation }: { subjects: { id: string; name: string }[]; navigation: Nav }) {
  const styles = useStyles();
  const [id, setId] = useState(subjects[0]?.id ?? "");
  const path = useLoad((s) => (id ? getPath(id, s) : Promise.resolve(null)), [id]);
  return (
    <Card>
      <Text style={styles.title}>Learning path</Text>
      <Text style={styles.muted}>Study what you have not begun, fix weak skills, then keep the rest fresh.</Text>
      <OptionList label="Subject" options={subjects} value={id} onChange={(v) => v && setId(v)} emptyText="" />
      <LoadState loading={path.loading && !path.data} error={path.error} onRetry={path.reload}>
        {path.data?.next_exam && <Text style={styles.bold}>{path.data.next_exam.title} in {path.data.next_exam.days_left} days</Text>}
        {path.data?.steps.map((st, i) => (
          <View key={i} style={styles.skill}>
            <Text style={styles.bold}>{i + 1}. {st.title}</Text>
            <Text style={styles.muted}>{st.reason} About {st.minutes} min (suggested).</Text>
            <ActionButton action={st.action} label={st.title} navigation={navigation} />
          </View>
        ))}
        {path.data && <Text style={styles.muted}>{path.data.steps.length > 0 ? `${path.data.total_minutes} minutes in total. ` : ""}{path.data.note}</Text>}
      </LoadState>
    </Card>
  );
}

function ExplainCard() {
  const styles = useStyles();
  const status = useLoad(getStatus);
  const run = useSubmit();
  const [out, setOut] = useState<Explanation | null>(null);
  const s = status.data;
  if (!s) return null;
  return (
    <Card>
      <Text style={styles.title}>Explain in words (AI)</Text>
      {!s.ai ? (
        <Text style={styles.muted}>No AI provider is configured on this server. Everything above works without it.</Text>
      ) : (
        <>
          <Text style={styles.muted}>Sends only subject and skill names, counts and levels: no question text, notes or code. {s.daily_remaining} of {s.daily_limit} left today.</Text>
          {!s.consent && <Text style={styles.muted}>Agree to share data with the AI provider in the AI Study Assistant first.</Text>}
          {run.banner && <ErrorBanner message={run.banner} />}
          <Button title="Explain my progress" disabled={!s.consent || s.daily_remaining === 0} loading={run.pending} onPress={() => void run.run(async () => setOut(await explain()), status.reload)} />
          {out && (
            <>
              <Text style={styles.body} accessibilityLiveRegion="polite">{out.text}</Text>
              <Text style={styles.muted}>{out.notice} ({out.model})</Text>
            </>
          )}
        </>
      )}
    </Card>
  );
}

export function InsightsScreen({ navigation }: NativeStackScreenProps<AppStackParams, "Insights">) {
  const styles = useStyles();
  const colour = useLevelColour();
  const q = useLoad(getOverview);
  const r = q.data;
  return (
    <SubScreen title="Insights" subtitle="What your own practice says about your strengths and gaps. Never official records, never a prediction of exam marks." onBack={navigation.goBack}>
      <LoadState loading={q.loading && !r} error={q.error} onRetry={q.reload}>
        {r && (
          <>
            <Card>
              <Text style={styles.title}>Summary</Text>
              <Text style={styles.body}>Answered {r.totals.attempts} questions · accuracy {formatAccuracy(r.totals.accuracy)} · {r.totals.questions} in your bank</Text>
              <Text style={styles.body}>Coding: {r.coding.solved} of {r.coding.problems} problems solved</Text>
              <Text style={styles.body}>Study plan (14 days): {r.study.consistency === null ? "n/a (needs 3 planned sessions)" : `${formatAccuracy(r.study.consistency)} completed`}</Text>
              {r.notes.map((n) => <Text key={n} style={styles.muted}>{n}</Text>)}
            </Card>

            <Text style={styles.title}>What to do next</Text>
            {r.recommendations.length === 0 && <Empty>Nothing needs attention right now.</Empty>}
            {r.recommendations.map((x) => (
              <Card key={x.id}>
                <Text style={styles.bold}>{x.title}</Text>
                <Text style={styles.muted}>{x.reason}</Text>
                <ActionButton action={x.action} label={x.title} navigation={navigation} />
              </Card>
            ))}

            {r.subjects.length > 0 && <Text style={styles.title}>Strengths and weaknesses</Text>}
            {r.subjects.map((s) => (
              <Card key={s.id}>
                <Text style={styles.bold}>{s.name} <Text style={{ color: colour(s.level) }}>{LEVEL_LABELS[s.level]}</Text></Text>
                <Text style={styles.muted}>{formatAccuracy(s.accuracy)} over {s.attempts} attempts{s.next_exam ? ` · ${s.next_exam.title} in ${s.next_exam.days_left} days` : ""}</Text>
                {s.skills.map((k) => <SkillLine key={k.topic_id || k.name} s={k} />)}
              </Card>
            ))}

            {r.subjects.length > 0 && <PathCard subjects={r.subjects.map((s) => ({ id: s.id, name: s.name }))} navigation={navigation} />}
            <ExplainCard />
          </>
        )}
      </LoadState>
      <LinkButton title="‹ Back" onPress={navigation.goBack} />
    </SubScreen>
  );
}

const useStyles = makeStyles((colors) => ({
  title: { color: colors.ink, fontWeight: "700", fontSize: 18 },
  bold: { color: colors.ink, fontWeight: "700", fontSize: 15 },
  body: { color: colors.ink, fontSize: 14 },
  muted: { color: colors.inkMuted, fontSize: 13 },
  skill: { gap: 4, borderTopWidth: 1, borderTopColor: colors.line, paddingTop: 8 },
}));
