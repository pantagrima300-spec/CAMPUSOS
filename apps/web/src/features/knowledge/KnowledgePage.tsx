import {
  EDGE_KINDS, EDGE_KIND_LABELS, NODE_KINDS, NODE_KIND_LABELS, REVIEW_STATUS_LABELS, buildTree, describeConfidence, edgeInputSchema, graphImportInputSchema, nodeInputSchema,
  type KnowledgeEdge, type KnowledgeGraph, type KnowledgeNode, type TreeItem,
} from "@campusos/api-contracts";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState, type FormEvent } from "react";
import { Button, Card, EmptyState, ErrorBanner, Field, PageHeader, Select } from "../../components/ui";
import { describeError, validate, type FieldErrors } from "../../lib/forms";
import { keys as acadKeys, listSubjects } from "../academics/api";
import { GraphView } from "./GraphView";
import { NodePanel } from "./NodePanel";
import { bulk, createEdge, createNode, deleteEdge, deleteNode, getGaps, getGraph, getPrereqs, getRecs, importText, keys, setEdgeStatus, setNodeStatus } from "./api";

const badge = (status: string) =>
  `rounded-full px-2 py-0.5 text-xs font-bold ${status === "suggested" ? "bg-warn-bg text-warn" : status === "rejected" ? "bg-danger-bg text-danger" : "bg-ok-bg text-ok"}`;

function Prereqs({ nodeId }: { nodeId: string }) {
  const q = useQuery({ queryKey: keys.prereqs(nodeId), queryFn: ({ signal }) => getPrereqs(nodeId, signal) });
  if (q.isPending) return <p className="text-xs text-muted">Loading…</p>;
  if (q.isError) return <p className="text-xs text-danger">Could not load prerequisites.</p>;
  if (q.data.length === 0) return <p className="text-xs text-muted">No confirmed prerequisites.</p>;
  return (
    <ul className="mt-1 space-y-0.5 text-xs">
      {q.data.map((p) => <li key={p.node.id} style={{ paddingLeft: (p.depth - 1) * 12 }}>Needs <span className="font-bold">{p.node.title}</span>{p.topic_status ? ` (planner: ${p.topic_status.replace("_", " ")})` : " (not linked to a planner topic)"}</li>)}
    </ul>
  );
}

function Row({ item, depth, act, showPre, setShowPre }: { item: TreeItem; depth: number; act: Actions; showPre: string | null; setShowPre: (id: string | null) => void }) {
  const n = item.node;
  return (
    <li>
      <div className="flex flex-wrap items-center gap-2 rounded-lg border border-line bg-panel px-3 py-2" style={{ marginLeft: depth * 20 }}>
        <span className="text-xs font-bold uppercase text-muted">{NODE_KIND_LABELS[n.kind]}</span>
        <span className="font-semibold">{n.title}</span>
        <span className={badge(n.status)}>{REVIEW_STATUS_LABELS[n.status]}</span>
        {n.origin === "extracted" && n.confidence !== null && n.status === "suggested" && <span className="text-xs text-muted">from your text: {describeConfidence(n.confidence)}</span>}
        {n.topic_id && <span className="text-xs text-muted">linked to a planner topic</span>}
        <span className="ml-auto flex gap-1">
          {n.status === "suggested" && <Button variant="secondary" aria-label={`Confirm ${n.title}`} onClick={() => act.node(n.id, "confirmed")}>Confirm</Button>}
          {n.status === "suggested" && <Button variant="secondary" aria-label={`Reject ${n.title}`} onClick={() => act.node(n.id, "rejected")}>Reject</Button>}
          <Button variant="secondary" aria-label={`Details of ${n.title}`} onClick={() => act.select(n.id)}>Details</Button>
          <Button variant="secondary" aria-label={`Prerequisites of ${n.title}`} onClick={() => setShowPre(showPre === n.id ? null : n.id)}>Prerequisites</Button>
          <Button variant="secondary" aria-label={`Delete ${n.title}`} onClick={() => { if (window.confirm(`Delete "${n.title}" and its relationships?`)) act.remove(n.id); }}>Delete</Button>
        </span>
      </div>
      {showPre === n.id && <div style={{ marginLeft: depth * 20 + 12 }}><Prereqs nodeId={n.id} /></div>}
      {item.children.length > 0 && <ul className="mt-1 space-y-1">{item.children.map((c) => <Row key={c.node.id} item={c} depth={depth + 1} act={act} showPre={showPre} setShowPre={setShowPre} />)}</ul>}
    </li>
  );
}

interface Actions { node: (id: string, s: "confirmed" | "rejected") => void; remove: (id: string) => void; select: (id: string) => void }

function AddNode({ subjectId, nodes, onDone }: { subjectId: string; nodes: KnowledgeNode[]; onDone: () => void }) {
  const qc = useQueryClient();
  const [v, setV] = useState({ kind: "topic", title: "", parent_id: "" });
  const [errors, setErrors] = useState<FieldErrors>({});
  const [banner, setBanner] = useState<string | null>(null);
  const save = useMutation({
    mutationFn: createNode,
    onSuccess: async () => { await qc.invalidateQueries({ queryKey: keys.all }); onDone(); },
    onError: (e) => { const d = describeError(e); setErrors(d.fields); setBanner(d.banner); },
  });
  function submit(e: FormEvent) {
    e.preventDefault();
    setBanner(null);
    const r = validate(nodeInputSchema, { subject_id: subjectId, kind: v.kind, title: v.title, parent_id: v.parent_id || null });
    if (r.errors) return setErrors(r.errors);
    setErrors({});
    save.mutate(r.data);
  }
  return (
    <Card>
      <form onSubmit={submit} noValidate aria-label="Add item" className="space-y-3">
        {banner && <ErrorBanner>{banner}</ErrorBanner>}
        <div className="grid gap-3 sm:grid-cols-3">
          <Select label="Type" value={v.kind} onChange={(e) => setV({ ...v, kind: e.target.value })}>{NODE_KINDS.map((k) => <option key={k} value={k}>{NODE_KIND_LABELS[k]}</option>)}</Select>
          <Field label="Title" value={v.title} onChange={(e) => setV({ ...v, title: e.target.value })} error={errors.title} />
          <Select label="Inside (optional)" value={v.parent_id} onChange={(e) => setV({ ...v, parent_id: e.target.value })} error={errors.parent_id}>
            <option value="">Nothing (top level)</option>
            {nodes.filter((n) => n.status !== "rejected").map((n) => <option key={n.id} value={n.id}>{n.title}</option>)}
          </Select>
        </div>
        <div className="flex gap-2"><Button type="submit" disabled={save.isPending}>Add item</Button><Button type="button" variant="secondary" onClick={onDone}>Cancel</Button></div>
      </form>
    </Card>
  );
}

function Relationships({ g }: { g: KnowledgeGraph }) {
  const qc = useQueryClient();
  const all = [...g.nodes, ...g.external].filter((n) => n.status !== "rejected");
  const title = (id: string) => [...g.nodes, ...g.external].find((n) => n.id === id)?.title ?? "?";
  const [v, setV] = useState({ from_id: "", kind: "REQUIRES", to_id: "" });
  const [errors, setErrors] = useState<FieldErrors>({});
  const refresh = () => qc.invalidateQueries({ queryKey: keys.all });
  const add = useMutation({ mutationFn: createEdge, onSuccess: async () => { setV({ from_id: "", kind: "REQUIRES", to_id: "" }); await refresh(); }, onError: (e) => setErrors({ form: describeError(e).banner ?? Object.values(describeError(e).fields)[0] ?? "Could not add." }) });
  const review = useMutation({ mutationFn: ({ id, s }: { id: string; s: "confirmed" | "rejected" }) => setEdgeStatus(id, s), onSuccess: refresh, onError: (e) => setErrors({ form: describeError(e).banner ?? "Could not update." }) });
  const del = useMutation({ mutationFn: deleteEdge, onSuccess: refresh });
  const edges = g.edges.filter((e: KnowledgeEdge) => e.kind !== "CONTAINS");
  return (
    <section aria-labelledby="rels" className="space-y-3">
      <h2 id="rels" className="text-lg font-extrabold">Relationships</h2>
      <p className="text-sm text-muted">"Requires" means you should understand the second item first. It can link items in different subjects. Only confirmed relationships are used to look for gaps.</p>
      {errors.form && <ErrorBanner>{errors.form}</ErrorBanner>}
      <Card>
        <form aria-label="Add relationship" noValidate className="grid items-end gap-3 sm:grid-cols-4" onSubmit={(e) => {
          e.preventDefault();
          const r = validate(edgeInputSchema, v);
          if (r.errors) return setErrors({ form: Object.values(r.errors)[0] ?? "Check the form." });
          setErrors({});
          add.mutate(r.data);
        }}>
          <Select label="This item" value={v.from_id} onChange={(e) => setV({ ...v, from_id: e.target.value })}><option value="">Choose…</option>{all.map((n) => <option key={n.id} value={n.id}>{n.title}</option>)}</Select>
          <Select label="Relationship" value={v.kind} onChange={(e) => setV({ ...v, kind: e.target.value })}>{EDGE_KINDS.filter((k) => k !== "CONTAINS").map((k) => <option key={k} value={k}>{EDGE_KIND_LABELS[k]}</option>)}</Select>
          <Select label="That item" value={v.to_id} onChange={(e) => setV({ ...v, to_id: e.target.value })}><option value="">Choose…</option>{all.map((n) => <option key={n.id} value={n.id}>{n.title}</option>)}</Select>
          <Button type="submit" disabled={add.isPending}>Add relationship</Button>
        </form>
      </Card>
      {edges.length === 0 ? <EmptyState>No relationships yet.</EmptyState> : (
        <ul className="space-y-1">
          {edges.map((e) => (
            <li key={e.id} className="flex flex-wrap items-center gap-2 rounded-lg border border-line bg-panel px-3 py-2 text-sm">
              <span className="font-semibold">{title(e.from_id)}</span> {EDGE_KIND_LABELS[e.kind].toLowerCase()} <span className="font-semibold">{title(e.to_id)}</span>
              <span className={badge(e.status)}>{REVIEW_STATUS_LABELS[e.status]}</span>
              <span className="ml-auto flex gap-1">
                {e.status !== "confirmed" && <Button variant="secondary" aria-label={`Confirm ${title(e.from_id)} ${e.kind} ${title(e.to_id)}`} onClick={() => review.mutate({ id: e.id, s: "confirmed" })}>Confirm</Button>}
                {e.status === "suggested" && <Button variant="secondary" aria-label={`Reject ${title(e.from_id)} ${e.kind} ${title(e.to_id)}`} onClick={() => review.mutate({ id: e.id, s: "rejected" })}>Reject</Button>}
                <Button variant="secondary" aria-label={`Remove relationship ${title(e.from_id)} ${e.kind} ${title(e.to_id)}`} onClick={() => del.mutate(e.id)}>Remove</Button>
              </span>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

function Recs({ subjectId, onSelect }: { subjectId: string; onSelect: (id: string) => void }) {
  const q = useQuery({ queryKey: keys.recs(subjectId), queryFn: ({ signal }) => getRecs(subjectId, signal) });
  if (q.isPending || q.isError) return null;
  return (
    <section aria-labelledby="recs" className="space-y-2">
      <h2 id="recs" className="text-lg font-extrabold">Worth doing next</h2>
      {q.data.recommendations.length === 0 ? <EmptyState>Nothing to suggest from the structure you have confirmed.</EmptyState> : (
        <ul className="space-y-2">
          {q.data.recommendations.map((r) => (
            <li key={r.id} className="flex flex-wrap items-center gap-3 rounded-card border border-line bg-panel p-3 shadow-card">
              <div className="min-w-0 flex-1"><p className="font-semibold">{r.title}</p><p className="text-sm text-muted">{r.reason}</p></div>
              <Button variant="secondary" aria-label={`Open ${r.title}`} onClick={() => onSelect(r.node_id)}>Open</Button>
            </li>
          ))}
        </ul>
      )}
      <ul className="space-y-0.5 text-xs text-muted">{q.data.notes.map((n) => <li key={n}>{n}</li>)}</ul>
    </section>
  );
}

function Gaps({ subjectId }: { subjectId: string }) {
  const q = useQuery({ queryKey: keys.gaps(subjectId), queryFn: ({ signal }) => getGaps(subjectId, signal) });
  if (q.isPending || q.isError) return null;
  return (
    <section aria-labelledby="gaps" className="space-y-2">
      <h2 id="gaps" className="text-lg font-extrabold">Possible prerequisite gaps</h2>
      {q.data.gaps.length === 0 ? <EmptyState>No gaps found among your confirmed relationships.</EmptyState> : (
        <ul className="space-y-2">{q.data.gaps.map((x) => <li key={x.node.id + x.prerequisite.id} className="rounded-card border border-line bg-panel p-3 text-sm shadow-card">{x.reason}</li>)}</ul>
      )}
      <ul className="space-y-0.5 text-xs text-muted">{q.data.notes.map((n) => <li key={n}>{n}</li>)}{q.data.unlinked_prerequisites > 0 && <li>{q.data.unlinked_prerequisites} confirmed prerequisite(s) are not linked to a planner topic, so nothing is known about them.</li>}</ul>
    </section>
  );
}

export function KnowledgePage() {
  const qc = useQueryClient();
  const subjects = useQuery({ queryKey: acadKeys.subjects, queryFn: ({ signal }) => listSubjects(signal) });
  const [picked, setPicked] = useState("");
  const subjectId = picked || subjects.data?.[0]?.id || "";
  const graph = useQuery({ queryKey: keys.graph(subjectId), queryFn: ({ signal }) => getGraph(subjectId, signal), enabled: !!subjectId });
  const [text, setText] = useState("");
  const [textErr, setTextErr] = useState<string | undefined>();
  const [note, setNote] = useState<string | null>(null);
  const [adding, setAdding] = useState(false);
  const [showPre, setShowPre] = useState<string | null>(null);
  const [view, setView] = useState<"outline" | "graph">("outline");
  const [selected, setSelected] = useState<string | null>(null);
  const refresh = () => qc.invalidateQueries({ queryKey: keys.all });
  const imp = useMutation({
    mutationFn: () => importText(subjectId, text),
    onSuccess: async (r) => { setText(""); setNote(`Added ${r.created_nodes} suggested item(s) and ${r.created_edges} placement(s)${r.linked_topics ? `, ${r.linked_topics} linked to planner topics by name` : ""}. ${r.skipped} line(s) skipped (blank, duplicate or too long). Review them below.`); await refresh(); },
    onError: (e) => setTextErr(describeError(e).fields.text ?? describeError(e).banner ?? "Could not import."),
  });
  const mass = useMutation({ mutationFn: (a: "confirm_suggested" | "discard_suggested") => bulk(subjectId, a), onSuccess: refresh });
  const nodeStatus = useMutation({ mutationFn: ({ id, s }: { id: string; s: "confirmed" | "rejected" }) => setNodeStatus(id, s), onSuccess: refresh });
  const remove = useMutation({ mutationFn: deleteNode, onSuccess: refresh });
  const act: Actions = { node: (id, s) => nodeStatus.mutate({ id, s }), remove: (id) => remove.mutate(id), select: (id) => setSelected(id) };
  const g = graph.data;
  const selectedNode = g?.nodes.find((n) => n.id === selected) ?? null;
  const suggested = g ? g.nodes.filter((n) => n.status === "suggested").length : 0;
  const err = mass.error ?? nodeStatus.error ?? remove.error;

  return (
    <main className="mx-auto max-w-6xl space-y-6 px-4 py-6 sm:px-6 lg:px-7">
      <PageHeader eyebrow="CampusOS / Learning" title="Knowledge Graph" subtitle="The structure of each subject as you understand it: units, topics, and what depends on what. Suggestions from your pasted syllabus are only that until you confirm them. Nothing here is an official syllabus." />
      {subjects.isSuccess && subjects.data.length === 0 ? <EmptyState>Add a subject in Academics first, then build its graph here.</EmptyState> : (
        <>
          <div className="w-64"><Select label="Subject" value={subjectId} onChange={(e) => { setPicked(e.target.value); setShowPre(null); setSelected(null); }}>{subjects.data?.map((s) => <option key={s.id} value={s.id}>{s.name}</option>)}</Select></div>
          {graph.isError && <ErrorBanner>{describeError(graph.error).banner ?? "Could not load."}</ErrorBanner>}
          {err && <ErrorBanner>{describeError(err).banner ?? "Could not save."}</ErrorBanner>}

          <Card>
            <h2 className="font-extrabold">Suggest a structure from your syllabus text</h2>
            <p className="text-sm text-muted">Paste the syllabus. Lines like "Unit 2: Trees", numbering ("1.", "1.1") and indentation are used to guess units, topics and subtopics. Nothing else is guessed, and every result waits for your review.</p>
            <form noValidate className="mt-3 space-y-2" aria-label="Import syllabus" onSubmit={(e) => {
              e.preventDefault();
              setNote(null);
              const r = validate(graphImportInputSchema, { subject_id: subjectId, text });
              if (r.errors) return setTextErr(r.errors.text ?? r.errors.subject_id);
              setTextErr(undefined);
              imp.mutate();
            }}>
              <label htmlFor="syl" className="block text-sm font-bold">Syllabus text</label>
              <textarea id="syl" rows={6} value={text} onChange={(e) => setText(e.target.value)} aria-invalid={textErr ? true : undefined} className="block w-full rounded-lg border border-line bg-soft px-3 py-2 text-sm aria-[invalid=true]:border-danger" />
              {textErr && <p className="text-xs font-medium text-danger">{textErr}</p>}
              <Button type="submit" disabled={imp.isPending || !subjectId}>Suggest structure</Button>
            </form>
            {note && <p role="status" className="mt-2 text-sm">{note}</p>}
          </Card>

          {g && (
            <section aria-labelledby="outline" className="space-y-3">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <h2 id="outline" className="text-lg font-extrabold">Outline</h2>
                <div className="flex flex-wrap gap-2">
                  {suggested > 0 && <Button variant="secondary" onClick={() => mass.mutate("confirm_suggested")}>Confirm all {suggested} suggested</Button>}
                  {suggested > 0 && <Button variant="secondary" onClick={() => { if (window.confirm(`Discard ${suggested} suggested item(s)?`)) mass.mutate("discard_suggested"); }}>Discard suggestions</Button>}
                  <Button onClick={() => setAdding(true)}>Add item</Button>
                </div>
              </div>
              {adding && <AddNode subjectId={subjectId} nodes={g.nodes} onDone={() => setAdding(false)} />}
              <div className="flex gap-2" role="group" aria-label="View">
                <Button variant={view === "outline" ? "primary" : "secondary"} aria-pressed={view === "outline"} onClick={() => setView("outline")}>Outline</Button>
                <Button variant={view === "graph" ? "primary" : "secondary"} aria-pressed={view === "graph"} onClick={() => setView("graph")}>Graph</Button>
              </div>
              {selectedNode && <NodePanel key={selectedNode.id} node={selectedNode} onClose={() => setSelected(null)} />}
              {g.nodes.filter((n) => n.status !== "rejected").length === 0 ? <EmptyState>Nothing here yet. Paste your syllabus above or add an item.</EmptyState> : view === "graph" ? (
                <GraphView graph={g} selected={selected} onSelect={setSelected} />
              ) : (
                <ul className="space-y-1">{buildTree(g).map((t) => <Row key={t.node.id} item={t} depth={0} act={act} showPre={showPre} setShowPre={setShowPre} />)}</ul>
              )}
              <Relationships g={g} />
              <Recs subjectId={subjectId} onSelect={setSelected} />
              <Gaps subjectId={subjectId} />
            </section>
          )}
        </>
      )}
    </main>
  );
}
