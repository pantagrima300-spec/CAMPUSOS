import { DOC_TYPES, DOC_TYPE_LABELS, PAGE_FLAG_LABELS, pendingCount, type DocDetail, type DocItem } from "@campusos/api-contracts";
import type { NativeStackScreenProps } from "@react-navigation/native-stack";
import { useState } from "react";
import { Text, View } from "react-native";
import { Button, Card, ErrorBanner, LinkButton, OptionList, TextField } from "../../components/ui";
import type { AppStackParams } from "../../navigation/types";
import { makeStyles, spacing } from "../../theme";
import { useLoad, useSubmit } from "../academics/hooks";
import { Empty, LoadState, SubScreen } from "../academics/shared";
import { analyseDoc, getDoc, markReviewed, patchItem, setDocType } from "./api";
import { STATUS_LABEL } from "./DocsScreen";

const pct = (v: number) => `${Math.round(v * 100)}%`;

function Row({ item, onChange }: { item: DocItem; onChange: (id: string, body: { status: "confirmed" | "rejected" | "suggested" } | { value: string }) => void }) {
  const styles = useStyles();
  const [editing, setEditing] = useState(false);
  const [draft, setDraft] = useState(item.value);
  const decided = item.status !== "suggested";
  return (
    <View style={styles.row}>
      <Text style={[styles.strong, item.status === "rejected" && styles.struck]}>{item.level === "subtopic" ? "↳ " : ""}{item.value}{item.label ? ` (${item.label.replace("_", " ")})` : ""}</Text>
      <Text style={styles.muted}>
        {item.page_number ? `page ${item.page_number} · ` : ""}{item.method} · clarity {pct(item.confidence)} · {item.status}
        {item.original_value ? ` (was “${item.original_value}”)` : ""}
      </Text>
      {editing ? (
        <View style={{ gap: spacing.xs }}>
          <TextField label="Corrected value" value={draft} maxLength={300} onChangeText={setDraft} />
          <Button title="Save" onPress={() => { onChange(item.id, { value: draft }); setEditing(false); }} />
          <LinkButton title="Cancel" onPress={() => setEditing(false)} />
        </View>
      ) : (
        <View style={styles.actions}>
          {!decided && <LinkButton title={`Confirm ${item.value}`} onPress={() => onChange(item.id, { status: "confirmed" })} />}
          {!decided && <LinkButton title={`Reject ${item.value}`} onPress={() => onChange(item.id, { status: "rejected" })} />}
          <LinkButton title={`Correct ${item.value}`} onPress={() => { setDraft(item.value); setEditing(true); }} />
          {decided && <LinkButton title={`Undo ${item.value}`} onPress={() => onChange(item.id, { status: "suggested" })} />}
        </View>
      )}
    </View>
  );
}

export function DocReviewScreen({ navigation, route }: NativeStackScreenProps<AppStackParams, "DocReview">) {
  const styles = useStyles();
  const { id } = route.params;
  const load = useLoad((s) => getDoc(id, s), [id]);
  const act = useSubmit();
  const d: DocDetail | null = load.data;
  const run = (fn: () => Promise<unknown>) => void act.run(fn, load.reload);
  const group = (k: DocItem["kind"]) => d?.items.filter((i) => i.kind === k) ?? [];
  const onItem = (iid: string, body: { status: "confirmed" | "rejected" | "suggested" } | { value: string }) => run(() => patchItem(iid, body));

  return (
    <SubScreen title={d?.title ?? "Document"} subtitle="Suggestions come from simple visible rules. Nothing is verified." onBack={navigation.goBack}>
      <LoadState loading={load.loading && !d} error={load.error} onRetry={load.reload}>
        {d && (
          <>
            {act.banner && <ErrorBanner message={act.banner} />}
            <Card>
              <Text style={styles.body}>{d.filename} · {d.page_count} page{d.page_count === 1 ? "" : "s"} · {STATUS_LABEL[d.status]}</Text>
              <Text style={styles.muted}>{d.statement}</Text>
              <Button title={d.analysed ? "Analyse again" : "Analyse this document"} onPress={() => run(() => analyseDoc(id))} loading={act.pending} />
            </Card>
            {!d.analysed ? (
              <Empty>This document has not been analysed yet.</Empty>
            ) : (
              <>
                <Card>
                  <Text accessibilityRole="header" style={styles.title}>What kind of document is it?</Text>
                  <Text style={styles.body}>
                    {DOC_TYPE_LABELS[d.doc_type as keyof typeof DOC_TYPE_LABELS] ?? d.doc_type} — {d.doc_type_method === "student" ? "set by you" : `guessed by rules, evidence strength ${pct(d.doc_type_confidence)}`}
                  </Text>
                  {d.doc_type_evidence.length > 0 && <Text style={styles.muted}>Matched: {d.doc_type_evidence.map((e) => `“${e.term}” ×${e.count}`).join(", ")}</Text>}
                  <OptionList label="Change the type" options={DOC_TYPES.map((t) => ({ id: t, name: DOC_TYPE_LABELS[t] }))} value={d.doc_type} onChange={(t) => t && t !== d.doc_type && run(() => setDocType(id, t))} emptyText="" />
                </Card>
                <Card>
                  <Text accessibilityRole="header" style={styles.title}>How readable is the text?</Text>
                  <Text style={styles.body}>Overall {pct(d.text_confidence)}. This measures whether the text looks like readable words, not whether it is correct.</Text>
                  {d.pages.map((p) => (
                    <Text key={p.page_number} style={styles.body}>
                      Page {p.page_number}: {pct(p.confidence)} ({p.chars} characters){p.flags.length ? ` — ${p.flags.map((f) => PAGE_FLAG_LABELS[f] ?? f).join("; ")}` : ""}
                    </Text>
                  ))}
                </Card>
                {(["metadata", "syllabus_item", "heading"] as const).map((k) => {
                  const rows = group(k);
                  if (rows.length === 0) return null;
                  return (
                    <Card key={k}>
                      <Text accessibilityRole="header" style={styles.title}>{{ metadata: "Details found", syllabus_item: "Suggested topic outline", heading: "Headings found" }[k]}</Text>
                      {k === "metadata" && <Text style={styles.muted}>Text patterns only; not checked against any record.</Text>}
                      {rows.map((i) => <Row key={i.id} item={i} onChange={onItem} />)}
                    </Card>
                  );
                })}
                <Text style={styles.muted}>{pendingCount(d.items)} item{pendingCount(d.items) === 1 ? "" : "s"} still waiting for a decision. Adding confirmed topics to the Knowledge Graph is available on the web app.</Text>
                <Button title="Mark as reviewed" variant="secondary" onPress={() => run(() => markReviewed(id))} loading={act.pending} />
              </>
            )}
          </>
        )}
      </LoadState>
    </SubScreen>
  );
}

const useStyles = makeStyles((colors) => ({
  title: { color: colors.ink, fontWeight: "700", fontSize: 17 },
  body: { color: colors.ink, fontSize: 14, lineHeight: 20 },
  strong: { color: colors.ink, fontWeight: "700", fontSize: 15 },
  struck: { textDecorationLine: "line-through", color: colors.inkMuted },
  muted: { color: colors.inkMuted, fontSize: 13, lineHeight: 18 },
  row: { gap: 4, paddingVertical: spacing.xs },
  actions: { flexDirection: "row", flexWrap: "wrap", gap: spacing.md },
}));
