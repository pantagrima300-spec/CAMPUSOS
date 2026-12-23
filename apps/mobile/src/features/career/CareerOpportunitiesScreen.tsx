import { OPP_KINDS, OPP_KIND_LABELS, OPP_STATUSES, OPP_STATUS_LABELS, daysLeftText, opportunityInputSchema, type Opportunity } from "@campusos/api-contracts";
import type { NativeStackScreenProps } from "@react-navigation/native-stack";
import { useState } from "react";
import { Text, View } from "react-native";
import { Button, Card, ErrorBanner, OptionList, TextField } from "../../components/ui";
import type { AppStackParams } from "../../navigation/types";
import { makeStyles } from "../../theme";
import { useLoad, useSubmit } from "../academics/hooks";
import { Empty, LoadState, SubScreen } from "../academics/shared";
import { createOpp, deleteOpp, listOpps, setOppStatus } from "./api";

const statusOptions = OPP_STATUSES.map((s) => ({ id: s, name: OPP_STATUS_LABELS[s] }));

function AddForm({ onDone }: { onDone: () => void }) {
  const [v, setV] = useState({ kind: "internship", title: "", organisation: "", source_label: "", url: "" });
  const sub = useSubmit();
  return (
    <Card>
      {sub.banner && <ErrorBanner message={sub.banner} />}
      <OptionList label="Type" options={OPP_KINDS.map((k) => ({ id: k, name: OPP_KIND_LABELS[k] }))} value={v.kind} onChange={(kind) => kind && setV({ ...v, kind })} emptyText="" />
      <TextField label="Title" value={v.title} onChangeText={(title) => setV({ ...v, title })} error={sub.errors.title} />
      <TextField label="Organisation" value={v.organisation} onChangeText={(organisation) => setV({ ...v, organisation })} error={sub.errors.organisation} />
      <TextField label="Where did you find this?" hint="For example: placement cell notice. CampusOS does not verify listings." value={v.source_label} onChangeText={(source_label) => setV({ ...v, source_label })} error={sub.errors.source_label} />
      <TextField label="Link (optional)" value={v.url} autoCapitalize="none" onChangeText={(url) => setV({ ...v, url })} error={sub.errors.url} />
      <Button title="Add opportunity" loading={sub.pending} onPress={() => {
        const r = opportunityInputSchema.safeParse({ ...v, location: "", deadline: null, status: "saved", notes: "" });
        if (!r.success) { sub.setErrors(Object.fromEntries(r.error.issues.map((i) => [String(i.path[0]), i.message]))); return; }
        void sub.run(() => createOpp(r.data), onDone);
      }} />
      <Button title="Cancel" variant="secondary" onPress={onDone} />
    </Card>
  );
}

function Row({ o, reload }: { o: Opportunity; reload: () => void }) {
  const styles = useStyles();
  const sub = useSubmit();
  const [confirm, setConfirm] = useState(false);
  const days = o.deadline ? Math.ceil((new Date(o.deadline).getTime() - Date.now()) / 86400000) : null;
  return (
    <Card>
      <Text style={styles.bold}>{o.title}</Text>
      <Text style={styles.muted}>{OPP_KIND_LABELS[o.kind]}{o.organisation ? ` · ${o.organisation}` : ""} · from {o.source_label}{days !== null ? ` · deadline ${daysLeftText(days)}` : ""}</Text>
      {sub.banner && <ErrorBanner message={sub.banner} />}
      <OptionList label={`Status of ${o.title}`} options={statusOptions} value={o.status} onChange={(s) => s && s !== o.status && void sub.run(() => setOppStatus(o.id, s, ""), reload)} emptyText="" />
      {confirm ? (
        <View style={styles.row}>
          <Button title={`Confirm delete ${o.title}`} onPress={() => void sub.run(() => deleteOpp(o.id), reload)} />
          <Button title="Keep" variant="secondary" onPress={() => setConfirm(false)} />
        </View>
      ) : <Button title={`Delete ${o.title}`} variant="secondary" onPress={() => setConfirm(true)} />}
    </Card>
  );
}

export function CareerOpportunitiesScreen({ navigation }: NativeStackScreenProps<AppStackParams, "CareerOpportunities">) {
  const q = useLoad(listOpps);
  const [adding, setAdding] = useState(false);
  return (
    <SubScreen title="Opportunities" subtitle="You add each one and say where you found it. CampusOS does not verify postings or deadlines. Deadlines, interview dates and notes are on the website." onBack={navigation.goBack}>
      {adding ? <AddForm onDone={() => { setAdding(false); q.reload(); }} /> : <Button title="Add opportunity" onPress={() => setAdding(true)} />}
      <LoadState loading={q.loading && !q.data} error={q.error} onRetry={q.reload}>
        {q.data?.length === 0 && <Empty>Nothing tracked yet.</Empty>}
        {q.data?.map((o) => <Row key={o.id} o={o} reload={q.reload} />)}
      </LoadState>
    </SubScreen>
  );
}

const useStyles = makeStyles((colors) => ({
  bold: { color: colors.ink, fontWeight: "700", fontSize: 15 },
  muted: { color: colors.inkMuted, fontSize: 13 },
  row: { gap: 8 },
}));
