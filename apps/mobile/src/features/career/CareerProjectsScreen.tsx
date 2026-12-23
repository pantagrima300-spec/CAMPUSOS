import { PROJECT_STATUSES, PROJECT_STATUS_LABELS, projectInputSchema, splitList, type Project } from "@campusos/api-contracts";
import type { NativeStackScreenProps } from "@react-navigation/native-stack";
import { useState } from "react";
import { Text, View } from "react-native";
import { Button, Card, ErrorBanner, OptionList, TextField } from "../../components/ui";
import type { AppStackParams } from "../../navigation/types";
import { makeStyles } from "../../theme";
import { useLoad, useSubmit } from "../academics/hooks";
import { Empty, LoadState, SubScreen } from "../academics/shared";
import { createProject, deleteProject, listProjects } from "./api";

function AddForm({ onDone }: { onDone: () => void }) {
  const [v, setV] = useState({ title: "", summary: "", tech: "", repo_url: "", status: "idea", highlights: "" });
  const sub = useSubmit();
  return (
    <Card>
      {sub.banner && <ErrorBanner message={sub.banner} />}
      <TextField label="Project title" value={v.title} onChangeText={(title) => setV({ ...v, title })} error={sub.errors.title} />
      <TextField label="Summary" multiline value={v.summary} onChangeText={(summary) => setV({ ...v, summary })} error={sub.errors.summary} />
      <TextField label="Technologies (comma separated)" value={v.tech} onChangeText={(tech) => setV({ ...v, tech })} error={sub.errors.tech} />
      <TextField label="Highlights (comma separated, at most 5)" value={v.highlights} onChangeText={(highlights) => setV({ ...v, highlights })} error={sub.errors.highlights} />
      <TextField label="Repository link" value={v.repo_url} autoCapitalize="none" onChangeText={(repo_url) => setV({ ...v, repo_url })} error={sub.errors.repo_url} />
      <OptionList label="Status" options={PROJECT_STATUSES.map((s) => ({ id: s, name: PROJECT_STATUS_LABELS[s] }))} value={v.status} onChange={(status) => status && setV({ ...v, status })} emptyText="" />
      <Button title="Add project" loading={sub.pending} onPress={() => {
        const r = projectInputSchema.safeParse({ title: v.title, summary: v.summary, role: "", tech: splitList(v.tech), repo_url: v.repo_url, demo_url: "", status: v.status, highlights: splitList(v.highlights), featured: false, started_on: "" });
        if (!r.success) { sub.setErrors(Object.fromEntries(r.error.issues.map((i) => [String(i.path[0]), i.message]))); return; }
        void sub.run(() => createProject(r.data), onDone);
      }} />
      <Button title="Cancel" variant="secondary" onPress={onDone} />
    </Card>
  );
}

function Row({ p, reload }: { p: Project; reload: () => void }) {
  const styles = useStyles();
  const sub = useSubmit();
  const [confirm, setConfirm] = useState(false);
  return (
    <Card>
      <Text style={styles.bold}>{p.title}{p.featured ? " (featured)" : ""}</Text>
      <Text style={styles.muted}>{PROJECT_STATUS_LABELS[p.status]}{p.tech.length ? ` · ${p.tech.join(", ")}` : ""}</Text>
      {p.summary ? <Text style={styles.body}>{p.summary}</Text> : null}
      {p.gaps.length > 0 && (
        <View>
          <Text style={styles.bold}>Ways to strengthen</Text>
          {p.gaps.map((g) => <Text key={g} style={styles.muted}>• {g}</Text>)}
        </View>
      )}
      {sub.banner && <ErrorBanner message={sub.banner} />}
      {confirm ? (
        <View style={styles.row}>
          <Button title={`Confirm delete ${p.title}`} onPress={() => void sub.run(() => deleteProject(p.id), reload)} />
          <Button title="Keep" variant="secondary" onPress={() => setConfirm(false)} />
        </View>
      ) : <Button title={`Delete ${p.title}`} variant="secondary" onPress={() => setConfirm(true)} />}
    </Card>
  );
}

export function CareerProjectsScreen({ navigation }: NativeStackScreenProps<AppStackParams, "CareerProjects">) {
  const q = useLoad(listProjects);
  const [adding, setAdding] = useState(false);
  return (
    <SubScreen title="Projects" subtitle="Your portfolio. The strengthen list is a simple checklist, not a quality score. Editing a project is on the website." onBack={navigation.goBack}>
      {adding ? <AddForm onDone={() => { setAdding(false); q.reload(); }} /> : <Button title="Add project" onPress={() => setAdding(true)} />}
      <LoadState loading={q.loading && !q.data} error={q.error} onRetry={q.reload}>
        {q.data?.length === 0 && <Empty>No projects yet.</Empty>}
        {q.data?.map((p) => <Row key={p.id} p={p} reload={q.reload} />)}
      </LoadState>
    </SubScreen>
  );
}

const useStyles = makeStyles((colors) => ({
  bold: { color: colors.ink, fontWeight: "700", fontSize: 15 },
  body: { color: colors.ink, fontSize: 14 },
  muted: { color: colors.inkMuted, fontSize: 13 },
  row: { gap: 8 },
}));
