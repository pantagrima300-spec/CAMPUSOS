import { NavLink, Outlet } from "react-router-dom";
import { PageHeader, pillClass } from "../../components/ui";

const TABS = [
  ["/planner", "This week", true],
  ["/planner/topics", "Topics", false],
  ["/planner/availability", "Availability", false],
] as const;

export function PlannerLayout() {
  return (
    <main className="mx-auto max-w-6xl px-4 py-6 sm:px-6 lg:px-7">
      <PageHeader eyebrow="CampusOS / Planning" title="Study Planner" subtitle={"Turn your syllabus into topics and a weekly plan around your classes. Priorities come from a transparent formula whose weights are starting assumptions, not proven science."} />
      <nav aria-label="Planner sections" className="flex flex-wrap gap-2">
        {TABS.map(([to, label, end]) => (
          <NavLink
            key={to}
            to={to}
            end={end}
            className={({ isActive }) => pillClass(isActive)}
          >
            {label}
          </NavLink>
        ))}
      </nav>
      <div className="mt-6">
        <Outlet />
      </div>
    </main>
  );
}
