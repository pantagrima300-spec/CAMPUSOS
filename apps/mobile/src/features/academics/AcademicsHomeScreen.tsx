import { describeStanding, formatPercent } from "@campusos/api-contracts";
import type { NativeStackScreenProps } from "@react-navigation/native-stack";
import { Text, View } from "react-native";
import { Button, Card } from "../../components/ui";
import type { AppStackParams } from "../../navigation/types";
import { makeStyles, spacing } from "../../theme";
import { fetchOverview } from "./api";
import { useLoad } from "./hooks";
import { Dot, LoadState, SubScreen, formatWhen } from "./shared";

export function AcademicsHomeScreen({ navigation }: NativeStackScreenProps<AppStackParams, "Academics">) {
  const styles = useStyles();
  const q = useLoad(fetchOverview);
  const o = q.data;
  const overdue = o?.assignments.filter((a) => new Date(a.due_at).getTime() < Date.now()).length ?? 0;
  const attention = o?.attendance.filter((s) => s.status === "below" || s.status === "at_edge") ?? [];

  return (
    <SubScreen title="Academics" subtitle="Your own subjects, timetable, deadlines and attendance. None of it is an official record." onBack={navigation.goBack}>
      <LoadState loading={q.loading && !q.data} error={q.error} onRetry={q.reload}>
        {o && o.subject_count === 0 ? (
          <Card>
            <Text style={styles.muted}>Start by adding your subjects.</Text>
          </Card>
        ) : (
          o && (
            <>
              <Card>
                <Text style={styles.title}>Today&apos;s classes</Text>
                {o.today_classes.length === 0 && <Text style={styles.muted}>No classes on your timetable today.</Text>}
                {o.today_classes.map((c) => (
                  <View key={c.id} style={styles.row}>
                    <View style={[styles.row, { flexShrink: 1 }]}>
                      <Dot colour={c.subject_colour} />
                      <Text style={styles.body}>
                        {c.start_time} {c.subject_name}
                        {c.room ? ` · ${c.room}` : ""}
                      </Text>
                    </View>
                    <Text style={styles.muted}>{c.marked ?? "not marked"}</Text>
                  </View>
                ))}
              </Card>

              <Card>
                <Text style={styles.title}>Deadlines (next 14 days)</Text>
                {overdue > 0 && <Text style={styles.overdue}>{overdue} overdue</Text>}
                {o.assignments.length === 0 && <Text style={styles.muted}>Nothing due soon.</Text>}
                {o.assignments.slice(0, 6).map((a) => (
                  <Text key={a.id} style={styles.body}>
                    {a.title} <Text style={styles.muted}>· {formatWhen(a.due_at)}</Text>
                  </Text>
                ))}
              </Card>

              <Card>
                <Text style={styles.title}>Upcoming exams (next 30 days)</Text>
                {o.exams.length === 0 && <Text style={styles.muted}>No exams in the next 30 days.</Text>}
                {o.exams.map((x) => (
                  <Text key={x.id} style={styles.body}>
                    {x.title} <Text style={styles.muted}>· {formatWhen(x.starts_at)}</Text>
                  </Text>
                ))}
              </Card>

              <Card>
                <Text style={styles.title}>Attendance needs attention</Text>
                {attention.length === 0 && <Text style={styles.muted}>Nothing at or below your targets.</Text>}
                {attention.map((s) => (
                  <View key={s.subject_id}>
                    <Text style={styles.body}>
                      {s.name} {s.percent !== null && `(${formatPercent(s.percent)})`}
                    </Text>
                    <Text style={styles.muted}>{describeStanding(s)}</Text>
                  </View>
                ))}
              </Card>
            </>
          )
        )}
      </LoadState>

      <Button title="Subjects" variant="secondary" onPress={() => navigation.navigate("Subjects")} />
      <Button title="Timetable" variant="secondary" onPress={() => navigation.navigate("Timetable")} />
      <Button title="Assignments" variant="secondary" onPress={() => navigation.navigate("Assignments")} />
      <Button title="Exams" variant="secondary" onPress={() => navigation.navigate("Exams")} />
      <Button title="Attendance" onPress={() => navigation.navigate("Attendance")} />
    </SubScreen>
  );
}

const useStyles = makeStyles((colors) => ({
  row: { flexDirection: "row", alignItems: "center", justifyContent: "space-between", gap: spacing.sm },
  title: { color: colors.ink, fontWeight: "700", fontSize: 15 },
  body: { color: colors.ink, fontSize: 14 },
  muted: { color: colors.inkMuted, fontSize: 13, fontWeight: "400" },
  overdue: { color: colors.danger, fontWeight: "700", fontSize: 13 },
}));
