import { EVENT_KIND_LABELS, EVENT_KINDS, OPP_KINDS, OPP_KIND_LABELS, OPP_STATUSES, OPP_STATUS_LABELS, daysLeftText, eventInputSchema, localToIso, opportunityInputSchema, type Opportunity, type OppKind, type OppStatus } from "@campusos/api-contracts";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState, type FormEvent } from "react";
import { useSearchParams } from "react-router-dom";
import { Button, Card, EmptyState, ErrorBanner, Field, Select } from "../../components/ui";
import { describeError, validate, type FieldErrors } from "../../lib/forms";
import { addEvent, createOpp, deleteEvent, deleteOpp, getOpp, keys, listOpps, setOppStatus, updateOpp } from "./api";
import { ExternalLink, TextArea, dateText, isoToLocal } from "./shared";

function OppForm({ existing, onDone }: { existing?: Opportunity | undefined; onDone: () => void }) {
  const qc = useQueryClient();
  const [v, setV] = useState({
    kind: existing?.kind ?? "internship", title: existing?.title ?? "", organisation: existing?.organisation ?? "", url: existing?.url ?? "", source_label: existing?.source_label ?? "",
    location: existing?.location ?? "", deadline: isoToLocal(existing?.deadline ?? null), status: existing?.status ?? "saved", notes: existing?.notes ?? "",
  });
  const [errors, setErrors] = useState<FieldErrors>({});
  const [banner, setBanner] = useState<string | null>(null);
  const set = (k: keyof typeof v) => (e: { target: { value: string } }) => setV({ ...v, [k]: e.target.value });
  const save = useMutation({
    mutationFn: (body: ReturnType<typeof opportunityInputSchema.parse>) => (existing ? updateOpp(existing.id, body) : createOpp(body)),
    onSuccess: async () => { await qc.invalidateQueries({ queryKey: keys.all }); onDone(); },
    onError: (e) => { const d = describeError(e); setErrors(d.fields); setBanner(d.banner); },
  });
  function submit(e: FormEvent) {
    e.preventDefault();
    setBanner(null);
    const r = validate(opportunityInputSchema, { ...v, deadline: v.deadline ? localToIso(v.deadline) || null : null });
    if (r.errors) return setErrors(r.errors);
    setErrors({});
    save.mutate(r.data);
  }
  return (
    <Card>
      <form onSubmit={submit} className="space-y-3" noValidate aria-label={existing ? "Edit opportunity" : "Add opportunity"}>
        {banner && <ErrorBanner>{banner}</ErrorBanner>}
        <div className="grid gap-3 sm:grid-cols-2">
          <Select label="Type" value={v.kind} onChange={set("kind")}>{OPP_KINDS.map((k) => <option key={k} value={k}>{OPP_KIND_LABELS[k]}</option>)}</Select>
          <Field label="Title" value={v.title} onChange={set("title")} error={errors.title} />
        </div>
        <div className="grid gap-3 sm:grid-cols-2">
          <Field label="Organisation" value={v.organisation} onChange={set("organisation")} error={errors.organisation} />
          <Field label="Location (optional)" value={v.location} onChange={set("location")} error={errors.location} />
        </div>
        <Field label="Where did you find this?" hint="For example: placement cell notice, LinkedIn post, a friend. CampusOS does not verify listings." value={v.source_label} onChange={set("source_label")} error={errors.source_label} />
        <div className="grid gap-3 sm:grid-cols-2">
          <Field label="Link (optional)" value={v.url} onChange={set("url")} error={errors.url} placeholder="https://" />
          <Field label="Deadline (optional)" type="datetime-local" value={v.deadline} onChange={set("deadline")} error={errors.deadline} />
        </div>
        {!existing && <Select label="Status" value={v.status} onChange={set("status")}>{OPP_STATUSES.map((s) => <option key={s} value={s}>{OPP_STATUS_LABELS[s]}</option>)}</Select>}
        <TextArea label="Notes (optional)" value={v.notes} onChange={(x) => setV({ ...v, notes: x })} error={errors.notes} />
        <div className="flex gap-2">
          <Button type="submit" disabled={save.isPending}>{existing ? "Save changes" : "Add opportunity"}</Button>
          <Button type="button" variant="secondary" onClick={onDone}>Cancel</Button>
        </div>
      </form>
    </Card>
  );
}

function Detail({ id, onEdit, onClose }: { id: string; onEdit: (o: Opportunity) => void; onClose: () => void }) {
  const qc = useQueryClient();
  const q = useQuery({ queryKey: ["career", "opp", id], queryFn: ({ signal }) => getOpp(id, signal) });
  const [status, setStatus] = useState<string>("");
  const [note, setNote] = useState("");
  const [ev, setEv] = useState({ kind: "interview", at: "", note: "" });
  const [evErr, setEvErr] = useState<FieldErrors>({});
  const refresh = () => qc.invalidateQueries({ queryKey: keys.all });
  const change = useMutation({ mutationFn: () => setOppStatus(id, status, note.trim()), onSuccess: async () => { setNote(""); setStatus(""); await qc.invalidateQueries({ queryKey: ["career", "opp", id] }); await refresh(); } });
  const addEv = useMutation({ mutationFn: (b: { kind: string; at: string; note: string }) => addEvent(id, b), onSuccess: async () => { setEv({ kind: "interview", at: "", note: "" }); await qc.invalidateQueries({ queryKey: ["career", "opp", id] }); await refresh(); } });
  const delEv = useMutation({ mutationFn: (eid: string) => deleteEvent(id, eid), onSuccess: async () => { await qc.invalidateQueries({ queryKey: ["career", "opp", id] }); await refresh(); } });
  const del = useMutation({ mutationFn: () => deleteOpp(id), onSuccess: async () => { await refresh(); onClose(); } });
  if (q.isPending) return <p className="text-sm text-muted">Loading…</p>;
  if (q.isError) return <ErrorBanner>{describeError(q.error).banner ?? "Could not load."}</ErrorBanner>;
  const o = q.data;
  const err = change.error ?? addEv.error ?? delEv.error ?? del.error;
  return (
    <Card>
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div>
          <h2 className="text-lg font-extrabold">{o.title}</h2>
          <p className="text-sm text-muted">{OPP_KIND_LABELS[o.kind as OppKind]}{o.organisation ? ` · ${o.organisation}` : ""}{o.location ? ` · ${o.location}` : ""}</p>
          <p className="text-sm">Source: <span className="font-semibold">{o.source_label}</span> <span className="text-muted">(entered by you, not verified)</span></p>
          {o.url && <p className="text-sm"><ExternalLink href={o.url}>Open the link you saved</ExternalLink></p>}
          {o.deadline && <p className="text-sm">Deadline: {dateText(o.deadline)}</p>}
          {o.notes && <p className="mt-1 text-sm text-ink-muted">{o.notes}</p>}
        </div>
        <div className="flex gap-2">
          <Button variant="secondary" onClick={() => onEdit(o)}>Edit details</Button>
          <Button variant="secondary" onClick={() => { if (window.confirm(`Delete "${o.title}" and its history?`)) del.mutate(); }}>Delete</Button>
          <Button variant="secondary" onClick={onClose}>Close</Button>
        </div>
      </div>
      {err && <div className="mt-3"><ErrorBanner>{describeError(err).banner ?? "Could not save."}</ErrorBanner></div>}

      <div className="mt-4 grid gap-4 md:grid-cols-2">
        <section aria-label="Change status" className="space-y-2">
          <h3 className="font-extrabold">Status: {OPP_STATUS_LABELS[o.status as OppStatus]}</h3>
          <Select label="Move to" value={status || o.status} onChange={(e) => setStatus(e.target.value)}>{OPP_STATUSES.map((s) => <option key={s} value={s}>{OPP_STATUS_LABELS[s]}</option>)}</Select>
          <Field label="Note (optional)" value={note} onChange={(e) => setNote(e.target.value)} />
          <Button disabled={change.isPending || !status || status === o.status} onClick={() => change.mutate()}>Update status</Button>
        </section>
        <section aria-label="Add event" className="space-y-2">
          <h3 className="font-extrabold">Add an assessment, interview or note</h3>
          <Select label="Event type" value={ev.kind} onChange={(e) => setEv({ ...ev, kind: e.target.value })}>{EVENT_KINDS.map((k) => <option key={k} value={k}>{EVENT_KIND_LABELS[k]}</option>)}</Select>
          <Field label="When" type="datetime-local" value={ev.at} onChange={(e) => setEv({ ...ev, at: e.target.value })} error={evErr.at} />
          <Field label="Event note" value={ev.note} onChange={(e) => setEv({ ...ev, note: e.target.value })} error={evErr.note} />
          <Button variant="secondary" disabled={addEv.isPending} onClick={() => {
            const r = validate(eventInputSchema, { ...ev, at: localToIso(ev.at) });
            if (r.errors) return setEvErr(r.errors);
            setEvErr({});
            addEv.mutate(r.data);
          }}>Add event</Button>
        </section>
      </div>

      <section aria-label="History" className="mt-4">
        <h3 className="font-extrabold">History</h3>
        {o.events.length === 0 ? <p className="text-sm text-muted">Nothing recorded yet.</p> : (
          <ul className="mt-1 space-y-1 text-sm">
            {o.events.map((e) => (
              <li key={e.id} className="flex flex-wrap items-center gap-2">
                <span className="font-semibold">{e.kind === "status_change" ? `Status: ${OPP_STATUS_LABELS[e.status_to as OppStatus] ?? e.status_to}` : EVENT_KIND_LABELS[e.kind] ?? e.kind}</span>
                <span className="text-muted">{dateText(e.at)}</span>
                {e.note && <span>{e.note}</span>}
                {e.kind !== "status_change" && <button className="text-xs font-bold text-danger underline" aria-label={`Remove ${EVENT_KIND_LABELS[e.kind] ?? e.kind} on ${dateText(e.at)}`} onClick={() => delEv.mutate(e.id)}>Remove</button>}
              </li>
            ))}
          </ul>
        )}
      </section>
    </Card>
  );
}

export function OpportunitiesPage() {
  const [params, setParams] = useSearchParams();
  const status = params.get("status") ?? "";
  const kind = params.get("kind") ?? "";
  const open = params.get("open");
  const [q, setQ] = useState("");
  const [form, setForm] = useState<"none" | "new" | Opportunity>("none");
  const query = `?${new URLSearchParams({ ...(status && { status }), ...(kind && { kind }), ...(q.trim() && { q: q.trim() }) }).toString()}`;
  const list = useQuery({ queryKey: keys.opps(query), queryFn: ({ signal }) => listOpps(query, signal) });
  const setP = (k: string, val: string) => { const n = new URLSearchParams(params); if (val) n.set(k, val); else n.delete(k); setParams(n); };
  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-end gap-3">
        <div className="w-40"><Select label="Type" value={kind} onChange={(e) => setP("kind", e.target.value)}><option value="">All types</option>{OPP_KINDS.map((k) => <option key={k} value={k}>{OPP_KIND_LABELS[k]}</option>)}</Select></div>
        <div className="w-40"><Select label="Status" value={status} onChange={(e) => setP("status", e.target.value)}><option value="">Any status</option>{OPP_STATUSES.map((s) => <option key={s} value={s}>{OPP_STATUS_LABELS[s]}</option>)}</Select></div>
        <div className="w-56"><Field label="Search" value={q} onChange={(e) => setQ(e.target.value)} /></div>
        <Button className="ml-auto" onClick={() => setForm("new")}>Add opportunity</Button>
      </div>
      <p className="text-sm text-muted">You add each opportunity yourself and say where you found it. CampusOS does not fetch the links, check that a posting is real or confirm a deadline.</p>
      {form === "new" && <OppForm onDone={() => setForm("none")} />}
      {form !== "new" && form !== "none" && <OppForm existing={form} onDone={() => setForm("none")} />}
      {open && <Detail key={open} id={open} onEdit={setForm} onClose={() => setP("open", "")} />}
      {list.isPending ? <p className="text-sm text-muted">Loading…</p> : list.isError ? <ErrorBanner>{describeError(list.error).banner ?? "Could not load."}</ErrorBanner> : list.data.length === 0 ? (
        <EmptyState>{status || kind || q ? "No opportunities match these filters." : "Nothing tracked yet. Add an internship, job, hackathon or scholarship you are considering."}</EmptyState>
      ) : (
        <ul className="space-y-2">
          {list.data.map((o) => {
            const days = o.deadline ? Math.ceil((new Date(o.deadline).getTime() - Date.now()) / 86400000) : null;
            return (
              <li key={o.id} className="flex flex-wrap items-center gap-3 rounded-card border border-line bg-panel p-3 shadow-card">
                <div className="min-w-0 flex-1">
                  <p className="font-semibold">{o.title}</p>
                  <p className="text-xs text-muted">{OPP_KIND_LABELS[o.kind]}{o.organisation ? ` · ${o.organisation}` : ""} · from {o.source_label}{days !== null ? ` · deadline ${daysLeftText(days)}` : ""}</p>
                </div>
                <span className="rounded-full bg-tint px-2.5 py-0.5 text-xs font-bold text-brand">{OPP_STATUS_LABELS[o.status]}</span>
                <Button variant="secondary" aria-label={`Open ${o.title}`} onClick={() => setP("open", o.id)}>Open</Button>
              </li>
            );
          })}
        </ul>
      )}
    </div>
  );
}
