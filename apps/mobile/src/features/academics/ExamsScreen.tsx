import { EXAM_KINDS, dateAndTimeToIso, examInputSchema, numOrNull, validate } from "@campusos/api-contracts";
import type { NativeStackScreenProps } from "@react-navigation/native-stack";
import { useState } from "react";
import { Text, View } from "react-native";
import { Button, Card, ErrorBanner, OptionList, TextField } from "../../components/ui";
import type { AppStackParams } from "../../navigation/types";
import { makeStyles, spacing } from "../../theme";
import { createExam, deleteExam, listExams, listSubjects } from "./api";
import { useLoad, useSubmit } from "./hooks";
import { Dot, Empty, LoadState, SubScreen, SubjectPicker, formatWhen } from "./shared";

export function ExamsScreen({ navigation }: NativeStackScreenProps<AppStackParams, "Exams">) {
  const styles = useStyles();
  const subjects = useLoad(listSubjects);
  const exams = useLoad(listExams);
  const form = useSubmit();
  const rowAction = useSubmit();
  const blank = { subject_id: "", title: "", kind: "midterm", date: "", time: "09:00", duration: "", location: "", max: "", got: "" };
  const [v, setV] = useState(blank);
  const set = (k: keyof typeof v) => (t: string) => setV((p) => ({ ...p, [k]: t }));

  const add = async () => {
    const at = dateAndTimeToIso(v.date, v.time);
    const r = validate(examInputSchema, {
      subject_id: v.subject_id, title: v.title, kind: v.kind, starts_at: at,
      duration_minutes: numOrNull(v.duration), location: v.location, syllabus_notes: "",
      max_marks: numOrNull(v.max), marks_obtained: numOrNull(v.got),
    });
    const errors = r.errors ?? {};
    if (!at) errors.starts_at = "Enter a real date (YYYY-MM-DD) and time (HH:MM)";
    form.setErrors(errors);
    form.setBanner(null);
    if (!r.data) return;
    const input = r.data;
    await form.run(() => createExam(input), () => {
      setV({ ...blank, subject_id: v.subject_id });
      exams.reload();
    });
  };

  const byId = new Map((subjects.data ?? []).map((s) => [s.id, s]));
  const reload = () => {
    subjects.reload();
    exams.reload();
  };

  return (
    <SubScreen title="Exams" subtitle="Exam dates and your own marks." onBack={navigation.goBack}>
      <LoadState loading={(subjects.loading && !subjects.data) || (exams.loading && !exams.data)} error={subjects.error ?? exams.error} onRetry={reload}>
        {subjects.data?.length === 0 ? (
          <Empty>Add a subject first, then add exams.</Empty>
        ) : (
          <>
            {rowAction.banner && <ErrorBanner message={rowAction.banner} />}
            {exams.data?.length === 0 && <Empty>No exams yet.</Empty>}
            {exams.data?.map((x) => {
              const sub = byId.get(x.subject_id);
              return (
                <Card key={x.id}>
                  <Text style={styles.name}>
                    {x.title} <Text style={styles.muted}>({x.kind})</Text>
                  </Text>
                  <View style={styles.row}>
                    <Dot colour={sub?.colour ?? "#94a3b8"} />
                    <Text style={styles.muted}>
                      {sub?.name ?? "Subject"} · {formatWhen(x.starts_at)}
                      {x.duration_minutes ? ` · ${x.duration_minutes} min` : ""}
                      {x.location ? ` · ${x.location}` : ""}
                    </Text>
                  </View>
                  {x.marks_obtained !== null && x.max_marks !== null && (
                    <Text style={styles.muted}>
                      Your marks: {x.marks_obtained}/{x.max_marks} ({Math.round((x.marks_obtained / x.max_marks) * 1000) / 10}%)
                    </Text>
                  )}
                  <Button title="Delete" variant="secondary" onPress={() => void rowAction.run(() => deleteExam(x.id), exams.reload)} />
                </Card>
              );
            })}

            <Card>
              <Text style={styles.name}>Add an exam</Text>
              {form.banner && <ErrorBanner message={form.banner} />}
              <SubjectPicker subjects={subjects.data ?? []} value={v.subject_id} onChange={set("subject_id")} error={form.errors.subject_id} />
              <TextField label="Title" value={v.title} onChangeText={set("title")} error={form.errors.title} maxLength={200} />
              <OptionList label="Type" options={EXAM_KINDS.map((k) => ({ id: k, name: k[0]!.toUpperCase() + k.slice(1) }))} value={v.kind} onChange={(id) => id && set("kind")(id)} emptyText="" />
              <TextField label="Date (YYYY-MM-DD)" value={v.date} onChangeText={set("date")} error={form.errors.starts_at} keyboardType="numbers-and-punctuation" maxLength={10} placeholder="2026-03-15" />
              <TextField label="Start time (HH:MM, 24-hour)" value={v.time} onChangeText={set("time")} keyboardType="numbers-and-punctuation" maxLength={5} />
              <TextField label="Minutes (optional)" value={v.duration} onChangeText={set("duration")} error={form.errors.duration_minutes} keyboardType="number-pad" />
              <TextField label="Location (optional)" value={v.location} onChangeText={set("location")} error={form.errors.location} />
              <TextField label="Max marks (optional)" value={v.max} onChangeText={set("max")} error={form.errors.max_marks} keyboardType="decimal-pad" />
              <TextField label="Marks obtained (optional)" value={v.got} onChangeText={set("got")} error={form.errors.marks_obtained} keyboardType="decimal-pad" />
              <Button title="Add exam" onPress={() => void add()} loading={form.pending} />
            </Card>
          </>
        )}
      </LoadState>
    </SubScreen>
  );
}

const useStyles = makeStyles((colors) => ({
  row: { flexDirection: "row", alignItems: "center", gap: spacing.sm },
  name: { color: colors.ink, fontWeight: "700", fontSize: 16 },
  muted: { color: colors.inkMuted, fontSize: 13, fontWeight: "400", flexShrink: 1 },
}));
