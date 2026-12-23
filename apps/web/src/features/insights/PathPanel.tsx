import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { Card, ErrorBanner, Select } from "../../components/ui";
import { getPath, keys } from "./api";
import { ActionButton } from "./shared";

const KIND: Record<string, string> = { study_topic: "Study", practise: "Practise", review: "Review" };

export function PathPanel({ subjects }: { subjects: { id: string; name: string }[] }) {
  const [id, setId] = useState(subjects[0]?.id ?? "");
  const q = useQuery({ queryKey: keys.path(id), queryFn: ({ signal }) => getPath(id, signal), enabled: id !== "" });
  return (
    <Card>
      <h2 className="text-lg font-extrabold">Learning path</h2>
      <p className="mt-1 text-sm text-muted">An ordered list for one subject: study what you have not begun, fix weak skills, then keep the rest fresh.</p>
      <div className="mt-3 max-w-xs">
        <Select label="Subject" value={id} onChange={(e) => setId(e.target.value)}>
          {subjects.map((s) => <option key={s.id} value={s.id}>{s.name}</option>)}
        </Select>
      </div>
      {q.isPending && id !== "" && <p role="status" className="mt-3 text-ink-muted">Loading…</p>}
      {q.isError && <div className="mt-3"><ErrorBanner>We could not build this path. Please try again.</ErrorBanner></div>}
      {q.data && (
        <div className="mt-3">
          {q.data.next_exam && <p className="mb-2 text-sm font-semibold">{q.data.next_exam.title} in {q.data.next_exam.days_left} day{q.data.next_exam.days_left === 1 ? "" : "s"}</p>}
          {q.data.steps.length > 0 && (
            <ol className="space-y-2">
              {q.data.steps.map((s, i) => (
                <li key={i} className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-line p-3">
                  <div className="min-w-0 flex-1">
                    <p className="font-semibold"><span className="mr-2 text-xs font-bold uppercase text-muted">{KIND[s.kind]}</span>{s.title.replace(/^(Study|Practise): /, "")}</p>
                    <p className="text-xs text-muted">{s.reason} About {s.minutes} min (suggested).</p>
                  </div>
                  <ActionButton action={s.action} label={`${s.title}`} />
                </li>
              ))}
            </ol>
          )}
          <p className="mt-3 text-sm text-ink-muted">{q.data.steps.length > 0 ? `${q.data.total_minutes} minutes in total. ` : ""}{q.data.note}</p>
        </div>
      )}
    </Card>
  );
}
