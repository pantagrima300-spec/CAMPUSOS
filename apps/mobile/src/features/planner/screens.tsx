import {
  WEEKDAYS,
  addDays,
  explainPriority,
  importInputSchema,
  localDate,
  minutesLabel,
  mondayOf,
  numOrNull,
  settingsSchema,
  topicInputSchema,
  validate,
  type StudySession,
  type Topic,
  type Window,
} from "@campusos/api-contracts";
import type { NativeStackScreenProps } from "@react-navigation/native-stack";
import { useEffect, useState } from "react";
import { Text, View } from "react-native";
import { Button, Card, ErrorBanner, LinkButton, OptionList, TextField } from "../../components/ui";
import type { AppStackParams } from "../../navigation/types";
import { makeStyles, spacing } from "../../theme";
import { listSubjects } from "../academics/api";
import { useLoad, useSubmit } from "../academics/hooks";
import { Dot, Empty, LoadState, SubScreen, SubjectPicker } from "../academics/shared";
import { createTopic, deleteTopic, generatePlan, getPlan, getSettings, importTopics, listTopics, putSettings, setSessionStatus, setTopicStatus } from "./api";

type Props<T extends keyof AppStackParams> = NativeStackScreenProps<AppStackParams, T>;

// ---------------------------------------------------------------- This week

function SessionRow({ s, onChange }: { s: StudySession; onChange: (st: StudySession["status"]) => void }) {
  const styles = useStyles();
  return (
    <Card>
      <View style={styles.row}>
        <Dot colour={s.subject_colour} />
        <Text style={[styles.name, s.status === "skipped" && styles.struck]}>{s.topic_title}</Text>
      </View>
      <Text style={styles.muted}>
        {s.start_time}–{s.end_time} · {minutesLabel(s.minutes)} · {s.subject_name}
        {s.status !== "planned" ? ` · ${s.status}` : ""}
      </Text>
      <View style={styles.actions}>
        {s.status !== "done" && <Button title="Done" variant="secondary" onPress={() => onChange("done")} />}
        {s.status === "planned" && <Button title="Skip" variant="secondary" onPress={() => onChange("skipped")} />}
        {s.status !== "planned" && <Button title="Undo" variant="secondary" onPress={() => onChange("planned")} />}
      </View>
    </Card>
  );
}

export function PlannerScreen({ navigation }: Props<"Planner">) {
  const styles = useStyles();
  const thisMonday = mondayOf(localDate());
  const [week, setWeek] = useState(thisMonday);
  const plan = useLoad((signal) => getPlan(week, signal), [week]);
  const act = useSubmit();

  const generate = () => void act.run(() => generatePlan(week), plan.reload);
  const change = (id: string, st: StudySession["status"]) => void act.run(() => setSessionStatus(id, st), plan.reload);
  const p = plan.data;

  return (
    <SubScreen title="Study Planner" subtitle="A weekly plan around your classes. Priorities use a heuristic whose weights are starting assumptions, not proven science." onBack={navigation.goBack}>
      <View style={styles.actions}>
        <Button title="Topics" variant="secondary" onPress={() => navigation.navigate("PlannerTopics")} />
        <Button title="Availability" variant="secondary" onPress={() => navigation.navigate("PlannerAvailability")} />
      </View>

      <Card>
        <Text style={styles.name}>
          Week of {week} <Text style={styles.muted}>to {addDays(week, 6)}</Text>
        </Text>
        <View style={styles.actions}>
          <Button title="Previous week" variant="secondary" disabled={week <= addDays(thisMonday, -7)} onPress={() => setWeek(addDays(week, -7))} />
          <Button title="This week" variant="secondary" disabled={week === thisMonday} onPress={() => setWeek(thisMonday)} />
          <Button title="Next week" variant="secondary" onPress={() => setWeek(addDays(week, 7))} />
        </View>
      </Card>

      <LoadState loading={plan.loading && !p} error={plan.error} onRetry={plan.reload}>
        {act.banner && <ErrorBanner message={act.banner} />}
        {p?.needs_availability ? (
          <Empty>Tell the planner when you can study first (Availability).</Empty>
        ) : (
          <Button title={p?.sessions.length ? "Regenerate plan" : "Generate plan"} onPress={generate} loading={act.pending} />
        )}
        {p && !p.needs_availability && <Text style={styles.muted}>Regenerating replaces planned sessions in this week. Sessions you completed stay.</Text>}
        {p && p.sessions.length === 0 && !p.needs_availability && <Empty>No sessions this week yet. Add topics, then generate a plan.</Empty>}

        {WEEKDAYS.map((name, i) => {
          const date = addDays(week, i);
          const items = (p?.sessions ?? []).filter((s) => s.on_date === date);
          if (items.length === 0) return null;
          const total = items.filter((s) => s.status !== "skipped").reduce((n, s) => n + s.minutes, 0);
          return (
            <View key={date} style={{ gap: spacing.sm }}>
              <Text style={styles.day}>
                {name} {date} · {minutesLabel(total)}
              </Text>
              {items.map((s) => (
                <SessionRow key={s.id} s={s} onChange={(st) => change(s.id, st)} />
              ))}
            </View>
          );
        })}

        {p && !p.needs_availability && p.unscheduled.length > 0 && (
          <Card>
            <Text style={styles.name}>Not scheduled</Text>
            <Text style={styles.muted}>This work did not fit. Nothing is dropped silently: free more time, raise your daily limit, or reduce estimates.</Text>
            {p.unscheduled.map((u) => (
              <View key={u.topic_id}>
                <Text style={styles.item}>
                  {u.title} <Text style={styles.muted}>({u.subject_name}) · {minutesLabel(u.remaining_minutes)} left</Text>
                </Text>
                <Text style={styles.muted}>{u.reason}</Text>
              </View>
            ))}
          </Card>
        )}
      </LoadState>
    </SubScreen>
  );
}

// ------------------------------------------------------------------- Topics

const NEXT_STATUS: Record<Topic["status"], { title: string; to: Topic["status"] }[]> = {
  not_started: [{ title: "Start", to: "in_progress" }, { title: "Done", to: "done" }],
  in_progress: [{ title: "Done", to: "done" }, { title: "Reset", to: "not_started" }],
  done: [{ title: "Reopen", to: "in_progress" }],
};
const STATUS_LABEL: Record<Topic["status"], string> = { not_started: "Not started", in_progress: "In progress", done: "Done" };

export function PlannerTopicsScreen({ navigation }: Props<"PlannerTopics">) {
  const styles = useStyles();
  const subjects = useLoad(listSubjects);
  const topics = useLoad(listTopics);
  const imp = useSubmit();
  const add = useSubmit();
  const row = useSubmit();
  const [importSubject, setImportSubject] = useState("");
  const [text, setText] = useState("");
  const [notice, setNotice] = useState<string | null>(null);
  const blank = { subject_id: "", title: "", difficulty: "3", minutes: "60" };
  const [v, setV] = useState(blank);
  const set = (k: keyof typeof v) => (t: string) => setV((p) => ({ ...p, [k]: t }));
  const [open, setOpen] = useState<string | null>(null);

  const doImport = async () => {
    setNotice(null);
    const r = validate(importInputSchema, { text });
    imp.setErrors({ ...(r.errors ?? {}), ...(importSubject ? {} : { subject_id: "Choose a subject" }) });
    imp.setBanner(null);
    if (!r.data || !importSubject) return;
    const body = r.data.text;
    await imp.run(async () => {
      const res = await importTopics(importSubject, body);
      setNotice(`Added ${res.created} topic${res.created === 1 ? "" : "s"}${res.skipped ? `; skipped ${res.skipped} (duplicates, very long lines or over the limit of 200)` : ""}. Review them below.`);
    }, () => {
      setText("");
      topics.reload();
    });
  };

  const addTopic = async () => {
    const r = validate(topicInputSchema, { subject_id: v.subject_id, title: v.title, difficulty: numOrNull(v.difficulty), estimated_minutes: numOrNull(v.minutes) });
    add.setErrors(r.errors ?? {});
    add.setBanner(null);
    if (!r.data) return;
    const input = r.data;
    await add.run(() => createTopic(input), () => {
      setV({ ...blank, subject_id: v.subject_id });
      topics.reload();
    });
  };

  const byId = new Map((subjects.data ?? []).map((s) => [s.id, s]));
  const reload = () => {
    subjects.reload();
    topics.reload();
  };

  return (
    <SubScreen title="Topics" subtitle="What you need to study. Higher priority is planned first." onBack={navigation.goBack}>
      <LoadState loading={(subjects.loading && !subjects.data) || (topics.loading && !topics.data)} error={subjects.error ?? topics.error} onRetry={reload}>
        {subjects.data?.length === 0 ? (
          <Empty>Add a subject in Academics first, then add topics.</Empty>
        ) : (
          <>
            {row.banner && <ErrorBanner message={row.banner} />}
            {topics.data?.items.length === 0 && <Empty>No topics yet. Paste a syllabus below or add one by hand.</Empty>}
            {topics.data?.items.map((t) => {
              const sub = byId.get(t.subject_id);
              return (
                <Card key={t.id}>
                  <View style={styles.row}>
                    <Dot colour={sub?.colour ?? "#94a3b8"} />
                    <Text style={styles.name}>{t.title}</Text>
                  </View>
                  <Text style={styles.muted}>
                    {sub?.name ?? "Subject"} · {STATUS_LABEL[t.status]} · difficulty {t.difficulty}/5 · {minutesLabel(t.estimated_minutes)} needed
                  </Text>
                  {t.priority ? (
                    <>
                      <LinkButton title={`Priority ${t.priority.score.toFixed(1)} / 100: ${open === t.id ? "hide" : "why?"}`} onPress={() => setOpen(open === t.id ? null : t.id)} />
                      {open === t.id && (
                        <Text style={styles.muted}>
                          {explainPriority(t.priority)} Deadline {t.priority.deadline}, exam {t.priority.exam}, difficulty {t.priority.difficulty}, progress {t.priority.incompletion}, revision {t.priority.revision} (each 0–100).
                        </Text>
                      )}
                    </>
                  ) : (
                    <Text style={styles.muted}>Finished: not scheduled.</Text>
                  )}
                  <View style={styles.actions}>
                    {NEXT_STATUS[t.status].map((n) => (
                      <Button key={n.title} title={n.title} variant="secondary" onPress={() => void row.run(() => setTopicStatus(t.id, n.to), topics.reload)} />
                    ))}
                    <Button title="Delete" variant="secondary" onPress={() => void row.run(() => deleteTopic(t.id), topics.reload)} />
                  </View>
                </Card>
              );
            })}

            <Card>
              <Text style={styles.name}>Import syllabus</Text>
              <Text style={styles.muted}>One topic per line (or separated by semicolons). Numbering, bullets and headings like "Unit 2:" are removed. You can edit everything afterwards.</Text>
              {notice && <Text accessibilityLiveRegion="polite" style={styles.ok}>{notice}</Text>}
              {imp.banner && <ErrorBanner message={imp.banner} />}
              <SubjectPicker subjects={subjects.data ?? []} value={importSubject} onChange={setImportSubject} error={imp.errors.subject_id} />
              <TextField label="Syllabus text" value={text} onChangeText={setText} error={imp.errors.text} multiline numberOfLines={6} textAlignVertical="top" />
              <Button title="Import topics" onPress={() => void doImport()} loading={imp.pending} />
            </Card>

            <Card>
              <Text style={styles.name}>Add a topic</Text>
              {add.banner && <ErrorBanner message={add.banner} />}
              <SubjectPicker subjects={subjects.data ?? []} value={v.subject_id} onChange={set("subject_id")} error={add.errors.subject_id} />
              <TextField label="Title" value={v.title} onChangeText={set("title")} error={add.errors.title} maxLength={200} />
              <TextField label="Difficulty (1 easy to 5 hard)" value={v.difficulty} onChangeText={set("difficulty")} error={add.errors.difficulty} keyboardType="number-pad" maxLength={1} />
              <TextField label="Minutes needed" value={v.minutes} onChangeText={set("minutes")} error={add.errors.estimated_minutes} keyboardType="number-pad" maxLength={3} />
              <Button title="Add topic" onPress={() => void addTopic()} loading={add.pending} />
            </Card>
          </>
        )}
      </LoadState>
    </SubScreen>
  );
}

// ------------------------------------------------------------- Availability

export function PlannerAvailabilityScreen({ navigation }: Props<"PlannerAvailability">) {
  const styles = useStyles();
  const settings = useLoad(getSettings);
  const form = useSubmit();
  const [windows, setWindows] = useState<Window[]>([]);
  const [limits, setLimits] = useState({ max: "240", session: "50", brk: "10" });
  const [w, setW] = useState({ day: "1", start: "18:00", end: "20:00" });
  const [winError, setWinError] = useState<string | null>(null);
  const [saved, setSaved] = useState(false);

  useEffect(() => {
    const d = settings.data;
    if (!d) return;
    setWindows(d.windows);
    setLimits({ max: String(d.max_minutes_per_day), session: String(d.session_minutes), brk: String(d.break_minutes) });
  }, [settings.data]);

  const addWindow = () => {
    const next = [...windows, { day_of_week: Number(w.day), start_time: w.start, end_time: w.end }];
    const r = validate(settingsSchema, { max_minutes_per_day: 240, session_minutes: 50, break_minutes: 10, windows: next });
    const msg = r.errors && Object.entries(r.errors).find(([k]) => k.startsWith("windows"))?.[1];
    if (!r.data) {
      setWinError(msg ?? "Check the day and times (HH:MM, 24-hour; the end must be after the start; windows must not overlap).");
      return;
    }
    setWinError(null);
    setSaved(false);
    setWindows(next);
  };

  const save = async () => {
    const r = validate(settingsSchema, { max_minutes_per_day: numOrNull(limits.max), session_minutes: numOrNull(limits.session), break_minutes: numOrNull(limits.brk), windows });
    form.setErrors(r.errors ?? {});
    form.setBanner(null);
    setSaved(false);
    if (!r.data) return;
    const input = r.data;
    await form.run(() => putSettings(input), () => setSaved(true));
  };

  const sorted = [...windows].map((x, i) => ({ x, i })).sort((a, b) => a.x.day_of_week - b.x.day_of_week || a.x.start_time.localeCompare(b.x.start_time));

  return (
    <SubScreen title="Availability" subtitle="The planner only schedules inside these windows, never over your timetable classes." onBack={navigation.goBack}>
      <LoadState loading={settings.loading && !settings.data} error={settings.error} onRetry={settings.reload}>
        <Card>
          <Text style={styles.name}>When can you study?</Text>
          {sorted.length === 0 && <Text style={styles.muted}>No windows yet.</Text>}
          {sorted.map(({ x, i }) => (
            <View key={`${x.day_of_week}-${x.start_time}`} style={styles.between}>
              <Text style={styles.item}>
                {WEEKDAYS[x.day_of_week - 1]} {x.start_time}–{x.end_time}
              </Text>
              <Button title={`Remove ${WEEKDAYS[x.day_of_week - 1]} ${x.start_time}`} variant="secondary" onPress={() => { setSaved(false); setWindows(windows.filter((_, j) => j !== i)); }} />
            </View>
          ))}
          <OptionList label="Day" options={WEEKDAYS.map((n, i) => ({ id: String(i + 1), name: n }))} value={w.day} onChange={(id) => id && setW((p) => ({ ...p, day: id }))} emptyText="" />
          <TextField label="From (HH:MM, 24-hour)" value={w.start} onChangeText={(t) => setW((p) => ({ ...p, start: t }))} keyboardType="numbers-and-punctuation" maxLength={5} />
          <TextField label="To (HH:MM, 24-hour)" value={w.end} onChangeText={(t) => setW((p) => ({ ...p, end: t }))} keyboardType="numbers-and-punctuation" maxLength={5} error={winError ?? undefined} />
          <Button title="Add window" variant="secondary" onPress={addWindow} />
        </Card>

        <Card>
          <Text style={styles.name}>Limits</Text>
          {form.banner && <ErrorBanner message={form.banner} />}
          {form.errors.windows && <ErrorBanner message={form.errors.windows} />}
          <TextField label="Most minutes to study per day" value={limits.max} onChangeText={(t) => setLimits((p) => ({ ...p, max: t }))} error={form.errors.max_minutes_per_day} keyboardType="number-pad" />
          <TextField label="Longest single session (minutes)" value={limits.session} onChangeText={(t) => setLimits((p) => ({ ...p, session: t }))} error={form.errors.session_minutes} keyboardType="number-pad" />
          <TextField label="Break after each session (minutes)" value={limits.brk} onChangeText={(t) => setLimits((p) => ({ ...p, brk: t }))} error={form.errors.break_minutes} keyboardType="number-pad" />
          {saved && <Text accessibilityLiveRegion="polite" style={styles.ok}>Saved. Generate your plan to use it.</Text>}
          <Button title="Save availability" onPress={() => void save()} loading={form.pending} />
        </Card>
      </LoadState>
    </SubScreen>
  );
}

const useStyles = makeStyles((colors) => ({
  row: { flexDirection: "row", alignItems: "center", gap: spacing.sm },
  between: { flexDirection: "row", alignItems: "center", justifyContent: "space-between", gap: spacing.sm },
  actions: { gap: spacing.sm },
  name: { color: colors.ink, fontWeight: "700", fontSize: 16, flexShrink: 1 },
  item: { color: colors.ink, fontWeight: "600", fontSize: 14 },
  day: { color: colors.inkMuted, fontWeight: "700", fontSize: 13 },
  muted: { color: colors.inkMuted, fontSize: 13, fontWeight: "400", flexShrink: 1 },
  ok: { color: colors.ok, fontSize: 13, fontWeight: "600" },
  struck: { textDecorationLine: "line-through" },
}));
