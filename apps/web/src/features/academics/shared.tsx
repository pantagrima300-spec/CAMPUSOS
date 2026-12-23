import type { Subject } from "@campusos/api-contracts";
import { useQuery } from "@tanstack/react-query";
import { Link } from "react-router-dom";
import { EmptyState, ErrorBanner, Select } from "../../components/ui";
import { keys, listSubjects } from "./api";

export function useSubjects() {
  return useQuery({ queryKey: keys.subjects, queryFn: ({ signal }) => listSubjects(signal) });
}

/** Wraps a page that needs at least one subject; explains how to proceed otherwise. */
export function NeedsSubjects({ children }: { children: (subjects: Subject[]) => React.ReactNode }) {
  const q = useSubjects();
  if (q.isPending) return <p role="status" className="text-ink-muted">Loading…</p>;
  if (q.isError) return <ErrorBanner>We could not load your subjects. Please refresh the page.</ErrorBanner>;
  if (q.data.length === 0)
    return (
      <EmptyState>
        Add a subject first.{" "}
        <Link to="/academics/subjects" className="font-medium text-brand-700 underline">
          Go to Subjects
        </Link>
      </EmptyState>
    );
  return <>{children(q.data)}</>;
}

export function SubjectSelect({ subjects, value, onChange, error }: { subjects: Subject[]; value: string; onChange: (v: string) => void; error?: string | undefined }) {
  return (
    <Select label="Subject" value={value} onChange={(e) => onChange(e.target.value)} error={error}>
      <option value="">Choose a subject…</option>
      {subjects.map((s) => (
        <option key={s.id} value={s.id}>
          {s.name} (sem {s.semester})
        </option>
      ))}
    </Select>
  );
}

export function SubjectDot({ colour }: { colour: string }) {
  return <span aria-hidden className="inline-block h-2.5 w-2.5 shrink-0 rounded-full" style={{ backgroundColor: colour }} />;
}

export const formatDateTime = (iso: string) =>
  new Date(iso).toLocaleString(undefined, { weekday: "short", day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" });
