import { problemInputSchema, validate, type Problem } from "@campusos/api-contracts";
import type { NativeStackScreenProps } from "@react-navigation/native-stack";
import { useState } from "react";
import { Alert, Text } from "react-native";
import { Button, Card, ErrorBanner, LinkButton, TextField } from "../../components/ui";
import type { AppStackParams } from "../../navigation/types";
import { makeStyles } from "../../theme";
import { useLoad, useSubmit } from "../academics/hooks";
import { Empty, LoadState, SubScreen } from "../academics/shared";
import { createProblem, deleteProblem, getStatus, listProblems } from "./api";

const LEVEL = ["", "Easy", "Medium", "Hard"];

function AddForm({ onSaved }: { onSaved: () => void }) {
  const styles = useStyles();
  const save = useSubmit();
  const [v, setV] = useState({ title: "", statement: "", time_limit_ms: "2000", memory_mb: "128" });
  const [tests, setTests] = useState([{ input: "", expected_output: "" }]);
  const setTest = (i: number, patch: object) => setTests((p) => p.map((t, j) => (j === i ? { ...t, ...patch } : t)));

  const submit = async () => {
    const r = validate(problemInputSchema, { ...v, difficulty: 2, time_limit_ms: Number(v.time_limit_ms), memory_mb: Number(v.memory_mb), tests });
    save.setErrors(r.errors ?? {});
    save.setBanner(null);
    if (!r.data) return;
    const input = r.data;
    await save.run(() => createProblem(input), () => {
      setV({ title: "", statement: "", time_limit_ms: "2000", memory_mb: "128" });
      setTests([{ input: "", expected_output: "" }]);
      onSaved();
    });
  };

  return (
    <Card>
      <Text style={styles.title}>Add a problem</Text>
      {save.banner && <ErrorBanner message={save.banner} />}
      <TextField label="Title" value={v.title} onChangeText={(t) => setV((p) => ({ ...p, title: t }))} error={save.errors.title} maxLength={120} />
      <TextField label="Problem statement" value={v.statement} onChangeText={(t) => setV((p) => ({ ...p, statement: t }))} error={save.errors.statement} multiline maxLength={8000} />
      <TextField label="Time limit (ms)" value={v.time_limit_ms} onChangeText={(t) => setV((p) => ({ ...p, time_limit_ms: t }))} keyboardType="number-pad" error={save.errors.time_limit_ms} hint="500 to 10000" />
      <TextField label="Memory limit (MB)" value={v.memory_mb} onChangeText={(t) => setV((p) => ({ ...p, memory_mb: t }))} keyboardType="number-pad" error={save.errors.memory_mb} hint="32 to 256" />
      {save.errors.tests && <Text style={styles.err}>{save.errors.tests}</Text>}
      {tests.map((t, i) => (
        <Card key={i}>
          <TextField label={`Test ${i + 1} input`} value={t.input} onChangeText={(x) => setTest(i, { input: x })} multiline autoCapitalize="none" autoCorrect={false} />
          <TextField label={`Test ${i + 1} expected output`} value={t.expected_output} onChangeText={(x) => setTest(i, { expected_output: x })} multiline autoCapitalize="none" autoCorrect={false} error={i === 0 ? save.errors.tests : undefined} />
          {tests.length > 1 && <Button title={`Remove test ${i + 1}`} variant="secondary" onPress={() => setTests((p) => p.filter((_, j) => j !== i))} />}
        </Card>
      ))}
      {tests.length < 30 && <Button title="Add a test" variant="secondary" onPress={() => setTests((p) => [...p, { input: "", expected_output: "" }])} />}
      <Text style={styles.muted}>Output is compared exactly, except trailing spaces and blank lines. Only add outputs you have checked yourself.</Text>
      <Button title="Save problem" onPress={() => void submit()} loading={save.pending} />
    </Card>
  );
}

function Row({ p, onOpen, onChanged }: { p: Problem; onOpen: () => void; onChanged: () => void }) {
  const styles = useStyles();
  const act = useSubmit();
  const confirmDelete = () =>
    Alert.alert("Delete problem?", "Its tests are deleted too. Your past submissions stay in your history.", [
      { text: "Cancel", style: "cancel" },
      { text: "Delete", style: "destructive", onPress: () => void act.run(() => deleteProblem(p.id), onChanged) },
    ]);
  return (
    <Card>
      <Text style={styles.title}>{p.title}</Text>
      <Text style={styles.muted}>
        {LEVEL[p.difficulty]} · {p.test_count} test{p.test_count === 1 ? "" : "s"} · {p.time_limit_ms} ms · {p.memory_mb} MB ·{" "}
        {p.attempts === 0 ? "Not attempted" : p.solved ? "Solved" : `${p.attempts} attempt${p.attempts === 1 ? "" : "s"}, not solved yet`}
      </Text>
      {act.banner && <ErrorBanner message={act.banner} />}
      <Button title={`Solve: ${p.title}`} onPress={onOpen} />
      <Button title={`Delete: ${p.title}`} variant="secondary" onPress={confirmDelete} disabled={act.pending} />
    </Card>
  );
}

export function CodingScreen({ navigation }: NativeStackScreenProps<AppStackParams, "Coding">) {
  const styles = useStyles();
  const status = useLoad(getStatus);
  const problems = useLoad(listProblems);
  return (
    <SubScreen title="Coding Arena" subtitle="Write your own problems with test cases, then solve them. Code runs in an isolated sandbox; verdicts come from real runs." onBack={navigation.goBack}>
      {status.data && !status.data.enabled && (
        <Text style={styles.warn} accessibilityRole="alert">Code execution is not available right now: {status.data.reason} You can still write problems.</Text>
      )}
      <AddForm onSaved={problems.reload} />
      <LoadState loading={problems.loading && !problems.data} error={problems.error} onRetry={problems.reload}>
        {problems.data?.items.length === 0 && <Empty>No problems yet. CampusOS ships none: add one with test cases whose answers you have checked.</Empty>}
        {problems.data?.items.map((p) => <Row key={p.id} p={p} onOpen={() => navigation.navigate("CodingProblem", { id: p.id })} onChanged={problems.reload} />)}
      </LoadState>
      <Button title="Past submissions" variant="secondary" onPress={() => navigation.navigate("CodingHistory")} />
      <LinkButton title="‹ Back" onPress={navigation.goBack} />
    </SubScreen>
  );
}

const useStyles = makeStyles((colors) => ({
  title: { color: colors.ink, fontWeight: "700", fontSize: 18 },
  muted: { color: colors.inkMuted, fontSize: 13 },
  err: { color: colors.danger, fontSize: 12, fontWeight: "600" },
  warn: { color: colors.warn, backgroundColor: colors.warnBg, padding: 10, borderRadius: 8, fontWeight: "600" },
}));
