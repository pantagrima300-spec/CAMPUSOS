import type { Overview, Profile } from "@campusos/api-contracts";
import { useQuery } from "@tanstack/react-query";
import type { ComponentType, ReactNode, SVGProps } from "react";
import { Link } from "react-router-dom";
import { IconArrow, IconBook, IconCalendar, IconClock, IconCube, IconList, IconSparkle, IconTarget, IconUsers } from "../../components/icons";
import { Card, PageHeader } from "../../components/ui";
import { fetchOverview, keys } from "../academics/api";
import { MODULES } from "../roadmap/modules";
import { ApiStatus } from "../status/ApiStatus";

export function greeting(hour: number): string {
  return hour < 5 ? "Good evening" : hour < 12 ? "Good morning" : hour < 17 ? "Good afternoon" : "Good evening";
}

const longDate = (d: Date) => d.toLocaleDateString(undefined, { weekday: "long", month: "long", day: "numeric" });
const when = (iso: string) => new Date(iso).toLocaleString(undefined, { weekday: "short", day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" });

type Ico = ComponentType<SVGProps<SVGSVGElement>>;

function Stat({ to, icon: Ico, tone, label, value, note }: { to: string; icon: Ico; tone: string; label: string; value: ReactNode; note: string }) {
  return (
    <Link to={to} className="min-w-0 rounded-card border border-line bg-panel p-3.5 shadow-card hover:border-brand sm:p-4">
      <div className="flex items-center gap-2.5">
        <span className={`inline-flex size-9 shrink-0 items-center justify-center rounded-xl ${tone}`}>
          <Ico />
        </span>
        <span className="text-sm leading-tight font-bold text-muted">{label}</span>
      </div>
      <div className="font-display mt-3 text-[25px] leading-tight font-extrabold tracking-[-.04em]">{value}</div>
      <div className="mt-1 text-sm text-muted">{note}</div>
    </Link>
  );
}

function nextUp(o: Overview | undefined): { kicker: string; title: string; body: string; cta: string; to: string } {
  if (!o || o.subject_count === 0)
    return { kicker: "Get started", title: "Set up your semester.", body: "Add your subjects first. Your timetable, deadlines, planner and attendance all build on them.", cta: "Add subjects", to: "/academics/subjects" };
  const now = Date.now();
  const upcoming = [
    ...o.assignments.filter((a) => new Date(a.due_at).getTime() >= now).map((a) => ({ at: a.due_at, label: `${a.title} is due`, to: "/academics/assignments" })),
    ...o.exams.map((x) => ({ at: x.starts_at, label: `${x.title} starts`, to: "/academics/exams" })),
  ].sort((a, b) => a.at.localeCompare(b.at));
  const first = upcoming[0];
  if (first) return { kicker: "Next up", title: `${first.label} ${when(first.at)}.`, body: "Plan study time for it, or ask the assistant about your notes.", cta: "Open planner", to: "/planner" };
  const overdue = o.assignments.filter((a) => new Date(a.due_at).getTime() < now).length;
  if (overdue > 0) return { kicker: "Needs attention", title: `${overdue} assignment${overdue > 1 ? "s are" : " is"} overdue.`, body: "Mark finished ones as done, or move the date if it changed.", cta: "Open assignments", to: "/academics/assignments" };
  const low = o.attendance.filter((s) => s.status === "below");
  if (low.length > 0)
    return { kicker: "Needs attention", title: low.length === 1 ? `${low[0]?.name} attendance is below your target.` : `${low.length} subjects are below your attendance target.`, body: "Check which classes you can still attend to get back on track.", cta: "Open attendance", to: "/academics/attendance" };
  return { kicker: "All clear", title: "Nothing due soon.", body: "A good time to get ahead: turn a syllabus into topics and a weekly plan.", cta: "Open planner", to: "/planner" };
}

export function Dashboard({ profile }: { profile: Profile }) {
  const w = profile.workspace;
  const q = useQuery({ queryKey: keys.overview, queryFn: ({ signal }) => fetchOverview(signal) });
  const o = q.data;
  const first = profile.user.display_name.split(/\s+/)[0] ?? profile.user.display_name;
  const next = nextUp(o);
  const now = new Date();
  const deadlines = (o?.assignments ?? []).slice(0, 4);

  return (
    <main className="mx-auto max-w-[1580px] px-4 pt-5 sm:px-6 sm:pt-6 lg:px-7 2xl:px-9">
      <PageHeader
        eyebrow="Student workspace"
        title={`${greeting(now.getHours())}, ${first}.`}
        subtitle="Here’s what’s happening in your academic workspace."
        actions={<div className="flex min-h-11 items-center gap-2 rounded-lg border border-line bg-panel px-3.5 text-sm font-semibold text-muted">{longDate(now)}</div>}
      />

      <section aria-labelledby="next-h" className="relative isolate overflow-hidden rounded-[19px] bg-[#231847] bg-gradient-to-br from-[#2b1d57] to-[#1a1236] px-5 py-6 text-white sm:px-7 sm:py-7">
        <IconCube className="absolute -right-6 -bottom-8 -z-10 size-56 text-[#8d69ed]/25 sm:right-10 sm:size-64" strokeWidth={0.8} />
        <div className="relative max-w-[480px]">
          <div className="mb-3 inline-flex items-center gap-1.5 rounded-full border border-[#a788fa]/45 bg-[#493376] px-2.5 py-1 text-xs font-bold tracking-[.08em] text-[#f0e6ff] uppercase">
            <IconSparkle className="size-3.5" />
            {next.kicker}
          </div>
          <h2 id="next-h" className="text-[24px] leading-tight font-extrabold tracking-[-.04em] sm:text-[29px]">
            {next.title}
          </h2>
          <p className="mt-2 max-w-[405px] text-sm leading-relaxed text-[#e1d6f6]">{next.body}</p>
          <Link to={next.to} className="mt-4 inline-flex min-h-11 items-center justify-center gap-2 rounded-lg bg-white px-3.5 text-sm font-bold text-[#372363] hover:bg-[#eee8ff]">
            {next.cta}
            <IconArrow className="size-4" />
          </Link>
        </div>
      </section>

      <div className="mt-5 grid grid-cols-2 gap-3 lg:grid-cols-4">
        <Stat to="/academics/subjects" icon={IconBook} tone="bg-[#eee9ff] text-[#6037c4] dark:bg-[#342750] dark:text-[#d6c8ff]" label="Active subjects" value={o ? String(o.subject_count) : "–"} note={w ? `Semester ${w.semester}` : "Your subjects"} />
        <Stat to="/academics/timetable" icon={IconClock} tone="bg-[#e8f2ff] text-[#2459b2] dark:bg-[#1a2c4a] dark:text-[#a9cdff]" label="Classes today" value={o ? String(o.today_classes.length) : "–"} note="From your timetable" />
        <Stat to="/academics/assignments" icon={IconList} tone="bg-[#fff0e5] text-[#a74719] dark:bg-[#3a2616] dark:text-[#fdba74]" label="Due soon" value={o ? String(o.assignments.length) : "–"} note="Assignments, next 14 days" />
        <Stat to="/academics/exams" icon={IconTarget} tone="bg-[#e3f6ef] text-[#187553] dark:bg-[#12332e] dark:text-[#5eead4]" label="Exams" value={o ? String(o.exams.length) : "–"} note="Next 30 days" />
      </div>
      {q.isError && <p role="alert" className="mt-3 rounded-lg bg-danger-bg px-3 py-2 text-sm font-medium text-danger">We could not load your overview. Subjects and deadlines will appear once it loads.</p>}

      <div className="mt-5 grid gap-4 xl:grid-cols-[1.45fr_1fr]">
        <Card className="min-w-0 !p-4 sm:!p-5">
          <div className="mb-3 flex items-center justify-between gap-2">
            <h2 className="text-lg font-extrabold">Jump back in</h2>
          </div>
          <div className="grid gap-3 sm:grid-cols-3">
            {[
              { to: "/planner", icon: IconCalendar, title: "Study Planner", text: "Topics and a weekly plan around your classes." },
              { to: "/assistant", icon: IconSparkle, title: "AI Study Assistant", text: "Ask questions about your own notes, with sources." },
              { to: "/rooms", icon: IconUsers, title: "Study Rooms", text: "A shared timer, tasks and chat with classmates." },
            ].map((m) => (
              <Link key={m.to} to={m.to} aria-label={`Open ${m.title}`} className="rounded-xl border border-line bg-soft p-4 hover:border-brand">
                <span className="inline-flex size-9 items-center justify-center rounded-xl bg-tint text-brand">
                  <m.icon />
                </span>
                <p className="mt-3 font-bold">{m.title}</p>
                <p className="mt-1 text-sm text-muted">{m.text}</p>
              </Link>
            ))}
          </div>
          {w && (
            <section aria-labelledby="ws-h" className="mt-4 rounded-xl border border-line p-4">
              <div className="flex items-start justify-between gap-3">
                <h3 id="ws-h" className="text-sm font-extrabold text-muted">Your workspace</h3>
                <Link to="/onboarding" className="text-sm font-bold text-brand">Edit</Link>
              </div>
              <p className="mt-2 text-lg font-bold">{w.university.name}</p>
              <p className="text-sm text-muted">{[w.department?.name, w.programme?.name].filter(Boolean).join(" · ") || "Department and programme not set"}</p>
              <p className="text-sm text-muted">Semester {w.semester} · {w.academic_year}</p>
              <p className="mt-3 text-xs text-muted">Self-reported details that organise your personal workspace. Not an official university record.</p>
            </section>
          )}
        </Card>

        <Card className="min-w-0 !p-4 sm:!p-5">
          <div className="mb-3 flex items-center justify-between gap-2">
            <h2 className="text-lg font-extrabold">Upcoming deadlines</h2>
            <Link to="/academics/assignments" className="inline-flex items-center gap-1 text-sm font-bold text-brand">View all <IconArrow className="size-4" /></Link>
          </div>
          {!o && !q.isError && <p className="text-sm text-muted">Loading…</p>}
          {o && deadlines.length === 0 && <p className="text-sm text-muted">Nothing due in the next 14 days.</p>}
          <ul className="space-y-2">
            {deadlines.map((a) => {
              const d = new Date(a.due_at);
              return (
                <li key={a.id}>
                  <Link to="/academics/assignments" className="flex items-center gap-3 rounded-xl border border-line p-2.5 hover:border-brand">
                    <span className="grid size-11 shrink-0 place-items-center rounded-lg bg-warn-bg text-center text-warn">
                      <span className="text-[10px] leading-none font-extrabold uppercase">{d.toLocaleDateString(undefined, { month: "short" })}</span>
                      <span className="text-base leading-none font-extrabold">{d.getDate()}</span>
                    </span>
                    <span className="min-w-0">
                      <span className="block truncate text-sm font-bold">{a.title}</span>
                      <span className="block text-xs text-muted">{when(a.due_at)}</span>
                    </span>
                  </Link>
                </li>
              );
            })}
          </ul>
        </Card>
      </div>

      {import.meta.env.DEV && (
        <div className="mt-5">
          <ApiStatus />
        </div>
      )}

      {MODULES.some((m) => m.phase > 9) && <section aria-labelledby="modules-heading" className="mt-8 pb-4">
        <h2 id="modules-heading" className="text-lg font-extrabold">Coming next</h2>
        <p className="mt-1 text-sm text-muted">These modules are not available yet. Each shows the phase that delivers it.</p>
        <ul className="mt-4 grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
          {MODULES.filter((m) => m.phase > 9).map((m) => (
            <li key={m.name} className="rounded-card border border-line bg-panel p-4 shadow-card">
              <div className="flex items-start justify-between gap-3">
                <h3 className="font-bold">{m.name}</h3>
                <span className="shrink-0 rounded-full bg-tint px-2 py-0.5 text-xs font-bold text-brand">Phase {m.phase}</span>
              </div>
              <p className="mt-1 text-sm text-muted">{m.summary}</p>
            </li>
          ))}
        </ul>
      </section>}
    </main>
  );
}
