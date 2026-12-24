import type { GoalKind, ShareableMetric } from "@campusos/api-contracts";
import type { NativeStackScreenProps } from "@react-navigation/native-stack";
import { useState } from "react";
import { Text, View } from "react-native";
import { Button, Card, ErrorBanner, LinkButton, OptionList, TextField } from "../../components/ui";
import type { AppStackParams } from "../../navigation/types";
import { makeStyles, spacing } from "../../theme";
import { useLoad, useSubmit } from "../academics/hooks";
import { LoadState, SubScreen } from "../academics/shared";
import { listSubjects } from "../academics/api";
import { createGoal, deleteGoal, getProfile, getRevision, getSharing, listGoals, setSharing } from "./api";

type How = { definition: string; source: string; min_evidence: string }[];

function Section({ title, how, children }: { title: string; how?: How; children: React.ReactNode }) {
  const styles = useStyles();
  const [open, setOpen] = useState(false);
  return (
    <Card>
      <Text style={styles.title}>{title}</Text>
      <View style={{ gap: spacing.xs }}>{children}</View>
      {how && how.length > 0 && (
        <>
          <LinkButton title={open ? "Hide how this is calculated" : "How this is calculated"} onPress={() => setOpen((o) => !o)} />
          {open &&
            how.map((m) => (
              <Text key={m.definition} style={styles.muted}>
                {m.definition} Source: {m.source}. Needs: {m.min_evidence}.
              </Text>
            ))}
        </>
      )}
    </Card>
  );
}

function Suggestions({ how }: { how: How }) {
  const styles = useStyles();
  const load = useLoad((s) => getRevision(s));
  return (
    <LoadState loading={load.loading && !load.data} error={load.error} onRetry={load.reload}>
      {load.data && (
        <Section title="Worth revising" how={how}>
          {load.data.items.length === 0 ? (
            <Text style={styles.muted}>
              Nothing to suggest right now. Suggestions appear when a topic you practised looks weak (at least 3 answers) or has questions past their review date.
            </Text>
          ) : (
            load.data.items.map((s) => (
              <View key={s.topic_id}>
                <Text style={styles.strong}>{s.topic} · {s.subject}</Text>
                <Text style={styles.body}>{s.text}</Text>
              </View>
            ))
          )}
          {load.data.already_planned > 0 && <Text style={styles.muted}>{load.data.already_planned} more weak or due topic(s) already have a planned session.</Text>}
          {load.data.not_linked > 0 && <Text style={styles.muted}>{load.data.not_linked} more are not linked to a planner topic, so they cannot be planned from here.</Text>}
          <Text style={styles.muted}>{load.data.statement}</Text>
        </Section>
      )}
    </LoadState>
  );
}

const STATUS_TEXT = { upcoming: "Not started yet", active: "In progress", met: "Reached", missed: "Date passed, not reached" } as const;

function Goals() {
  const styles = useStyles();
  const load = useLoad((s) => listGoals(s));
  const subjects = useLoad((s) => listSubjects(s));
  const sub = useSubmit();
  const del = useSubmit();
  const [kind, setKind] = useState<GoalKind | "">("study_minutes");
  const [subject, setSubject] = useState("");
  const [target, setTarget] = useState("");
  const [due, setDue] = useState("");
  const [title, setTitle] = useState("");
  const data = load.data;
  const kinfo = data?.kinds.find((k) => k.key === kind);
  return (
    <LoadState loading={load.loading && !data} error={load.error} onRetry={load.reload}>
      {data && (
        <Section title="Goals">
          <Text style={styles.body}>{data.statement}</Text>
          {data.items.length === 0 && <Text style={styles.muted}>No goals yet. Set one below, for example "study 300 minutes by Friday".</Text>}
          {data.items.map((g) => {
            const unit = data.kinds.find((k) => k.key === g.kind)?.unit ?? "";
            const name = g.title || data.kinds.find((k) => k.key === g.kind)?.label || g.kind;
            return (
              <View key={g.id} style={{ gap: 2 }}>
                <Text style={styles.strong}>{name}{g.subject_name ? ` · ${g.subject_name}` : ""}</Text>
                <View accessible accessibilityRole="progressbar" accessibilityLabel={`${name} progress`} accessibilityValue={{ min: 0, max: 100, now: g.percent }} style={styles.track}>
                  <View style={[styles.fill, { width: `${g.percent}%` }]} />
                </View>
                <Text style={styles.body}>
                  {g.progress} of {g.target} {unit} · {STATUS_TEXT[g.status]}
                  {g.status === "active" ? ` · ${g.remaining} to go, ${g.days_left} day(s) left including ${g.due_date}` : ` · ${g.start_date} to ${g.due_date}`}
                </Text>
                <LinkButton title={`Delete goal ${name}`} onPress={() => void del.run(() => deleteGoal(g.id), load.reload)} />
              </View>
            );
          })}
          {del.banner && <ErrorBanner message={del.banner} />}
          {data.items.length < data.limit ? (
            <View style={{ gap: spacing.xs }}>
              <Text style={styles.strong}>New goal</Text>
              <OptionList label="What to count" options={data.kinds.map((k) => ({ id: k.key, name: k.label }))} value={kind} onChange={(v) => setKind(v as GoalKind | "")} emptyText="" />
              {kinfo && <Text style={styles.muted}>{kinfo.definition}</Text>}
              {kind === "topics_done" && (
                <OptionList label="Subject" options={(subjects.data ?? []).map((s) => ({ id: s.id, name: s.name }))} value={subject} onChange={setSubject} emptyText="Add a subject first." />
              )}
              {sub.errors.subject_id && <Text style={styles.muted}>{sub.errors.subject_id}</Text>}
              <TextField label={`Target (${kinfo?.unit ?? ""})`} value={target} onChangeText={setTarget} keyboardType="number-pad" error={sub.errors.target} />
              <TextField label="Due date (YYYY-MM-DD)" value={due} onChangeText={setDue} keyboardType="numbers-and-punctuation" maxLength={10} placeholder="2026-03-15" error={sub.errors.due_date} />
              <TextField label="Name (optional)" value={title} onChangeText={setTitle} maxLength={80} error={sub.errors.title} />
              {sub.errors.goals && <ErrorBanner message={sub.errors.goals} />}
              {sub.banner && <ErrorBanner message={sub.banner} />}
              <Button
                title="Add goal"
                loading={sub.pending}
                disabled={!kind}
                onPress={() =>
                  void sub.run(
                    () => createGoal({ kind: kind as GoalKind, target: Number(target), due_date: due, ...(title.trim() ? { title: title.trim() } : {}), ...(kind === "topics_done" && subject ? { subject_id: subject } : {}) }),
                    () => {
                      setTarget("");
                      setDue("");
                      setTitle("");
                      load.reload();
                    },
                  )
                }
              />
            </View>
          ) : (
            <Text style={styles.muted}>You have {data.limit} goals, the most you can keep. Delete one to add another.</Text>
          )}
        </Section>
      )}
    </LoadState>
  );
}

function Sharing() {
  const styles = useStyles();
  const load = useLoad((s) => getSharing(s));
  const sub = useSubmit();
  return (
    <LoadState loading={load.loading && !load.data} error={load.error} onRetry={load.reload}>
      {load.data && (
        <Section title="What study rooms can see">
          <Text style={styles.body}>{load.data.statement}</Text>
          {load.data.rooms.length === 0 && <Text style={styles.muted}>You are not in any study room, so nothing is shared.</Text>}
          {load.data.rooms.map((room) => (
            <View key={room.room_id} style={{ gap: spacing.xs }}>
              <Text style={styles.strong}>{room.title}</Text>
              {load.data!.metrics.map((m) => {
                const on = room.metrics.includes(m.key);
                const next: ShareableMetric[] = on ? room.metrics.filter((k) => k !== m.key) : [...room.metrics, m.key];
                return (
                  <View key={m.key}>
                    <Button
                      title={`${m.label}: ${on ? "shared" : "private"}`}
                      variant="secondary"
                      loading={sub.pending}
                      onPress={() => void sub.run(() => setSharing(room.room_id, next), load.reload)}
                    />
                    <Text style={styles.muted}>{m.description}</Text>
                  </View>
                );
              })}
            </View>
          ))}
          {sub.banner && <ErrorBanner message={sub.banner} />}
        </Section>
      )}
    </LoadState>
  );
}

export function LearningScreen({ navigation }: NativeStackScreenProps<AppStackParams, "Learning">) {
  const styles = useStyles();
  const load = useLoad((s) => getProfile(s));
  const p = load.data;
  const how = (...k: string[]) => (p ? p.metrics.filter((m) => k.includes(m.key)) : []);
  return (
    <SubScreen title="Learning profile" subtitle="From what you entered. Not official, and not a prediction." onBack={() => navigation.goBack()}>
      <LoadState loading={load.loading && !p} error={load.error} onRetry={load.reload}>
        {p && (
          <View style={{ gap: spacing.sm }}>
            <Card><Text style={styles.body}>{p.statement}</Text></Card>
            <Suggestions how={how("revision.suggestions")} />
            <Goals />

            <Section title="Subjects" how={how("planner_done_percent", "practice_accuracy_percent")}>
              {p.subjects.length === 0 && <Text style={styles.muted}>No subjects yet.</Text>}
              {p.subjects.map((s) => (
                <View key={s.subject_id}>
                  <Text style={styles.strong}>{s.name}</Text>
                  <Text style={styles.body}>
                    Planner: {s.planner_done_percent === null ? "no topics yet" : `${s.planner_done_percent}% of ${s.topics_total} topics marked done`}
                  </Text>
                  <Text style={styles.body}>
                    Practice:{" "}
                    {s.practice_accuracy_percent === null
                      ? s.accuracy_withheld_reason ?? "not enough answers yet"
                      : `${s.practice_accuracy_percent}% correct (range ${s.accuracy_low}%–${s.accuracy_high}%, ${s.practice_answers} answers)`}
                  </Text>
                </View>
              ))}
              <Text style={styles.muted}>Planner progress and practice accuracy are shown separately on purpose.</Text>
            </Section>

            <Section title="Topic estimates" how={how("mastery.estimate")}>
              {p.mastery.length === 0 && <Text style={styles.muted}>No estimates yet. Link practice questions to confirmed Knowledge Graph topics.</Text>}
              {p.mastery.map((m) => (
                <Text key={m.node_id} style={styles.body}>
                  {m.title}: {m.enough_evidence && m.estimate !== null ? `${m.estimate}% (range ${m.low}%–${m.high}%)` : "not enough answers yet"} · {m.attempts} answer(s)
                </Text>
              ))}
              <Text style={styles.muted}>An estimate summarises how your recent practice went. It is not a measure of what you know.</Text>
            </Section>

            <Section title="Practice consistency" how={how("consistency.active_days", "consistency.longest_gap_days")}>
              {p.consistency.sufficient ? (
                <Text style={styles.body}>
                  {p.consistency.active_days} active day(s) in the last 8 weeks
                  {p.consistency.longest_gap_days !== null ? `; longest gap: ${p.consistency.longest_gap_days} day(s)` : ""}.
                </Text>
              ) : (
                <Text style={styles.muted}>{p.consistency.note ?? "Not enough practice days yet to show a pattern."}</Text>
              )}
            </Section>

            <Section title="Study sessions" how={how("workload.minutes", "workload.completion_percent")}>
              {p.workload.completion_percent === null ? (
                <Text style={styles.muted}>{p.workload.note ?? "Not enough finished sessions yet."}</Text>
              ) : (
                <Text style={styles.body}>{p.workload.completion_percent}% of {p.workload.finished_sessions} finished sessions were done. You set the status yourself.</Text>
              )}
            </Section>

            <Section title="Repeated mistakes">
              <Text style={styles.body}>{p.mistakes.note}</Text>
              <LinkButton title="Open Mistake Review" onPress={() => navigation.navigate("Mistakes")} />
            </Section>

            <Sharing />
          </View>
        )}
      </LoadState>
    </SubScreen>
  );
}

const useStyles = makeStyles((colors) => ({
  title: { color: colors.ink, fontWeight: "700", fontSize: 17 },
  body: { color: colors.ink, fontSize: 14, lineHeight: 20 },
  strong: { color: colors.ink, fontWeight: "700", fontSize: 14 },
  muted: { color: colors.inkMuted, fontSize: 13, lineHeight: 18 },
  track: { height: 8, borderRadius: 4, backgroundColor: colors.line, overflow: "hidden" },
  fill: { height: 8, backgroundColor: colors.brand600 },
}));
