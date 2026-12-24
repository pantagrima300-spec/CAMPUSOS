import { validateUpload, type Chunk, type Source, type StudyDocument } from "@campusos/api-contracts";
import type { NativeStackScreenProps } from "@react-navigation/native-stack";
import * as DocumentPicker from "expo-document-picker";
import { useState } from "react";
import { Alert, Text, View } from "react-native";
import { Button, Card, ErrorBanner, LinkButton, TextField } from "../../components/ui";
import type { AppStackParams } from "../../navigation/types";
import { makeStyles, spacing } from "../../theme";
import { ApiRequestError } from "../../lib/http";
import { useLoad, useSubmit } from "../academics/hooks";
import { Empty, LoadState, SubScreen } from "../academics/shared";
import { SourceList } from "./SourceList";
import {
  deleteConversation,
  deleteDocument,
  documentChunks,
  getStatus,
  listConversations,
  listDocuments,
  reprocessDocument,
  searchDocuments,
  setConsent,
  uploadDocument,
  type PickedFile,
} from "./api";

const msg = (e: unknown) => (e instanceof ApiRequestError ? e.message : "Something went wrong. Please try again.");

type OcrInfo = { available: boolean; maxPages: number; pagesLeft: number };

function DocumentCard({ doc, selected, onToggle, onChanged, ocr }: { doc: StudyDocument; selected: boolean; onToggle: () => void; onChanged: () => void; ocr: OcrInfo | null }) {
  const styles = useStyles();
  const [chunks, setChunks] = useState<Chunk[] | null>(null);
  const [showing, setShowing] = useState(false);
  const [note, setNote] = useState<string | null>(null);
  const act = useSubmit();

  const toggleExcerpts = async () => {
    if (showing) return setShowing(false);
    setShowing(true);
    if (!chunks) {
      try {
        setChunks((await documentChunks(doc.id)).items);
      } catch (e) {
        setNote(msg(e));
      }
    }
  };
  const confirmOcr = () =>
    Alert.alert(
      "Send this file to an external AI service?",
      `To read a scan, the whole file (${doc.page_count} pages) is sent to the AI provider chosen by this server's operator. Up to ${ocr?.maxPages ?? 0} pages at a time; ${ocr?.pagesLeft ?? 0} pages left today. The result can contain mistakes and is not checked.`,
      [
        { text: "Cancel", style: "cancel" },
        {
          text: "Send and read",
          onPress: () =>
            void act.run(async () => {
              const r = await reprocessDocument(doc.id, { method: "ocr", confirmExternal: true });
              setNote(r.warning ?? "Read with OCR.");
              setChunks(null);
              setShowing(false);
            }, onChanged),
        },
      ],
    );
  const confirmDelete = () =>
    Alert.alert("Delete document?", `"${doc.title}" and everything derived from it will be removed. This cannot be undone.`, [
      { text: "Cancel", style: "cancel" },
      { text: "Delete", style: "destructive", onPress: () => void act.run(() => deleteDocument(doc.id), onChanged) },
    ]);

  return (
    <Card>
      <Text style={styles.name}>{doc.title}</Text>
      <Text style={styles.muted}>
        {doc.page_count > 0 ? `${doc.page_count} pages, ` : ""}
        {doc.chunk_count} excerpts · {doc.embedding_model ? "semantic + keyword search" : "keyword search only"}
      </Text>
      {doc.needs_ocr && <Text style={styles.muted}>Scanned PDF: it has no text yet, so it cannot be searched or used for answers.</Text>}
      {doc.text_source === "ocr_vision" && <Text style={styles.muted}>Text read by an AI vision model from your scan. It has not been checked, so compare it with the original.</Text>}
      <Button title={selected ? `Using ${doc.title}` : `Use ${doc.title}`} variant={selected ? "primary" : "secondary"} onPress={onToggle} />
      <View style={styles.row}>
        <LinkButton title={showing ? "Hide excerpts" : "View excerpts"} onPress={() => void toggleExcerpts()} />
        {!doc.needs_ocr && (
          <LinkButton
            title="Reprocess"
            onPress={() =>
              void act.run(async () => {
                const r = await reprocessDocument(doc.id);
                setNote(r.warning ?? "Reprocessed. Earlier answers no longer link to this document's excerpts.");
                setChunks(null);
                setShowing(false);
              }, onChanged)
            }
          />
        )}
        {doc.needs_ocr && ocr?.available && <LinkButton title="Read with OCR" onPress={confirmOcr} />}
        {doc.needs_ocr && ocr && !ocr.available && <Text style={styles.muted}>OCR is not set up on this server.</Text>}
        <LinkButton title="Delete" onPress={confirmDelete} />
      </View>
      {act.banner && <ErrorBanner message={act.banner} />}
      {note && <Text accessibilityLiveRegion="polite" style={styles.muted}>{note}</Text>}
      {showing &&
        (chunks ? (
          chunks.map((c) => (
            <Text key={c.id} style={styles.excerpt}>
              {c.page > 0 ? `p.${c.page} · ` : ""}#{c.index + 1} {c.content}
            </Text>
          ))
        ) : (
          <Text style={styles.muted}>Loading…</Text>
        ))}
    </Card>
  );
}

export function AssistantScreen({ navigation }: NativeStackScreenProps<AppStackParams, "Assistant">) {
  const styles = useStyles();
  const status = useLoad(getStatus);
  const docs = useLoad(listDocuments);
  const convs = useLoad(listConversations);
  const consent = useSubmit();
  const upload = useSubmit();
  const [selected, setSelected] = useState<string[]>([]);
  const [picked, setPicked] = useState<PickedFile | null>(null);
  const [title, setTitle] = useState("");
  const [fileError, setFileError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [q, setQ] = useState("");
  const [results, setResults] = useState<Source[] | null>(null);
  const [openRes, setOpenRes] = useState<Record<number, boolean>>({});
  const search = useSubmit();

  const toggle = (id: string) => setSelected((s) => (s.includes(id) ? s.filter((x) => x !== id) : [...s, id]));

  const choose = async () => {
    setFileError(null);
    const r = await DocumentPicker.getDocumentAsync({ type: ["application/pdf", "text/plain", "text/markdown"], copyToCacheDirectory: true });
    if (r.canceled || !r.assets[0]) return;
    const a = r.assets[0];
    const err = validateUpload(a.name, a.size ?? 1);
    if (err) {
      setPicked(null);
      return setFileError(err);
    }
    setPicked({ uri: a.uri, name: a.name, mimeType: a.mimeType });
  };
  const doUpload = async () => {
    if (!picked) return setFileError("Choose a file first");
    setNotice(null);
    let newId = "";
    await upload.run(async () => {
      const d = await uploadDocument(picked, title);
      newId = d.id;
      setNotice(d.warning ?? null);
    }, () => {
      setPicked(null);
      setTitle("");
      setSelected((s) => [...s, newId]);
      docs.reload();
    });
  };
  const doSearch = async () => {
    if (!q.trim()) return;
    await search.run(async () => setResults((await searchDocuments(q.trim(), selected)).items));
  };
  const dropConv = (id: string) => void deleteConversation(id).then(convs.reload).catch(() => convs.reload());

  const st = status.data;
  return (
    <SubScreen title="Study Assistant" subtitle="Ask questions about your own notes. Answers show their sources and say when your notes don't cover something." onBack={navigation.goBack}>
      <LoadState loading={status.loading && !status.data} error={status.error} onRetry={status.reload}>
        {st && !st.consent && (
          <Card>
            <Text style={styles.name}>Before you start</Text>
            <Text style={styles.muted}>
              To answer questions, CampusOS sends the relevant parts of your documents and your question to an AI provider chosen by this server's operator. Nothing is shared with other students. You can delete a document,
              a conversation or this consent at any time. Answers can be wrong: check anything important against your textbook or instructor.
            </Text>
            {consent.banner && <ErrorBanner message={consent.banner} />}
            <Button title="I agree" loading={consent.pending} onPress={() => void consent.run(() => setConsent(true), () => { status.reload(); docs.reload(); convs.reload(); })} />
          </Card>
        )}

        {st?.consent && (
          <>
            {!st.generation && <Empty>The AI assistant is not configured on this server, so questions can't be answered. Your documents are still searchable.</Empty>}

            <Text style={styles.section}>Your documents</Text>
            <Text style={styles.muted}>PDF, .txt or .md, up to 8 MB. Scanned PDFs without text are not supported. Select documents to use; none selected means all.</Text>
            <Card>
              <Button title="Choose a file" variant="secondary" onPress={() => void choose()} />
              {picked && <Text style={styles.muted}>Selected: {picked.name}</Text>}
              {fileError && <Text accessibilityLiveRegion="polite" style={styles.error}>{fileError}</Text>}
              <TextField label="Title (optional)" value={title} onChangeText={setTitle} maxLength={200} />
              {upload.banner && <ErrorBanner message={upload.banner} />}
              {upload.errors.file && <Text style={styles.error}>{upload.errors.file}</Text>}
              {notice && <Text accessibilityLiveRegion="polite" style={styles.muted}>{notice}</Text>}
              <Button title="Upload" loading={upload.pending} onPress={() => void doUpload()} />
            </Card>
            <LoadState loading={docs.loading && !docs.data} error={docs.error} onRetry={docs.reload}>
              {docs.data?.items.length === 0 && <Empty>No documents yet. Upload your notes to ask questions about them.</Empty>}
              {docs.data?.items.map((d) => (
                <DocumentCard key={d.id} doc={d} selected={selected.includes(d.id)} onToggle={() => toggle(d.id)} onChanged={docs.reload} ocr={st ? { available: st.ocr, maxPages: st.ocr_max_pages, pagesLeft: st.ocr_pages_left } : null} />
              ))}
            </LoadState>

            <Text style={styles.section}>Search your documents</Text>
            <Text style={styles.muted}>Shows the excerpts the assistant would be given. Works without the AI provider.</Text>
            <Card>
              <TextField label="Search text" value={q} onChangeText={setQ} maxLength={4000} />
              {search.banner && <ErrorBanner message={search.banner} />}
              <Button title="Search" variant="secondary" loading={search.pending} onPress={() => void doSearch()} />
              {results?.length === 0 && <Text style={styles.muted}>Nothing found in the selected documents.</Text>}
              {results && results.length > 0 && <SourceList sources={results} open={openRes} onToggle={(r) => setOpenRes((o) => ({ ...o, [r]: !o[r] }))} />}
            </Card>

            <Text style={styles.section}>Conversations</Text>
            <Button title="New conversation" disabled={!st.generation} onPress={() => navigation.navigate("AssistantChat", { documentIds: selected })} />
            <Text style={styles.muted}>{selected.length === 0 ? "Using all documents" : `Using ${selected.length} selected`} · {st.daily_remaining} questions left today</Text>
            {convs.data?.items.map((c) => (
              <Card key={c.id}>
                <Text style={styles.name}>{c.title}</Text>
                <View style={styles.row}>
                  <LinkButton title={`Open ${c.title}`} onPress={() => navigation.navigate("AssistantChat", { id: c.id, documentIds: selected })} />
                  <LinkButton title={`Delete ${c.title}`} onPress={() => dropConv(c.id)} />
                </View>
              </Card>
            ))}
          </>
        )}
      </LoadState>
    </SubScreen>
  );
}

const useStyles = makeStyles((colors) => ({
  section: { fontSize: 18, fontWeight: "700", color: colors.ink, marginTop: spacing.md },
  name: { fontSize: 16, fontWeight: "600", color: colors.ink },
  muted: { color: colors.inkMuted, fontSize: 13, lineHeight: 19 },
  excerpt: { color: colors.inkMuted, fontSize: 12, lineHeight: 18 },
  error: { color: colors.danger, fontSize: 12, fontWeight: "600" },
  row: { flexDirection: "row", flexWrap: "wrap", gap: spacing.md },
}));
