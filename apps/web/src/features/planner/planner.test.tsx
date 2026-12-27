import { addDays, mondayOf, localDate } from "@campusos/api-contracts";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import App from "../../App";
import { setSession } from "../../lib/session";
import { mockApi, session } from "../../test/mockApi";
import { AuthProvider } from "../auth/AuthProvider";

const profile = {
  user: session().user,
  workspace: { university: { id: "u", name: "Graphic Era University" }, department: null, programme: null, semester: 4, academic_year: "2025-26" },
};
const SID = "11111111-1111-4111-8111-111111111111";
const subject = { id: SID, name: "Data Structures", code: null, semester: 4, credits: null, colour: "#4f46e5", attendance_target: 75 };
const weights = { deadline: 0.3, exam: 0.25, difficulty: 0.2, incompletion: 0.15, revision: 0.1 };
const topic = {
  id: "22222222-2222-4222-8222-222222222222", subject_id: SID, title: "Binary trees", difficulty: 4, estimated_minutes: 90, status: "not_started", studied_minutes: 0, last_studied_on: null,
  priority: { score: 71.5, deadline: 100, exam: 80, difficulty: 75, incompletion: 100, revision: 0 },
};
const base = { "POST /auth/refresh": () => ({ body: session() }), "GET /me": () => ({ body: profile }), "GET /academics/subjects": () => ({ body: { items: [subject] } }) };

function renderAt(path: string) {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={client}>
      <MemoryRouter initialEntries={[path]}>
        <AuthProvider>
          <App />
        </AuthProvider>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}
afterEach(() => {
  vi.unstubAllGlobals();
  setSession(null);
});

describe("Topics", () => {
  it("explains a priority score in plain words, with its components", async () => {
    mockApi({ ...base, "GET /planner/topics": () => ({ body: { items: [topic], weights } }) });
    renderAt("/planner/topics");
    await userEvent.click(await screen.findByText(/Priority 71.5 \/ 100/));
    expect(screen.getByText("Ranked high mainly because of a close deadline and an upcoming exam.")).toBeInTheDocument();
    expect(screen.getByText(/Deadline 100 · Exam 80/)).toBeInTheDocument();
  });

  it("requires a subject and text before importing, with no API call", async () => {
    const api = mockApi({ ...base, "GET /planner/topics": () => ({ body: { items: [], weights } }) });
    renderAt("/planner/topics");
    await userEvent.click(await screen.findByRole("button", { name: "Import topics" }));
    expect(await screen.findByText("Choose a subject")).toBeInTheDocument();
    expect(screen.getByText("Paste at least one topic")).toBeInTheDocument();
    expect(api.calls.some((c) => c.key.includes("/import"))).toBe(false);
  });

  it("imports pasted text and reports created and skipped counts", async () => {
    const api = mockApi({
      ...base,
      "GET /planner/topics": () => ({ body: { items: [], weights } }),
      [`POST /planner/subjects/${SID}/import`]: () => ({ status: 201, body: { created: 4, skipped: 2 } }),
    });
    renderAt("/planner/topics");
    const form = await screen.findByRole("form", { name: "Import syllabus" });
    await userEvent.selectOptions(within(form).getByLabelText("Subject"), SID);
    await userEvent.type(within(form).getByLabelText("Syllabus text"), "Arrays{enter}Trees");
    await userEvent.click(within(form).getByRole("button", { name: "Import topics" }));
    expect(await screen.findByText(/Added 4 topics; skipped 2/)).toBeInTheDocument();
    expect(api.calls.find((c) => c.key.endsWith("/import"))?.body).toEqual({ text: "Arrays\nTrees" });
  });

  it("changes a topic's status through the status endpoint", async () => {
    const api = mockApi({
      ...base,
      "GET /planner/topics": () => ({ body: { items: [topic], weights } }),
      [`PATCH /planner/topics/${topic.id}/status`]: () => ({ body: { ...topic, status: "done", priority: null } }),
    });
    renderAt("/planner/topics");
    await userEvent.click(await screen.findByRole("button", { name: "Mark Binary trees done" }));
    await waitFor(() => expect(api.count(`PATCH /planner/topics/${topic.id}/status`)).toBe(1));
    expect(api.calls.find((c) => c.key.startsWith("PATCH"))?.body).toEqual({ status: "done" });
  });

  it("rejects an out-of-range estimate on the client", async () => {
    const api = mockApi({ ...base, "GET /planner/topics": () => ({ body: { items: [], weights } }) });
    renderAt("/planner/topics");
    const form = await screen.findByRole("form", { name: "Add topic" });
    await userEvent.selectOptions(within(form).getByLabelText("Subject"), SID);
    await userEvent.type(within(form).getByLabelText("Title"), "Heaps");
    const mins = within(form).getByLabelText("Minutes needed");
    await userEvent.clear(mins);
    await userEvent.type(mins, "5");
    await userEvent.click(within(form).getByRole("button", { name: "Add topic" }));
    expect(await screen.findByText("At least 15 minutes")).toBeInTheDocument();
    expect(api.count("POST /planner/topics")).toBe(0);
  });
});

describe("Availability", () => {
  const settings = { max_minutes_per_day: 240, session_minutes: 50, break_minutes: 10, windows: [{ day_of_week: 1, start_time: "08:00", end_time: "10:00" }] };

  it("refuses a window that overlaps an existing one", async () => {
    mockApi({ ...base, "GET /planner/settings": () => ({ body: settings }) });
    renderAt("/planner/availability");
    const from = await screen.findByLabelText("From");
    await userEvent.clear(from);
    await userEvent.type(from, "09:00");
    await userEvent.click(screen.getByRole("button", { name: "Add window" }));
    expect(await screen.findByText("Windows on the same day must not overlap")).toBeInTheDocument();
  });

  it("saves the windows and limits", async () => {
    const api = mockApi({ ...base, "GET /planner/settings": () => ({ body: settings }), "PUT /planner/settings": ({ body }) => ({ body }) });
    renderAt("/planner/availability");
    await screen.findByText("Monday 08:00–10:00");
    await userEvent.click(screen.getByRole("button", { name: "Add window" }));
    await userEvent.click(screen.getByRole("button", { name: "Save availability" }));
    await waitFor(() => expect(api.count("PUT /planner/settings")).toBe(1));
    const sent = api.calls.find((c) => c.key === "PUT /planner/settings")?.body as typeof settings;
    expect(sent.windows).toHaveLength(2);
    expect(sent).toMatchObject({ max_minutes_per_day: 240, session_minutes: 50, break_minutes: 10 });
    expect(await screen.findByText(/Saved/)).toBeInTheDocument();
  });
});

describe("Plan", () => {
  const monday = mondayOf(localDate());
  const view = (over: object = {}) => ({ week_start: monday, sessions: [], unscheduled: [], needs_availability: false, weights, ...over });
  const sess = { id: "s1", topic_id: topic.id, topic_title: "Binary trees", subject_id: SID, subject_name: "Data Structures", subject_colour: "#4f46e5", on_date: monday, start_time: "08:00", end_time: "08:50", minutes: 50, status: "planned" };

  it("asks for availability first and blocks generation", async () => {
    mockApi({ ...base, "GET /planner/plan": () => ({ body: view({ needs_availability: true }) }) });
    renderAt("/planner");
    expect(await screen.findByText(/Tell the planner when you can study first/)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Generate plan" })).toBeDisabled();
  });

  it("shows sessions and lists unscheduled work with its reason", async () => {
    mockApi({
      ...base,
      "GET /planner/plan": () => ({
        body: view({ sessions: [sess], unscheduled: [{ topic_id: "t2", title: "Graphs", subject_name: "Data Structures", remaining_minutes: 90, reason: "your daily study limit is reached on the days that have free time" }] }),
      }),
    });
    renderAt("/planner");
    expect(await screen.findByText("Binary trees")).toBeInTheDocument();
    expect(screen.getByText(/08:00–08:50 · 50 min/)).toBeInTheDocument();
    expect(screen.getByText("Not scheduled")).toBeInTheDocument();
    expect(screen.getByText(/1 h 30 min left/)).toBeInTheDocument();
    expect(screen.getByText(/your daily study limit is reached/)).toBeInTheDocument();
  });

  it("generates for the displayed Monday with the student's local clock, and marks a session done", async () => {
    const api = mockApi({
      ...base,
      "GET /planner/plan": () => ({ body: view() }),
      "POST /planner/plan/generate": () => ({ body: view({ sessions: [sess] }) }),
      "PATCH /planner/sessions/s1/status": () => ({ body: { ...sess, status: "done" } }),
    });
    renderAt("/planner");
    await userEvent.click(await screen.findByRole("button", { name: "Generate plan" }));
    expect(await screen.findByText("Binary trees")).toBeInTheDocument();
    const body = api.calls.find((c) => c.key === "POST /planner/plan/generate")?.body as { week_start: string; now_local: string };
    expect(body.week_start).toBe(monday);
    expect(body.now_local).toMatch(/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$/);
    await userEvent.click(screen.getByRole("button", { name: "Mark Binary trees session done" }));
    await waitFor(() => expect(api.count("PATCH /planner/sessions/s1/status")).toBe(1));
    expect(api.calls.find((c) => c.key.startsWith("PATCH"))?.body).toMatchObject({ status: "done", now_local: expect.stringMatching(/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$/) });
  });

  it("does not let a session on a later day be marked done", async () => {
    const later = { ...sess, on_date: addDays(monday, 7) };
    mockApi({ ...base, "GET /planner/plan": () => ({ body: view({ sessions: [later] }) }) });
    renderAt("/planner");
    await userEvent.click(await screen.findByRole("button", { name: "Next week" }));
    expect(await screen.findByRole("button", { name: "Mark Binary trees session done" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "Skip Binary trees session" })).toBeEnabled();
  });
});
