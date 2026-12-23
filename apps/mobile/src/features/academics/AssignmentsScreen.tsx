import { assignmentInputSchema, dateAndTimeToIso, validate, type Assignment } from "@campusos/api-contracts";
import type { NativeStackScreenProps } from "@react-navigation/native-stack";
import { useState } from "react";
import { Text, View } from "react-native";
import { Button, Card, ErrorBanner, TextField } from "../../components/ui";
import type { AppStackParams } from "../../navigation/types";
import { makeStyles, spacing } from "../../theme";
import { createAssignment, deleteAssignment, listAssignments, listSubjects, setAssignmentStatus } from "./api";
import { useLoad, useSubmit } from "./hooks";
import { Dot, Empty, LoadState, SubScreen, SubjectPicker, formatWhen } from "./shared";

export function AssignmentsScreen({ navigation }: NativeStackScreenProps<AppStackParams, "Assignments">) {
  const styles = useStyles();
  const subjects = useLoad(listSubjects);
  const items = useLoad(listAssignments);
  const form = useSubmit();
  const rowAction = useSubmit();
  const [v, setV] = useState({ subject_id: "", title: "", date: "", time: "23:59", notes: "" });
  const set = (k: keyof typeof v) => (t: string) => setV((p) => ({ ...p, [k]: t }));

  const add = async () => {
    const due = dateAndTimeToIso(v.date, v.time);
    const r = validate(assignmentInputSchema, { subject_id: v.subject_id, title: v.title, notes: v.notes, due_at: due, status: "todo" });
    const errors = r.errors ?? {};
    if (!due) errors.due_at = "Enter a real date (YYYY-MM-DD) and time (HH:MM)";
    form.setErrors(errors);
    form.setBanner(null);
    if (!r.data) return;
    const input = r.data;
    await form.run(() => createAssignment(input), () => {
      setV((p) => ({ ...p, title: "", date: "", notes: "" }));
      items.reload();
    });
  };

  const byId = new Map((subjects.data ?? []).map((s) => [s.id, s]));
  const reload = () => {
    subjects.reload();
    items.reload();
  };
  const row = (a: Assignment) => {
    const sub = byId.get(a.subject_id);
    const done = a.status === "done";
    const overdue = !done && new Date(a.due_at).getTime() < Date.now();
    return (
      <Card key={a.id}>
        <Text style={[styles.name, done && styles.done]}>{a.title}</Text>
        <View style={styles.row}>
          <Dot colour={sub?.colour ?? "#94a3b8"} />
          <Text style={styles.muted}>
            {sub?.name ?? "Subject"} · due {formatWhen(a.due_at)}
          </Text>
          {overdue && <Text style={styles.overdue}>Overdue</Text>}
        </View>
        {a.notes && <Text style={styles.muted}>{a.notes}</Text>}
        <View style={styles.row}>
          <Button title={done ? "Reopen" : "Mark done"} variant="secondary" onPress={() => void rowAction.run(() => setAssignmentStatus(a.id, done ? "todo" : "done"), items.reload)} />
          <Button title="Delete" variant="secondary" onPress={() => void rowAction.run(() => deleteAssignment(a.id), items.reload)} />
        </View>
      </Card>
    );
  };

  const open = (items.data ?? []).filter((a) => a.status !== "done");
  const done = (items.data ?? []).filter((a) => a.status === "done");

  return (
    <SubScreen title="Assignments" subtitle="Deadlines you track yourself." onBack={navigation.goBack}>
      <LoadState loading={(subjects.loading && !subjects.data) || (items.loading && !items.data)} error={subjects.error ?? items.error} onRetry={reload}>
        {subjects.data?.length === 0 ? (
          <Empty>Add a subject first, then add assignments.</Empty>
        ) : (
          <>
            {rowAction.banner && <ErrorBanner message={rowAction.banner} />}
            {items.data?.length === 0 && <Empty>Nothing due. Add an assignment when you get one.</Empty>}
            {open.map(row)}
            {done.length > 0 && <Text style={styles.section}>Done</Text>}
            {done.map(row)}

            <Card>
              <Text style={styles.name}>Add an assignment</Text>
              {form.banner && <ErrorBanner message={form.banner} />}
              <SubjectPicker subjects={subjects.data ?? []} value={v.subject_id} onChange={set("subject_id")} error={form.errors.subject_id} />
              <TextField label="Title" value={v.title} onChangeText={set("title")} error={form.errors.title} maxLength={200} />
              <TextField label="Due date (YYYY-MM-DD)" value={v.date} onChangeText={set("date")} error={form.errors.due_at} keyboardType="numbers-and-punctuation" maxLength={10} placeholder="2026-03-15" />
              <TextField label="Due time (HH:MM, 24-hour)" value={v.time} onChangeText={set("time")} keyboardType="numbers-and-punctuation" maxLength={5} />
              <TextField label="Notes (optional)" value={v.notes} onChangeText={set("notes")} error={form.errors.notes} />
              <Button title="Add assignment" onPress={() => void add()} loading={form.pending} />
            </Card>
          </>
        )}
      </LoadState>
    </SubScreen>
  );
}

const useStyles = makeStyles((colors) => ({
  row: { flexDirection: "row", alignItems: "center", gap: spacing.sm, flexWrap: "wrap" },
  name: { color: colors.ink, fontWeight: "700", fontSize: 16 },
  done: { color: colors.inkMuted, textDecorationLine: "line-through" },
  muted: { color: colors.inkMuted, fontSize: 13, flexShrink: 1 },
  overdue: { color: colors.danger, backgroundColor: colors.dangerBg, fontSize: 12, fontWeight: "700", paddingHorizontal: 8, paddingVertical: 2, borderRadius: 999, overflow: "hidden" },
  section: { color: colors.inkMuted, fontWeight: "700", fontSize: 14, marginTop: spacing.sm },
}));
