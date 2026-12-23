import { LANGUAGE_LABELS, summariseSubmission, type Submission } from "@campusos/api-contracts";
import type { NativeStackScreenProps } from "@react-navigation/native-stack";
import { useState } from "react";
import { Alert, Text } from "react-native";
import { Button, Card, ErrorBanner, LinkButton } from "../../components/ui";
import type { AppStackParams } from "../../navigation/types";
import { makeStyles } from "../../theme";
import { useLoad, useSubmit } from "../academics/hooks";
import { Empty, LoadState, SubScreen, formatWhen } from "../academics/shared";
import { deleteSubmission, getSubmission, listSubmissions } from "./api";
import { ResultView } from "./ResultView";

function Row({ s, onChanged }: { s: Submission; onChanged: () => void }) {
  const styles = useStyles();
  const act = useSubmit();
  const [full, setFull] = useState<Submission | null>(null);
  const title = s.kind === "run" ? "Trial run" : (s.problem_title ?? "Deleted problem");
  const toggle = () => (full ? setFull(null) : void act.run(async () => setFull(await getSubmission(s.id))));
  const confirmDelete = () =>
    Alert.alert("Delete submission?", "This cannot be undone.", [
      { text: "Cancel", style: "cancel" },
      { text: "Delete", style: "destructive", onPress: () => void act.run(() => deleteSubmission(s.id), onChanged) },
    ]);
  return (
    <Card>
      <Text style={styles.title}>{title}</Text>
      <Text style={styles.muted}>{LANGUAGE_LABELS[s.language]} · {summariseSubmission(s)} · {formatWhen(s.created_at)}</Text>
      {act.banner && <ErrorBanner message={act.banner} />}
      <Button title={`${full ? "Hide" : "Show"} details: ${title}`} variant="secondary" onPress={toggle} disabled={act.pending} />
      {full && (
        <>
          <Text style={styles.mono} selectable>{full.source}</Text>
          <ResultView s={full} />
        </>
      )}
      <Button title={`Delete submission: ${title}`} variant="secondary" onPress={confirmDelete} disabled={act.pending || s.status !== "done"} />
    </Card>
  );
}

export function CodingHistoryScreen({ navigation }: NativeStackScreenProps<AppStackParams, "CodingHistory">) {
  const list = useLoad(listSubmissions);
  return (
    <SubScreen title="Submissions" subtitle="Your most recent runs and submissions." onBack={navigation.goBack}>
      <LoadState loading={list.loading && !list.data} error={list.error} onRetry={list.reload}>
        {list.data?.items.length === 0 && <Empty>Nothing submitted yet.</Empty>}
        {list.data?.items.map((s) => <Row key={s.id} s={s} onChanged={list.reload} />)}
      </LoadState>
      <LinkButton title="‹ Back" onPress={navigation.goBack} />
    </SubScreen>
  );
}

const useStyles = makeStyles((colors) => ({
  title: { color: colors.ink, fontWeight: "700", fontSize: 16 },
  muted: { color: colors.inkMuted, fontSize: 13 },
  mono: { color: colors.ink, fontFamily: "monospace", fontSize: 12 },
}));
