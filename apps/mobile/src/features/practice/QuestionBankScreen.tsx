import { DIFFICULTY_LABELS, KIND_LABELS, isSelfGraded, QUESTION_KINDS, SOURCE_LABELS, parseTags, questionInputSchema, validate, type Question, type Subject } from "@campusos/api-contracts";
import type { NativeStackScreenProps } from "@react-navigation/native-stack";
import { useState } from "react";
import { Alert, Text, View } from "react-native";
import { Button, Card, ErrorBanner, LinkButton, OptionList, TextField } from "../../components/ui";
import type { AppStackParams } from "../../navigation/types";
import { makeStyles, spacing } from "../../theme";
import { listSubjects } from "../academics/api";
import { useLoad, useSubmit } from "../academics/hooks";
import { Dot, Empty, LoadState, SubScreen, SubjectPicker } from "../academics/shared";
import { createQuestion, deleteQuestion, getQuestionCollections, listCollections, listQuestions, setBookmark, setCollectionMember } from "./api";

const blank = { subject_id: "", kind: "mcq", prompt: "", difficulty: "2", unit: "", tags: "", explanation: "", options: ["", "", "", ""], correct: "0", model_answer: "", marks: "", estimated_minutes: "", hint1: "", hint2: "", hint3: "", numeric_answer: "", numeric_tolerance: "0", source_kind: "own", source_year: "" };

function AddForm({ subjects, onSaved }: { subjects: Subject[]; onSaved: () => void }) {
  const styles = useStyles();
  const save = useSubmit();
  const [v, setV] = useState({ ...blank, subject_id: subjects[0]?.id ?? "" });
  const set = (k: keyof typeof blank) => (t: string) => setV((p) => ({ ...p, [k]: t }));

  const submit = async () => {
    const opts = v.options.map((b, i) => ({ body: b, is_correct: String(i) === v.correct })).filter((o) => o.body.trim() !== "");
    const num = v.numeric_answer.trim() === "" ? null : Number(v.numeric_answer);
    const r = validate(questionInputSchema, {
      subject_id: v.subject_id, unit: v.unit, kind: v.kind, prompt: v.prompt, difficulty: Number(v.difficulty), tags: parseTags(v.tags), explanation: v.explanation,
      source_kind: v.source_kind, source_year: v.source_kind === "pyq" && v.source_year.trim() ? Number(v.source_year) : null,
      options: v.kind === "mcq" ? opts : [], model_answer: isSelfGraded(v.kind) ? v.model_answer : "",
      marks: v.marks.trim() ? Number(v.marks) : null, estimated_minutes: v.estimated_minutes.trim() ? Number(v.estimated_minutes) : null,
      hints: [v.hint1, v.hint2, v.hint3].map((h) => h.trim()).filter(Boolean),
      numeric_answer: v.kind === "numerical" ? num : null, numeric_tolerance: v.kind === "numerical" ? Number(v.numeric_tolerance || 0) : null,
    });
    save.setErrors(r.errors ?? {});
    save.setBanner(null);
    if (!r.data) return;
    const input = r.data;
    await save.run(() => createQuestion(input), () => {
      setV({ ...blank, subject_id: v.subject_id });
      onSaved();
    });
  };

  return (
    <Card>
      <Text style={styles.title}>Add a question</Text>
      {save.banner && <ErrorBanner message={save.banner} />}
      <SubjectPicker subjects={subjects} value={v.subject_id} onChange={set("subject_id")} error={save.errors.subject_id} />
      <OptionList label="Question type" options={QUESTION_KINDS.map((k) => ({ id: k, name: KIND_LABELS[k] }))} value={v.kind} onChange={(id) => id && set("kind")(id)} emptyText="" />
      <TextField label="Question" value={v.prompt} onChangeText={set("prompt")} error={save.errors.prompt} multiline maxLength={4000} />
      {v.kind === "mcq" && (
        <View style={{ gap: spacing.sm }}>
          {v.options.map((o, i) => (
            <TextField key={i} label={`Option ${i + 1}${String(i) === v.correct ? " (correct)" : ""}`} value={o} onChangeText={(t) => setV((p) => ({ ...p, options: p.options.map((x, j) => (j === i ? t : x)) }))} maxLength={500} />
          ))}
          <OptionList label="Which option is correct?" options={v.options.map((_, i) => ({ id: String(i), name: `Option ${i + 1}` }))} value={v.correct} onChange={(id) => id && set("correct")(id)} emptyText="" />
          {save.errors.options && <Text style={styles.error}>{save.errors.options}</Text>}
        </View>
      )}
      {v.kind === "numerical" && (
        <>
          <TextField label="Correct answer" value={v.numeric_answer} onChangeText={set("numeric_answer")} keyboardType="numbers-and-punctuation" error={save.errors.numeric_answer} />
          <TextField label="Accepted error (±)" value={v.numeric_tolerance} onChangeText={set("numeric_tolerance")} keyboardType="numbers-and-punctuation" error={save.errors.numeric_tolerance} hint="0 means the number must match exactly." />
        </>
      )}
      {isSelfGraded(v.kind) && <TextField label="Model answer" value={v.model_answer} onChangeText={set("model_answer")} error={save.errors.model_answer} multiline maxLength={4000} />}
      <TextField label="Marks (optional)" value={v.marks} onChangeText={set("marks")} keyboardType="number-pad" error={save.errors.marks} />
      <TextField label="Estimated minutes (optional)" value={v.estimated_minutes} onChangeText={set("estimated_minutes")} keyboardType="number-pad" error={save.errors.estimated_minutes} />
      <TextField label="Hint 1 (optional)" value={v.hint1} onChangeText={set("hint1")} maxLength={500} error={save.errors.hints} />
      <TextField label="Hint 2 (optional)" value={v.hint2} onChangeText={set("hint2")} maxLength={500} />
      <TextField label="Hint 3 (optional)" value={v.hint3} onChangeText={set("hint3")} maxLength={500} />
      <TextField label="Explanation (optional)" value={v.explanation} onChangeText={set("explanation")} multiline maxLength={4000} />
      <OptionList label="Difficulty" options={[1, 2, 3].map((d) => ({ id: String(d), name: DIFFICULTY_LABELS[d] ?? "" }))} value={v.difficulty} onChange={(id) => id && set("difficulty")(id)} emptyText="" />
      <TextField label="Unit or chapter (optional)" value={v.unit} onChangeText={set("unit")} maxLength={120} />
      <TextField label="Tags (comma separated)" value={v.tags} onChangeText={set("tags")} error={save.errors.tags} />
      <OptionList label="Where is it from?" options={[{ id: "own", name: "My own" }, { id: "pyq", name: "Previous year" }, { id: "textbook", name: "Textbook" }, { id: "other", name: "Other" }]} value={v.source_kind} onChange={(id) => id && set("source_kind")(id)} emptyText="" />
      {v.source_kind === "pyq" && <TextField label="Exam year" value={v.source_year} onChangeText={set("source_year")} keyboardType="number-pad" error={save.errors.source_year} maxLength={4} />}
      <Button title="Add question" onPress={() => void submit()} loading={save.pending} />
    </Card>
  );
}

function CollectionPicker({ q }: { q: Question }) {
  const styles = useStyles();
  const all = useLoad(listCollections);
  const mine = useLoad((signal) => getQuestionCollections(q.id, signal), [q.id]);
  const act = useSubmit();
  if (all.loading || mine.loading) return <Text style={styles.muted}>Loading…</Text>;
  if (!all.data || !mine.data) return <Text style={styles.error}>Could not load collections.</Text>;
  if (all.data.items.length === 0) return <Text style={styles.muted}>Create a collection first (PracticeLab › Collections).</Text>;
  const set = new Set(mine.data.collection_ids);
  return (
    <>
      {act.banner && <ErrorBanner message={act.banner} />}
      {all.data.items.map((c) => (
        <LinkButton key={c.id} title={`${set.has(c.id) ? "☑" : "☐"} ${c.name}`} onPress={() => void act.run(() => setCollectionMember(c.id, q.id, !set.has(c.id)), mine.reload)} />
      ))}
    </>
  );
}

function Row({ q, onChanged }: { q: Question; onChanged: () => void }) {
  const styles = useStyles();
  const act = useSubmit();
  const [picking, setPicking] = useState(false);
  const confirmDelete = () =>
    Alert.alert("Delete question?", "This also deletes its attempt history and cannot be undone.", [
      { text: "Cancel", style: "cancel" },
      { text: "Delete", style: "destructive", onPress: () => void act.run(() => deleteQuestion(q.id), onChanged) },
    ]);
  const meta = [KIND_LABELS[q.kind], DIFFICULTY_LABELS[q.difficulty], q.source_kind === "own" ? null : `${SOURCE_LABELS[q.source_kind]}${q.source_year ? ` ${q.source_year}` : ""}`, q.unit].filter(Boolean).join(" · ");
  return (
    <Card>
      <View style={styles.subject}><Dot colour={q.subject_colour} /><Text style={styles.muted}>{q.subject_name}</Text></View>
      <Text style={styles.body}>{q.prompt}</Text>
      <Text style={styles.muted}>{meta}</Text>
      <Text style={styles.muted}>{q.attempts === 0 ? "Not attempted yet" : `Attempted ${q.attempts}×, ${q.correct} correct`}</Text>
      {act.banner && <ErrorBanner message={act.banner} />}
      <Button title={q.bookmarked ? "★ Bookmarked (tap to remove)" : "☆ Bookmark"} variant="secondary" onPress={() => void act.run(() => setBookmark(q.id, !q.bookmarked), onChanged)} disabled={act.pending} />
      <Button title={picking ? "Hide collections" : "Collections"} variant="secondary" onPress={() => setPicking((p) => !p)} />
      {picking && <CollectionPicker q={q} />}
      <Button title={`Delete: ${q.prompt.slice(0, 30)}`} variant="secondary" onPress={confirmDelete} disabled={act.pending} />
    </Card>
  );
}

export function QuestionBankScreen({ navigation }: NativeStackScreenProps<AppStackParams, "PracticeBank">) {
  const styles = useStyles();
  const subjects = useLoad(listSubjects);
  const qs = useLoad(listQuestions);
  return (
    <SubScreen title="Question bank" subtitle="Questions you have added. Nothing here is supplied or verified by CampusOS." onBack={navigation.goBack}>
      <LoadState loading={subjects.loading && !subjects.data} error={subjects.error} onRetry={subjects.reload}>
        {subjects.data?.length === 0 ? <Empty>Add a subject under Academics first.</Empty> : subjects.data && <AddForm subjects={subjects.data} onSaved={qs.reload} />}
      </LoadState>
      <LoadState loading={qs.loading && !qs.data} error={qs.error} onRetry={qs.reload}>
        <Text style={styles.title}>{qs.data ? `${qs.data.total} question${qs.data.total === 1 ? "" : "s"}` : ""}</Text>
        {qs.data?.items.length === 0 && <Empty>No questions yet.</Empty>}
        {qs.data?.items.map((q) => <Row key={q.id} q={q} onChanged={qs.reload} />)}
      </LoadState>
      <LinkButton title="‹ Back" onPress={navigation.goBack} />
    </SubScreen>
  );
}

const useStyles = makeStyles((colors) => ({
  title: { color: colors.ink, fontWeight: "700", fontSize: 18 },
  body: { color: colors.ink, fontSize: 15 },
  muted: { color: colors.inkMuted, fontSize: 13 },
  error: { color: colors.danger, fontSize: 12, fontWeight: "600" },
  subject: { flexDirection: "row", alignItems: "center", gap: spacing.sm },
}));
