import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import { describeStanding, type AttendanceSummary } from "@campusos/api-contracts";
import App from "../../App";
import { setSession } from "../../lib/session";
import { mockApi, session } from "../../test/mockApi";
import { AuthProvider } from "../auth/AuthProvider";

const profile = {
  user: session().user,
  workspace: { university: { id: "u", name: "Graphic Era University" }, department: null, programme: null, semester: 4, academic_year: "2025-26" },
};
const SID = "11111111-1111-4111-8111-111111111111";
const subject = { id: SID, name: "Data Structures", code: "CS201", semester: 4, credits: 4, colour: "#4f46e5", attendance_target: 75 };
const base = {
  "POST /auth/refresh": () => ({ body: session() }),
  "GET /me": () => ({ body: profile }),
};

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

describe("Academics overview", () => {
  it("guides a new student to add subjects", async () => {
    mockApi({ ...base, "GET /academics/overview": () => ({ body: { date: "2026-03-09", today_classes: [], assignments: [], exams: [], attendance: [], subject_count: 0 } }) });
    renderAt("/academics");
    expect(await screen.findByText(/Start by adding your subjects/)).toBeInTheDocument();
  });

  it("states that the data is the student's own, not official", async () => {
    mockApi({ ...base, "GET /academics/overview": () => ({ body: { date: "d", today_classes: [], assignments: [], exams: [], attendance: [], subject_count: 0 } }) });
    renderAt("/academics");
    expect(await screen.findByText(/none of it is an official record/)).toBeInTheDocument();
  });
});

describe("Subjects", () => {
  it("validates on the client and makes no API call for an empty form", async () => {
    const api = mockApi({ ...base, "GET /academics/subjects": () => ({ body: { items: [] } }) });
    renderAt("/academics/subjects");
    await userEvent.click(await screen.findByRole("button", { name: "Add subject" }));
    expect(await screen.findByText("Enter a name")).toBeInTheDocument();
    expect(api.count("POST /academics/subjects")).toBe(0);
  });

  it("defaults the semester to the workspace semester and sends clean numbers", async () => {
    const api = mockApi({
      ...base,
      "GET /academics/subjects": () => ({ body: { items: [] } }),
      "POST /academics/subjects": () => ({ status: 201, body: subject }),
    });
    renderAt("/academics/subjects");
    await userEvent.type(await screen.findByLabelText("Name"), "  Data Structures ");
    await userEvent.click(screen.getByRole("button", { name: "Add subject" }));
    await waitFor(() => expect(api.count("POST /academics/subjects")).toBe(1));
    const sent = api.calls.find((c) => c.key === "POST /academics/subjects")?.body;
    expect(sent).toMatchObject({ name: "Data Structures", semester: 4, code: null, credits: null, attendance_target: 75 });
  });

  it("suggests a colour no other subject uses yet", async () => {
    const api = mockApi({
      ...base,
      "GET /academics/subjects": () => ({ body: { items: [subject] } }),
      "POST /academics/subjects": () => ({ status: 201, body: { ...subject, id: "x", name: "Networks" } }),
    });
    renderAt("/academics/subjects");
    await screen.findByText("Data Structures");
    await userEvent.type(screen.getByLabelText("Name"), "Networks");
    await userEvent.click(screen.getByRole("button", { name: "Add subject" }));
    await waitFor(() => expect(api.count("POST /academics/subjects")).toBe(1));
    expect(api.calls.find((c) => c.key === "POST /academics/subjects")?.body).toMatchObject({ name: "Networks", colour: "#0891b2" });
  });

  it("shows a server-side field error next to the field", async () => {
    mockApi({
      ...base,
      "GET /academics/subjects": () => ({ body: { items: [] } }),
      "POST /academics/subjects": () => ({ status: 409, body: { error: { code: "duplicate", message: "you already have this subject in that semester" } } }),
    });
    renderAt("/academics/subjects");
    await userEvent.type(await screen.findByLabelText("Name"), "Algorithms");
    await userEvent.click(screen.getByRole("button", { name: "Add subject" }));
    expect(await screen.findByText("You already have this subject in that semester")).toBeInTheDocument();
  });
});

describe("Timetable", () => {
  it("asks for a subject first when there are none", async () => {
    mockApi({ ...base, "GET /academics/subjects": () => ({ body: { items: [] } }) });
    renderAt("/academics/timetable");
    expect(await screen.findByText(/Add a subject first/)).toBeInTheDocument();
  });

  it("rejects an end time before the start without calling the API", async () => {
    const api = mockApi({
      ...base,
      "GET /academics/subjects": () => ({ body: { items: [subject] } }),
      "GET /academics/timetable": () => ({ body: { items: [] } }),
    });
    renderAt("/academics/timetable");
    await userEvent.selectOptions(await screen.findByLabelText("Subject"), SID);
    const end = screen.getByLabelText("Ends");
    await userEvent.clear(end);
    await userEvent.type(end, "08:00");
    await userEvent.click(screen.getByRole("button", { name: "Add class" }));
    expect(await screen.findByText("Must be after the start time")).toBeInTheDocument();
    expect(api.count("POST /academics/timetable")).toBe(0);
  });

  it("shows a clash reported by the server next to the start time", async () => {
    mockApi({
      ...base,
      "GET /academics/subjects": () => ({ body: { items: [subject] } }),
      "GET /academics/timetable": () => ({ body: { items: [] } }),
      "POST /academics/timetable": () => ({
        status: 422,
        body: { error: { code: "validation_failed", message: "some fields are invalid", fields: { start_time: "clashes with another class that day (09:00–09:50)" } } },
      }),
    });
    renderAt("/academics/timetable");
    await userEvent.selectOptions(await screen.findByLabelText("Subject"), SID);
    await userEvent.click(screen.getByRole("button", { name: "Add class" }));
    expect(await screen.findByText("Clashes with another class that day (09:00–09:50)")).toBeInTheDocument();
  });

  it("asks before removing a class and only deletes after a yes", async () => {
    const slot = { id: "33333333-3333-4333-8333-333333333333", subject_id: SID, day_of_week: 1, start_time: "09:00", end_time: "09:50", room: null, kind: "lecture" };
    const api = mockApi({
      ...base,
      "GET /academics/subjects": () => ({ body: { items: [subject] } }),
      "GET /academics/timetable": () => ({ body: { items: [slot] } }),
      [`DELETE /academics/timetable/${slot.id}`]: () => ({ status: 204 }),
    });
    const confirm = vi.fn().mockReturnValueOnce(false).mockReturnValueOnce(true);
    vi.stubGlobal("confirm", confirm);
    renderAt("/academics/timetable");
    expect(await screen.findByText(/09:00–09:50 · Lecture/)).toBeInTheDocument();
    const remove = screen.getByRole("button", { name: "Remove Data Structures on Monday at 09:00" });
    await userEvent.click(remove);
    expect(api.count(`DELETE /academics/timetable/${slot.id}`)).toBe(0);
    await userEvent.click(remove);
    await waitFor(() => expect(api.count(`DELETE /academics/timetable/${slot.id}`)).toBe(1));
    expect(confirm).toHaveBeenCalledTimes(2);
  });
});

describe("Timetable editing and per-class attendance", () => {
  const slot = { id: "33333333-3333-4333-8333-333333333333", subject_id: SID, day_of_week: 1, start_time: "09:00", end_time: "09:50", room: null, kind: "lecture" };

  it("edits a class in place instead of only allowing remove", async () => {
    const api = mockApi({
      ...base,
      "GET /academics/subjects": () => ({ body: { items: [subject] } }),
      "GET /academics/timetable": () => ({ body: { items: [slot] } }),
      [`PUT /academics/timetable/${slot.id}`]: ({ body }) => ({ body: { id: slot.id, ...(body as object) } }),
    });
    renderAt("/academics/timetable");
    await userEvent.click(await screen.findByRole("button", { name: "Edit Data Structures on Monday at 09:00" }));
    expect(screen.getByRole("heading", { name: "Edit class" })).toBeInTheDocument();
    const ends = screen.getByLabelText("Ends");
    await userEvent.clear(ends);
    await userEvent.type(ends, "10:10");
    await userEvent.click(screen.getByRole("button", { name: "Save changes" }));
    await waitFor(() => expect(api.count(`PUT /academics/timetable/${slot.id}`)).toBe(1));
    expect(api.calls.find((c) => c.key === `PUT /academics/timetable/${slot.id}`)?.body).toMatchObject({ subject_id: SID, end_time: "10:10" });
  });

  it("marks a single class from Today's classes and sends which class it was", async () => {
    const today = { ...slot, subject_name: "Data Structures", subject_colour: "#4f46e5", marked: null };
    const api = mockApi({
      ...base,
      "GET /academics/overview": () => ({ body: { date: "2026-03-09", today_classes: [today], assignments: [], exams: [], attendance: [], subject_count: 1 } }),
      "PUT /academics/attendance": ({ body }) => ({ body: { id: "r", ...(body as object) } }),
    });
    renderAt("/academics");
    await userEvent.click(await screen.findByRole("button", { name: "Present: Data Structures at 09:00" }));
    await waitFor(() => expect(api.count("PUT /academics/attendance")).toBe(1));
    expect(api.calls.find((c) => c.key === "PUT /academics/attendance")?.body).toEqual({ subject_id: SID, on_date: "2026-03-09", status: "present", slot_id: slot.id });
  });
});

describe("Assignments", () => {
  it("marks an assignment done through the status endpoint", async () => {
    const a = { id: "22222222-2222-4222-8222-222222222222", subject_id: SID, title: "Lab report", notes: null, due_at: "2099-01-01T10:00:00Z", status: "todo", completed_at: null };
    const api = mockApi({
      ...base,
      "GET /academics/subjects": () => ({ body: { items: [subject] } }),
      "GET /academics/assignments": () => ({ body: { items: [a] } }),
      [`PATCH /academics/assignments/${a.id}/status`]: () => ({ body: { ...a, status: "done", completed_at: "2026-01-01T00:00:00Z" } }),
    });
    renderAt("/academics/assignments");
    await userEvent.click(await screen.findByRole("checkbox", { name: /Mark "Lab report" done/ }));
    await waitFor(() => expect(api.count(`PATCH /academics/assignments/${a.id}/status`)).toBe(1));
    expect(api.calls.find((c) => c.key.startsWith("PATCH"))?.body).toEqual({ status: "done" });
  });
});

describe("Attendance", () => {
  const summary = { subject_id: SID, name: "Data Structures", colour: "#4f46e5", target: 75, present: 5, absent: 2, cancelled: 0, percent: 71.43, status: "below", can_miss: 0, must_attend: 1 };

  it("shows the percentage with a plain-language explanation and records a mark", async () => {
    const api = mockApi({
      ...base,
      "GET /academics/attendance/summary": () => ({ body: { items: [summary] } }),
      "PUT /academics/attendance": ({ body }) => ({ body: { id: "r", ...(body as object) } }),
    });
    renderAt("/academics/attendance");
    expect(await screen.findByText("71.4%")).toBeInTheDocument();
    expect(screen.getByText(/Attending the next 1 class in a row/)).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Absent" }));
    await waitFor(() => expect(api.count("PUT /academics/attendance")).toBe(1));
    expect(api.calls.find((c) => c.key === "PUT /academics/attendance")?.body).toMatchObject({ subject_id: SID, status: "absent" });
  });
});

describe("describeStanding", () => {
  const s = (p: Partial<AttendanceSummary>): AttendanceSummary => ({
    subject_id: "a", name: "A", colour: "#000000", target: 75, present: 0, absent: 0, cancelled: 0, percent: null, status: "no_data", can_miss: 0, must_attend: null, ...p,
  });
  it("covers every status without overpromising", () => {
    expect(describeStanding(s({}))).toMatch(/No classes recorded/);
    expect(describeStanding(s({ status: "safe", can_miss: 1 }))).toBe("You can miss 1 more class and stay at or above 75%.");
    expect(describeStanding(s({ status: "safe", can_miss: 3 }))).toMatch(/3 more classes/);
    expect(describeStanding(s({ status: "at_edge" }))).toMatch(/Missing the next class would drop/);
    expect(describeStanding(s({ status: "at_edge", present: 1, percent: 100 }))).toBe("Above your 75% target, but missing the next class would drop you below it.");
    expect(describeStanding(s({ status: "below", must_attend: 4 }))).toMatch(/next 4 classes in a row/);
    expect(describeStanding(s({ status: "below", must_attend: null, target: 100 }))).toMatch(/cannot be reached/);
  });
});
