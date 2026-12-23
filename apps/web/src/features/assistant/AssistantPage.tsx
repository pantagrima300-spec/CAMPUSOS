import {
  ASSISTANT_LEVELS,
  ASSISTANT_MODES,
  MODE_LABELS,
  askInputSchema,
  basisLabel,
  splitCitations,
  validateUpload,
  type AssistantMessage,
  type Source,
  type StudyDocument,
} from "@campusos/api-contracts";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useRef, useState, type FormEvent } from "react";
import { Button, Card, EmptyState, ErrorBanner, Field, PageHeader, Select } from "../../components/ui";
import { describeError } from "../../lib/forms";
import {
  ask,
  createConversation,
  deleteConversation,
  deleteDocument,
  documentChunks,
  getConversation,
  getStatus,
  keys,
  listConversations,
  listDocuments,
  reprocessDocument,
  searchDocuments,
  setConsent,
  uploadDocument,
} from "./api";

function Consent({ onDone }: { onDone: () => void }) {
  const m = useMutation({ mutationFn: () => setConsent(true), onSuccess: onDone });
  return (
    <Card>
      <h2 className="text-lg font-semibold">Before you start</h2>
      <p className="mt-2 text-sm text-ink-muted">
        To answer questions, CampusOS sends the relevant parts of your documents and your question to an AI provider chosen by this
        server&apos;s operator. Nothing is shared with other students. You can delete a document, a conversation or this consent at any
        time. Answers can be wrong: check anything important against your textbook or instructor.
      </p>
      {m.isError && <ErrorBanner>{describeError(m.error).banner}</ErrorBanner>}
      <Button className="mt-3" onClick={() => m.mutate()} disabled={m.isPending}>
        I agree
      </Button>
    </Card>
  );
}

function DocumentRow({ doc, selected, onToggle }: { doc: StudyDocument; selected: boolean; onToggle: () => void }) {
  const qc = useQueryClient();
  const [showText, setShowText] = useState(false);
  const [note, setNote] = useState<string | null>(null);
  const chunks = useQuery({ queryKey: keys.chunks(doc.id), queryFn: ({ signal }) => documentChunks(doc.id, signal), enabled: showText });
  const refresh = () => void qc.invalidateQueries({ queryKey: keys.documents });
  const re = useMutation({
    mutationFn: () => reprocessDocument(doc.id),
    onSuccess: (r) => {
      setNote(r.warning ?? "Reprocessed. Earlier answers no longer link to this document's excerpts.");
      void qc.invalidateQueries({ queryKey: keys.chunks(doc.id) });
      void qc.invalidateQueries({ queryKey: ["assistant", "conversation"] });
      refresh();
    },
    onError: (e) => setNote(describeError(e).banner),
  });
  const del = useMutation({
    mutationFn: () => deleteDocument(doc.id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["assistant", "conversation"] });
      refresh();
    },
    onError: (e) => setNote(describeError(e).banner),
  });
  return (
    <li className="rounded-lg border border-line p-3">
      <div className="flex items-start gap-2">
        <input type="checkbox" className="mt-1" checked={selected} onChange={onToggle} aria-label={`Use ${doc.title}`} />
        <div className="min-w-0 flex-1">
          <p className="truncate font-medium">{doc.title}</p>
          <p className="text-xs text-ink-muted">
            {doc.page_count > 0 ? `${doc.page_count} pages, ` : ""}
            {doc.chunk_count} excerpts · {doc.embedding_model ? "semantic + keyword search" : "keyword search only"}
          </p>
        </div>
      </div>
      <div className="mt-2 flex flex-wrap gap-2">
        <Button variant="secondary" onClick={() => setShowText((v) => !v)} aria-label={`${showText ? "Hide" : "View"} excerpts of ${doc.title}`}>
          {showText ? "Hide excerpts" : "View excerpts"}
        </Button>
        <Button variant="secondary" onClick={() => re.mutate()} disabled={re.isPending} aria-label={`Reprocess ${doc.title}`}>
          Reprocess
        </Button>
        <Button
          variant="secondary"
          onClick={() => {
            if (window.confirm(`Delete "${doc.title}" and everything derived from it? This cannot be undone.`)) del.mutate();
          }}
          disabled={del.isPending}
          aria-label={`Delete ${doc.title}`}
        >
          Delete
        </Button>
      </div>
      {note && (
        <p role="status" className="mt-2 text-xs text-ink-muted">
          {note}
        </p>
      )}
      {showText && (
        <div className="mt-2 max-h-64 space-y-2 overflow-y-auto rounded-lg bg-canvas p-2 text-xs">
          {chunks.isPending && <p>Loading…</p>}
          {chunks.data?.items.map((c) => (
            <p key={c.id} className="whitespace-pre-wrap">
              <span className="font-semibold">{c.page > 0 ? `p.${c.page} · ` : ""}#{c.index + 1}</span> {c.content}
            </p>
          ))}
        </div>
      )}
    </li>
  );
}

function Documents({ selected, setSelected }: { selected: string[]; setSelected: (ids: string[]) => void }) {
  const qc = useQueryClient();
  const docs = useQuery({ queryKey: keys.documents, queryFn: ({ signal }) => listDocuments(signal) });
  const fileRef = useRef<HTMLInputElement>(null);
  const [title, setTitle] = useState("");
  const [fileError, setFileError] = useState<string | null>(null);
  const [banner, setBanner] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const up = useMutation({
    mutationFn: ({ file, t }: { file: File; t: string }) => uploadDocument(file, t),
    onSuccess: (d) => {
      setTitle("");
      if (fileRef.current) fileRef.current.value = "";
      setNotice(d.warning ?? null);
      setSelected([...selected, d.id]);
      void qc.invalidateQueries({ queryKey: keys.documents });
    },
    onError: (e) => {
      const d = describeError(e);
      setBanner(d.fields.file ?? d.banner);
    },
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    setBanner(null);
    setNotice(null);
    const f = fileRef.current?.files?.[0];
    if (!f) return setFileError("Choose a file");
    const err = validateUpload(f.name, f.size);
    setFileError(err);
    if (!err) up.mutate({ file: f, t: title });
  };
  const toggle = (id: string) => setSelected(selected.includes(id) ? selected.filter((x) => x !== id) : [...selected, id]);
  const items = docs.data?.items ?? [];
  return (
    <Card>
      <h2 className="text-lg font-semibold">Your documents</h2>
      <p className="mt-1 text-xs text-ink-muted">PDF, .txt or .md, up to 8 MB. Scanned PDFs without text are not supported. Tick the documents to use; none ticked means all.</p>
      <form onSubmit={submit} noValidate className="mt-3 space-y-2" aria-label="Upload a document">
        <div>
          <label htmlFor="doc-file" className="block text-sm font-medium">
            File
          </label>
          <input id="doc-file" ref={fileRef} type="file" accept=".pdf,.txt,.md,application/pdf,text/plain,text/markdown" className="mt-1 block w-full text-sm" />
          {fileError && <p className="mt-1 text-xs font-medium text-danger">{fileError}</p>}
        </div>
        <Field label="Title (optional)" value={title} onChange={(e) => setTitle(e.target.value)} maxLength={200} />
        {banner && <ErrorBanner>{banner}</ErrorBanner>}
        {notice && (
          <p role="status" className="text-xs text-ink-muted">
            {notice}
          </p>
        )}
        <Button type="submit" disabled={up.isPending}>
          {up.isPending ? "Processing…" : "Upload"}
        </Button>
      </form>
      <ul className="mt-4 space-y-2">
        {docs.isPending && <li className="text-sm text-ink-muted">Loading…</li>}
        {docs.isError && <ErrorBanner>{describeError(docs.error).banner}</ErrorBanner>}
        {items.map((d) => (
          <DocumentRow key={d.id} doc={d} selected={selected.includes(d.id)} onToggle={() => toggle(d.id)} />
        ))}
      </ul>
      {docs.isSuccess && items.length === 0 && <EmptyState>No documents yet. Upload your notes to ask questions about them.</EmptyState>}
    </Card>
  );
}

function SourceBox({ s, open, onToggle }: { s: Source; open: boolean; onToggle: (o: boolean) => void }) {
  return (
    <details open={open} onToggle={(e) => onToggle((e.target as HTMLDetailsElement).open)} className="rounded-lg border border-line p-2 text-xs">
      <summary className="cursor-pointer font-medium">
        [{s.ref}] {s.chunk.document_title}
        {s.chunk.page > 0 ? `, page ${s.chunk.page}` : ""}
      </summary>
      <p className="mt-1 whitespace-pre-wrap text-ink-muted">{s.chunk.content}</p>
    </details>
  );
}

function Message({ m }: { m: AssistantMessage }) {
  const [open, setOpen] = useState<Record<number, boolean>>({});
  if (m.role === "user") {
    return (
      <div className="ml-auto max-w-[85%] rounded-lg bg-brand-600 px-3 py-2 text-sm text-white">
        <p className="whitespace-pre-wrap">{m.content}</p>
      </div>
    );
  }
  const known = new Set(m.sources.map((s) => s.ref));
  return (
    <div className="max-w-[90%] rounded-lg border border-line bg-surface px-3 py-2 text-sm">
      {m.basis && (
        <p className={`mb-1 text-xs font-semibold ${m.basis === "grounded" ? "text-brand-700" : "text-warning"}`}>{basisLabel(m.basis)}</p>
      )}
      <p className="whitespace-pre-wrap">
        {splitCitations(m.content).map((p, i) =>
          p.type === "text" ? (
            <span key={i}>{p.text}</span>
          ) : known.has(p.ref) ? (
            <button key={i} type="button" className="mx-0.5 rounded bg-brand-50 px-1 text-xs font-semibold text-brand-700" onClick={() => setOpen((o) => ({ ...o, [p.ref]: true }))} aria-label={`Show source ${p.ref}`}>
              [{p.ref}]
            </button>
          ) : (
            <span key={i}>[{p.ref}]</span>
          ),
        )}
      </p>
      {m.sources.length > 0 && (
        <div className="mt-2 space-y-1">
          {m.sources.map((s) => (
            <SourceBox key={s.ref} s={s} open={!!open[s.ref]} onToggle={(o) => setOpen((x) => ({ ...x, [s.ref]: o }))} />
          ))}
        </div>
      )}
      {m.basis === "grounded" && m.sources.length === 0 && <p className="mt-2 text-xs text-ink-muted">The cited excerpts are no longer available (the document was reprocessed or deleted).</p>}
    </div>
  );
}

function Chat({ selected, canAnswer, remaining }: { selected: string[]; canAnswer: boolean; remaining: number }) {
  const qc = useQueryClient();
  const convs = useQuery({ queryKey: keys.conversations, queryFn: ({ signal }) => listConversations(signal) });
  const [activeId, setActiveId] = useState<string | null>(null);
  const [text, setText] = useState("");
  const [mode, setMode] = useState<(typeof ASSISTANT_MODES)[number]>("ask");
  const [level, setLevel] = useState("");
  const [general, setGeneral] = useState(false);
  const [banner, setBanner] = useState<string | null>(null);
  const [dropped, setDropped] = useState(0);
  const detail = useQuery({ queryKey: keys.conversation(activeId ?? "none"), queryFn: ({ signal }) => getConversation(activeId!, signal), enabled: !!activeId });
  const sendM = useMutation({
    mutationFn: async (input: ReturnType<typeof askInputSchema.parse>) => {
      const id = activeId ?? (await createConversation()).id;
      setActiveId(id);
      return { id, res: await ask(id, input) };
    },
    onSuccess: ({ id, res }) => {
      setText("");
      setDropped(res.dropped_citations);
      void qc.invalidateQueries({ queryKey: keys.conversation(id) });
      void qc.invalidateQueries({ queryKey: keys.conversations });
      void qc.invalidateQueries({ queryKey: keys.status });
    },
    onError: (e) => setBanner(describeError(e).banner),
  });
  const del = useMutation({
    mutationFn: deleteConversation,
    onSuccess: (_d, id) => {
      if (id === activeId) setActiveId(null);
      void qc.invalidateQueries({ queryKey: keys.conversations });
    },
  });
  const send = (e: FormEvent) => {
    e.preventDefault();
    setBanner(null);
    setDropped(0);
    const r = askInputSchema.safeParse({ content: text, mode, level, document_ids: selected, allow_general: general });
    if (!r.success) return setBanner(r.error.issues[0]?.message ?? "Check your question");
    sendM.mutate(r.data);
  };
  const msgs = detail.data?.messages ?? [];
  return (
    <Card>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 className="text-lg font-semibold">Study assistant</h2>
        <div className="flex gap-2">
          <Button variant="secondary" onClick={() => { setActiveId(null); setBanner(null); }}>
            New conversation
          </Button>
        </div>
      </div>
      {(convs.data?.items.length ?? 0) > 0 && (
        <ul className="mt-2 flex flex-wrap gap-2" aria-label="Conversations">
          {convs.data!.items.map((c) => (
            <li key={c.id} className="flex items-center gap-1 rounded-full border border-line px-2 py-1 text-xs">
              <button type="button" className={c.id === activeId ? "font-semibold" : ""} onClick={() => setActiveId(c.id)}>
                {c.title}
              </button>
              <button type="button" aria-label={`Delete conversation ${c.title}`} onClick={() => del.mutate(c.id)}>
                ×
              </button>
            </li>
          ))}
        </ul>
      )}
      <div className="mt-3 min-h-40 space-y-3" aria-live="polite">
        {msgs.map((m) => (
          <Message key={m.id} m={m} />
        ))}
        {sendM.isPending && <p className="text-sm text-ink-muted">Thinking…</p>}
        {!activeId && msgs.length === 0 && <EmptyState>Ask about your notes. Answers cite the excerpts they use, and say when your documents don&apos;t cover the question.</EmptyState>}
      </div>
      {dropped > 0 && <p role="status" className="mt-2 text-xs text-warning">The model referred to {dropped} source{dropped > 1 ? "s" : ""} that do not exist; those references were removed.</p>}
      {!canAnswer && (
        <p role="status" className="mt-2 rounded-lg bg-canvas p-2 text-sm text-ink-muted">
          The AI assistant is not configured on this server, so questions can&apos;t be answered. Your documents are still searchable below.
        </p>
      )}
      <form onSubmit={send} noValidate className="mt-3 space-y-2" aria-label="Ask the assistant">
        <div className="grid gap-2 sm:grid-cols-2">
          <Select label="What do you want to do?" value={mode} onChange={(e) => setMode(e.target.value as typeof mode)}>
            {ASSISTANT_MODES.map((m) => (
              <option key={m} value={m}>
                {MODE_LABELS[m]}
              </option>
            ))}
          </Select>
          <Select label="Level" value={level} onChange={(e) => setLevel(e.target.value)}>
            <option value="">Any</option>
            {ASSISTANT_LEVELS.map((l) => (
              <option key={l} value={l}>
                {l}
              </option>
            ))}
          </Select>
        </div>
        <div>
          <label htmlFor="ask-text" className="block text-sm font-medium">
            Your question
          </label>
          <textarea id="ask-text" value={text} onChange={(e) => setText(e.target.value)} rows={3} maxLength={4000} className="mt-1 block w-full rounded-lg border border-line bg-surface px-3 py-2 text-sm" />
        </div>
        <label className="flex items-center gap-2 text-sm">
          <input type="checkbox" checked={general} onChange={(e) => setGeneral(e.target.checked)} />
          Allow general knowledge when my documents aren&apos;t enough (clearly labelled)
        </label>
        {banner && <ErrorBanner>{banner}</ErrorBanner>}
        <div className="flex items-center gap-3">
          <Button type="submit" disabled={sendM.isPending || !canAnswer}>
            Send
          </Button>
          <span className="text-xs text-ink-muted">{selected.length === 0 ? "Using all documents" : `Using ${selected.length} selected`} · {remaining} questions left today</span>
        </div>
      </form>
    </Card>
  );
}

function SearchBox({ selected }: { selected: string[] }) {
  const [q, setQ] = useState("");
  const m = useMutation({ mutationFn: () => searchDocuments(q.trim(), selected) });
  return (
    <Card>
      <h2 className="text-lg font-semibold">Search your documents</h2>
      <p className="mt-1 text-xs text-ink-muted">Shows the excerpts the assistant would be given. Works without the AI provider.</p>
      <form
        className="mt-2 flex gap-2"
        onSubmit={(e) => {
          e.preventDefault();
          if (q.trim()) m.mutate();
        }}
        aria-label="Search documents"
      >
        <input aria-label="Search text" value={q} onChange={(e) => setQ(e.target.value)} className="min-w-0 flex-1 rounded-lg border border-line bg-surface px-3 py-2 text-sm" maxLength={4000} />
        <Button type="submit" disabled={m.isPending}>
          Search
        </Button>
      </form>
      {m.isError && <ErrorBanner>{describeError(m.error).banner}</ErrorBanner>}
      {m.isSuccess && m.data.items.length === 0 && <EmptyState>Nothing found in the selected documents.</EmptyState>}
      <div className="mt-2 space-y-1">
        {m.data?.items.map((s) => (
          <SourceBox key={s.chunk.id} s={s} open={false} onToggle={() => {}} />
        ))}
      </div>
    </Card>
  );
}

export function AssistantPage() {
  const qc = useQueryClient();
  const status = useQuery({ queryKey: keys.status, queryFn: ({ signal }) => getStatus(signal) });
  const [selected, setSelected] = useState<string[]>([]);
  return (
    <main className="mx-auto max-w-6xl px-4 py-6 sm:px-6 lg:px-7">
      <PageHeader eyebrow="CampusOS / Learning" title="AI Study Assistant" subtitle="Ask questions about your own notes and get answers that show their sources." />
      {status.isPending && <p className="mt-4 text-sm text-ink-muted">Loading…</p>}
      {status.isError && <ErrorBanner>{describeError(status.error).banner}</ErrorBanner>}
      {status.data && !status.data.consent && (
        <div className="mt-4">
          <Consent onDone={() => void qc.invalidateQueries({ queryKey: keys.status })} />
        </div>
      )}
      {status.data?.consent && (
        <div className="mt-4 grid gap-4 lg:grid-cols-[2fr_3fr]">
          <div className="space-y-4">
            <Documents selected={selected} setSelected={setSelected} />
            <SearchBox selected={selected} />
          </div>
          <Chat selected={selected} canAnswer={status.data.generation} remaining={status.data.daily_remaining} />
        </div>
      )}
    </main>
  );
}
