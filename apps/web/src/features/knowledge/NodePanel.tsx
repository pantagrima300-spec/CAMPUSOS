import { LINK_RELATION_LABELS, NODE_KIND_LABELS, type KnowledgeNode } from "@campusos/api-contracts";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Button, Card, ErrorBanner } from "../../components/ui";
import { describeError } from "../../lib/forms";
import { addLink, deleteLink, getLinks, getSuggestions, keys } from "./api";

/** Documents and questions the student has attached to one node, plus word-match suggestions to attach. */
export function NodePanel({ node, onClose }: { node: KnowledgeNode; onClose: () => void }) {
  const qc = useQueryClient();
  const links = useQuery({ queryKey: keys.links(node.id), queryFn: ({ signal }) => getLinks(node.id, signal) });
  const sugg = useQuery({ queryKey: keys.suggestions(node.id), queryFn: ({ signal }) => getSuggestions(node.id, signal) });
  const refresh = () => qc.invalidateQueries({ queryKey: keys.all });
  const attach = useMutation({ mutationFn: (t: { document_id: string } | { question_id: string }) => addLink(node.id, t), onSuccess: refresh });
  const detach = useMutation({ mutationFn: deleteLink, onSuccess: refresh });
  const err = attach.error ?? detach.error;
  return (
    <Card>
      <div className="flex items-start justify-between gap-2">
        <div>
          <h3 className="font-extrabold">{node.title}</h3>
          <p className="text-xs text-muted">{NODE_KIND_LABELS[node.kind]} · {node.status}{node.topic_id ? " · linked to a planner topic" : ""}</p>
        </div>
        <Button variant="secondary" onClick={onClose}>Close</Button>
      </div>
      {err && <div className="mt-2"><ErrorBanner>{describeError(err).banner ?? "Could not save."}</ErrorBanner></div>}
      <div className="mt-3 grid gap-4 md:grid-cols-2">
        <section aria-label="Linked material">
          <h4 className="font-bold">Linked</h4>
          {links.isPending ? <p className="text-sm text-muted">Loading…</p> : links.isError ? <p className="text-sm text-danger">Could not load links.</p> : links.data.documents.length + links.data.questions.length === 0 ? (
            <p className="text-sm text-muted">Nothing linked yet.</p>
          ) : (
            <ul className="space-y-1 text-sm">
              {links.data.documents.map((d) => <li key={d.link_id} className="flex items-center gap-2"><span><b>{LINK_RELATION_LABELS.EXPLAINED_BY}:</b> {d.title}</span><button className="ml-auto text-xs font-bold text-danger underline" aria-label={`Unlink ${d.title}`} onClick={() => detach.mutate(d.link_id)}>Unlink</button></li>)}
              {links.data.questions.map((q) => <li key={q.link_id} className="flex items-center gap-2"><span><b>{LINK_RELATION_LABELS[q.relation] ?? q.relation}:</b> {q.prompt}</span><button className="ml-auto text-xs font-bold text-danger underline" aria-label={`Unlink ${q.prompt}`} onClick={() => detach.mutate(q.link_id)}>Unlink</button></li>)}
            </ul>
          )}
        </section>
        <section aria-label="Suggestions">
          <h4 className="font-bold">Suggested matches</h4>
          {sugg.isPending ? <p className="text-sm text-muted">Looking…</p> : sugg.isError ? <p className="text-sm text-danger">Could not load suggestions.</p> : (
            <>
              {sugg.data.items.length === 0 ? <p className="text-sm text-muted">No unlinked question or document matches this title.</p> : (
                <ul className="space-y-1 text-sm">
                  {sugg.data.items.map((s) => (
                    <li key={s.kind + s.id} className="flex items-center gap-2">
                      <span><b>{s.kind === "document" ? "Document" : "Question"}:</b> {s.title} <span className="text-xs text-muted">(matched: {s.matched.join(", ")})</span></span>
                      <Button variant="secondary" aria-label={`Link ${s.title}`} className="ml-auto" onClick={() => attach.mutate(s.kind === "document" ? { document_id: s.id } : { question_id: s.id })}>Link</Button>
                    </li>
                  ))}
                </ul>
              )}
              <p className="mt-2 text-xs text-muted">{sugg.data.note}</p>
            </>
          )}
        </section>
      </div>
    </Card>
  );
}
