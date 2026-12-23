import { PROJECT_STATUSES, PROJECT_STATUS_LABELS, projectInputSchema, splitList, type Project, type ProjectStatus } from "@campusos/api-contracts";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState, type FormEvent } from "react";
import { Button, Card, EmptyState, ErrorBanner, Field, Select } from "../../components/ui";
import { describeError, validate, type FieldErrors } from "../../lib/forms";
import { createProject, deleteProject, keys, listProjects, updateProject } from "./api";
import { ExternalLink, TextArea } from "./shared";

function ProjectForm({ existing, onDone }: { existing?: Project | undefined; onDone: () => void }) {
  const qc = useQueryClient();
  const [v, setV] = useState({
    title: existing?.title ?? "", summary: existing?.summary ?? "", role: existing?.role ?? "", tech: existing?.tech.join(", ") ?? "", repo_url: existing?.repo_url ?? "",
    demo_url: existing?.demo_url ?? "", status: existing?.status ?? "idea", highlights: existing?.highlights.join("\n") ?? "", featured: existing?.featured ?? false, started_on: existing?.started_on ?? "",
  });
  const [errors, setErrors] = useState<FieldErrors>({});
  const [banner, setBanner] = useState<string | null>(null);
  const set = (k: keyof typeof v) => (e: { target: { value: string } }) => setV({ ...v, [k]: e.target.value });
  const save = useMutation({
    mutationFn: (body: ReturnType<typeof projectInputSchema.parse>) => (existing ? updateProject(existing.id, body) : createProject(body)),
    onSuccess: async () => { await qc.invalidateQueries({ queryKey: keys.all }); onDone(); },
    onError: (e) => { const d = describeError(e); setErrors(d.fields); setBanner(d.banner); },
  });
  function submit(e: FormEvent) {
    e.preventDefault();
    setBanner(null);
    const r = validate(projectInputSchema, { ...v, tech: splitList(v.tech), highlights: splitList(v.highlights, /\n/) });
    if (r.errors) return setErrors(r.errors);
    setErrors({});
    save.mutate(r.data);
  }
  return (
    <Card>
      <form onSubmit={submit} className="space-y-3" noValidate aria-label={existing ? "Edit project" : "Add project"}>
        {banner && <ErrorBanner>{banner}</ErrorBanner>}
        <div className="grid gap-3 sm:grid-cols-2">
          <Field label="Project title" value={v.title} onChange={set("title")} error={errors.title} />
          <Field label="Your role (optional)" value={v.role} onChange={set("role")} error={errors.role} />
        </div>
        <TextArea label="Summary" value={v.summary} onChange={(x) => setV({ ...v, summary: x })} error={errors.summary} />
        <Field label="Technologies (comma separated)" value={v.tech} onChange={set("tech")} error={errors.tech} />
        <TextArea label="Highlights (one per line, at most 5)" value={v.highlights} onChange={(x) => setV({ ...v, highlights: x })} error={errors.highlights} rows={3} />
        <div className="grid gap-3 sm:grid-cols-2">
          <Field label="Repository link" value={v.repo_url} onChange={set("repo_url")} error={errors.repo_url} placeholder="https://" />
          <Field label="Demo link" value={v.demo_url} onChange={set("demo_url")} error={errors.demo_url} placeholder="https://" />
        </div>
        <div className="grid gap-3 sm:grid-cols-2">
          <Select label="Status" value={v.status} onChange={set("status")}>{PROJECT_STATUSES.map((s) => <option key={s} value={s}>{PROJECT_STATUS_LABELS[s]}</option>)}</Select>
          <Field label="Started on" type="date" value={v.started_on} onChange={set("started_on")} error={errors.started_on} />
        </div>
        <label className="flex items-center gap-2 text-sm font-semibold"><input type="checkbox" checked={v.featured} onChange={(e) => setV({ ...v, featured: e.target.checked })} /> Feature this project</label>
        <div className="flex gap-2">
          <Button type="submit" disabled={save.isPending}>{existing ? "Save changes" : "Add project"}</Button>
          <Button type="button" variant="secondary" onClick={onDone}>Cancel</Button>
        </div>
      </form>
    </Card>
  );
}

export function ProjectsPage() {
  const qc = useQueryClient();
  const [form, setForm] = useState<"none" | "new" | string>("none");
  const list = useQuery({ queryKey: keys.projects, queryFn: ({ signal }) => listProjects(signal) });
  const del = useMutation({ mutationFn: deleteProject, onSuccess: () => qc.invalidateQueries({ queryKey: keys.all }) });
  const editing = list.data?.find((p) => p.id === form);
  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between gap-3">
        <p className="text-sm text-muted">Your portfolio. "Ways to strengthen" are simple checks (missing link, summary or highlights), not a quality score.</p>
        <Button onClick={() => setForm("new")}>Add project</Button>
      </div>
      {form === "new" && <ProjectForm onDone={() => setForm("none")} />}
      {editing && <ProjectForm key={editing.id} existing={editing} onDone={() => setForm("none")} />}
      {del.isError && <ErrorBanner>{describeError(del.error).banner ?? "Could not delete."}</ErrorBanner>}
      {list.isPending ? <p className="text-sm text-muted">Loading…</p> : list.isError ? <ErrorBanner>{describeError(list.error).banner ?? "Could not load."}</ErrorBanner> : list.data.length === 0 ? (
        <EmptyState>No projects yet. Add one you built, even a small one, so you can talk about it in interviews.</EmptyState>
      ) : (
        <ul className="grid gap-4 md:grid-cols-2">
          {list.data.map((p) => (
            <li key={p.id}>
              <Card className="h-full">
                <div className="flex items-start justify-between gap-2">
                  <h2 className="font-extrabold">{p.title}{p.featured && <span className="ml-2 rounded-full bg-tint px-2 py-0.5 text-xs font-bold text-brand">Featured</span>}</h2>
                  <span className="text-xs font-bold text-muted">{PROJECT_STATUS_LABELS[p.status as ProjectStatus]}</span>
                </div>
                {p.role && <p className="text-xs text-muted">{p.role}</p>}
                {p.summary && <p className="mt-2 text-sm">{p.summary}</p>}
                {p.tech.length > 0 && <p className="mt-2 text-xs text-muted">{p.tech.join(" · ")}</p>}
                {p.highlights.length > 0 && <ul className="mt-2 list-disc pl-5 text-sm">{p.highlights.map((h) => <li key={h}>{h}</li>)}</ul>}
                <p className="mt-2 flex gap-3 text-sm">{p.repo_url && <ExternalLink href={p.repo_url}>Repository</ExternalLink>}{p.demo_url && <ExternalLink href={p.demo_url}>Demo</ExternalLink>}</p>
                {p.gaps.length > 0 && (
                  <div className="mt-3 rounded-lg bg-warn-bg p-2 text-sm text-warn">
                    <p className="font-bold">Ways to strengthen</p>
                    <ul className="list-disc pl-5">{p.gaps.map((g) => <li key={g}>{g}</li>)}</ul>
                  </div>
                )}
                <div className="mt-3 flex gap-2">
                  <Button variant="secondary" aria-label={`Edit ${p.title}`} onClick={() => setForm(p.id)}>Edit</Button>
                  <Button variant="secondary" aria-label={`Delete ${p.title}`} onClick={() => { if (window.confirm(`Delete "${p.title}"?`)) del.mutate(p.id); }}>Delete</Button>
                </div>
              </Card>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
