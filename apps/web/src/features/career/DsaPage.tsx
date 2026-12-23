import { DSA_DIFFICULTY_LABELS, DSA_STATUSES, DSA_STATUS_LABELS, DSA_TOPICS, DSA_TOPIC_LABELS, dsaInputSchema, topicLabel, type DsaItem, type DsaStatus } from "@campusos/api-contracts";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState, type FormEvent } from "react";
import { useSearchParams } from "react-router-dom";
import { Button, Card, EmptyState, ErrorBanner, Field, Select } from "../../components/ui";
import { describeError, validate, type FieldErrors } from "../../lib/forms";
import { createDsa, deleteDsa, keys, listDsa, updateDsa } from "./api";
import { ExternalLink, TextArea } from "./shared";

function DsaForm({ existing, defaultTopic, onDone }: { existing?: DsaItem | undefined; defaultTopic: string; onDone: () => void }) {
  const qc = useQueryClient();
  const [v, setV] = useState({
    title: existing?.title ?? "", topic: existing?.topic ?? (defaultTopic || "arrays"), difficulty: String(existing?.difficulty ?? 2), platform: existing?.platform ?? "",
    url: existing?.url ?? "", status: existing?.status ?? "todo", notes: existing?.notes ?? "",
  });
  const [errors, setErrors] = useState<FieldErrors>({});
  const [banner, setBanner] = useState<string | null>(null);
  const set = (k: keyof typeof v) => (e: { target: { value: string } }) => setV({ ...v, [k]: e.target.value });
  const save = useMutation({
    mutationFn: (body: ReturnType<typeof dsaInputSchema.parse>) => (existing ? updateDsa(existing.id, body) : createDsa(body)),
    onSuccess: async () => { await qc.invalidateQueries({ queryKey: keys.all }); onDone(); },
    onError: (e) => { const d = describeError(e); setErrors(d.fields); setBanner(d.banner); },
  });
  function submit(e: FormEvent) {
    e.preventDefault();
    setBanner(null);
    const r = validate(dsaInputSchema, { ...v, difficulty: Number(v.difficulty) });
    if (r.errors) return setErrors(r.errors);
    setErrors({});
    save.mutate(r.data);
  }
  return (
    <Card>
      <form onSubmit={submit} className="space-y-3" noValidate aria-label={existing ? "Edit problem" : "Add problem"}>
        {banner && <ErrorBanner>{banner}</ErrorBanner>}
        <Field label="Problem title" value={v.title} onChange={set("title")} error={errors.title} />
        <div className="grid gap-3 sm:grid-cols-3">
          <Select label="Topic" value={v.topic} onChange={set("topic")} error={errors.topic}>{DSA_TOPICS.map((t) => <option key={t} value={t}>{DSA_TOPIC_LABELS[t]}</option>)}</Select>
          <Select label="Difficulty" value={v.difficulty} onChange={set("difficulty")}>{[1, 2, 3].map((d) => <option key={d} value={d}>{DSA_DIFFICULTY_LABELS[d]}</option>)}</Select>
          <Select label="Status" value={v.status} onChange={set("status")}>{DSA_STATUSES.map((s) => <option key={s} value={s}>{DSA_STATUS_LABELS[s]}</option>)}</Select>
        </div>
        <div className="grid gap-3 sm:grid-cols-2">
          <Field label="Platform (optional)" value={v.platform} onChange={set("platform")} error={errors.platform} />
          <Field label="Link (optional)" value={v.url} onChange={set("url")} error={errors.url} placeholder="https://" />
        </div>
        <TextArea label="Notes (optional)" value={v.notes} onChange={(x) => setV({ ...v, notes: x })} error={errors.notes} />
        <div className="flex gap-2">
          <Button type="submit" disabled={save.isPending}>{existing ? "Save changes" : "Add problem"}</Button>
          <Button type="button" variant="secondary" onClick={onDone}>Cancel</Button>
        </div>
      </form>
    </Card>
  );
}

export function DsaPage() {
  const qc = useQueryClient();
  const [params, setParams] = useSearchParams();
  const topic = params.get("topic") ?? "";
  const status = params.get("status") ?? "";
  const [q, setQ] = useState("");
  const [form, setForm] = useState<"none" | "new" | string>("none");
  const query = `?${new URLSearchParams({ ...(topic && { topic }), ...(status && { status }), ...(q.trim() && { q: q.trim() }) }).toString()}`;
  const list = useQuery({ queryKey: keys.dsa(query), queryFn: ({ signal }) => listDsa(query, signal) });
  const refresh = () => qc.invalidateQueries({ queryKey: keys.all });
  const quick = useMutation({
    mutationFn: ({ d, s }: { d: DsaItem; s: DsaStatus }) => updateDsa(d.id, { title: d.title, topic: d.topic, difficulty: d.difficulty, platform: d.platform ?? "", url: d.url ?? "", status: s, notes: d.notes ?? "" }),
    onSuccess: refresh,
  });
  const del = useMutation({ mutationFn: deleteDsa, onSuccess: refresh });
  const setFilter = (k: string, val: string) => { const n = new URLSearchParams(params); if (val) n.set(k, val); else n.delete(k); setParams(n); };
  const editing = list.data?.find((d) => d.id === form);

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-end gap-3">
        <div className="w-48"><Select label="Topic" value={topic} onChange={(e) => setFilter("topic", e.target.value)}><option value="">All topics</option>{DSA_TOPICS.map((t) => <option key={t} value={t}>{DSA_TOPIC_LABELS[t]}</option>)}</Select></div>
        <div className="w-40"><Select label="Status" value={status} onChange={(e) => setFilter("status", e.target.value)}><option value="">Any status</option>{DSA_STATUSES.map((s) => <option key={s} value={s}>{DSA_STATUS_LABELS[s]}</option>)}</Select></div>
        <div className="w-56"><Field label="Search" value={q} onChange={(e) => setQ(e.target.value)} /></div>
        <Button onClick={() => setForm("new")} className="ml-auto">Add problem</Button>
      </div>
      <p className="text-sm text-muted">This is your own log. Marking a problem solved here is self-reported and is not linked to the Coding Arena.</p>
      {form === "new" && <DsaForm defaultTopic={topic} onDone={() => setForm("none")} />}
      {editing && <DsaForm key={editing.id} existing={editing} defaultTopic="" onDone={() => setForm("none")} />}
      {(quick.isError || del.isError) && <ErrorBanner>{describeError(quick.error ?? del.error).banner ?? "Could not save."}</ErrorBanner>}
      {list.isPending ? <p className="text-sm text-muted">Loading…</p> : list.isError ? <ErrorBanner>{describeError(list.error).banner ?? "Could not load."}</ErrorBanner> : list.data.length === 0 ? (
        <EmptyState>{topic || status || q ? "No problems match these filters." : "No problems logged yet. Add the ones you have attempted or plan to solve."}</EmptyState>
      ) : (
        <ul className="space-y-2">
          {list.data.map((d) => (
            <li key={d.id} className="flex flex-wrap items-center gap-3 rounded-card border border-line bg-panel p-3 shadow-card">
              <div className="min-w-0 flex-1">
                <p className="font-semibold">{d.url ? <ExternalLink href={d.url}>{d.title}</ExternalLink> : d.title}</p>
                <p className="text-xs text-muted">{topicLabel(d.topic)} · {DSA_DIFFICULTY_LABELS[d.difficulty]}{d.platform ? ` · ${d.platform}` : ""}</p>
                {d.notes && <p className="mt-1 text-sm text-ink-muted">{d.notes}</p>}
              </div>
              <label className="text-xs font-bold">
                <span className="sr-only">Status of {d.title}</span>
                <select value={d.status} onChange={(e) => quick.mutate({ d, s: e.target.value as DsaStatus })} className="rounded-lg border border-line bg-soft px-2 py-1.5 text-sm">
                  {DSA_STATUSES.map((s) => <option key={s} value={s}>{DSA_STATUS_LABELS[s]}</option>)}
                </select>
              </label>
              <Button variant="secondary" aria-label={`Edit ${d.title}`} onClick={() => setForm(d.id)}>Edit</Button>
              <Button variant="secondary" aria-label={`Delete ${d.title}`} onClick={() => { if (window.confirm(`Delete "${d.title}"?`)) del.mutate(d.id); }}>Delete</Button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
