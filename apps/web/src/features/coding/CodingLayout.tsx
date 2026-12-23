import { useQuery } from "@tanstack/react-query";
import { NavLink, Outlet } from "react-router-dom";
import { PageHeader, pillClass } from "../../components/ui";
import { getStatus, keys } from "./api";

export function CodingLayout() {
  const status = useQuery({ queryKey: keys.status, queryFn: ({ signal }) => getStatus(signal) });
  return (
    <main className="mx-auto max-w-6xl px-4 py-6 sm:px-6 lg:px-7">
      <PageHeader
        eyebrow="CampusOS / Learning"
        title="Coding Arena"
        subtitle="Write your own problems with test cases, then solve them. Your code runs in an isolated sandbox with time and memory limits; the verdicts come from real runs, not from this page."
      />
      {status.data && !status.data.enabled && (
        <p role="status" className="mb-4 rounded-lg bg-warn-bg px-3 py-2 text-sm font-medium text-warn">
          Code execution is not available right now: {status.data.reason} You can still write problems and tests; running code needs the code-runner service.
        </p>
      )}
      <nav aria-label="Coding Arena sections" className="flex flex-wrap gap-2">
        <NavLink to="/coding" end className={({ isActive }) => pillClass(isActive)}>Problems</NavLink>
        <NavLink to="/coding/history" className={({ isActive }) => pillClass(isActive)}>Submissions</NavLink>
      </nav>
      <div className="mt-6">
        <Outlet />
      </div>
    </main>
  );
}
