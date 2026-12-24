import type { Profile } from "@campusos/api-contracts";
import { useEffect, useRef, useState, type ComponentType, type ReactNode, type SVGProps } from "react";
import { Link, NavLink, useLocation } from "react-router-dom";
import { useAuth } from "../features/auth/AuthProvider";
import { MODULES } from "../features/roadmap/modules";
import { useTheme } from "../lib/theme";
import {
  IconBook,
  IconCalendar,
  IconCheck,
  IconChevron,
  IconClock,
  IconCube,
  IconGrid,
  IconHome,
  IconList,
  IconLock,
  IconLogout,
  IconMenu,
  IconMoon,
  IconPlus,
  IconSparkle,
  IconSun,
  IconBriefcase,
  IconChart,
  IconGraph,
  IconCode,
  IconTarget,
  IconUsers,
} from "./icons";

type Icon = ComponentType<SVGProps<SVGSVGElement>>;
interface Item {
  to: string;
  label: string;
  icon: Icon;
  end?: boolean;
}

/** Only real, working destinations. Modules that are not built yet are listed separately and disabled. */
export const NAV_GROUPS: { title: string; items: Item[] }[] = [
  { title: "Overview", items: [{ to: "/", label: "Dashboard", icon: IconGrid, end: true }] },
  {
    title: "Academics",
    items: [
      { to: "/academics", label: "Overview", icon: IconHome, end: true },
      { to: "/academics/subjects", label: "Subjects", icon: IconBook },
      { to: "/academics/timetable", label: "Timetable", icon: IconClock },
      { to: "/academics/assignments", label: "Assignments", icon: IconList },
      { to: "/academics/exams", label: "Exams", icon: IconTarget },
      { to: "/academics/attendance", label: "Attendance Tracker", icon: IconCheck },
    ],
  },
  {
    title: "Planning",
    items: [
      { to: "/planner", label: "Study Planner", icon: IconCalendar, end: true },
      { to: "/planner/topics", label: "Topics", icon: IconList },
      { to: "/planner/availability", label: "Availability", icon: IconClock },
    ],
  },
  {
    title: "Learning",
    items: [
      { to: "/assistant", label: "AI Study Assistant", icon: IconSparkle },
      { to: "/documents", label: "Document Review", icon: IconList },
      { to: "/practice", label: "PracticeLab", icon: IconTarget },
      { to: "/coding", label: "Coding Arena", icon: IconCode },
      { to: "/profile/learning", label: "Learning Profile", icon: IconChart },
      { to: "/mistakes", label: "Mistake Review", icon: IconList },
      { to: "/knowledge", label: "Knowledge Graph", icon: IconGraph },
      { to: "/insights", label: "Insights", icon: IconChart },
      { to: "/optlab", label: "Optimisation Lab", icon: IconChart },
      { to: "/career", label: "Career", icon: IconBriefcase },
    ],
  },
  { title: "Collaboration", items: [{ to: "/rooms", label: "Study Rooms", icon: IconUsers }] },
];

const TABS: Item[] = [
  { to: "/", label: "Home", icon: IconGrid, end: true },
  { to: "/academics", label: "Academics", icon: IconBook },
  { to: "/planner", label: "Planner", icon: IconCalendar },
  { to: "/assistant", label: "AI", icon: IconSparkle },
  { to: "/rooms", label: "Rooms", icon: IconUsers },
];

const QUICK: { to: string; label: string }[] = [
  { to: "/academics/assignments", label: "Add an assignment" },
  { to: "/planner/topics", label: "Add a study topic" },
  { to: "/assistant", label: "Upload notes and ask a question" },
  { to: "/practice/questions", label: "Add a practice question" },
  { to: "/rooms", label: "Create a study room" },
];

const initials = (name: string) =>
  name
    .split(/\s+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((p) => p[0]!.toUpperCase())
    .join("") || "?";

/** Closes a popover on outside click or Escape. */
function useDismiss(open: boolean, close: () => void) {
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!open) return;
    const onDown = (e: MouseEvent) => {
      if (ref.current && !ref.current.contains(e.target as Node)) close();
    };
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && close();
    document.addEventListener("mousedown", onDown);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("mousedown", onDown);
      document.removeEventListener("keydown", onKey);
    };
  }, [open, close]);
  return ref;
}

function NavItem({ item, onNavigate }: { item: Item; onNavigate: () => void }) {
  const Ico = item.icon;
  return (
    <NavLink
      to={item.to}
      end={item.end}
      onClick={onNavigate}
      className={({ isActive }) =>
        `relative flex min-h-11 w-full items-center gap-2.5 rounded-lg px-2.5 text-sm ${
          isActive ? "bg-tint font-bold text-brand" : "font-semibold text-muted hover:bg-soft hover:text-ink"
        }`
      }
    >
      <Ico />
      <span className="truncate">{item.label}</span>
    </NavLink>
  );
}

function Sidebar({ open, close, profile }: { open: boolean; close: () => void; profile: Profile }) {
  const soon = MODULES.filter((m) => m.phase > 9);
  return (
    <>
      {open && <div className="fixed inset-0 z-40 bg-black/40 lg:hidden" onClick={close} aria-hidden="true" />}
      <aside
        id="app-sidebar"
        aria-label="Main navigation"
        className={`fixed inset-y-0 left-0 z-50 flex w-64 flex-col border-r border-line bg-panel transition-transform lg:w-[244px] lg:translate-x-0 ${open ? "translate-x-0" : "-translate-x-full"}`}
      >
        <div className="flex h-[68px] shrink-0 items-center justify-between gap-2.5 border-b border-line px-4 lg:px-[18px]">
          <Link to="/" onClick={close} className="flex min-h-11 items-center gap-2.5">
            <span className="flex size-9 shrink-0 items-center justify-center rounded-[10px] bg-[#704ee4] text-white shadow-[0_3px_8px_#6948d84a]">
              <IconCube />
            </span>
            <span className="font-display text-[20px] font-extrabold tracking-[-.05em]">
              Campus<span className="text-brand">OS</span>
            </span>
          </Link>
          <button type="button" onClick={close} aria-label="Close navigation" className="grid size-11 place-items-center rounded-lg text-muted hover:bg-soft lg:hidden">
            <IconMenu />
          </button>
        </div>
        <div className="min-h-0 flex-1 overflow-y-auto overscroll-contain px-3 py-3">
          <nav aria-label="Sections">
            {NAV_GROUPS.map((g) => (
              <div key={g.title} className="mb-3">
                <div className="px-2.5 pt-1 pb-1 text-xs font-extrabold tracking-[.13em] text-muted uppercase">{g.title}</div>
                {g.items.map((it) => (
                  <NavItem key={it.to} item={it} onNavigate={close} />
                ))}
              </div>
            ))}
            {soon.length > 0 && <div className="mb-3">
              <div className="px-2.5 pt-1 pb-1 text-xs font-extrabold tracking-[.13em] text-muted uppercase">Coming later</div>
              {soon.map((m) => (
                <div key={m.name} aria-disabled="true" className="flex min-h-11 w-full items-center gap-2.5 rounded-lg px-2.5 text-sm font-semibold text-muted opacity-70" title={`Not built yet (phase ${m.phase})`}>
                  <IconLock />
                  <span className="truncate">{m.name}</span>
                  <span className="ml-auto rounded-full bg-soft px-2 py-0.5 text-[11px] font-bold">Soon</span>
                </div>
              ))}
            </div>}
          </nav>
        </div>
        <div className="shrink-0 border-t border-line p-3">
          <Link to="/onboarding" onClick={close} className="flex min-h-11 items-center gap-2.5 rounded-lg px-2 hover:bg-soft">
            <span className="grid size-8 shrink-0 place-items-center rounded-full bg-tint text-xs font-extrabold text-brand">{initials(profile.user.display_name)}</span>
            <span className="min-w-0 text-left">
              <span className="block truncate text-sm font-bold">{profile.user.display_name}</span>
              <span className="block truncate text-xs text-muted">Student workspace</span>
            </span>
          </Link>
        </div>
      </aside>
    </>
  );
}

function Popover({ label, button, children, align = "right" }: { label: string; button: ReactNode; children: (close: () => void) => ReactNode; align?: "left" | "right" }) {
  const [open, setOpen] = useState(false);
  const ref = useDismiss(open, () => setOpen(false));
  return (
    <div ref={ref} className="relative">
      <button type="button" aria-label={label} aria-haspopup="menu" aria-expanded={open} onClick={() => setOpen((o) => !o)} className="contents">
        {button}
      </button>
      {open && (
        <div role="menu" aria-label={label} className={`absolute top-[calc(100%+6px)] z-50 w-64 rounded-xl border border-line bg-panel p-1.5 shadow-card ${align === "right" ? "right-0" : "left-0"}`}>
          {children(() => setOpen(false))}
        </div>
      )}
    </div>
  );
}

const menuItem = "flex min-h-11 w-full items-center gap-2 rounded-lg px-3 text-left text-sm font-semibold text-ink hover:bg-soft";

function TopBar({ profile, openNav }: { profile: Profile; openNav: () => void }) {
  const { theme, toggle } = useTheme();
  const { signOut } = useAuth();
  const dark = theme === "dark";
  return (
    <header className="sticky top-0 z-30 flex h-[68px] items-center justify-between gap-2 border-b border-line bg-panel px-3 sm:px-5 lg:px-7">
      <div className="flex min-w-0 flex-1 items-center gap-1 sm:gap-2">
        <button type="button" onClick={openNav} aria-label="Open navigation" aria-controls="app-sidebar" className="grid size-11 shrink-0 place-items-center rounded-lg text-muted hover:bg-soft lg:hidden">
          <IconMenu />
        </button>
        {profile.workspace && (
          <span className="hidden min-h-11 items-center gap-1.5 rounded-lg px-2.5 text-sm font-bold text-muted md:flex">
            <span className="size-1.5 rounded-full bg-[#8d69ed]" aria-hidden="true" />
            Semester {profile.workspace.semester} · {profile.workspace.academic_year}
          </span>
        )}
      </div>
      <div className="flex shrink-0 items-center gap-0.5 sm:gap-2">
        <Popover
          label="Quick actions"
          button={
            <span className="inline-flex min-h-11 items-center justify-center gap-2 rounded-lg bg-brand-600 px-2.5 text-sm font-bold text-white hover:bg-brand-hover sm:px-3.5">
              <IconPlus />
              <span className="hidden sm:inline">Quick actions</span>
            </span>
          }
        >
          {(close) =>
            QUICK.map((q) => (
              <Link key={q.to + q.label} to={q.to} role="menuitem" onClick={close} className={menuItem}>
                {q.label}
              </Link>
            ))
          }
        </Popover>
        <button type="button" onClick={toggle} aria-label={dark ? "Switch to light theme" : "Switch to dark theme"} className="grid size-11 place-items-center rounded-lg text-muted hover:bg-soft">
          {dark ? <IconSun /> : <IconMoon />}
        </button>
        <Popover
          label="Account menu"
          button={<span className="grid size-11 place-items-center rounded-full hover:bg-soft"><span className="grid size-8 place-items-center rounded-full bg-tint text-xs font-extrabold text-brand">{initials(profile.user.display_name)}</span></span>}
        >
          {(close) => (
            <>
              <div className="px-3 py-2">
                <p className="truncate text-sm font-bold">{profile.user.display_name}</p>
                <p className="truncate text-xs text-muted">{profile.user.email}</p>
              </div>
              <Link to="/onboarding" role="menuitem" onClick={close} className={menuItem}>
                <IconChevron className="-rotate-90" />
                Edit workspace
              </Link>
              <Link to="/account" role="menuitem" onClick={close} className={menuItem}>
                <IconChevron className="-rotate-90" />
                Your data
              </Link>
              <button type="button" role="menuitem" onClick={() => void signOut()} className={menuItem}>
                <IconLogout />
                Sign out
              </button>
            </>
          )}
        </Popover>
      </div>
    </header>
  );
}

function BottomTabs() {
  return (
    <nav aria-label="Primary" className="fixed inset-x-0 bottom-0 z-30 grid grid-cols-5 gap-1 border-t border-line bg-panel px-2 pt-1.5 pb-[max(0.375rem,env(safe-area-inset-bottom))] lg:hidden">
      {TABS.map((t) => {
        const Ico = t.icon;
        return (
          <NavLink
            key={t.to}
            to={t.to}
            end={t.end}
            className={({ isActive }) => `flex min-h-12 flex-col items-center justify-center gap-0.5 rounded-lg text-xs font-bold ${isActive ? "bg-tint text-brand" : "text-muted"}`}
          >
            <Ico />
            {t.label}
          </NavLink>
        );
      })}
    </nav>
  );
}

/** The signed-in frame: sidebar on large screens, a drawer plus bottom tabs on small ones. */
export function AppShell({ profile, children }: { profile: Profile; children: ReactNode }) {
  const [open, setOpen] = useState(false);
  const { pathname } = useLocation();
  useEffect(() => setOpen(false), [pathname]);
  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && setOpen(false);
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [open]);
  return (
    <div className="min-h-dvh bg-canvas font-sans text-ink">
      <Sidebar open={open} close={() => setOpen(false)} profile={profile} />
      <div className="lg:pl-[244px]">
        <TopBar profile={profile} openNav={() => setOpen(true)} />
        <div className="pb-24 lg:pb-8">{children}</div>
      </div>
      <BottomTabs />
    </div>
  );
}

