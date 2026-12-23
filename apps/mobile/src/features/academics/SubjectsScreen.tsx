import { subjectInputSchema, validate } from "@campusos/api-contracts";
import { numOrNull } from "@campusos/api-contracts";
import type { NativeStackScreenProps } from "@react-navigation/native-stack";
import { useState } from "react";
import { Alert, Text, View } from "react-native";
import { Button, Card, ErrorBanner, TextField } from "../../components/ui";
import type { AppStackParams } from "../../navigation/types";
import { makeStyles, spacing } from "../../theme";
import { useProfile } from "../profile/ProfileProvider";
import { createSubject, deleteSubject, listSubjects } from "./api";
import { useLoad, useSubmit } from "./hooks";
import { Dot, Empty, LoadState, SubScreen } from "./shared";

const PALETTE = ["#4f46e5", "#0891b2", "#059669", "#d97706", "#db2777", "#7c3aed", "#dc2626", "#0d9488"];

export function SubjectsScreen({ navigation }: NativeStackScreenProps<AppStackParams, "Subjects">) {
  const styles = useStyles();
  const { profile } = useProfile();
  const list = useLoad(listSubjects);
  const form = useSubmit();
  const [v, setV] = useState({ name: "", code: "", semester: String(profile?.workspace?.semester ?? 1), credits: "", target: "75" });
  const set = (k: keyof typeof v) => (t: string) => setV((p) => ({ ...p, [k]: t }));

  const add = async () => {
    const r = validate(subjectInputSchema, {
      name: v.name,
      code: v.code,
      semester: Number(v.semester),
      credits: numOrNull(v.credits),
      colour: PALETTE[(list.data?.length ?? 0) % PALETTE.length],
      attendance_target: Number(v.target),
    });
    form.setErrors(r.errors ?? {});
    form.setBanner(null);
    if (!r.data) return;
    const input = r.data;
    await form.run(() => createSubject(input), () => {
      setV((p) => ({ ...p, name: "", code: "", credits: "" }));
      list.reload();
    });
  };

  const confirmDelete = (id: string, name: string) =>
    Alert.alert(`Delete ${name}?`, "This also deletes its timetable slots, assignments, exams and attendance. This cannot be undone.", [
      { text: "Cancel", style: "cancel" },
      {
        text: "Delete",
        style: "destructive",
        onPress: () => void form.run(() => deleteSubject(id), list.reload),
      },
    ]);

  return (
    <SubScreen title="Subjects" subtitle="The subjects you are taking. You enter these yourself." onBack={navigation.goBack}>
      <LoadState loading={list.loading && !list.data} error={list.error} onRetry={list.reload}>
        {list.data?.length === 0 && <Empty>No subjects yet. Add the ones you are taking this semester.</Empty>}
        {list.data?.map((s) => (
          <Card key={s.id}>
            <View style={styles.row}>
              <View style={{ flexShrink: 1, gap: 2 }}>
                <View style={styles.row}>
                  <Dot colour={s.colour} />
                  <Text style={styles.name}>{s.name}</Text>
                </View>
                <Text style={styles.muted}>
                  {[s.code, `Semester ${s.semester}`, s.credits !== null ? `${s.credits} credits` : null, `target ${s.attendance_target}%`].filter(Boolean).join(" · ")}
                </Text>
              </View>
              <Button title="Delete" variant="secondary" onPress={() => confirmDelete(s.id, s.name)} />
            </View>
          </Card>
        ))}
      </LoadState>

      <Card>
        <Text style={styles.name}>Add a subject</Text>
        {form.banner && <ErrorBanner message={form.banner} />}
        <TextField label="Name" value={v.name} onChangeText={set("name")} error={form.errors.name} maxLength={120} />
        <TextField label="Code (optional)" value={v.code} onChangeText={set("code")} error={form.errors.code} maxLength={24} autoCapitalize="characters" />
        <TextField label="Semester" value={v.semester} onChangeText={set("semester")} error={form.errors.semester} keyboardType="number-pad" />
        <TextField label="Credits (optional)" value={v.credits} onChangeText={set("credits")} error={form.errors.credits} keyboardType="decimal-pad" />
        <TextField label="Attendance target (%)" value={v.target} onChangeText={set("target")} error={form.errors.attendance_target} keyboardType="number-pad" hint="Your own goal. Check your handbook for the rule." />
        <Button title="Add subject" onPress={() => void add()} loading={form.pending} />
      </Card>
    </SubScreen>
  );
}

const useStyles = makeStyles((colors) => ({
  row: { flexDirection: "row", alignItems: "center", justifyContent: "space-between", gap: spacing.sm },
  name: { color: colors.ink, fontWeight: "700", fontSize: 16, flexShrink: 1 },
  muted: { color: colors.inkMuted, fontSize: 13 },
}));
