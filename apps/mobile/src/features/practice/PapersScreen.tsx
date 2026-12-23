import {
  KIND_LABELS,
  QUESTION_KINDS,
  numOrNull,
  pyqPaperInputSchema,
  pyqPromoteInputSchema,
  topicShare,
  validate,
  type PyqAnalysis,
  type PyqQuestion,
  type QuestionKind,
} from "@campusos/api-contracts";
import type { NativeStackScreenProps } from "@react-navigation/native-stack";
import { useState } from "react";
import { Alert, Text, View } from "react-native";
import { Button, Card, ErrorBanner, LinkButton, OptionList, TextField } from "../../components/ui";
import type { AppStackParams } from "../../navigation/types";
import { makeStyles, spacing } from "../../theme";
import { listSubjects } from "../academics/api";
import { useLoad, useSubmit } from "../academics/hooks";
import { Empty, LoadState, SubScreen } from "../academics/shared";
import { createPaper, deletePaper, deleteQuestion, editQuestion, getAnalysis, getGraph, getPaper, listPapers, promoteQuestion, remapPaper, reviewPaper } from "./pyqApi";

function AddPaper({ subject, onCreated }: { subject: string; onCreated: (id: string) => void }) {
  const styles = useStyles();
  const save = useSubmit();
  const [v, setV] = useState({ title: "", exam_year: String(new Date().getFullYear()), text: "" });
  const submit = async () => {
    const r = validate(pyqPaperInputSchema, { subject_id: subject, title: v.title, exam_year: numOrNull(v.exam_year) ?? 0, exam_label: "", document_id: null, text: v.text });
    save.setErrors(r.errors ?? {});
    save.setBanner(null);
    if (!r.data) return;
    const input = r.data;
    let id = "";
    await save.run(async () => { id = (await createPaper(input)).paper.id; }, () => onCreated(id));
  };
  return (
    <Card>
      <Text style={styles.title}>Add a past paper</Text>
      <Text style={styles.muted}>Use a paper you are allowed to keep. Questions are found with simple rules and shown to you to check; nothing is counted until you confirm it.</Text>
      {save.banner && <ErrorBanner message={save.banner} />}
      <TextField label="Paper title" value={v.title} onChangeText={(t) => setV((p) => ({ ...p, title: t }))} error={save.errors.title} maxLength={160} />
      <TextField label="Exam year" value={v.exam_year} onChangeText={(t) => setV((p) => ({ ...p, exam_year: t }))} keyboardType="number-pad" error={save.errors.exam_year} maxLength={4} />
      <TextField label="Paper text" value={v.text} onChangeText={(t) => setV((p) => ({ ...p, text: t }))} error={save.errors.text} multiline />
      <Button title="Find questions" onPress={() => void submit()} loading={save.pending} />
    </Card>
  );
}

function Analysis({ subject }: { subject: string }) {
  const styles = useStyles();
  const load = useLoad((signal) => getAnalysis(subject, signal), [subject]);
  const a: PyqAnalysis | null = load.data;
  return (
    <LoadState loading={load.loading && !a} error={load.error} onRetry={load.reload}>
      {a && a.observed.confirmed === 0 && <Empty>{`Nothing to analyse yet. Add a paper and confirm its questions: only confirmed questions are counted.${a.observed.pending > 0 ? ` You have ${a.observed.pending} waiting for review.` : ""}`}</Empty>}
      {a && a.observed.confirmed > 0 && (
        <>
          <Card><Text accessibilityRole="summary" style={styles.muted}>{a.notice}</Text></Card>
          <Card>
            <Text style={styles.title}>Observed in your uploaded papers</Text>
            <Text style={styles.body}>{a.observed.confirmed} confirmed question{a.observed.confirmed === 1 ? "" : "s"} from {a.observed.papers} paper{a.observed.papers === 1 ? "" : "s"} ({a.observed.years.join(", ")}). {a.observed.mapped} matched to a topic, {a.observed.unmapped} not.</Text>
            {a.observed.pending > 0 && <Text style={styles.muted}>{a.observed.pending} more are waiting for review and are not counted.</Text>}
            <Text style={styles.strong}>Questions per topic</Text>
            {a.observed.topics.length === 0 && <Text style={styles.muted}>No question is matched to a topic yet.</Text>}
            {a.observed.topics.map((t) => (
              <Text key={t.node_id} style={styles.body}>{t.title}: {t.count} ({topicShare(t, a.observed.mapped)}%) · years {t.years.map((y) => `${y.year}${y.count > 1 ? ` ×${y.count}` : ""}`).join(", ")}{t.marks ? ` · ${t.marks} marks` : ""}</Text>
            ))}
            <Text style={styles.strong}>Similar questions seen in more than one year</Text>
            {a.observed.recurring.length === 0 && <Text style={styles.muted}>None found (similarity compares shared words, not meaning).</Text>}
            {a.observed.recurring.map((c, i) => (
              <View key={i} style={{ gap: spacing.xs }}>
                <Text style={styles.muted}>Seen in {c.years.join(", ")}</Text>
                {c.items.map((x) => <Text key={x.id} style={styles.body}>{x.year} {x.label}: {x.prompt.slice(0, 120)}</Text>)}
              </View>
            ))}
          </Card>
          <Card>
            <Text style={styles.title}>Suggestions (not findings)</Text>
            <Text style={styles.muted}>{a.recommendations.statement}</Text>
            <Text style={styles.strong}>Topics with no question in your papers</Text>
            <Text style={styles.body}>{a.recommendations.not_observed.length === 0 ? "Every confirmed topic has at least one question." : `${a.recommendations.not_observed.map((n) => n.title).join(", ")}. This may only mean you have not uploaded a paper that covers them: check your syllabus yourself.`}</Text>
            <Text style={styles.strong}>Practice set to add to your bank</Text>
            {a.recommendations.practice_set.length === 0 && <Text style={styles.muted}>Nothing left to add.</Text>}
            {a.recommendations.practice_set.map((p) => (
              <View key={p.id}>
                <Text style={styles.body}>{p.year} {p.label}: {p.prompt.slice(0, 120)}</Text>
                <Text style={styles.muted}>{p.reason}</Text>
              </View>
            ))}
          </Card>
        </>
      )}
    </LoadState>
  );
}

export function PapersScreen({ navigation }: NativeStackScreenProps<AppStackParams, "PracticePapers">) {
  const styles = useStyles();
  const subjects = useLoad(listSubjects);
  const [subject, setSubject] = useState("");
  const [view, setView] = useState<"papers" | "analysis">("papers");
  const [adding, setAdding] = useState(false);
  const papers = useLoad((signal) => (subject ? listPapers(subject, signal) : Promise.resolve({ items: [] })), [subject]);
  return (
    <SubScreen title="Past papers" subtitle="Papers you supply. Everything here is observed in them: it is not official and not a forecast." onBack={navigation.goBack}>
      <LoadState loading={subjects.loading && !subjects.data} error={subjects.error} onRetry={subjects.reload}>
        {subjects.data?.length === 0 ? <Empty>Add a subject under Academics first.</Empty> : (
          <OptionList label="Subject" options={(subjects.data ?? []).map((s) => ({ id: s.id, name: s.name }))} value={subject} onChange={(id) => { setSubject(id); setAdding(false); }} emptyText="" />
        )}
      </LoadState>
      {subject !== "" && (
        <>
          <OptionList label="View" options={[{ id: "papers", name: "Papers" }, { id: "analysis", name: "Analysis" }]} value={view} onChange={(id) => id && setView(id as "papers" | "analysis")} emptyText="" />
          {view === "analysis" ? <Analysis subject={subject} /> : (
            <>
              {adding ? <AddPaper subject={subject} onCreated={(id) => { setAdding(false); papers.reload(); navigation.navigate("PracticePaper", { id, subjectId: subject }); }} /> : <Button title="Add a paper" onPress={() => setAdding(true)} />}
              <LoadState loading={papers.loading && !papers.data} error={papers.error} onRetry={papers.reload}>
                {papers.data?.items.length === 0 && !adding && <Empty>No papers for this subject yet.</Empty>}
                {papers.data?.items.map((p) => (
                  <Card key={p.id}>
                    <Text style={styles.body}>{p.title} · {p.exam_year}</Text>
                    <Text style={styles.muted}>{p.confirmed} of {p.questions} questions confirmed</Text>
                    <Button title={`Review ${p.title}`} variant="secondary" onPress={() => navigation.navigate("PracticePaper", { id: p.id, subjectId: subject })} />
                  </Card>
                ))}
              </LoadState>
            </>
          )}
        </>
      )}
      <LinkButton title="‹ Back" onPress={navigation.goBack} />
    </SubScreen>
  );
}

function Promote({ q, onDone }: { q: PyqQuestion; onDone: () => void }) {
  const styles = useStyles();
  const save = useSubmit();
  const [kind, setKind] = useState<QuestionKind>(q.kind);
  const [v, setV] = useState({ model_answer: "", numeric_answer: "", options: ["", "", "", ""], correct: "0" });
  const submit = async () => {
    const opts = v.options.map((b, i) => ({ body: b, is_correct: String(i) === v.correct })).filter((o) => o.body.trim() !== "");
    const r = validate(pyqPromoteInputSchema, {
      kind, difficulty: 2, model_answer: kind === "mcq" || kind === "numerical" ? "" : v.model_answer, explanation: "",
      numeric_answer: kind === "numerical" ? numOrNull(v.numeric_answer) : null, numeric_tolerance: kind === "numerical" ? 0 : null, options: kind === "mcq" ? opts : [],
    });
    save.setErrors(r.errors ?? {});
    save.setBanner(null);
    if (!r.data) return;
    const input = r.data;
    await save.run(() => promoteQuestion(q.id, input), onDone);
  };
  return (
    <View style={{ gap: spacing.sm }}>
      <Text style={styles.muted}>A paper has no answers, so you write them. It joins your bank as a {q.exam_year} previous-year question.</Text>
      {save.banner && <ErrorBanner message={save.banner} />}
      <OptionList label="Question type" options={QUESTION_KINDS.map((k) => ({ id: k, name: KIND_LABELS[k] }))} value={kind} onChange={(id) => id && setKind(id as QuestionKind)} emptyText="" />
      {kind === "mcq" && (
        <>
          {v.options.map((o, i) => <TextField key={i} label={`Option ${i + 1}${String(i) === v.correct ? " (correct)" : ""}`} value={o} onChangeText={(t) => setV((p) => ({ ...p, options: p.options.map((x, j) => (j === i ? t : x)) }))} maxLength={500} />)}
          <OptionList label="Which option is correct?" options={v.options.map((_, i) => ({ id: String(i), name: `Option ${i + 1}` }))} value={v.correct} onChange={(id) => id && setV((p) => ({ ...p, correct: id }))} emptyText="" />
          {save.errors.options && <Text style={styles.error}>{save.errors.options}</Text>}
        </>
      )}
      {kind === "numerical" && <TextField label="Correct answer" value={v.numeric_answer} onChangeText={(t) => setV((p) => ({ ...p, numeric_answer: t }))} keyboardType="numbers-and-punctuation" error={save.errors.numeric_answer} />}
      {kind !== "mcq" && kind !== "numerical" && <TextField label="Model answer" value={v.model_answer} onChangeText={(t) => setV((p) => ({ ...p, model_answer: t }))} error={save.errors.model_answer} multiline maxLength={4000} />}
      <Button title="Add to bank" onPress={() => void submit()} loading={save.pending} />
    </View>
  );
}

function QuestionRow({ q, nodes, onChanged }: { q: PyqQuestion; nodes: { id: string; name: string }[]; onChanged: () => void }) {
  const styles = useStyles();
  const act = useSubmit();
  const [open, setOpen] = useState<"promote" | "topic" | null>(null);
  const short = q.prompt.slice(0, 30);
  const match = q.node_method === "title_match" ? " (suggested by word match)" : q.node_method === "student" ? " (your choice)" : "";
  const confirmDiscard = () =>
    Alert.alert("Discard this question?", "It is removed from the extracted list.", [
      { text: "Cancel", style: "cancel" },
      { text: "Discard", style: "destructive", onPress: () => void act.run(() => deleteQuestion(q.id), onChanged) },
    ]);
  return (
    <Card>
      <Text style={styles.muted}>{q.label ?? `#${q.position}`} · {q.status === "confirmed" ? "Confirmed" : "To review"}{q.marks !== null ? ` · ${q.marks} marks` : ""} · {KIND_LABELS[q.kind]}{q.kind_method === "heuristic" ? " (guessed)" : ""}{q.question_id ? " · In your bank" : ""}</Text>
      <Text style={styles.body}>{q.prompt}</Text>
      <Text style={styles.muted}>Topic: {q.node_title ?? "not mapped"}{match}</Text>
      {act.banner && <ErrorBanner message={act.banner} />}
      {q.status === "suggested" ? (
        <Button title={`Confirm: ${short}`} onPress={() => void act.run(() => editQuestion(q.id, { status: "confirmed" }), onChanged)} disabled={act.pending} />
      ) : (
        <Button title={`Unconfirm: ${short}`} variant="secondary" onPress={() => void act.run(() => editQuestion(q.id, { status: "suggested" }), onChanged)} disabled={act.pending} />
      )}
      <Button title={open === "topic" ? "Hide topics" : "Change topic"} variant="secondary" onPress={() => setOpen(open === "topic" ? null : "topic")} />
      {open === "topic" && <OptionList label="Topic (tap the chosen one again to clear)" options={nodes} value={q.node_id ?? ""} onChange={(id) => void act.run(() => editQuestion(q.id, { node_id: id }), onChanged)} emptyText="No confirmed topics in your Knowledge Graph for this subject yet." />}
      {q.status === "confirmed" && !q.question_id && <Button title={open === "promote" ? "Hide" : "Add to bank"} variant="secondary" onPress={() => setOpen(open === "promote" ? null : "promote")} />}
      {open === "promote" && <Promote q={q} onDone={() => { setOpen(null); onChanged(); }} />}
      <Button title={`Discard: ${short}`} variant="secondary" onPress={confirmDiscard} disabled={act.pending} />
    </Card>
  );
}

export function PaperScreen({ navigation, route }: NativeStackScreenProps<AppStackParams, "PracticePaper">) {
  const styles = useStyles();
  const { id, subjectId } = route.params;
  const detail = useLoad((signal) => getPaper(id, signal), [id]);
  const graph = useLoad((signal) => getGraph(subjectId, signal), [subjectId]);
  const bulk = useSubmit();
  const nodes = (graph.data?.nodes ?? []).filter((n) => n.status === "confirmed" && ["topic", "subtopic", "concept"].includes(n.kind)).map((n) => ({ id: n.id, name: n.title }));
  const pending = detail.data?.questions.filter((q) => q.status === "suggested").length ?? 0;
  const confirmDelete = () =>
    Alert.alert("Delete this paper?", "Its extracted questions are deleted. Questions already added to your bank stay.", [
      { text: "Cancel", style: "cancel" },
      { text: "Delete", style: "destructive", onPress: () => void bulk.run(() => deletePaper(id), navigation.goBack) },
    ]);
  return (
    <SubScreen title={detail.data?.paper.title ?? "Past paper"} subtitle={detail.data ? `${detail.data.paper.exam_year} · review the questions found` : undefined} onBack={navigation.goBack}>
      <LoadState loading={detail.loading && !detail.data} error={detail.error} onRetry={detail.reload}>
        {detail.data && (
          <>
            {bulk.banner && <ErrorBanner message={bulk.banner} />}
            <Button title="Confirm all to-review" variant="secondary" onPress={() => void bulk.run(() => reviewPaper(id, "confirm"), detail.reload)} disabled={pending === 0 || bulk.pending} />
            <Button title="Discard all to-review" variant="secondary" onPress={() => Alert.alert("Discard all to-review?", `${pending} question${pending === 1 ? "" : "s"} will be removed.`, [{ text: "Cancel", style: "cancel" }, { text: "Discard", style: "destructive", onPress: () => void bulk.run(() => reviewPaper(id, "discard"), detail.reload) }])} disabled={pending === 0 || bulk.pending} />
            <Button title="Re-run topic matching" variant="secondary" onPress={() => void bulk.run(() => remapPaper(id), () => { detail.reload(); graph.reload(); })} disabled={bulk.pending} />
            {nodes.length === 0 && <Text style={styles.muted}>No confirmed topics in your Knowledge Graph for this subject yet, so questions cannot be matched to topics.</Text>}
            {detail.data.questions.map((q) => <QuestionRow key={`${q.id}-${q.status}-${q.node_id}-${q.kind}-${q.question_id}`} q={q} nodes={nodes} onChanged={detail.reload} />)}
            <Button title="Delete paper" variant="secondary" onPress={confirmDelete} disabled={bulk.pending} />
          </>
        )}
      </LoadState>
      <LinkButton title="‹ Back" onPress={navigation.goBack} />
    </SubScreen>
  );
}

const useStyles = makeStyles((colors) => ({
  title: { color: colors.ink, fontWeight: "700", fontSize: 18 },
  strong: { color: colors.ink, fontWeight: "700", fontSize: 15 },
  body: { color: colors.ink, fontSize: 15 },
  muted: { color: colors.inkMuted, fontSize: 13 },
  error: { color: colors.danger, fontSize: 12, fontWeight: "600" },
}));
