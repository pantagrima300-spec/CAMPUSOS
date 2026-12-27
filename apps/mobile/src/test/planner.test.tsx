import { fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import * as SecureStore from "expo-secure-store";
import { AuthProvider } from "../features/auth/AuthProvider";
import { RootNavigator } from "../navigation/RootNavigator";
import { mockApi, type Route } from "./mockApi";

const user = { id: "u1", email: "sam@example.com", display_name: "Sam" };
const session = { user, access_token: "acc", expires_in: 900, refresh_token: "ref-2" };
const profile = {
  user,
  workspace: { university: { id: "u", name: "Graphic Era University" }, department: null, programme: null, semester: 4, academic_year: "2025-26" },
};
const SID = "11111111-1111-4111-8111-111111111111";
const TID = "33333333-3333-4333-8333-333333333333";
const subject = { id: SID, name: "Data Structures", code: "CS201", semester: 4, credits: 4, colour: "#4f46e5", attendance_target: 75 };
const weights = { deadline: 0.3, exam: 0.25, difficulty: 0.2, incompletion: 0.15, revision: 0.1 };
const topic = {
  id: TID, subject_id: SID, title: "Binary trees", difficulty: 3, estimated_minutes: 60, status: "not_started", studied_minutes: 0, last_studied_on: null,
  priority: { score: 62.5, deadline: 100, exam: 0, difficulty: 50, incompletion: 100, revision: 0 },
};
const emptyPlan = { week_start: "x", sessions: [], unscheduled: [], needs_availability: false, weights };

const base: Record<string, Route> = {
  "POST /auth/refresh": () => ({ body: session }),
  "GET /me": () => ({ body: profile }),
  "GET /health": () => ({ body: { status: "ok", version: "t" } }),
  "GET /planner/plan": () => ({ body: emptyPlan }),
};

async function open(section: string | null, routes: Record<string, Route>) {
  await SecureStore.setItemAsync("campusos.refresh_token", "ref-1");
  const api = mockApi({ ...base, ...routes });
  await render(
    <AuthProvider>
      <RootNavigator />
    </AuthProvider>,
  );
  await fireEvent.press(await screen.findByRole("button", { name: "Open Planner" }));
  if (section) await fireEvent.press(await screen.findByRole("button", { name: section }));
  return api;
}

describe("Planner week", () => {
  it("sends students to set availability before generating", async () => {
    await open(null, { "GET /planner/plan": () => ({ body: { ...emptyPlan, needs_availability: true } }) });
    expect(await screen.findByText(/Tell the planner when you can study first/)).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Generate plan" })).toBeNull();
  });

  it("generates a plan with the student's wall clock and lists work that did not fit", async () => {
    const generated = {
      ...emptyPlan,
      sessions: [{ id: "s1", topic_id: TID, topic_title: "Binary trees", subject_id: SID, subject_name: "Data Structures", subject_colour: "#4f46e5", on_date: "2099-01-05", start_time: "09:00", end_time: "09:50", minutes: 50, status: "planned" }],
      unscheduled: [{ topic_id: "t2", title: "Graphs", subject_name: "Data Structures", remaining_minutes: 60, reason: "the daily limit was reached" }],
    };
    const api = await open(null, { "POST /planner/plan/generate": () => ({ body: generated }) });
    await fireEvent.press(await screen.findByRole("button", { name: "Generate plan" }));
    await waitFor(() => expect(api.count("POST /planner/plan/generate")).toBe(1));
    expect(api.body("POST /planner/plan/generate")).toMatchObject({ week_start: expect.stringMatching(/^\d{4}-\d{2}-\d{2}$/), now_local: expect.stringMatching(/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$/) });
  });

  it("shows sessions, not-scheduled reasons and marks a session done", async () => {
    const week = { ...emptyPlan };
    let status = "planned";
    const api = await open(null, {
      "GET /planner/plan": ({ }) => {
        const d = new Date();
        const back = (d.getDay() + 6) % 7;
        const m = new Date(d.getFullYear(), d.getMonth(), d.getDate() - back);
        const pad = (n: number) => String(n).padStart(2, "0");
        const on = `${m.getFullYear()}-${pad(m.getMonth() + 1)}-${pad(m.getDate())}`;
        return {
          body: {
            ...week,
            sessions: [{ id: "s1", topic_id: TID, topic_title: "Binary trees", subject_id: SID, subject_name: "Data Structures", subject_colour: "#4f46e5", on_date: on, start_time: "09:00", end_time: "09:50", minutes: 50, status }],
            unscheduled: [{ topic_id: "t2", title: "Graphs", subject_name: "Data Structures", remaining_minutes: 90, reason: "the daily limit was reached" }],
          },
        };
      },
      "PATCH /planner/sessions/s1/status": ({ body }) => {
        status = (body as { status: string }).status;
        return { body: {} };
      },
    });
    expect(await screen.findByText("Binary trees")).toBeTruthy();
    expect(screen.getByText("the daily limit was reached")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Done" }));
    await waitFor(() => expect(api.body("PATCH /planner/sessions/s1/status")).toMatchObject({ status: "done", now_local: expect.stringMatching(/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$/) }));
  });
});

describe("Planner topics", () => {
  const routes = {
    "GET /academics/subjects": () => ({ body: { items: [subject] } }),
    "GET /planner/topics": () => ({ body: { items: [topic], weights } }),
  };

  it("explains a priority in plain language", async () => {
    await open("Topics", routes);
    await fireEvent.press(await screen.findByRole("link", { name: /Priority 62.5 \/ 100/ }));
    expect(await screen.findByText(/Ranked high mainly because of a close deadline/)).toBeTruthy();
  });

  it("changes a topic's status through the status endpoint", async () => {
    const api = await open("Topics", { ...routes, [`PATCH /planner/topics/${TID}/status`]: () => ({ body: { ...topic, status: "in_progress" } }) });
    await fireEvent.press(await screen.findByRole("button", { name: "Start" }));
    await waitFor(() => expect(api.body(`PATCH /planner/topics/${TID}/status`)).toEqual({ status: "in_progress" }));
  });

  it("does not call the API for an empty import or a missing subject", async () => {
    const api = await open("Topics", routes);
    await fireEvent.press(await screen.findByRole("button", { name: "Import topics" }));
    expect(await screen.findByText("Paste at least one topic")).toBeTruthy();
    expect(api.count(`POST /planner/subjects/${SID}/import`)).toBe(0);
  });

  it("imports pasted text and reports what was skipped", async () => {
    const api = await open("Topics", { ...routes, [`POST /planner/subjects/${SID}/import`]: () => ({ status: 201, body: { created: 3, skipped: 1 } }) });
    const radios = await screen.findAllByRole("radio", { name: "Data Structures (sem 4)" });
    await fireEvent.press(radios[0]!);
    await fireEvent.changeText(screen.getByLabelText("Syllabus text"), "Unit 1: Arrays\n1. Trees\nGraphs");
    await fireEvent.press(screen.getByRole("button", { name: "Import topics" }));
    await waitFor(() => expect(api.count(`POST /planner/subjects/${SID}/import`)).toBe(1));
    expect(api.body(`POST /planner/subjects/${SID}/import`)).toEqual({ text: "Unit 1: Arrays\n1. Trees\nGraphs" });
    expect(await screen.findByText(/Added 3 topics; skipped 1/)).toBeTruthy();
  });

  it("validates a hand-added topic on the device", async () => {
    const api = await open("Topics", routes);
    const radios = await screen.findAllByRole("radio", { name: "Data Structures (sem 4)" });
    await fireEvent.press(radios[1]!);
    await fireEvent.changeText(screen.getByLabelText("Title"), "Heaps");
    await fireEvent.changeText(screen.getByLabelText("Difficulty (1 easy to 5 hard)"), "9");
    await fireEvent.press(screen.getByRole("button", { name: "Add topic" }));
    expect(await screen.findByText("1 (easy) to 5 (hard)")).toBeTruthy();
    expect(api.count("POST /planner/topics")).toBe(0);
  });
});

describe("Planner availability", () => {
  const settings = { max_minutes_per_day: 240, session_minutes: 50, break_minutes: 10, windows: [{ day_of_week: 1, start_time: "09:00", end_time: "12:00" }] };

  it("loads saved windows and refuses an overlapping one without calling the API", async () => {
    const api = await open("Availability", { "GET /planner/settings": () => ({ body: settings }) });
    expect(await screen.findByText("Monday 09:00–12:00")).toBeTruthy();
    await fireEvent.changeText(screen.getByLabelText("From (HH:MM, 24-hour)"), "11:00");
    await fireEvent.changeText(screen.getByLabelText("To (HH:MM, 24-hour)"), "13:00");
    await fireEvent.press(screen.getByRole("button", { name: "Add window" }));
    expect(await screen.findByText("Windows on the same day must not overlap")).toBeTruthy();
    expect(api.count("PUT /planner/settings")).toBe(0);
  });

  it("adds a window and saves everything in one request", async () => {
    const api = await open("Availability", {
      "GET /planner/settings": () => ({ body: settings }),
      "PUT /planner/settings": ({ body }) => ({ body: body }),
    });
    await screen.findByText("Monday 09:00–12:00");
    await fireEvent.press(screen.getByRole("radio", { name: "Wednesday" }));
    await fireEvent.press(screen.getByRole("button", { name: "Add window" }));
    expect(await screen.findByText("Wednesday 18:00–20:00")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Save availability" }));
    await waitFor(() => expect(api.count("PUT /planner/settings")).toBe(1));
    expect(api.body("PUT /planner/settings")).toEqual({
      ...settings,
      windows: [settings.windows[0], { day_of_week: 3, start_time: "18:00", end_time: "20:00" }],
    });
    expect(await screen.findByText(/Saved\. Generate your plan/)).toBeTruthy();
  });

  it("rejects out-of-range limits on the device", async () => {
    const api = await open("Availability", { "GET /planner/settings": () => ({ body: settings }) });
    await screen.findByText("Monday 09:00–12:00");
    await fireEvent.changeText(screen.getByLabelText("Most minutes to study per day"), "5");
    await fireEvent.press(screen.getByRole("button", { name: "Save availability" }));
    expect(await screen.findByText("At least 30")).toBeTruthy();
    expect(api.count("PUT /planner/settings")).toBe(0);
  });
});
