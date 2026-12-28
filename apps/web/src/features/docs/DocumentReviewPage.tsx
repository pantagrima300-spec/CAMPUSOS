import { DOC_TYPES, DOC_TYPE_LABELS, PAGE_FLAG_LABELS, buildOutlineText, pendingCount, type DocDetail, type DocItem } from "@campusos/api-contracts";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { Button, Card, EmptyState, ErrorBanner, Field, PageHeader, Select } from "../../components/ui";
import { describeError } from "../../lib/forms";
import { keys as acadKeys, listSubjects } from "../academics/api";
import { importText } from "../knowledge/api";
import { analyseDoc, getDoc, keys, listDocs, markReviewed, patchItem, setDocType } from "./api";

const pct = (v: number) => `${Math.round(v * 100)}%`;
const STATUS_LABEL: Record<string, string> = { not_analysed: "Not analysed", needs_review: "Needs your review", ready: "Reviewed" };

function ItemRow({ item, onChange }: { item: DocItem; onChange: (id: string, body: { status: "confirmed" | "rejected" | "suggested" } | { value: string }) => void }) {
  const [editing, setEditing] = useState(false);
  const [draft, setDraft] = useState(item.value);
  const decided = item.status !== "suggested";
  return (
    <li className="py-2 text-sm">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <span className={item.status === "rejected" ? "line-through text-muted" : "font-bold"}>{item.level === "subtopic" ? "↳ " : ""}{item.value}</span>
          {item.label && <span className="ml-2 text-xs text-muted">{item.label.replace("_", " ")}</span>}
          <p className="text-xs text-muted">
            {item.page_number ? `page ${item.page_number} · ` : ""}{item.method} · clarity {pct(item.confidence)} · {item.status}
            {item.original_value ? ` (was “${item.original_value}”)` : ""}
          </p>
        </div>
        {editing ? (
          <div className="flex items-end gap-2">
            <Field label="Corrected value" value={draft} maxLength={300} onChange={(e) => setDraft(e.target.value)} />
            <Button onClick={() => { onChange(item.id, { value: draft }); setEditing(false); }}>Save</Button>
            <Button variant="secondary" onClick={() => setEditing(false)}>Cancel</Button>
          </div>
        ) : (
          <div className="flex flex-wrap gap-2">
            {!decided && <Button variant="secondary" aria-label={`Confirm ${item.value}`} onClick={() => onChange(item.id, { status: "confirmed" })}>Confirm</Button>}
            {!decided && <Button variant="secondary" aria-label={`Reject ${item.value}`} onClick={() => onChange(item.id, { status: "rejected" })}>Reject</Button>}
            <Button variant="secondary" aria-label={`Correct ${item.value}`} onClick={() => { setDraft(item.value); setEditing(true); }}>Correct</Button>
            {decided && <Button variant="secondary" aria-label={`Undo ${item.value}`} onClick={() => onChange(item.id, { status: "suggested" })}>Undo</Button>}
          </div>
        )}
      </div>
    </li>
  );
}

function Detail({ id }: { id: string }) {
  const qc = useQueryClient();
  const q = useQuery({ queryKey: keys.one(id), queryFn: ({ signal }) => getDoc(id, signal) });
  const subjects = useQuery({ queryKey: acadKeys.subjects, queryFn: ({ signal }) => listSubjects(signal) });
  const [subject, setSubject] = useState("");
  const [banner, setBanner] = useState<string | null>(null);
  const [sent, setSent] = useState<string | null>(null);
  const store = (d: DocDetail) => {
    qc.setQueryData(keys.one(id), d);
    void qc.invalidateQueries({ queryKey: keys.list });
  };
  const fail = (e: unknown) => setBanner(describeError(e).banner ?? "That could not be saved.");
  const analyse = useMutation({ mutationFn: () => analyseDoc(id), onSuccess: store, onError: fail });
  const retype = useMutation({ mutationFn: (t: string) => setDocType(id, t), onSuccess: store, onError: fail });
  const review = useMutation({ mutationFn: () => markReviewed(id), onSuccess: store, onError: fail });
  const item = useMutation({
    mutationFn: (v: { id: string; body: { status: "confirmed" | "rejected" | "suggested" } | { value: string } }) => patchItem(v.id, v.body),
    onSuccess: () => void qc.invalidateQueries({ queryKey: keys.one(id) }).then(() => qc.invalidateQueries({ queryKey: keys.list })),
    onError: fail,
  });
  const send = useMutation({
    mutationFn: (v: { subject: string; text: string }) => importText(v.subject, v.text),
    onSuccess: (r) => setSent(`Added ${r.created_nodes} topic${r.created_nodes === 1 ? "" : "s"} to your Knowledge Graph (${r.skipped} skipped).`),
    onError: fail,
  });
  if (q.isPending) return <p role="status" className="text-sm text-muted">Loading…</p>;
  if (q.isError) return <ErrorBanner>Could not load this document.</ErrorBanner>;
  const d = q.data;
  const onItem = (iid: string, body: { status: "confirmed" | "rejected" | "suggested" } | { value: string }) => item.mutate({ id: iid, body });
  const group = (kind: DocItem["kind"]) => d.items.filter((i) => i.kind === kind);
  const outline = buildOutlineText(d.items);
  const subjectId = subject || subjects.data?.[0]?.id || "";

  return (
    <div className="space-y-4">
      {banner && <ErrorBanner>{banner}</ErrorBanner>}
      <Card>
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div>
            <h2 className="text-lg font-extrabold">{d.title}</h2>
            <p className="text-sm text-muted">{d.filename} · {d.page_count} page{d.page_count === 1 ? "" : "s"} · {STATUS_LABEL[d.status]}</p>
          </div>
          <Button onClick={() => analyse.mutate()} disabled={analyse.isPending}>{d.analysed ? "Analyse again" : "Analyse this document"}</Button>
        </div>
        <p className="mt-2 text-xs text-muted">{d.statement}</p>
      </Card>

      {!d.analysed ? (
        <EmptyState>This document has not been analysed yet.</EmptyState>
      ) : (
        <>
          <Card>
            <h3 className="font-extrabold">What kind of document is it?</h3>
            <p className="mt-1 text-sm">
              {DOC_TYPE_LABELS[d.doc_type as keyof typeof DOC_TYPE_LABELS] ?? d.doc_type} — {d.doc_type_method === "student" ? "set by you" : `guessed by rules, evidence strength ${pct(d.doc_type_confidence)}`}
            </p>
            {d.doc_type_evidence.length > 0 && <p className="text-xs text-muted">Matched: {d.doc_type_evidence.map((e) => `“${e.term}” ×${e.count}`).join(", ")}</p>}
            <div className="mt-2 w-56">
              <Select label="Change the type" value={d.doc_type} onChange={(e) => retype.mutate(e.target.value)}>
                {DOC_TYPES.map((t) => <option key={t} value={t}>{DOC_TYPE_LABELS[t]}</option>)}
              </Select>
            </div>
          </Card>

          <Card>
            <h3 className="font-extrabold">How readable is the text?</h3>
            <p className="mt-1 text-sm">Overall {pct(d.text_confidence)}. This measures whether the text looks like readable words, not whether it is correct.</p>
            <ul className="mt-2 text-sm">
              {d.pages.map((p) => (
                <li key={p.page_number}>
                  Page {p.page_number}: {pct(p.confidence)} ({p.chars} characters, {p.method})
                  {p.flags.map((f) => <span key={f} className="ml-2 rounded bg-soft px-1.5 py-0.5 text-xs">{PAGE_FLAG_LABELS[f] ?? f}</span>)}
                </li>
              ))}
            </ul>
          </Card>

          {(["metadata", "syllabus_item", "heading"] as const).map((k) => {
            const rows = group(k);
            if (rows.length === 0) return null;
            const title = { metadata: "Details found", syllabus_item: "Suggested topic outline", heading: "Headings found" }[k];
            return (
              <Card key={k}>
                <h3 className="font-extrabold">{title}</h3>
                {k === "metadata" && <p className="text-xs text-muted">Text patterns only; they are not checked against any record.</p>}
                <ul className="mt-1 divide-y divide-line">{rows.map((i) => <ItemRow key={i.id} item={i} onChange={onItem} />)}</ul>
              </Card>
            );
          })}

          <Card>
            <h3 className="font-extrabold">Use the confirmed outline</h3>
            {outline === "" ? (
              <p className="text-sm text-muted">Confirm or correct some outline items above to add them to your Knowledge Graph. Suggested and rejected items are never used.</p>
            ) : (
              <div className="mt-2 flex flex-wrap items-end gap-3">
                <div className="w-64">
                  <Select label="Add to the graph of" value={subjectId} onChange={(e) => setSubject(e.target.value)}>
                    {subjects.data?.map((s) => <option key={s.id} value={s.id}>{s.name}</option>)}
                  </Select>
                </div>
                <Button disabled={!subjectId || send.isPending} onClick={() => { setSent(null); send.mutate({ subject: subjectId, text: outline }); }}>Add confirmed topics to the graph</Button>
              </div>
            )}
            {sent && <p role="status" className="mt-2 text-sm font-bold">{sent}</p>}
          </Card>

          <div className="flex items-center gap-3">
            <Button variant="secondary" onClick={() => review.mutate()} disabled={review.isPending}>Mark as reviewed</Button>
            <span className="text-xs text-muted">{pendingCount(d.items)} item{pendingCount(d.items) === 1 ? "" : "s"} still waiting for a decision</span>
          </div>
        </>
      )}
    </div>
  );
}

export function DocumentReviewPage() {
  const list = useQuery({ queryKey: keys.list, queryFn: ({ signal }) => listDocs(signal) });
  const [selected, setSelected] = useState<string | null>(null);
  if (list.isPending) return <p role="status" className="text-sm text-muted">Loading…</p>;
  if (list.isError) return <ErrorBanner>Could not load your documents.</ErrorBanner>;
  return (
    <main className="mx-auto max-w-6xl space-y-4 px-4 py-6 sm:px-6 lg:px-7">
      <PageHeader eyebrow="CampusOS / Learning" title="Document review" subtitle="Check what CampusOS found in your uploaded documents. Nothing is used elsewhere until you confirm it." />
      <Card>
        <h2 className="text-lg font-extrabold">Your documents</h2>
        {list.data.items.length === 0 ? (
          <div className="mt-2"><EmptyState>No documents yet. Upload notes or a syllabus in the AI Study Assistant first.</EmptyState></div>
        ) : (
          <ul className="mt-2 divide-y divide-line">
            {list.data.items.map((s) => (
              <li key={s.document_id} className="flex flex-wrap items-center justify-between gap-2 py-2 text-sm">
                <span>
                  <strong>{s.title}</strong> · {STATUS_LABEL[s.status]}
                  {s.doc_type ? ` · ${DOC_TYPE_LABELS[s.doc_type as keyof typeof DOC_TYPE_LABELS] ?? s.doc_type}` : ""}
                  {s.pending_items > 0 ? ` · ${s.pending_items} to review` : ""}
                </span>
                <Button variant="secondary" aria-pressed={selected === s.document_id} onClick={() => setSelected(s.document_id)}>{selected === s.document_id ? "Showing" : "Open"}</Button>
              </li>
            ))}
          </ul>
        )}
      </Card>
      {selected && <Detail key={selected} id={selected} />}
    </main>
  );
}
