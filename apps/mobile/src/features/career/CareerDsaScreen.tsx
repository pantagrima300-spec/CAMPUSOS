import { DSA_DIFFICULTY_LABELS, DSA_STATUSES, DSA_STATUS_LABELS, DSA_TOPICS, DSA_TOPIC_LABELS, dsaInputSchema, topicLabel, type DsaItem } from "@campusos/api-contracts";
import type { NativeStackScreenProps } from "@react-navigation/native-stack";
import { useState } from "react";
import { Text, View } from "react-native";
import { Button, Card, ErrorBanner, OptionList, TextField } from "../../components/ui";
import type { AppStackParams } from "../../navigation/types";
import { makeStyles } from "../../theme";
import { useLoad, useSubmit } from "../academics/hooks";
import { Empty, LoadState, SubScreen } from "../academics/shared";
import { createDsa, deleteDsa, listDsa, updateDsa } from "./api";

const topicOptions = DSA_TOPICS.map((t) => ({ id: t, name: DSA_TOPIC_LABELS[t] }));
const statusOptions = DSA_STATUSES.map((s) => ({ id: s, name: DSA_STATUS_LABELS[s] }));

function AddForm({ onDone }: { onDone: () => void }) {
  const [v, setV] = useState({ title: "", topic: "arrays", difficulty: 2, url: "", status: "todo" });
  const sub = useSubmit();
  return (
    <Card>
      {sub.banner && <ErrorBanner message={sub.banner} />}
      <TextField label="Problem title" value={v.title} onChangeText={(title) => setV({ ...v, title })} error={sub.errors.title} />
      <OptionList label="Topic" options={topicOptions} value={v.topic} onChange={(topic) => topic && setV({ ...v, topic })} emptyText="" />
      <OptionList label="Difficulty" options={[1, 2, 3].map((d) => ({ id: String(d), name: DSA_DIFFICULTY_LABELS[d] ?? "" }))} value={String(v.difficulty)} onChange={(d) => d && setV({ ...v, difficulty: Number(d) })} emptyText="" />
      <OptionList label="Status" options={statusOptions} value={v.status} onChange={(status) => status && setV({ ...v, status })} emptyText="" />
      <TextField label="Link (optional)" value={v.url} autoCapitalize="none" onChangeText={(url) => setV({ ...v, url })} error={sub.errors.url} />
      <Button title="Add problem" loading={sub.pending} onPress={() => {
        const r = dsaInputSchema.safeParse({ ...v, platform: "", notes: "" });
        if (!r.success) { sub.setErrors(Object.fromEntries(r.error.issues.map((i) => [String(i.path[0]), i.message]))); return; }
        void sub.run(() => createDsa(r.data), onDone);
      }} />
      <Button title="Cancel" variant="secondary" onPress={onDone} />
    </Card>
  );
}

function Row({ d, reload }: { d: DsaItem; reload: () => void }) {
  const styles = useStyles();
  const sub = useSubmit();
  const [confirm, setConfirm] = useState(false);
  const nextStatus = (s: string) => void sub.run(() => updateDsa(d.id, { title: d.title, topic: d.topic, difficulty: d.difficulty, platform: d.platform ?? "", url: d.url ?? "", status: s as DsaItem["status"], notes: d.notes ?? "" }), reload);
  return (
    <Card>
      <Text style={styles.bold}>{d.title}</Text>
      <Text style={styles.muted}>{topicLabel(d.topic)} · {DSA_DIFFICULTY_LABELS[d.difficulty]}</Text>
      {sub.banner && <ErrorBanner message={sub.banner} />}
      <OptionList label={`Status of ${d.title}`} options={statusOptions} value={d.status} onChange={(s) => s && s !== d.status && nextStatus(s)} emptyText="" />
      {confirm ? (
        <View style={styles.row}>
          <Button title={`Confirm delete ${d.title}`} onPress={() => void sub.run(() => deleteDsa(d.id), reload)} />
          <Button title="Keep" variant="secondary" onPress={() => setConfirm(false)} />
        </View>
      ) : <Button title={`Delete ${d.title}`} variant="secondary" onPress={() => setConfirm(true)} />}
    </Card>
  );
}

export function CareerDsaScreen({ navigation }: NativeStackScreenProps<AppStackParams, "CareerDsa">) {
  const styles = useStyles();
  const q = useLoad(listDsa);
  const [adding, setAdding] = useState(false);
  return (
    <SubScreen title="DSA practice log" subtitle="Your own log. Solved means solved by your own report; it is not linked to the Coding Arena. Editing details is on the website." onBack={navigation.goBack}>
      {adding ? <AddForm onDone={() => { setAdding(false); q.reload(); }} /> : <Button title="Add problem" onPress={() => setAdding(true)} />}
      <LoadState loading={q.loading && !q.data} error={q.error} onRetry={q.reload}>
        {q.data?.length === 0 && <Empty>No problems logged yet.</Empty>}
        {q.data?.map((d) => <Row key={d.id} d={d} reload={q.reload} />)}
      </LoadState>
      <Text style={styles.muted}>Statuses update straight away.</Text>
    </SubScreen>
  );
}

const useStyles = makeStyles((colors) => ({
  bold: { color: colors.ink, fontWeight: "700", fontSize: 15 },
  muted: { color: colors.inkMuted, fontSize: 13 },
  row: { gap: 8 },
}));
