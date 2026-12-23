import { DOC_TYPE_LABELS } from "@campusos/api-contracts";
import type { NativeStackScreenProps } from "@react-navigation/native-stack";
import { Text } from "react-native";
import { Card, LinkButton } from "../../components/ui";
import type { AppStackParams } from "../../navigation/types";
import { makeStyles } from "../../theme";
import { useLoad } from "../academics/hooks";
import { Empty, LoadState, SubScreen } from "../academics/shared";
import { listDocs } from "./api";

export const STATUS_LABEL: Record<string, string> = { not_analysed: "Not analysed", needs_review: "Needs your review", ready: "Reviewed" };

export function DocsScreen({ navigation }: NativeStackScreenProps<AppStackParams, "Docs">) {
  const styles = useStyles();
  const load = useLoad(listDocs);
  return (
    <SubScreen title="Document review" subtitle="Check what CampusOS found in your uploaded documents. Nothing is used elsewhere until you confirm it." onBack={navigation.goBack}>
      <LoadState loading={load.loading && !load.data} error={load.error} onRetry={load.reload}>
        {load.data && load.data.items.length === 0 && <Empty>No documents yet. Upload notes or a syllabus in the AI Study Assistant first.</Empty>}
        {load.data?.items.map((s) => (
          <Card key={s.document_id}>
            <Text style={styles.strong}>{s.title}</Text>
            <Text style={styles.muted}>
              {STATUS_LABEL[s.status]}
              {s.doc_type ? ` · ${DOC_TYPE_LABELS[s.doc_type as keyof typeof DOC_TYPE_LABELS] ?? s.doc_type}` : ""}
              {s.pending_items > 0 ? ` · ${s.pending_items} to review` : ""}
            </Text>
            <LinkButton title="Open" onPress={() => navigation.navigate("DocReview", { id: s.document_id })} />
          </Card>
        ))}
      </LoadState>
    </SubScreen>
  );
}

const useStyles = makeStyles((colors) => ({
  strong: { color: colors.ink, fontWeight: "700", fontSize: 15 },
  muted: { color: colors.inkMuted, fontSize: 13 },
}));
