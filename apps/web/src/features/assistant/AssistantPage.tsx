import {
  ASSISTANT_LEVELS,
  ASSISTANT_MODES,
  MODE_LABELS,
  askInputSchema,
  basisLabel,
  splitCitations,
  validateUpload,
  type AssistantAction,
  type AssistantMessage,
  type Conversation,
  type ReprocessMethod,
  type Source,
  type StudyDocument,
} from "@campusos/api-contracts";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef, useState, type FormEvent } from "react";
import { Link } from "react-router-dom";
import { NAV_GROUPS } from "../../components/AppShell";
import { Button, Card, EmptyState, ErrorBanner, Field } from "../../components/ui";
import { describeError } from "../../lib/forms";
import {
  askStream,
  cancelAction,
  confirmAction,
  createConversation,
  deleteConversation,
  deleteDocument,
  documentChunks,
  getConversation,
  getStatus,
  keys,
  listConversations,
  listDocuments,
  renameConversation,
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
  const [ocrOpen, setOcrOpen] = useState(false);
  const [ocrOk, setOcrOk] = useState(false);
  const status = useQuery({ queryKey: keys.status, queryFn: ({ signal }) => getStatus(signal) });
  const re = useMutation({
    mutationFn: (opts?: { method: ReprocessMethod; confirmExternal?: boolean }) => reprocessDocument(doc.id, opts),
    onSuccess: (r) => {
      setNote(r.warning ?? "Reprocessed. Earlier answers no longer link to this document's excerpts.");
      setOcrOpen(false);
      setOcrOk(false);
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
          {doc.needs_ocr && (
            <p className="mt-1 text-xs font-medium text-danger">Scanned PDF: it has no text yet, so it cannot be searched or used for answers.</p>
          )}
          {doc.text_source === "ocr_vision" && (
            <p className="mt-1 text-xs text-ink-muted">Text read by an AI vision model from your scan. It has not been checked, so compare it with the original.</p>
          )}
        </div>
      </div>
      <div className="mt-2 flex flex-wrap gap-2">
        <Button variant="secondary" onClick={() => setShowText((v) => !v)} aria-label={`${showText ? "Hide" : "View"} excerpts of ${doc.title}`}>
          {showText ? "Hide excerpts" : "View excerpts"}
        </Button>
        {!doc.needs_ocr && (
          <Button variant="secondary" onClick={() => re.mutate(undefined)} disabled={re.isPending} aria-label={`Reprocess ${doc.title}`}>
            Reprocess
          </Button>
        )}
        {doc.has_original && !doc.needs_ocr && doc.text_source === "extracted" && (
          <Button variant="secondary" onClick={() => re.mutate({ method: "original" })} disabled={re.isPending} aria-label={`Re-extract ${doc.title} from the original file`}>
            Re-extract from original
          </Button>
        )}
        {doc.needs_ocr && status.data?.ocr && (
          <Button variant="secondary" onClick={() => setOcrOpen((v) => !v)} aria-label={`Read ${doc.title} with OCR`}>
            Read with OCR
          </Button>
        )}
        {doc.needs_ocr && status.data && !status.data.ocr && (
          <span className="self-center text-xs text-ink-muted">OCR is not set up on this server.</span>
        )}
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
      {ocrOpen && status.data && (
        <div className="mt-2 rounded-lg border border-line p-3 text-xs">
          <p className="font-medium">Send this file to an external AI service?</p>
          <p className="mt-1 text-ink-muted">
            To read a scan, the whole file ({doc.page_count} pages) is sent to the AI provider chosen by this server&apos;s operator. Up to{" "}
            {status.data.ocr_max_pages} pages at a time; {status.data.ocr_pages_left} pages left today. The result can contain mistakes and is not
            checked. Nothing is sent until you confirm.
          </p>
          <label className="mt-2 flex items-start gap-2">
            <input type="checkbox" checked={ocrOk} onChange={(e) => setOcrOk(e.target.checked)} />
            <span>I understand that this file will be sent to an external AI service to be read.</span>
          </label>
          <div className="mt-2 flex gap-2">
            <Button onClick={() => re.mutate({ method: "ocr", confirmExternal: true })} disabled={!ocrOk || re.isPending}>
              {re.isPending ? "Reading…" : "Send and read"}
            </Button>
            <Button variant="secondary" onClick={() => setOcrOpen(false)}>
              Cancel
            </Button>
          </div>
        </div>
      )}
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

const ACTION_STATE: Record<string, string> = {
  confirmed: "Done. It was added to your workspace.",
  cancelled: "Cancelled. Nothing was changed.",
  expired: "Expired. Ask again if you still want it.",
};

/** One proposal. Nothing is changed until the student presses Confirm; the text shown is the server's rendering of the validated fields. */
function ActionCard({ action }: { action: AssistantAction }) {
  const qc = useQueryClient();
  const [state, setState] = useState<AssistantAction>(action);
  const [err, setErr] = useState<string | null>(null);
  useEffect(() => setState(action), [action]);
  const decide = useMutation({
    mutationFn: (kind: "confirm" | "cancel") => (kind === "confirm" ? confirmAction(state.id) : cancelAction(state.id)),
    onSuccess: (a) => {
      setState(a);
      setErr(null);
      void qc.invalidateQueries(); // a confirmed action changed data elsewhere in the app
    },
    onError: (e) => setErr(describeError(e).banner),
  });
  if (state.kind === "navigate") {
    return (
      <Link to={state.to ?? "/"} className="inline-flex items-center gap-1 rounded-lg border border-line bg-surface px-3 py-1.5 text-sm font-semibold text-brand hover:border-brand">
        {state.summary} →
      </Link>
    );
  }
  const waiting = state.status === "proposed";
  return (
    <section aria-label={`Proposed action: ${state.summary}`} className="rounded-xl border border-brand/40 bg-tint/40 p-3 text-sm">
      <p className="text-xs font-bold tracking-wide text-brand uppercase">{waiting ? "Waiting for your confirmation" : "Proposed action"}</p>
      <p className="mt-1 font-semibold">{state.summary}</p>
      <dl className="mt-2 grid grid-cols-[max-content_1fr] gap-x-3 gap-y-0.5 text-xs">
        {state.fields.map((f) => (
          <div key={f.label} className="contents">
            <dt className="text-ink-muted">{f.label}</dt>
            <dd>{f.value}</dd>
          </div>
        ))}
      </dl>
      {waiting && state.from_documents && <p className="mt-2 text-xs text-warning">This was proposed in an answer that used your documents. Check every detail before confirming.</p>}
      {waiting ? (
        <div className="mt-3 flex gap-2">
          <Button onClick={() => decide.mutate("confirm")} disabled={decide.isPending}>
            Confirm
          </Button>
          <Button variant="secondary" onClick={() => decide.mutate("cancel")} disabled={decide.isPending}>
            Cancel
          </Button>
        </div>
      ) : (
        <p role="status" className={`mt-2 text-xs font-medium ${state.status === "failed" ? "text-danger" : "text-ink-muted"}`}>
          {state.status === "failed" ? `Not done: ${state.error ?? "the request was refused"}. Nothing was changed.` : (ACTION_STATE[state.status] ?? "")}
        </p>
      )}
      {err && <p className="mt-2 text-xs text-danger">{err}</p>}
    </section>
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
      {m.actions.length > 0 && (
        <div className="mt-3 space-y-2">
          {m.actions.map((a) => (
            <ActionCard key={a.id} action={a} />
          ))}
        </div>
      )}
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

type ChatMode = (typeof ASSISTANT_MODES)[number];

const MODE_HINTS: Record<ChatMode, string> = {
  ask: "Answer from my notes",
  explain: "Explain step by step",
  hint: "Nudge me, don't give the answer",
  quiz: "Test me",
  summarise: "Summarise",
};

/** Dashboard destinations for the empty state; derived from the app navigation so a new page appears here by itself. */
const JUMP_GROUPS = NAV_GROUPS.map((g) => ({ ...g, items: g.items.filter((i) => i.to !== "/assistant") })).filter((g) => g.items.length > 0);

type DateGroup = "Today" | "Previous 7 days" | "Older";
function groupConversations(items: Conversation[], now: Date): { label: DateGroup; items: Conversation[] }[] {
  const day = 86_400_000;
  const startOfToday = new Date(now.getFullYear(), now.getMonth(), now.getDate()).getTime();
  const buckets: Record<DateGroup, Conversation[]> = { Today: [], "Previous 7 days": [], Older: [] };
  for (const c of items) {
    const t = Date.parse(c.updated_at);
    const g: DateGroup = Number.isNaN(t) || t < startOfToday - 6 * day ? "Older" : t >= startOfToday ? "Today" : "Previous 7 days";
    buckets[g].push(c);
  }
  return (["Today", "Previous 7 days", "Older"] as const).filter((l) => buckets[l].length > 0).map((label) => ({ label, items: buckets[label] }));
}

function HistoryItem({ c, active, onOpen, onDelete }: { c: Conversation; active: boolean; onOpen: () => void; onDelete: () => void }) {
  const qc = useQueryClient();
  const [editing, setEditing] = useState(false);
  const [title, setTitle] = useState(c.title);
  const [err, setErr] = useState<string | null>(null);
  const rename = useMutation({
    mutationFn: (t: string) => renameConversation(c.id, t),
    onSuccess: () => {
      setEditing(false);
      setErr(null);
      void qc.invalidateQueries({ queryKey: keys.conversations });
    },
    onError: (e) => setErr(describeError(e).banner),
  });
  if (editing) {
    return (
      <li className="px-1 py-1">
        <form
          onSubmit={(e) => {
            e.preventDefault();
            const t = title.trim();
            if (t && t !== c.title) rename.mutate(t);
            else setEditing(false);
          }}
        >
          <input aria-label={`New title for ${c.title}`} autoFocus value={title} maxLength={120} onChange={(e) => setTitle(e.target.value)} onKeyDown={(e) => e.key === "Escape" && setEditing(false)} className="w-full rounded-md border border-line bg-surface px-2 py-1 text-sm" />
          {err && <p className="mt-1 text-xs text-danger">{err}</p>}
        </form>
      </li>
    );
  }
  return (
    <li className={`group flex items-center gap-1 rounded-lg px-2 ${active ? "bg-tint" : "hover:bg-soft"}`}>
      <button type="button" aria-current={active ? "true" : undefined} className={`min-h-9 min-w-0 flex-1 truncate text-left text-sm ${active ? "font-semibold" : ""}`} onClick={onOpen}>
        {c.title}
      </button>
      <button type="button" aria-label={`Rename conversation ${c.title}`} className="rounded px-1 text-xs text-ink-muted hover:text-ink lg:opacity-0 lg:group-hover:opacity-100 lg:focus:opacity-100" onClick={() => { setTitle(c.title); setEditing(true); }}>
        Rename
      </button>
      <button type="button" aria-label={`Delete conversation ${c.title}`} className="rounded px-1 text-ink-muted hover:text-danger" onClick={onDelete}>
        ×
      </button>
    </li>
  );
}

function History({ activeId, onOpen, onNew, onDeleted }: { activeId: string | null; onOpen: (id: string) => void; onNew: () => void; onDeleted: (id: string) => void }) {
  const qc = useQueryClient();
  const convs = useQuery({ queryKey: keys.conversations, queryFn: ({ signal }) => listConversations(signal) });
  const del = useMutation({
    mutationFn: deleteConversation,
    onSuccess: (_d, id) => {
      onDeleted(id);
      void qc.invalidateQueries({ queryKey: keys.conversations });
    },
  });
  const groups = groupConversations(convs.data?.items ?? [], new Date());
  return (
    <nav aria-label="Conversation history" className="flex h-full min-h-0 flex-col">
      <button type="button" onClick={onNew} className="flex min-h-10 w-full items-center gap-2 rounded-lg bg-soft px-3 text-left text-sm font-medium hover:bg-tint">
        <span aria-hidden="true">✎</span> New chat
      </button>
      <div className="mt-3 min-h-0 flex-1 overflow-y-auto">
        {convs.isError && <ErrorBanner>{describeError(convs.error).banner}</ErrorBanner>}
        {convs.isSuccess && groups.length === 0 && <p className="px-2 text-xs text-ink-muted">Your chats will appear here.</p>}
        {groups.map((g) => (
          <section key={g.label} className="mb-3">
            <h3 className="px-2 pb-1 text-xs font-bold tracking-wide text-ink-muted uppercase">{g.label}</h3>
            <ul aria-label={g.label === "Today" ? "Conversations" : `Conversations, ${g.label.toLowerCase()}`}>
              {g.items.map((c) => (
                <HistoryItem key={c.id} c={c} active={c.id === activeId} onOpen={() => onOpen(c.id)} onDelete={() => del.mutate(c.id)} />
              ))}
            </ul>
          </section>
        ))}
      </div>
    </nav>
  );
}

function JumpTo() {
  return (
    <div className="mt-6 text-left">
      <h3 className="text-xs font-bold tracking-wide text-ink-muted uppercase">Jump to</h3>
      <div className="mt-2 grid gap-x-6 gap-y-3 sm:grid-cols-2">
        {JUMP_GROUPS.map((g) => (
          <nav key={g.title} aria-label={`Jump to ${g.title}`}>
            <p className="text-xs font-semibold text-ink-muted">{g.title}</p>
            <ul className="mt-1 flex flex-wrap gap-1.5">
              {g.items.map((i) => (
                <li key={i.to}>
                  <Link to={i.to} className="inline-block rounded-full border border-line bg-surface px-3 py-1 text-xs font-medium hover:border-brand">
                    {i.label}
                  </Link>
                </li>
              ))}
            </ul>
          </nav>
        ))}
      </div>
    </div>
  );
}

function Chat({ name, selected, setSelected, canAnswer, remaining, docsOpen, toggleDocs }: { name: string; selected: string[]; setSelected: (ids: string[]) => void; canAnswer: boolean; remaining: number; docsOpen: boolean; toggleDocs: () => void }) {
  const qc = useQueryClient();
  const docs = useQuery({ queryKey: keys.documents, queryFn: ({ signal }) => listDocuments(signal) });
  const [activeId, setActiveId] = useState<string | null>(null);
  const [text, setText] = useState("");
  const [mode, setMode] = useState<ChatMode>("ask");
  const [level, setLevel] = useState("");
  const [general, setGeneral] = useState(false);
  const [banner, setBanner] = useState<string | null>(null);
  const [dropped, setDropped] = useState(0);
  const [historyOpen, setHistoryOpen] = useState(false);
  const [pending, setPending] = useState<string | null>(null);
  const endRef = useRef<HTMLDivElement>(null);
  const detail = useQuery({ queryKey: keys.conversation(activeId ?? "none"), queryFn: ({ signal }) => getConversation(activeId!, signal), enabled: !!activeId });
  const [draft, setDraft] = useState("");
  const [stopped, setStopped] = useState(false);
  const abortRef = useRef<AbortController | null>(null);
  const sendM = useMutation({
    mutationFn: async (input: ReturnType<typeof askInputSchema.parse>) => {
      const id = activeId ?? (await createConversation()).id;
      setActiveId(id);
      const ac = new AbortController();
      abortRef.current = ac;
      return { id, res: await askStream(id, input, ac.signal, (t) => setDraft((d) => d + t)) };
    },
    onMutate: (input) => {
      setPending(input.content);
      setDraft("");
      setStopped(false);
    },
    onSuccess: ({ id, res }) => {
      setText("");
      setDropped(res.dropped_citations);
      void qc.invalidateQueries({ queryKey: keys.conversation(id) });
      void qc.invalidateQueries({ queryKey: keys.conversations });
      void qc.invalidateQueries({ queryKey: keys.status });
    },
    onError: (e) => {
      if (e instanceof DOMException && e.name === "AbortError") return setStopped(true);
      setBanner(describeError(e).banner);
    },
    onSettled: () => {
      setPending(null);
      setDraft("");
      abortRef.current = null;
    },
  });
  useEffect(() => () => abortRef.current?.abort(), []);
  const msgs = detail.data?.messages ?? [];
  useEffect(() => {
    endRef.current?.scrollIntoView?.({ block: "end" });
  }, [msgs.length, pending, draft]);
  const newChat = () => {
    setActiveId(null);
    setBanner(null);
    setDropped(0);
    setHistoryOpen(false);
  };
  const send = (e?: FormEvent) => {
    e?.preventDefault();
    if (sendM.isPending) return;
    setBanner(null);
    setDropped(0);
    setStopped(false);
    const r = askInputSchema.safeParse({ content: text, mode, level, document_ids: selected, allow_general: general, allow_actions: true });
    if (!r.success) return setBanner(r.error.issues[0]?.message ?? "Check your question");
    sendM.mutate(r.data);
  };
  const titleOf = (id: string) => docs.data?.items.find((d) => d.id === id)?.title ?? "Document";
  const empty = !activeId && msgs.length === 0 && !pending;
  const firstDoc = docs.data?.items[0]?.title;
  const suggestions: { label: string; mode: ChatMode; text: string }[] = [
    ...(firstDoc ? [{ label: `Summarise ${firstDoc}`, mode: "summarise" as const, text: `Summarise ${firstDoc}` }] : []),
    { label: "Explain a concept from my notes", mode: "explain", text: "Explain " },
    { label: "Generate practice questions", mode: "quiz", text: "Generate practice questions on " },
    { label: "Give me a hint", mode: "hint", text: "Give me a hint for " },
    { label: "Create a revision sheet", mode: "summarise", text: "Create a revision sheet of " },
  ];
  const composerRef = useRef<HTMLTextAreaElement>(null);
  const applySuggestion = (s: (typeof suggestions)[number]) => {
    setMode(s.mode);
    setText(s.text);
    composerRef.current?.focus();
  };
  const composer = (
    <form onSubmit={send} noValidate className="w-full rounded-2xl border border-line bg-surface px-3 py-2 shadow-card" aria-label="Ask the assistant">
      {selected.length > 0 && (
        <ul className="mb-1 flex flex-wrap gap-1.5" aria-label="Selected documents">
          {selected.map((id) => (
            <li key={id} className="flex items-center gap-1 rounded-full bg-tint px-2 py-0.5 text-xs">
              <span className="max-w-40 truncate">{titleOf(id)}</span>
              <button type="button" aria-label={`Stop using ${titleOf(id)}`} onClick={() => setSelected(selected.filter((x) => x !== id))}>
                ×
              </button>
            </li>
          ))}
        </ul>
      )}
      <label htmlFor="ask-text" className="sr-only">
        Your question
      </label>
      <div className="flex items-end gap-2">
        <button type="button" aria-label="Add or manage documents" title="Documents" onClick={toggleDocs} aria-expanded={docsOpen} className="mb-0.5 flex h-9 w-9 shrink-0 items-center justify-center rounded-full text-ink-muted hover:bg-soft">
          <svg aria-hidden="true" viewBox="0 0 24 24" className="h-5 w-5" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
            <path d="m21 11-8.5 8.5a5 5 0 0 1-7-7L14 4a3.5 3.5 0 0 1 5 5l-8.6 8.6a2 2 0 0 1-3-3L15 7" />
          </svg>
        </button>
        <textarea
          id="ask-text"
          ref={composerRef}
          value={text}
          onChange={(e) => setText(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing) send(e);
          }}
          rows={1}
          maxLength={4000}
          placeholder="Type your question here…"
          className="block max-h-40 min-h-10 w-full resize-none bg-transparent px-1 py-2 text-sm outline-none"
        />
        <select
          aria-label="Sources"
          value={selected.length > 0 ? "selected" : "all"}
          onChange={(e) => e.target.value === "all" && setSelected([])}
          className="mb-1 shrink-0 rounded-lg border border-line bg-surface px-2 py-1 text-xs font-medium"
        >
          <option value="all">All sources</option>
          <option value="selected" disabled={selected.length === 0}>
            {selected.length > 0 ? `${selected.length} selected` : "Selected only"}
          </option>
        </select>
        {sendM.isPending ? (
          <button type="button" aria-label="Stop" onClick={() => abortRef.current?.abort()} className="mb-0.5 flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-ink text-white">
            ■
          </button>
        ) : (
          <button type="submit" aria-label="Send" disabled={!canAnswer} className="mb-0.5 flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-brand text-white disabled:opacity-40">
            ↑
          </button>
        )}
      </div>
      {banner && <ErrorBanner>{banner}</ErrorBanner>}
      <div className="mt-1 flex flex-wrap items-center gap-x-3 gap-y-1 border-t border-line/60 pt-1.5 text-xs text-ink-muted">
        <label className="flex items-center gap-1">
          Level
          <select aria-label="Level" value={level} onChange={(e) => setLevel(e.target.value)} className="rounded border border-line bg-surface px-1 py-0.5 text-xs">
            <option value="">Any</option>
            {ASSISTANT_LEVELS.map((l) => (
              <option key={l} value={l}>
                {l}
              </option>
            ))}
          </select>
        </label>
        <label className="flex items-center gap-1">
          <input type="checkbox" checked={general} onChange={(e) => setGeneral(e.target.checked)} />
          Allow general knowledge (labelled)
        </label>
        <span className="ml-auto">{remaining} questions left today</span>
      </div>
    </form>
  );
  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h2 className="text-2xl font-extrabold tracking-tight sm:text-3xl">Hey, {name}! <span aria-hidden="true">👋</span></h2>
          <p className="mt-1 text-sm text-ink-muted">Ask, learn, and explore. Your AI study companion works from your own notes.</p>
        </div>
        <Button variant="secondary" onClick={() => setHistoryOpen(true)} aria-expanded={historyOpen}>
          History
        </Button>
      </div>

      <div role="radiogroup" aria-label="What do you want to do?" className="grid grid-cols-5 gap-1 rounded-2xl border border-line bg-surface p-1 shadow-card">
        {ASSISTANT_MODES.map((m) => (
          <button
            key={m}
            type="button"
            role="radio"
            aria-checked={mode === m}
            aria-label={MODE_LABELS[m]}
            title={MODE_HINTS[m]}
            onClick={() => setMode(m)}
            className={`rounded-xl px-0.5 py-2 text-[11px] font-bold sm:px-1 sm:text-sm ${mode === m ? "bg-brand text-white shadow" : "text-ink-muted hover:bg-soft"}`}
          >
            {SHORT_MODE[m]}
          </button>
        ))}
      </div>

      <div className="grid gap-4 rounded-card border border-line bg-surface p-3 shadow-card lg:grid-cols-[17rem_1fr] lg:p-4">
        <DocPanel selected={selected} setSelected={setSelected} onManage={toggleDocs} />
        <section aria-label="Chat" className="flex min-h-[26rem] min-w-0 flex-col lg:max-h-[calc(100dvh-22rem)] lg:min-h-[30rem]">
          {empty ? (
            <div className="flex min-h-0 flex-1 flex-col items-center overflow-y-auto">
              <div className="my-auto flex w-full flex-col items-center py-4 text-center">
                <div aria-hidden="true" className="mb-3 flex h-16 w-16 items-center justify-center rounded-full bg-tint text-brand">
                  <svg viewBox="0 0 24 24" className="h-8 w-8" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round">
                    <path d="M12 3l1.8 4.7L18.5 9.5l-4.7 1.8L12 16l-1.8-4.7L5.5 9.5l4.7-1.8L12 3z" />
                    <path d="M19 15l.8 2.2L22 18l-2.2.8L19 21l-.8-2.2L16 18l2.2-.8L19 15z" />
                  </svg>
                </div>
                <h3 className="text-xl font-bold">How can I help you today?</h3>
                <p className="mt-1 max-w-md text-sm text-ink-muted">Ask questions, upload notes, or choose a mode to get started.</p>
                <ul className="mt-4 flex flex-wrap justify-center gap-2" aria-label="Suggestions">
                  {suggestions.map((s) => (
                    <li key={s.label}>
                      <button type="button" onClick={() => applySuggestion(s)} className="rounded-full border border-line bg-surface px-3 py-1.5 text-xs font-medium hover:border-brand">
                        {s.label}
                      </button>
                    </li>
                  ))}
                </ul>
                {!canAnswer && (
                  <p role="status" className="mt-4 max-w-xl rounded-lg bg-canvas p-2 text-sm text-ink-muted">
                    The AI assistant is not configured on this server, so questions can&apos;t be answered. Your documents are still searchable.
                  </p>
                )}
              </div>
            </div>
          ) : (
            <div className="min-h-0 flex-1 overflow-y-auto" aria-live="polite">
              <div className="mx-auto max-w-3xl space-y-4 pb-2">
                {msgs.map((m) => (
                  <Message key={m.id} m={m} />
                ))}
                {pending && (
                  <>
                    {!msgs.some((m) => m.role === "user" && m.content === pending) && (
                      <div className="ml-auto max-w-[85%] rounded-lg bg-brand-600 px-3 py-2 text-sm text-white">
                        <p className="whitespace-pre-wrap">{pending}</p>
                      </div>
                    )}
                    {draft ? (
                      <div className="max-w-[90%] rounded-lg border border-line bg-surface px-3 py-2 text-sm" aria-label="Answer in progress">
                        <p className="whitespace-pre-wrap">
                          {draft.replace(/ ?\[\d+\]/g, "")}
                          <span aria-hidden="true" className="ml-0.5 inline-block animate-pulse">▍</span>
                        </p>
                        <p className="mt-1 text-xs text-ink-muted">Sources are checked when the answer finishes.</p>
                      </div>
                    ) : (
                      <p className="text-sm text-ink-muted">Thinking…</p>
                    )}
                  </>
                )}
                <div ref={endRef} />
              </div>
            </div>
          )}
          {!empty && stopped && <p role="status" className="mt-2 text-xs text-ink-muted">Stopped. That answer was not saved and did not use up a question.</p>}
          {!empty && dropped > 0 && <p role="status" className="mt-2 text-xs text-warning">The model referred to {dropped} source{dropped > 1 ? "s" : ""} that do not exist; those references were removed.</p>}
          {!empty && !canAnswer && (
            <p role="status" className="mt-2 rounded-lg bg-canvas p-2 text-sm text-ink-muted">
              The AI assistant is not configured on this server, so questions can&apos;t be answered. Your documents are still searchable.
            </p>
          )}
          <div className="mt-3">{composer}</div>
          <p className="mt-2 text-center text-xs text-ink-muted">Answers are based on your uploaded documents when available, and can be wrong. Check anything important.</p>
        </section>
      </div>

      <QuickActions onUpload={toggleDocs} />

      {historyOpen && (
        <>
          <button type="button" aria-label="Close history" className="fixed inset-0 z-30 bg-black/30" onClick={() => setHistoryOpen(false)} />
          <aside aria-label="History" className="fixed inset-y-0 left-0 z-40 flex w-80 max-w-[90vw] flex-col bg-panel p-3 pt-[76px] shadow-xl">
            <div className="min-h-0 flex-1">
              <History activeId={activeId} onOpen={(id) => { setActiveId(id); setBanner(null); setDropped(0); setStopped(false); setHistoryOpen(false); }} onNew={newChat} onDeleted={(id) => id === activeId && setActiveId(null)} />
            </div>
          </aside>
        </>
      )}
    </div>
  );
}

const SHORT_MODE: Record<ChatMode, string> = { ask: "Ask", explain: "Explain", hint: "Hint", quiz: "Practice", summarise: "Summarise" };

const QUICK: { to: string; label: string }[] = [
  { to: "/practice", label: "Open PracticeLab" },
  { to: "/academics/timetable", label: "View Timetable" },
  { to: "/rooms", label: "Explore Rooms" },
  { to: "/insights", label: "Check Insights" },
];

function QuickActions({ onUpload }: { onUpload: () => void }) {
  const tile = "flex min-h-16 flex-col items-center justify-center gap-1 rounded-xl border border-line bg-surface px-2 py-2 text-center text-xs font-semibold hover:border-brand";
  return (
    <section aria-label="Quick actions" className="rounded-card border border-line bg-surface p-3 shadow-card">
      <h3 className="text-sm font-bold">Quick Actions</h3>
      <div className="mt-2 grid grid-cols-2 gap-2 sm:grid-cols-5">
        <button type="button" onClick={onUpload} className={tile}>
          Upload Notes
        </button>
        {QUICK.map((q) => (
          <Link key={q.to} to={q.to} className={tile}>
            {q.label}
          </Link>
        ))}
      </div>
      <details className="mt-3">
        <summary className="cursor-pointer text-xs font-semibold text-brand">All pages</summary>
        <JumpTo />
      </details>
    </section>
  );
}

const fileSize = (n: number) => (n >= 1 << 20 ? `${(n / (1 << 20)).toFixed(1)} MB` : `${Math.max(1, Math.round(n / 1024))} KB`);

/** The compact document list beside the chat: pick what the assistant may read. Uploading and managing happen in the Documents drawer. */
function DocPanel({ selected, setSelected, onManage }: { selected: string[]; setSelected: (ids: string[]) => void; onManage: () => void }) {
  const docs = useQuery({ queryKey: keys.documents, queryFn: ({ signal }) => listDocuments(signal) });
  const [q, setQ] = useState("");
  const items = (docs.data?.items ?? []).filter((d) => d.title.toLowerCase().includes(q.trim().toLowerCase()));
  const toggle = (id: string) => setSelected(selected.includes(id) ? selected.filter((x) => x !== id) : [...selected, id]);
  return (
    <aside aria-label="Your documents" className="flex min-h-0 flex-col rounded-xl bg-canvas p-3 lg:max-h-[calc(100dvh-22rem)]">
      <div className="flex items-center justify-between gap-2">
        <h3 className="text-sm font-bold">Your Documents</h3>
        <button type="button" onClick={onManage} className="rounded-lg bg-tint px-2.5 py-1 text-xs font-bold text-brand">
          + Upload
        </button>
      </div>
      <input aria-label="Search your documents" value={q} onChange={(e) => setQ(e.target.value)} placeholder="Search documents…" className="mt-2 w-full rounded-lg border border-line bg-surface px-3 py-1.5 text-sm" />
      <ul className="mt-2 min-h-0 flex-1 space-y-1 overflow-y-auto">
        {docs.isPending && <li className="px-1 text-xs text-ink-muted">Loading…</li>}
        {docs.isError && <li className="px-1 text-xs text-danger">{describeError(docs.error).banner}</li>}
        {items.map((d) => {
          const on = selected.includes(d.id);
          return (
            <li key={d.id}>
              <button type="button" aria-pressed={on} aria-label={`${on ? "Stop using" : "Use"} ${d.title} as a source`} onClick={() => toggle(d.id)} className={`flex w-full items-center gap-2 rounded-lg px-2 py-2 text-left ${on ? "bg-tint" : "hover:bg-soft"}`}>
                <span aria-hidden="true" className="flex h-8 w-8 shrink-0 items-center justify-center rounded-md bg-surface text-[10px] font-extrabold text-brand">
                  {d.filename.split(".").pop()?.slice(0, 4).toUpperCase() || "DOC"}
                </span>
                <span className="min-w-0 flex-1">
                  <span className="block truncate text-sm font-medium">{d.title}</span>
                  <span className="block text-xs text-ink-muted">{fileSize(d.size_bytes)}</span>
                </span>
                {on && <span aria-hidden="true" className="text-brand">✓</span>}
              </button>
            </li>
          );
        })}
      </ul>
      {docs.isSuccess && (docs.data?.items.length ?? 0) === 0 && <p className="mt-2 text-xs text-ink-muted">No documents yet. Use “+ Upload” to add your notes.</p>}
      {docs.isSuccess && (docs.data?.items.length ?? 0) > 0 && items.length === 0 && <p className="mt-2 text-xs text-ink-muted">No document matches.</p>}
      <button type="button" onClick={onManage} className="mt-2 text-left text-xs font-semibold text-brand underline">
        Manage documents (OCR, reprocess, delete)
      </button>
    </aside>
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

export function AssistantPage({ displayName }: { displayName?: string }) {
  const qc = useQueryClient();
  const first = displayName?.trim().split(/\s+/)[0] || "there";
  const status = useQuery({ queryKey: keys.status, queryFn: ({ signal }) => getStatus(signal) });
  const [selected, setSelected] = useState<string[]>([]);
  const [docsOpen, setDocsOpen] = useState(false);
  return (
    <main className="mx-auto max-w-[1200px] px-3 py-4 sm:px-5 lg:px-7">
      <h1 className="sr-only">AI Study Assistant</h1>
      {status.isPending && <p className="mt-4 text-sm text-ink-muted">Loading…</p>}
      {status.isError && <ErrorBanner>{describeError(status.error).banner}</ErrorBanner>}
      {status.data && !status.data.consent && (
        <div className="mt-4">
          <Consent onDone={() => void qc.invalidateQueries({ queryKey: keys.status })} />
        </div>
      )}
      {status.data?.consent && (
        <>
          <Chat name={first} selected={selected} setSelected={setSelected} canAnswer={status.data.generation} remaining={status.data.daily_remaining} docsOpen={docsOpen} toggleDocs={() => setDocsOpen((v) => !v)} />
          {/* The full document tools (upload, excerpts, OCR, reprocess, delete, excerpt search) in a slide-over. Always mounted so uploads and selections persist. */}
          <aside aria-label="Documents" className={`${docsOpen ? "fixed inset-y-0 right-0 z-40 block w-[min(26rem,100vw)] overflow-y-auto bg-canvas p-3 pt-[76px] shadow-xl" : "hidden"}`}>
            <div className="space-y-4">
              <button type="button" className="rounded-lg border border-line px-3 py-1.5 text-sm font-medium" onClick={() => setDocsOpen(false)}>
                Close documents
              </button>
              <Documents selected={selected} setSelected={setSelected} />
              <SearchBox selected={selected} />
            </div>
          </aside>
          {docsOpen && <button type="button" aria-label="Close documents panel" className="fixed inset-0 z-30 bg-black/30" onClick={() => setDocsOpen(false)} />}
        </>
      )}
    </main>
  );
}
