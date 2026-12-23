import { DSA_TARGET_PER_TOPIC, checklistLabel, daysLeftText, topicLabel } from "@campusos/api-contracts";
import type { NativeStackScreenProps } from "@react-navigation/native-stack";
import { Pressable, Text } from "react-native";
import { Button, Card, ErrorBanner } from "../../components/ui";
import type { AppStackParams } from "../../navigation/types";
import { makeStyles } from "../../theme";
import { useLoad, useSubmit } from "../academics/hooks";
import { Empty, LoadState, SubScreen } from "../academics/shared";
import { getOverview, setChecklist } from "./api";

type Props = NativeStackScreenProps<AppStackParams, "Career">;

export function CareerScreen({ navigation }: Props) {
  const styles = useStyles();
  const q = useLoad(getOverview);
  const toggle = useSubmit();
  const r = q.data;
  const open = (a: { type: string; id: string }) => (a.type === "dsa" ? navigation.navigate("CareerDsa") : a.type === "project" ? navigation.navigate("CareerProjects") : a.type === "opportunity" || a.type === "opportunities" ? navigation.navigate("CareerOpportunities") : undefined);
  return (
    <SubScreen title="Career" subtitle="A tracker for your placement preparation. CampusOS lists, verifies and recommends no jobs: everything here is what you enter." onBack={navigation.goBack}>
      <Card>
        <Text style={styles.title}>Your trackers</Text>
        <Button title="DSA practice log" variant="secondary" onPress={() => navigation.navigate("CareerDsa")} />
        <Button title="Projects" variant="secondary" onPress={() => navigation.navigate("CareerProjects")} />
        <Button title="Opportunities" variant="secondary" onPress={() => navigation.navigate("CareerOpportunities")} />
      </Card>
      <LoadState loading={q.loading && !r} error={q.error} onRetry={q.reload}>
        {r && (
          <>
            <Card>
              <Text style={styles.title}>Summary</Text>
              <Text style={styles.body}>DSA solved: {r.dsa.solved} of {r.dsa.total} logged · {r.dsa.covered_topics} topics started</Text>
              <Text style={styles.body}>Projects: {r.projects.total} ({r.projects.shipped} shipped, {r.projects.with_gaps} with gaps)</Text>
              <Text style={styles.body}>Open applications: {r.opportunities.open} of {r.opportunities.total} tracked</Text>
              {r.notes.map((n) => <Text key={n} style={styles.muted}>{n}</Text>)}
            </Card>

            <Text style={styles.title}>What to do next</Text>
            {r.recommendations.length === 0 && <Empty>Nothing needs attention right now.</Empty>}
            {r.recommendations.map((x) => (
              <Card key={x.id}>
                <Text style={styles.bold}>{x.title}</Text>
                <Text style={styles.muted}>{x.reason}</Text>
                {x.action.type !== "checklist" && <Button title={`Open: ${x.title}`} variant="secondary" onPress={() => open(x.action)} />}
              </Card>
            ))}

            {(r.opportunities.events.length > 0 || r.opportunities.deadlines.length > 0) && (
              <Card>
                <Text style={styles.title}>Coming up</Text>
                {r.opportunities.events.map((e) => <Text key={`${e.opportunity_id}${e.at}`} style={styles.body}>{e.kind === "interview" ? "Interview" : "Assessment"}: {e.title} ({daysLeftText(e.days_left)})</Text>)}
                {r.opportunities.deadlines.map((d) => <Text key={d.id} style={styles.body}>Deadline: {d.title} ({daysLeftText(d.days_left)})</Text>)}
              </Card>
            )}

            <Card>
              <Text style={styles.title}>Readiness checklist</Text>
              <Text style={styles.muted}>Your own list. Nothing verifies it.</Text>
              {toggle.banner && <ErrorBanner message={toggle.banner} />}
              {r.checklist.map((c) => (
                <Pressable key={c.key} accessibilityRole="checkbox" accessibilityLabel={checklistLabel(c.key)} accessibilityState={{ checked: c.done }}
                  onPress={() => { void toggle.run(() => setChecklist(c.key, !c.done), q.reload); }} style={styles.check}>
                  <Text style={styles.body}>{c.done ? "☑" : "☐"} {checklistLabel(c.key)}</Text>
                </Pressable>
              ))}
            </Card>

            <Card>
              <Text style={styles.title}>DSA topic coverage</Text>
              <Text style={styles.muted}>Solved problems per topic. A target of {DSA_TARGET_PER_TOPIC} is a rule of thumb, not a standard.</Text>
              {r.dsa.topics.map((t) => <Text key={t.topic} style={styles.body}>{topicLabel(t.topic)}: {t.solved} solved of {t.total}</Text>)}
            </Card>
          </>
        )}
      </LoadState>
    </SubScreen>
  );
}

const useStyles = makeStyles((colors) => ({
  title: { color: colors.ink, fontWeight: "700", fontSize: 18 },
  bold: { color: colors.ink, fontWeight: "700", fontSize: 15 },
  body: { color: colors.ink, fontSize: 14 },
  muted: { color: colors.inkMuted, fontSize: 13 },
  check: { minHeight: 44, justifyContent: "center" },
}));
