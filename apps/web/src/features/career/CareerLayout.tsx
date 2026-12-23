import { NavLink, Outlet } from "react-router-dom";
import { PageHeader, pillClass } from "../../components/ui";

export function CareerLayout() {
  return (
    <main className="mx-auto max-w-6xl px-4 py-6 sm:px-6 lg:px-7">
      <PageHeader
        eyebrow="CampusOS / Career"
        title="Career"
        subtitle="A tracker for your placement preparation. CampusOS lists, verifies and recommends no jobs: everything here is what you enter, with the source you found it from."
      />
      <nav aria-label="Career sections" className="flex flex-wrap gap-2">
        <NavLink to="/career" end className={({ isActive }) => pillClass(isActive)}>Overview</NavLink>
        <NavLink to="/career/dsa" className={({ isActive }) => pillClass(isActive)}>DSA</NavLink>
        <NavLink to="/career/projects" className={({ isActive }) => pillClass(isActive)}>Projects</NavLink>
        <NavLink to="/career/opportunities" className={({ isActive }) => pillClass(isActive)}>Opportunities</NavLink>
      </nav>
      <div className="mt-6">
        <Outlet />
      </div>
    </main>
  );
}
