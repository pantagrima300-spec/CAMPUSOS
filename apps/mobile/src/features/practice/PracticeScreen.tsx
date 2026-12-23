import { KIND_LABELS, QUESTION_KINDS, scorePercent, sessionInputSchema, validate } from "@campusos/api-contracts";
import type { NativeStackScreenProps } from "@react-navigation/native-stack";
import { useState } from "react";
import { Pressable, Text, View } from "react-native";
import { Button, Card, ErrorBanner, LinkButton, OptionList, TextField } from "../../components/ui";
import type { AppStackParams } from "../../navigation/types";
import { makeStyles } from "../../theme";
import { useLoad, useSubmit } from "../academics/hooks";
import { Empty, LoadState, SubScreen, formatWhen } from "../academics/shared";
import { createSession, getFacets, getSuggestions, getTopicEstimates, listCollections, listSessions, startSuggested } from "./api";

export function PracticeScreen({ navigation }: NativeStackScreenProps<AppStackParams, "Practice">) {
  const styles = useStyles();
  const facets = useLoad(getFacets);
  const sessions = useLoad(listSessions);
  const collections = useLoad(listCollections);
  const start = useSubmit();
  const suggestions = useLoad(getSuggestions);
  const estimates = useLoad(getTopicEstimates);
  const practiseSuggested = useSubmit();
  const [v, setV] = useState({ subject_id: "", kind: "", collection_id: "", count: "10", order: "random", bookmarked: false, needs_revision: false, time_limit_minutes: "0" });

  const go = async () => {
    const r = validate(sessionInputSchema, { ...v, count: Number(v.count), time_limit_minutes: Number(v.time_limit_minutes || 0) });
    start.setErrors(r.errors ?? {});
    start.setBanner(null);
    if (!r.data) return;
    const input = r.data;
    let id = "";
    await start.run(async () => { id = (await createSession(input)).id; }, () => navigation.navigate("PracticeSession", { id }));
  };

  return (
    <SubScreen title="PracticeLab" subtitle="Practise from your own question bank. CampusOS supplies no questions; previous-year labels are yours, not verified." onBack={navigation.goBack}>
      {suggestions.data && suggestions.data.considered > 0 && (
        <Card>
          <Text accessibilityRole="header" style={styles.title}>Suggested next</Text>
          <Text style={styles.muted}>{suggestions.data.statement}</Text>
          {suggestions.data.due_for_review > 0 && <Text style={styles.strong}>{suggestions.data.due_for_review} question{suggestions.data.due_for_review === 1 ? " is" : "s are"} due for review on your spaced-repetition schedule.</Text>}
          {practiseSuggested.banner && <ErrorBanner message={practiseSuggested.banner} />}
          {suggestions.data.items.length === 0 ? (
            <Text style={styles.body}>Nothing stands out right now: everything you have answered recently was right and nothing else is waiting.</Text>
          ) : (
            <>
              {suggestions.data.items.map((it) => (
                <View key={it.question_id} style={styles.item}>
                  <Text style={styles.strong}>{it.prompt}</Text>
                  <Text style={styles.muted}>{it.subject_name}{it.topics.length > 0 ? ` · ${it.topics.join(", ")}` : ""}</Text>
                  {it.reasons.map((r) => <Text key={r.code} style={styles.body}>• {r.text}</Text>)}
                </View>
              ))}
              <Button title={`Practise these ${suggestions.data.items.length}`} loading={practiseSuggested.pending}
                onPress={() => { let id = ""; void practiseSuggested.run(async () => { id = (await startSuggested()).session_id; }, () => navigation.navigate("PracticeSession", { id })); }} />
            </>
          )}
        </Card>
      )}
      {estimates.data && estimates.data.items.length > 0 && (
        <Card>
          <Text accessibilityRole="header" style={styles.title}>Topic estimates</Text>
          <Text style={styles.muted}>{estimates.data.statement}</Text>
          {estimates.data.items.map((t) => (
            <View key={t.node_id} style={styles.item}>
              <Text style={styles.strong}>{t.title}</Text>
              {t.enough_evidence && t.estimate !== null ? (
                <Text style={styles.body}>Roughly {t.estimate}% right recently; the range is {t.low}% to {t.high}% from {t.attempts} answer{t.attempts === 1 ? "" : "s"}.</Text>
              ) : (
                <Text style={styles.body}>Not enough answers yet for an estimate (needs {estimates.data?.min_evidence}; you have {t.attempts}).</Text>
              )}
              {t.confident_errors > 0 && <Text style={styles.body}>{t.confident_errors} wrong while very sure: worth re-checking.</Text>}
              {t.guessed_right > 0 && <Text style={styles.body}>{t.guessed_right} right while guessing.</Text>}
              {t.due_now > 0 && <Text style={styles.body}>{t.due_now} linked question{t.due_now === 1 ? " is" : "s are"} due for review.</Text>}
            </View>
          ))}
        </Card>
      )}

      <LoadState loading={facets.loading && !facets.data} error={facets.error} onRetry={facets.reload}>
        {facets.data && facets.data.total === 0 ? (
          <Empty>Your question bank is empty, so there is nothing to practise yet. Add your first question below.</Empty>
        ) : (
          <Card>
            <Text style={styles.title}>Start a session</Text>
            {start.banner && <ErrorBanner message={start.banner} />}
            {start.errors.filters && <ErrorBanner message={start.errors.filters} />}
            <OptionList label="Subject (any if none chosen)" options={(facets.data?.subjects ?? []).map((s) => ({ id: s.subject_id, name: `${s.name} (${s.total})` }))} value={v.subject_id} onChange={(id) => setV((p) => ({ ...p, subject_id: id }))} emptyText="" />
            <OptionList label="Type (any if none chosen)" options={QUESTION_KINDS.map((k) => ({ id: k, name: KIND_LABELS[k] }))} value={v.kind} onChange={(id) => setV((p) => ({ ...p, kind: id }))} emptyText="" />
            {(collections.data?.items.length ?? 0) > 0 && (
              <OptionList label="Collection (any if none chosen)" options={(collections.data?.items ?? []).map((c) => ({ id: c.id, name: `${c.name} (${c.questions})` }))} value={v.collection_id} onChange={(id) => setV((p) => ({ ...p, collection_id: id }))} emptyText="" />
            )}
            <OptionList label="Order" options={[{ id: "random", name: "Random" }, { id: "needs_work", name: "Needs work first" }]} value={v.order} onChange={(id) => id && setV((p) => ({ ...p, order: id }))} emptyText="" />
            <TextField label="How many questions" value={v.count} onChangeText={(t) => setV((p) => ({ ...p, count: t }))} keyboardType="number-pad" error={start.errors.count} maxLength={2} />
            <Pressable accessibilityRole="checkbox" accessibilityState={{ checked: v.bookmarked }} onPress={() => setV((p) => ({ ...p, bookmarked: !p.bookmarked }))} style={styles.check}>
              <Text style={styles.body}>{v.bookmarked ? "☑" : "☐"} Bookmarked questions only</Text>
            </Pressable>
            <TextField label="Time limit in minutes (0 = none)" value={v.time_limit_minutes} onChangeText={(t) => setV((p) => ({ ...p, time_limit_minutes: t }))} keyboardType="number-pad" error={start.errors.time_limit_minutes} maxLength={3} hint="The clock starts when the session starts and keeps running if you leave." />
            <Pressable accessibilityRole="checkbox" accessibilityState={{ checked: v.needs_revision }} onPress={() => setV((p) => ({ ...p, needs_revision: !p.needs_revision }))} style={styles.check}>
              <Text style={styles.body}>{v.needs_revision ? "☑" : "☐"} Only questions I last got wrong ({facets.data?.needs_revision ?? 0})</Text>
            </Pressable>
            <Button title="Start practising" onPress={() => void go()} loading={start.pending} />
          </Card>
        )}
      </LoadState>

      <Button title="Question bank" variant="secondary" onPress={() => navigation.navigate("PracticeBank")} />
      <Button title="Past papers" variant="secondary" onPress={() => navigation.navigate("PracticePapers")} />
      <Button title="My progress" variant="secondary" onPress={() => navigation.navigate("PracticeProgress")} />
      <Button title="Collections" variant="secondary" onPress={() => navigation.navigate("PracticeCollections")} />
      <Button title="Evaluation" variant="secondary" onPress={() => navigation.navigate("PracticeEvaluation")} />

      <LoadState loading={sessions.loading && !sessions.data} error={sessions.error} onRetry={sessions.reload}>
        {sessions.data && sessions.data.items.length > 0 && <Text style={styles.title}>Recent sessions</Text>}
        {sessions.data?.items.map((s) => {
          const pct = scorePercent(s.summary);
          return (
            <Card key={s.id}>
              <Text style={styles.body}>{formatWhen(s.created_at)} · {s.summary.total} questions</Text>
              <Text style={styles.muted}>
                {s.status === "completed" ? "Completed" : "In progress"} · {s.summary.answered}/{s.summary.total} answered{pct !== null ? ` · ${s.summary.correct} correct (${pct}%)` : ""}
              </Text>
              <LinkButton title={s.status === "completed" ? "Review" : "Resume"} onPress={() => navigation.navigate("PracticeSession", { id: s.id })} />
            </Card>
          );
        })}
      </LoadState>
      <LinkButton title="‹ Back" onPress={navigation.goBack} />
    </SubScreen>
  );
}

const useStyles = makeStyles((colors) => ({
  title: { color: colors.ink, fontWeight: "700", fontSize: 18 },
  body: { color: colors.ink, fontSize: 15 },
  muted: { color: colors.inkMuted, fontSize: 13 },
  check: { minHeight: 44, justifyContent: "center" },
  strong: { color: colors.ink, fontWeight: "700", fontSize: 15 },
  item: { gap: 2, paddingVertical: 6 },
}));
