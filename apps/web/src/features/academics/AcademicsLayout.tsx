import { NavLink, Outlet } from "react-router-dom";
import { PageHeader, pillClass } from "../../components/ui";

const TABS = [
  ["/academics", "Overview", true],
  ["/academics/subjects", "Subjects", false],
  ["/academics/timetable", "Timetable", false],
  ["/academics/assignments", "Assignments", false],
  ["/academics/exams", "Exams", false],
  ["/academics/attendance", "Attendance", false],
] as const;

export function AcademicsLayout() {
  return (
    <main className="mx-auto max-w-6xl px-4 py-6 sm:px-6 lg:px-7">
      <PageHeader eyebrow="CampusOS / Academics" title="Academic Command Center" subtitle={"Your own subjects, timetable, deadlines and attendance. You enter everything yourself; none of it is an official record."} />
      <nav aria-label="Academics sections" className="flex flex-wrap gap-2">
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
