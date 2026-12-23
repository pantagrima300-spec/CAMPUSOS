import { DIFFICULTY_LABELS, KIND_LABELS, QUESTION_KINDS, SOURCE_KINDS, SOURCE_LABELS, type Question } from "@campusos/api-contracts";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { Button, EmptyState, ErrorBanner, Field, Select } from "../../components/ui";
import { NeedsSubjects, SubjectDot } from "../academics/shared";
import { deleteQuestion, filterQuery, keys, listCollections, listQuestions, setBookmark, type BankFilters } from "./api";
import { CollectionsPanel, QuestionCollectionsPicker } from "./Collections";
import { QuestionForm } from "./QuestionForm";

function QuestionRow({ q, onEdit }: { q: Question; onEdit: () => void }) {
  const qc = useQueryClient();
  const refresh = () => void qc.invalidateQueries({ queryKey: keys.all });
  const mark = useMutation({ mutationFn: () => setBookmark(q.id, !q.bookmarked), onSuccess: refresh });
  const del = useMutation({ mutationFn: () => deleteQuestion(q.id), onSuccess: refresh });
  const [picking, setPicking] = useState(false);
  const meta = [
    KIND_LABELS[q.kind],
    DIFFICULTY_LABELS[q.difficulty],
    q.source_kind === "own" ? null : `${SOURCE_LABELS[q.source_kind]}${q.source_year ? ` ${q.source_year}` : ""}`,
    q.marks !== null ? `${q.marks} mark${q.marks === 1 ? "" : "s"}` : null,
    q.estimated_minutes !== null ? `~${q.estimated_minutes} min` : null,
    q.unit,
  ].filter(Boolean);
  return (
    <li className="rounded-card border border-line bg-panel p-4 shadow-card">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0 flex-1">
          <p className="flex items-center gap-2 text-xs font-bold text-muted"><SubjectDot colour={q.subject_colour} />{q.subject_name}</p>
          <p className="mt-1 whitespace-pre-wrap break-words font-semibold">{q.prompt}</p>
          <p className="mt-1 text-xs text-muted">{meta.join(" · ")}</p>
          {q.tags.length > 0 && <p className="mt-1 text-xs text-muted">{q.tags.map((t) => `#${t}`).join(" ")}</p>}
          <p className="mt-1 text-xs text-muted">
            {q.attempts === 0 ? "Not attempted yet" : `Attempted ${q.attempts}×, ${q.correct} correct · last time ${q.last_correct ? "right" : "wrong"}`}
          </p>
        </div>
        <div className="flex flex-wrap gap-2">
          <Button variant="secondary" aria-pressed={q.bookmarked} aria-label={`${q.bookmarked ? "Remove bookmark from" : "Bookmark"}: ${q.prompt.slice(0, 40)}`} onClick={() => mark.mutate()} disabled={mark.isPending}>
            {q.bookmarked ? "★ Bookmarked" : "☆ Bookmark"}
          </Button>
          <Button variant="secondary" aria-expanded={picking} aria-label={`Collections for: ${q.prompt.slice(0, 40)}`} onClick={() => setPicking((p) => !p)}>Collections</Button>
          <Button variant="secondary" aria-label={`Edit: ${q.prompt.slice(0, 40)}`} onClick={onEdit}>Edit</Button>
          <Button variant="secondary" aria-label={`Delete: ${q.prompt.slice(0, 40)}`} disabled={del.isPending}
            onClick={() => { if (window.confirm("Delete this question and its attempt history? This cannot be undone.")) del.mutate(); }}>Delete</Button>
        </div>
      </div>
      {picking && <QuestionCollectionsPicker q={q} />}
    </li>
  );
}

function Bank({ subjects }: { subjects: Parameters<typeof QuestionForm>[0]["subjects"] }) {
  const [filters, setFilters] = useState<BankFilters>({});
  const [editing, setEditing] = useState<Question | "new" | null>(null);
  const [managing, setManaging] = useState(false);
  const collections = useQuery({ queryKey: keys.collections, queryFn: ({ signal }) => listCollections(signal) });
  const qs = filterQuery(filters);
  const q = useQuery({ queryKey: keys.questions(qs), queryFn: ({ signal }) => listQuestions(filters, signal) });
  const set = (patch: BankFilters) => setFilters((p) => ({ ...p, ...patch }));

  return (
    <>
      <div className="mb-4 flex flex-wrap items-end gap-3">
        <div className="min-w-48 flex-1"><Field label="Search questions" value={filters.q ?? ""} onChange={(e) => set({ q: e.target.value })} /></div>
        <Select label="Subject" value={filters.subject_id ?? ""} onChange={(e) => set({ subject_id: e.target.value })}>
          <option value="">All subjects</option>
          {subjects.map((s) => <option key={s.id} value={s.id}>{s.name}</option>)}
        </Select>
        <Select label="Type" value={filters.kind ?? ""} onChange={(e) => set({ kind: e.target.value })}>
          <option value="">All types</option>
          {QUESTION_KINDS.map((k) => <option key={k} value={k}>{KIND_LABELS[k]}</option>)}
        </Select>
        <Select label="Source" value={filters.source_kind ?? ""} onChange={(e) => set({ source_kind: e.target.value })}>
          <option value="">All sources</option>
          {SOURCE_KINDS.map((k) => <option key={k} value={k}>{SOURCE_LABELS[k]}</option>)}
        </Select>
        <Select label="Collection" value={filters.collection_id ?? ""} onChange={(e) => set({ collection_id: e.target.value })}>
          <option value="">All questions</option>
          {collections.data?.items.map((c) => <option key={c.id} value={c.id}>{c.name} ({c.questions})</option>)}
        </Select>
        <label className="flex min-h-10 items-center gap-2 text-sm font-semibold">
          <input type="checkbox" checked={!!filters.bookmarked} onChange={(e) => set({ bookmarked: e.target.checked })} className="size-4" />
          Bookmarked only
        </label>
        <Button variant="secondary" aria-expanded={managing} onClick={() => setManaging((m) => !m)}>Collections</Button>
        {editing === null && <Button onClick={() => setEditing("new")}>Add a question</Button>}
      </div>
      {managing && <div className="mb-4"><CollectionsPanel onClose={() => setManaging(false)} /></div>}

      {editing !== null && (
        <div className="mb-4">
          <QuestionForm key={editing === "new" ? "new" : editing.id} subjects={subjects} existing={editing === "new" ? undefined : editing} onDone={() => setEditing(null)} />
        </div>
      )}

      {q.isPending && <p role="status" className="text-ink-muted">Loading…</p>}
      {q.isError && <ErrorBanner>We could not load your questions. Please try again.</ErrorBanner>}
      {q.data && q.data.items.length === 0 && (
        <EmptyState>{Object.values(filters).some(Boolean) ? "No questions match these filters." : "No questions yet. Add one from your notes, a past paper or a textbook."}</EmptyState>
      )}
      {q.data && q.data.items.length > 0 && (
        <>
          <p className="mb-2 text-sm text-muted">{q.data.total} question{q.data.total === 1 ? "" : "s"}{q.data.total > q.data.items.length ? ` (showing the newest ${q.data.items.length})` : ""}</p>
          <ul className="space-y-3">{q.data.items.map((x) => <QuestionRow key={x.id} q={x} onEdit={() => setEditing(x)} />)}</ul>
        </>
      )}
    </>
  );
}

export function QuestionBankPage() {
  return <NeedsSubjects>{(subjects) => <Bank subjects={subjects} />}</NeedsSubjects>;
}
