import { describeStanding, formatPercent, localDate, type AttendanceSummary } from "@campusos/api-contracts";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { Button, Card, EmptyState, ErrorBanner, Field } from "../../components/ui";
import { describeError } from "../../lib/forms";
import { attendanceSummary, keys, markAttendance } from "./api";
import { SubjectDot } from "./shared";

const TONE: Record<AttendanceSummary["status"], string> = {
  no_data: "bg-canvas text-ink-muted",
  safe: "bg-ok-bg text-ok",
  at_edge: "bg-warn-bg text-warn",
  below: "bg-danger-bg text-danger",
};
const LABEL: Record<AttendanceSummary["status"], string> = { no_data: "No data", safe: "On track", at_edge: "At the edge", below: "Below target" };

export function AttendancePage() {
  const qc = useQueryClient();
  const [date, setDate] = useState(localDate());
  const [error, setError] = useState<string | null>(null);
  const q = useQuery({ queryKey: keys.attendance, queryFn: ({ signal }) => attendanceSummary(signal) });
  const mark = useMutation({
    mutationFn: markAttendance,
    onSuccess: () => {
      setError(null);
      void qc.invalidateQueries({ queryKey: ["academics"] });
    },
    onError: (e) => {
      const d = describeError(e);
      if (d.fields.on_date) setError(`Check the date: ${d.fields.on_date.toLowerCase()}.`);
      else setError(d.banner ?? Object.values(d.fields)[0] ?? "Could not save.");
    },
  });

  return (
    <section aria-labelledby="att-h" className="space-y-4">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h2 id="att-h" className="text-lg font-semibold">Attendance</h2>
          <p className="text-sm text-ink-muted">Your own tally. Mark a class from Today on the Overview tab, or a whole subject here. Cancelled classes are ignored. Your university&apos;s official record may differ.</p>
        </div>
        <div className="w-44"><Field label="Date" type="date" value={date} max={localDate()} onChange={(e) => setDate(e.target.value)} /></div>
      </div>
      {error && <ErrorBanner>{error}</ErrorBanner>}
      {q.isError && <ErrorBanner>We could not load your attendance.</ErrorBanner>}
      {q.data?.length === 0 && <EmptyState>Add subjects first, then mark attendance here.</EmptyState>}
      <ul className="space-y-3">
        {q.data?.map((s) => (
          <li key={s.subject_id}>
            <Card className="!p-4">
              <div className="flex flex-wrap items-start justify-between gap-3">
                <div>
                  <p className="flex items-center gap-2 font-semibold"><SubjectDot colour={s.colour} />{s.name}</p>
                  <p className="mt-1 text-2xl font-bold">{formatPercent(s.percent)}
                    <span className="ml-2 text-sm font-normal text-ink-muted">{s.present} present · {s.absent} absent{s.cancelled ? ` · ${s.cancelled} cancelled` : ""}</span>
                  </p>
                </div>
                <span className={`rounded-full px-2.5 py-1 text-xs font-semibold ${TONE[s.status]}`}>{LABEL[s.status]}</span>
              </div>
              <p className="mt-2 text-sm">{describeStanding(s)}</p>
              <div className="mt-3 flex flex-wrap gap-2" role="group" aria-label={`Mark ${s.name} on ${date}`}>
                {(["present", "absent", "cancelled"] as const).map((st) => (
                  <Button key={st} variant="secondary" disabled={mark.isPending} onClick={() => mark.mutate({ subject_id: s.subject_id, on_date: date, status: st })}>
                    {st[0]?.toUpperCase()}{st.slice(1)}
                  </Button>
                ))}
              </div>
            </Card>
          </li>
        ))}
      </ul>
    </section>
  );
}
