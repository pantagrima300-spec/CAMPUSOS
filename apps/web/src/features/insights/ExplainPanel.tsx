import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link } from "react-router-dom";
import { Button, Card, ErrorBanner } from "../../components/ui";
import { describeError } from "../../lib/forms";
import { explain, getStatus, keys } from "./api";

/** Optional AI summary of the figures. Off unless the server has a provider and the student has agreed. */
export function ExplainPanel({ hasData }: { hasData: boolean }) {
  const qc = useQueryClient();
  const status = useQuery({ queryKey: keys.status, queryFn: ({ signal }) => getStatus(signal) });
  const run = useMutation({ mutationFn: explain, onSettled: () => void qc.invalidateQueries({ queryKey: keys.status }) });
  const s = status.data;
  if (!s) return null;
  return (
    <Card>
      <h2 className="text-lg font-extrabold">Explain in words (AI)</h2>
      {!s.ai ? (
        <p className="mt-1 text-sm text-muted">No AI provider is configured on this server. Everything above works without it.</p>
      ) : (
        <>
          <p className="mt-1 text-sm text-muted">Sends only subject and skill names, counts and levels to the AI provider: no question text, notes or code. {s.daily_remaining} of {s.daily_limit} left today.</p>
          {!s.consent && <p className="mt-2 text-sm">You need to agree to share data with the AI provider first, in the <Link to="/assistant" className="font-bold text-brand-600">AI Study Assistant</Link>.</p>}
          <div className="mt-3">
            <Button disabled={!s.consent || !hasData || run.isPending || s.daily_remaining === 0} onClick={() => run.mutate()}>{run.isPending ? "Writing…" : "Explain my progress"}</Button>
          </div>
          {!hasData && <p className="mt-2 text-xs text-muted">Answer some practice questions first.</p>}
          {run.isError && <div className="mt-3"><ErrorBanner>{describeError(run.error).banner ?? "The AI could not answer."}</ErrorBanner></div>}
          {run.data && (
            <div className="mt-3" aria-live="polite">
              <p className="whitespace-pre-wrap text-sm">{run.data.text}</p>
              <p className="mt-2 text-xs text-muted">{run.data.notice} ({run.data.model})</p>
            </div>
          )}
        </>
      )}
    </Card>
  );
}
