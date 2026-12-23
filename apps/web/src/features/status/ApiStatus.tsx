import { useQuery } from "@tanstack/react-query";
import { fetchHealth } from "../../lib/api";

/** Live connection status to the CampusOS API (real request, no mock data). */
export function ApiStatus() {
  const { data, error, isPending, isFetching, refetch } = useQuery({
    queryKey: ["health"],
    queryFn: ({ signal }) => fetchHealth(signal),
    retry: false,
    refetchInterval: 30_000,
  });

  let tone = "bg-warn-bg text-warn";
  let label = "Checking API…";
  let detail = "";

  if (!isPending && data?.status === "ok") {
    tone = "bg-ok-bg text-ok";
    label = "API connected";
    detail = `Version ${data.version}`;
  } else if (!isPending && data?.status === "degraded") {
    tone = "bg-warn-bg text-warn";
    label = "API reachable, database unavailable";
    detail = `Version ${data.version}`;
  } else if (error) {
    tone = "bg-danger-bg text-danger";
    label = "API unreachable";
    detail = error.message;
  }

  return (
    <section aria-labelledby="api-status-heading" className="rounded-card border border-line bg-surface p-5">
      <h2 id="api-status-heading" className="text-sm font-semibold text-ink-muted">
        System status
      </h2>
      <div className="mt-3 flex flex-wrap items-center justify-between gap-3">
        <p role="status" className={`inline-flex items-center rounded-full px-3 py-1 text-sm font-medium ${tone}`}>
          {label}
        </p>
        <button
          type="button"
          onClick={() => void refetch()}
          disabled={isFetching}
          className="rounded-lg border border-line px-3 py-1.5 text-sm font-medium text-ink hover:bg-canvas disabled:opacity-50"
        >
          {isFetching ? "Checking…" : "Check again"}
        </button>
      </div>
      {detail && <p className="mt-2 text-sm text-ink-muted">{detail}</p>}
    </section>
  );
}
