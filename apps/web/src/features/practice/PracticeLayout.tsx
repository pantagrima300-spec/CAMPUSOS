import { NavLink, Outlet } from "react-router-dom";
import { PageHeader, pillClass } from "../../components/ui";

export function PracticeLayout() {
  return (
    <main className="mx-auto max-w-6xl px-4 py-6 sm:px-6 lg:px-7">
      <PageHeader
        eyebrow="CampusOS / Learning"
        title="PracticeLab"
        subtitle="Practise from your own question bank. CampusOS supplies no questions: everything here is what you add, and previous-year labels are yours, not verified."
      />
      <nav aria-label="PracticeLab sections" className="flex flex-wrap gap-2">
        <NavLink to="/practice" end className={({ isActive }) => pillClass(isActive)}>Practice</NavLink>
        <NavLink to="/practice/questions" className={({ isActive }) => pillClass(isActive)}>Question bank</NavLink>
        <NavLink to="/practice/pyq" className={({ isActive }) => pillClass(isActive)}>Past papers</NavLink>
        <NavLink to="/practice/progress" className={({ isActive }) => pillClass(isActive)}>Progress</NavLink>
        <NavLink to="/practice/evaluation" className={({ isActive }) => pillClass(isActive)}>Evaluation</NavLink>
      </nav>
      <div className="mt-6">
        <Outlet />
      </div>
    </main>
  );
}
