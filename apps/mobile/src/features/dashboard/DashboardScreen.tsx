import type { HealthResponse } from "@campusos/api-contracts";
import type { NativeStackScreenProps } from "@react-navigation/native-stack";
import { useCallback, useEffect, useState } from "react";
import { Text, View } from "react-native";
import { Button, Card, Heading, LinkButton, Screen, ThemeToggle } from "../../components/ui";
import type { AppStackParams } from "../../navigation/types";
import { makeStyles, radius, spacing, useTheme } from "../../theme";
import { fetchHealth } from "../auth/auth";
import { useAuth } from "../auth/AuthProvider";
import { useProfile } from "../profile/ProfileProvider";

// Modules not delivered yet (the later phases are not listed here until they are scheduled).
const UPCOMING: readonly { name: string; summary: string; phase: number }[] = [];

function useHealth() {
  const [h, setH] = useState<HealthResponse | "error" | "loading">("loading");
  const check = useCallback(() => {
    setH("loading");
    fetchHealth().then(setH).catch(() => setH("error"));
  }, []);
  useEffect(check, [check]);
  return [h, check] as const;
}

export function DashboardScreen({ navigation }: NativeStackScreenProps<AppStackParams, "Dashboard">) {
  const styles = useStyles();
  const { colors } = useTheme();
  const { signOut } = useAuth();
  const { profile } = useProfile();
  const [health, recheck] = useHealth();
  const [signingOut, setSigningOut] = useState(false);
  const w = profile?.workspace;

  const status =
    health === "loading" ? "Checking server…" : health === "error" ? "Server unreachable" : health.status === "ok" ? "Server connected" : "Server reachable, database unavailable";
  const bad = health === "error";

  return (
    <Screen>
      <ThemeToggle />
      <Heading eyebrow="CampusOS" title={`Hello, ${profile?.user.display_name ?? ""}`} />

      {w && (
        <Card>
          <View style={styles.between}>
            <Text style={styles.cardTitle}>Your workspace</Text>
            <LinkButton title="Edit" onPress={() => navigation.navigate("Onboarding")} />
          </View>
          <Text style={styles.uni}>{w.university.name}</Text>
          <Text style={styles.muted}>{[w.department?.name, w.programme?.name].filter(Boolean).join(" · ") || "Department and programme not set"}</Text>
          <Text style={styles.muted}>
            Semester {w.semester} · {w.academic_year}
          </Text>
          <Text style={styles.small}>Self-reported details that organise your personal workspace. Not an official university record.</Text>
        </Card>
      )}

      <Card>
        <Text style={styles.cardTitle}>Academic Command Center</Text>
        <Text style={styles.muted}>Subjects, timetable, assignments, exams and your own attendance tally.</Text>
        <Button title="Open Academics" onPress={() => navigation.navigate("Academics")} />
      </Card>

      <Card>
        <Text style={styles.cardTitle}>Study Planner</Text>
        <Text style={styles.muted}>Turn your syllabus into topics and a weekly plan around your classes.</Text>
        <Button title="Open Planner" onPress={() => navigation.navigate("Planner")} />
      </Card>

      <Card>
        <Text style={styles.cardTitle}>Group Study Rooms</Text>
        <Text style={styles.muted}>Study with classmates: a shared timer, tasks and chat.</Text>
        <Button title="Open Rooms" onPress={() => navigation.navigate("Rooms")} />
      </Card>

      <Card>
        <Text style={styles.cardTitle}>AI Study Assistant</Text>
        <Text style={styles.muted}>Upload your notes and ask questions. Answers cite your documents.</Text>
        <Button title="Open Assistant" onPress={() => navigation.navigate("Assistant")} />
      </Card>

      <Card>
        <Text style={styles.cardTitle}>PracticeLab</Text>
        <Text style={styles.muted}>Practise from your own question bank: multiple choice, numerical and short answer.</Text>
        <Button title="Open PracticeLab" onPress={() => navigation.navigate("Practice")} />
      </Card>

      <Card>
        <Text style={styles.cardTitle}>Document review</Text>
        <Text style={styles.muted}>Check what was found in your uploaded syllabi and notes, and correct or confirm it.</Text>
        <Button title="Open Document review" onPress={() => navigation.navigate("Docs")} />
      </Card>

      <Card>
        <Text style={styles.cardTitle}>Learning profile</Text>
        <Text style={styles.muted}>One honest view of your progress, topics worth revising, and what study rooms can see (nothing unless you choose).</Text>
        <Button title="Open Learning profile" onPress={() => navigation.navigate("Learning")} />
      </Card>

      <Card>
        <Text style={styles.cardTitle}>Mistake Review</Text>
        <Text style={styles.muted}>See likely causes of your wrong answers and failed submissions, with hints that never reveal answers early.</Text>
        <Button title="Open Mistake Review" onPress={() => navigation.navigate("Mistakes")} />
      </Card>

      <Card>
        <Text style={styles.cardTitle}>Optimisation Research Lab</Text>
        <Text style={styles.muted}>Compare scheduling algorithms on generated study weeks, with intervals and reproducibility details.</Text>
        <Button title="Open Optimisation Lab" onPress={() => navigation.navigate("Optlab")} />
      </Card>

      <Card>
        <Text style={styles.cardTitle}>Coding Arena</Text>
        <Text style={styles.muted}>Write your own problems and tests, then run Python or JavaScript solutions in a sandbox.</Text>
        <Button title="Open Coding Arena" onPress={() => navigation.navigate("Coding")} />
      </Card>

      <Card>
        <Text style={styles.cardTitle}>Insights</Text>
        <Text style={styles.muted}>Strengths, weaknesses and what to study next, from your own practice.</Text>
        <Button title="Open Insights" onPress={() => navigation.navigate("Insights")} />
      </Card>

      <Card>
        <Text style={styles.cardTitle}>Career</Text>
        <Text style={styles.muted}>Track DSA practice, projects and the opportunities you are considering. Everything is entered by you.</Text>
        <Button title="Open Career" onPress={() => navigation.navigate("Career")} />
      </Card>

      <Card>
        <Text style={styles.cardTitle}>System status</Text>
        <View style={[styles.pill, { backgroundColor: bad ? colors.dangerBg : health === "loading" ? colors.warnBg : colors.okBg }]} accessibilityLiveRegion="polite">
          <Text style={{ color: bad ? colors.danger : health === "loading" ? colors.warn : colors.ok, fontWeight: "600" }}>{status}</Text>
        </View>
        <Button title="Check again" variant="secondary" onPress={recheck} disabled={health === "loading"} />
      </Card>

      {UPCOMING.length > 0 && <Text style={styles.section}>Coming next</Text>}
      {UPCOMING.length > 0 && <Text style={styles.muted}>These modules are not available yet. Each shows the phase that delivers it.</Text>}
      {UPCOMING.map((m) => (
        <Card key={m.name}>
          <View style={styles.between}>
            <Text style={styles.cardTitle}>{m.name}</Text>
            <Text style={styles.badge}>Phase {m.phase}</Text>
          </View>
          <Text style={styles.muted}>{m.summary}</Text>
        </Card>
      ))}

      <Button title="Your data" variant="secondary" onPress={() => navigation.navigate("Account")} />
      <Button
        title="Sign out"
        variant="secondary"
        loading={signingOut}
        onPress={() => {
          setSigningOut(true);
          void signOut();
        }}
      />
    </Screen>
  );
}

const useStyles = makeStyles((colors) => ({
  between: { flexDirection: "row", justifyContent: "space-between", alignItems: "center", gap: spacing.sm },
  cardTitle: { color: colors.ink, fontWeight: "700", fontSize: 15, flexShrink: 1 },
  uni: { color: colors.ink, fontWeight: "700", fontSize: 18 },
  muted: { color: colors.inkMuted, fontSize: 14, lineHeight: 20 },
  small: { color: colors.inkMuted, fontSize: 12 },
  pill: { alignSelf: "flex-start", borderRadius: radius.pill, paddingHorizontal: 12, paddingVertical: 6 },
  section: { color: colors.ink, fontWeight: "700", fontSize: 18, marginTop: spacing.sm },
  badge: { color: colors.brand700, backgroundColor: colors.brand50, fontSize: 12, fontWeight: "600", paddingHorizontal: 8, paddingVertical: 2, borderRadius: radius.pill, overflow: "hidden" },
}));
