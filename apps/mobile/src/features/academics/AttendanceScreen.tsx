import { addDays, describeStanding, formatPercent, localDate, type AttendanceSummary } from "@campusos/api-contracts";
import type { NativeStackScreenProps } from "@react-navigation/native-stack";
import { useState } from "react";
import { Text, View } from "react-native";
import { Button, Card, ErrorBanner } from "../../components/ui";
import type { AppStackParams } from "../../navigation/types";
import { makeStyles, type Palette, useTheme, radius, spacing } from "../../theme";
import { attendanceSummary, markAttendance } from "./api";
import { useLoad, useSubmit } from "./hooks";
import { Dot, Empty, LoadState, SubScreen } from "./shared";

const tones = (colors: Palette): Record<AttendanceSummary["status"], { fg: string; bg: string; label: string }> => ({
  no_data: { fg: colors.inkMuted, bg: colors.canvas, label: "No data" },
  safe: { fg: colors.ok, bg: colors.okBg, label: "On track" },
  at_edge: { fg: colors.warn, bg: colors.warnBg, label: "At the edge" },
  below: { fg: colors.danger, bg: colors.dangerBg, label: "Below target" },
});

export function AttendanceScreen({ navigation }: NativeStackScreenProps<AppStackParams, "Attendance">) {
  const { colors } = useTheme();
  const TONE = tones(colors);
  const styles = useStyles();
  const list = useLoad(attendanceSummary);
  const mark = useSubmit();
  const today = localDate();
  const [date, setDate] = useState(today);

  return (
    <SubScreen title="Attendance" subtitle="Your own tally, one entry per subject per day. Cancelled classes are ignored. Your university's official record may differ." onBack={navigation.goBack}>
      <Card>
        <View style={styles.dateRow}>
          <Button title="‹" variant="secondary" onPress={() => setDate((d) => addDays(d, -1))} />
          <Text style={styles.date} accessibilityLabel={`Date ${date}`}>
            {date === today ? `Today, ${date}` : date}
          </Text>
          <Button title="›" variant="secondary" disabled={date >= today} onPress={() => setDate((d) => addDays(d, 1))} />
        </View>
      </Card>
      {mark.banner && <ErrorBanner message={mark.banner} />}
      <LoadState loading={list.loading && !list.data} error={list.error} onRetry={list.reload}>
        {list.data?.length === 0 && <Empty>Add subjects first, then mark attendance here.</Empty>}
        {list.data?.map((s) => {
          const tone = TONE[s.status];
          return (
            <Card key={s.subject_id}>
              <View style={styles.row}>
                <View style={styles.row}>
                  <Dot colour={s.colour} />
                  <Text style={styles.name}>{s.name}</Text>
                </View>
                <Text style={[styles.pill, { color: tone.fg, backgroundColor: tone.bg }]}>{tone.label}</Text>
              </View>
              <Text style={styles.big}>
                {formatPercent(s.percent)}{" "}
                <Text style={styles.muted}>
                  {s.present} present · {s.absent} absent{s.cancelled ? ` · ${s.cancelled} cancelled` : ""}
                </Text>
              </Text>
              <Text style={styles.muted}>{describeStanding(s)}</Text>
              <View style={styles.row} accessibilityRole="radiogroup" accessibilityLabel={`Mark ${s.name} on ${date}`}>
                {(["present", "absent", "cancelled"] as const).map((st) => (
                  <View key={st} style={{ flex: 1 }}>
                    <Button title={st[0]!.toUpperCase() + st.slice(1)} variant="secondary" disabled={mark.pending} onPress={() => void mark.run(() => markAttendance({ subject_id: s.subject_id, on_date: date, status: st }), list.reload)} />
                  </View>
                ))}
              </View>
            </Card>
          );
        })}
      </LoadState>
    </SubScreen>
  );
}

const useStyles = makeStyles((colors) => ({
  row: { flexDirection: "row", alignItems: "center", justifyContent: "space-between", gap: spacing.sm },
  dateRow: { flexDirection: "row", alignItems: "center", justifyContent: "space-between", gap: spacing.sm },
  date: { color: colors.ink, fontWeight: "700", fontSize: 16 },
  name: { color: colors.ink, fontWeight: "700", fontSize: 16, flexShrink: 1 },
  big: { color: colors.ink, fontWeight: "800", fontSize: 24 },
  muted: { color: colors.inkMuted, fontSize: 13, fontWeight: "400" },
  pill: { fontSize: 12, fontWeight: "700", paddingHorizontal: 10, paddingVertical: 4, borderRadius: radius.pill, overflow: "hidden" },
}));
