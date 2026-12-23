import { collectionInputSchema, validate, type Collection, type Question } from "@campusos/api-contracts";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState, type FormEvent } from "react";
import { Button, Card, ErrorBanner, Field } from "../../components/ui";
import { describeError } from "../../lib/forms";
import { createCollection, deleteCollection, getQuestionCollections, keys, listCollections, setCollectionMember, updateCollection } from "./api";

/** Create, rename and delete personal collections. Deleting one never deletes its questions. */
export function CollectionsPanel({ onClose }: { onClose: () => void }) {
  const qc = useQueryClient();
  const list = useQuery({ queryKey: keys.collections, queryFn: ({ signal }) => listCollections(signal) });
  const [name, setName] = useState("");
  const [renaming, setRenaming] = useState<{ id: string; name: string } | null>(null);
  const [error, setError] = useState<string | null>(null);
  const refresh = () => void qc.invalidateQueries({ queryKey: keys.all });
  const onError = (e: unknown) => {
    const d = describeError(e);
    setError(d.fields.name ?? d.banner ?? "Something went wrong.");
  };
  const add = useMutation({ mutationFn: (n: string) => createCollection({ name: n, description: "" }), onSuccess: () => { setName(""); setError(null); refresh(); }, onError });
  const rename = useMutation({ mutationFn: (r: { id: string; name: string }) => updateCollection(r.id, { name: r.name, description: "" }), onSuccess: () => { setRenaming(null); setError(null); refresh(); }, onError });
  const del = useMutation({ mutationFn: (id: string) => deleteCollection(id), onSuccess: refresh, onError });

  const submit = (e: FormEvent) => {
    e.preventDefault();
    const r = validate(collectionInputSchema, { name, description: "" });
    if (r.errors) return setError(r.errors.name ?? "Enter a name");
    add.mutate(r.data.name);
  };

  return (
    <Card>
      <div className="flex items-center justify-between gap-2">
        <h2 className="text-lg font-extrabold">My collections</h2>
        <Button variant="secondary" onClick={onClose}>Close</Button>
      </div>
      <p className="mt-1 text-sm text-muted">Group questions your own way, for example &quot;Exam week&quot; or &quot;Weak spots&quot;, then practise from one.</p>
      {error && <div className="mt-3"><ErrorBanner>{error}</ErrorBanner></div>}
      <form onSubmit={submit} noValidate aria-label="New collection" className="mt-3 flex items-end gap-2">
        <div className="flex-1"><Field label="New collection name" value={name} onChange={(e) => setName(e.target.value)} maxLength={80} /></div>
        <Button type="submit" disabled={add.isPending}>Create</Button>
      </form>
      <ul className="mt-4 space-y-2">
        {list.data?.items.map((c: Collection) => (
          <li key={c.id} className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-line bg-soft px-3 py-2 text-sm">
            {renaming?.id === c.id ? (
              <form className="flex flex-1 items-end gap-2" onSubmit={(e) => { e.preventDefault(); rename.mutate(renaming); }}>
                <div className="flex-1"><Field label={`Rename ${c.name}`} value={renaming.name} onChange={(e) => setRenaming({ id: c.id, name: e.target.value })} maxLength={80} /></div>
                <Button type="submit" disabled={rename.isPending}>Save</Button>
                <Button type="button" variant="secondary" onClick={() => setRenaming(null)}>Cancel</Button>
              </form>
            ) : (
              <>
                <span><span className="font-bold">{c.name}</span> · {c.questions} question{c.questions === 1 ? "" : "s"}</span>
                <span className="flex gap-2">
                  <Button variant="secondary" aria-label={`Rename collection ${c.name}`} onClick={() => setRenaming({ id: c.id, name: c.name })}>Rename</Button>
                  <Button variant="secondary" aria-label={`Delete collection ${c.name}`} disabled={del.isPending}
                    onClick={() => { if (window.confirm(`Delete the collection "${c.name}"? Its questions stay in your bank.`)) del.mutate(c.id); }}>Delete</Button>
                </span>
              </>
            )}
          </li>
        ))}
        {list.data?.items.length === 0 && <li className="text-sm text-muted">No collections yet.</li>}
      </ul>
    </Card>
  );
}

/** Tick the collections a question belongs to. */
export function QuestionCollectionsPicker({ q }: { q: Question }) {
  const qc = useQueryClient();
  const all = useQuery({ queryKey: keys.collections, queryFn: ({ signal }) => listCollections(signal) });
  const mine = useQuery({ queryKey: keys.questionCollections(q.id), queryFn: ({ signal }) => getQuestionCollections(q.id, signal) });
  const toggle = useMutation({
    mutationFn: (v: { id: string; on: boolean }) => setCollectionMember(v.id, q.id, v.on),
    onSuccess: () => void qc.invalidateQueries({ queryKey: keys.all }),
  });
  if (all.isPending || mine.isPending) return <p role="status" className="mt-2 text-xs text-muted">Loading…</p>;
  if (all.isError || mine.isError) return <p className="mt-2 text-xs text-danger">Could not load collections.</p>;
  if (all.data.items.length === 0) return <p className="mt-2 text-xs text-muted">Create a collection first (see &quot;Collections&quot; above).</p>;
  const set = new Set(mine.data.collection_ids);
  return (
    <fieldset className="mt-2 flex flex-wrap gap-3">
      <legend className="sr-only">Collections for this question</legend>
      {all.data.items.map((c) => (
        <label key={c.id} className="flex min-h-8 items-center gap-2 text-sm">
          <input type="checkbox" className="size-4" checked={set.has(c.id)} disabled={toggle.isPending} onChange={(e) => toggle.mutate({ id: c.id, on: e.target.checked })} />
          {c.name}
        </label>
      ))}
    </fieldset>
  );
}
