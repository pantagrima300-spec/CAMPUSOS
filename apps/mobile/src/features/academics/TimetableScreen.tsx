import { SLOT_KINDS, WEEKDAYS, slotInputSchema, validate } from "@campusos/api-contracts";
import type { NativeStackScreenProps } from "@react-navigation/native-stack";
import { useState } from "react";
import { Text, View } from "react-native";
import { Button, Card, ErrorBanner, OptionList, TextField } from "../../components/ui";
import type { AppStackParams } from "../../navigation/types";
import { makeStyles, spacing } from "../../theme";
import { createSlot, deleteSlot, listSlots, listSubjects } from "./api";
import { useLoad, useSubmit } from "./hooks";
import { Dot, Empty, LoadState, SubScreen, SubjectPicker } from "./shared";

export function TimetableScreen({ navigation }: NativeStackScreenProps<AppStackParams, "Timetable">) {
  const styles = useStyles();
  const subjects = useLoad(listSubjects);
  const slots = useLoad(listSlots);
  const form = useSubmit();
  const [v, setV] = useState({ subject_id: "", day: "1", start: "09:00", end: "09:50", room: "", kind: "lecture" });
  const set = (k: keyof typeof v) => (t: string) => setV((p) => ({ ...p, [k]: t }));

  const add = async () => {
    const r = validate(slotInputSchema, { subject_id: v.subject_id, day_of_week: Number(v.day), start_time: v.start, end_time: v.end, room: v.room, kind: v.kind });
    form.setErrors(r.errors ?? {});
    form.setBanner(null);
    if (!r.data) return;
    const input = r.data;
    await form.run(() => createSlot(input), slots.reload);
  };

  const byId = new Map((subjects.data ?? []).map((s) => [s.id, s]));
  const reload = () => {
    subjects.reload();
    slots.reload();
  };

  return (
    <SubScreen title="Timetable" subtitle="Your weekly classes, entered by you." onBack={navigation.goBack}>
      <LoadState loading={(subjects.loading && !subjects.data) || (slots.loading && !slots.data)} error={subjects.error ?? slots.error} onRetry={reload}>
        {subjects.data?.length === 0 ? (
          <Empty>Add a subject first, then build your timetable.</Empty>
        ) : (
          <>
            {slots.data?.length === 0 && <Empty>No classes yet. Add your weekly classes below.</Empty>}
            {WEEKDAYS.map((day, i) => {
              const items = (slots.data ?? []).filter((s) => s.day_of_week === i + 1);
              if (items.length === 0) return null;
              return (
                <View key={day} style={{ gap: spacing.sm }}>
                  <Text style={styles.day}>{day}</Text>
                  {items.map((s) => {
                    const sub = byId.get(s.subject_id);
                    return (
                      <Card key={s.id}>
                        <View style={styles.row}>
                          <View style={{ flexShrink: 1 }}>
                            <View style={styles.row}>
                              <Dot colour={sub?.colour ?? "#94a3b8"} />
                              <Text style={styles.name}>{sub?.name ?? "Subject"}</Text>
                            </View>
                            <Text style={styles.muted}>
                              {s.start_time}–{s.end_time} · {s.kind}
                              {s.room ? ` · ${s.room}` : ""}
                            </Text>
                          </View>
                          <Button title="Remove" variant="secondary" onPress={() => void form.run(() => deleteSlot(s.id), slots.reload)} />
                        </View>
                      </Card>
                    );
                  })}
                </View>
              );
            })}

            <Card>
              <Text style={styles.name}>Add a class</Text>
              {form.banner && <ErrorBanner message={form.banner} />}
              <SubjectPicker subjects={subjects.data ?? []} value={v.subject_id} onChange={set("subject_id")} error={form.errors.subject_id} />
              <OptionList label="Day" options={WEEKDAYS.map((d, i) => ({ id: String(i + 1), name: d }))} value={v.day} onChange={(id) => id && set("day")(id)} emptyText="" />
              <TextField label="Starts (HH:MM, 24-hour)" value={v.start} onChangeText={set("start")} error={form.errors.start_time} keyboardType="numbers-and-punctuation" maxLength={5} />
              <TextField label="Ends (HH:MM, 24-hour)" value={v.end} onChangeText={set("end")} error={form.errors.end_time} keyboardType="numbers-and-punctuation" maxLength={5} />
              <TextField label="Room (optional)" value={v.room} onChangeText={set("room")} error={form.errors.room} maxLength={60} />
              <OptionList label="Type" options={SLOT_KINDS.map((k) => ({ id: k, name: k[0]!.toUpperCase() + k.slice(1) }))} value={v.kind} onChange={(id) => id && set("kind")(id)} emptyText="" />
              <Button title="Add class" onPress={() => void add()} loading={form.pending} />
            </Card>
          </>
        )}
      </LoadState>
    </SubScreen>
  );
}

const useStyles = makeStyles((colors) => ({
  row: { flexDirection: "row", alignItems: "center", justifyContent: "space-between", gap: spacing.sm },
  day: { color: colors.inkMuted, fontWeight: "700", fontSize: 14 },
  name: { color: colors.ink, fontWeight: "700", fontSize: 16, flexShrink: 1 },
  muted: { color: colors.inkMuted, fontSize: 13 },
}));
