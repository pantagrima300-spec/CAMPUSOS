import { dateAndTimeToIso, localDate, addDays } from "@campusos/api-contracts";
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
const subject = { id: SID, name: "Data Structures", code: "CS201", semester: 4, credits: 4, colour: "#4f46e5", attendance_target: 75 };
const emptyOverview = { date: "d", today_classes: [], assignments: [], exams: [], attendance: [], subject_count: 0 };

const base: Record<string, Route> = {
  "POST /auth/refresh": () => ({ body: session }),
  "GET /me": () => ({ body: profile }),
  "GET /health": () => ({ body: { status: "ok", version: "t" } }),
  "GET /academics/overview": () => ({ body: emptyOverview }),
};

/** Signs in with a stored token, opens Academics, then opens one section. */
async function open(section: string | null, routes: Record<string, Route>) {
  await SecureStore.setItemAsync("campusos.refresh_token", "ref-1");
  const api = mockApi({ ...base, ...routes });
  await render(
    <AuthProvider>
      <RootNavigator />
    </AuthProvider>,
  );
  await fireEvent.press(await screen.findByRole("button", { name: "Open Academics" }));
  if (section) await fireEvent.press(await screen.findByRole("button", { name: section }));
  return api;
}

describe("Academics overview", () => {
  it("guides a new student to add subjects and states the data is their own", async () => {
    await open(null, {});
    expect(await screen.findByText("Start by adding your subjects.")).toBeTruthy();
    expect(screen.getByText(/None of it is an official record/)).toBeTruthy();
  });

  it("shows today's class, deadlines and the attendance warning in plain language", async () => {
    await open(null, {
      "GET /academics/overview": () => ({
        body: {
          ...emptyOverview,
          subject_count: 1,
          today_classes: [{ id: "s1", subject_id: SID, day_of_week: 2, start_time: "09:00", end_time: "09:50", room: "B-204", kind: "lecture", subject_name: "Data Structures", subject_colour: "#4f46e5", marked: "present" }],
          attendance: [{ subject_id: SID, name: "Data Structures", colour: "#4f46e5", target: 75, present: 1, absent: 2, cancelled: 0, percent: 33.33, status: "below", can_miss: 0, must_attend: 5 }],
        },
      }),
    });
    expect(await screen.findByText(/09:00 Data Structures · B-204/)).toBeTruthy();
    expect(screen.getByText("present")).toBeTruthy();
    expect(screen.getByText("(33.3%)", { exact: false })).toBeTruthy();
    expect(screen.getByText(/Attending the next 5 classes in a row/)).toBeTruthy();
  });
});

describe("Subjects", () => {
  it("validates on the device and makes no API call for an empty name", async () => {
    const api = await open("Subjects", { "GET /academics/subjects": () => ({ body: { items: [] } }) });
    await fireEvent.press(await screen.findByRole("button", { name: "Add subject" }));
    expect(await screen.findByText("Enter a name")).toBeTruthy();
    expect(api.count("POST /academics/subjects")).toBe(0);
  });

  it("defaults the semester to the workspace and sends clean values", async () => {
    const api = await open("Subjects", {
      "GET /academics/subjects": () => ({ body: { items: [] } }),
      "POST /academics/subjects": () => ({ status: 201, body: subject }),
    });
    await fireEvent.changeText(await screen.findByLabelText("Name"), "  Data Structures ");
    await fireEvent.press(screen.getByRole("button", { name: "Add subject" }));
    await waitFor(() => expect(api.count("POST /academics/subjects")).toBe(1));
    expect(api.body("POST /academics/subjects")).toMatchObject({ name: "Data Structures", semester: 4, code: null, credits: null, attendance_target: 75, colour: "#4f46e5" });
  });

  it("shows a server rejection as a banner", async () => {
    await open("Subjects", {
      "GET /academics/subjects": () => ({ body: { items: [] } }),
      "POST /academics/subjects": () => ({ status: 409, body: { error: { code: "duplicate", message: "you already have this subject in that semester" } } }),
    });
    await fireEvent.changeText(await screen.findByLabelText("Name"), "Algorithms");
    await fireEvent.press(screen.getByRole("button", { name: "Add subject" }));
    expect(await screen.findByText("you already have this subject in that semester")).toBeTruthy();
  });
});

describe("Timetable", () => {
  it("asks for a subject first when there are none", async () => {
    await open("Timetable", { "GET /academics/subjects": () => ({ body: { items: [] } }), "GET /academics/timetable": () => ({ body: { items: [] } }) });
    expect(await screen.findByText(/Add a subject first, then build your timetable/)).toBeTruthy();
  });

  it("rejects an end time that is not after the start", async () => {
    const api = await open("Timetable", { "GET /academics/subjects": () => ({ body: { items: [subject] } }), "GET /academics/timetable": () => ({ body: { items: [] } }) });
    await fireEvent.press(await screen.findByRole("radio", { name: "Data Structures (sem 4)" }));
    await fireEvent.changeText(screen.getByLabelText("Ends (HH:MM, 24-hour)"), "08:00");
    await fireEvent.press(screen.getByRole("button", { name: "Add class" }));
    expect(await screen.findByText("Must be after the start time")).toBeTruthy();
    expect(api.count("POST /academics/timetable")).toBe(0);
  });
});

describe("Assignments", () => {
  const routes = { "GET /academics/subjects": () => ({ body: { items: [subject] } }), "GET /academics/assignments": () => ({ body: { items: [] } }) };

  it("refuses an impossible date instead of silently moving the deadline", async () => {
    const api = await open("Assignments", routes);
    await fireEvent.press(await screen.findByRole("radio", { name: "Data Structures (sem 4)" }));
    await fireEvent.changeText(screen.getByLabelText("Title"), "Lab report");
    await fireEvent.changeText(screen.getByLabelText("Due date (YYYY-MM-DD)"), "2026-02-31");
    await fireEvent.press(screen.getByRole("button", { name: "Add assignment" }));
    expect(await screen.findByText(/Enter a real date/)).toBeTruthy();
    expect(api.count("POST /academics/assignments")).toBe(0);
  });

  it("sends the due instant for a valid local date and time", async () => {
    const api = await open("Assignments", { ...routes, "POST /academics/assignments": ({ body }) => ({ status: 201, body: { id: "a1", notes: null, completed_at: null, ...(body as object) } }) });
    await fireEvent.press(await screen.findByRole("radio", { name: "Data Structures (sem 4)" }));
    await fireEvent.changeText(screen.getByLabelText("Title"), "Lab report");
    await fireEvent.changeText(screen.getByLabelText("Due date (YYYY-MM-DD)"), "2030-03-15");
    await fireEvent.changeText(screen.getByLabelText("Due time (HH:MM, 24-hour)"), "17:30");
    await fireEvent.press(screen.getByRole("button", { name: "Add assignment" }));
    await waitFor(() => expect(api.count("POST /academics/assignments")).toBe(1));
    expect(api.body("POST /academics/assignments")).toMatchObject({ subject_id: SID, title: "Lab report", status: "todo", due_at: dateAndTimeToIso("2030-03-15", "17:30") });
  });

  it("marks an assignment done through the status endpoint", async () => {
    const a = { id: "22222222-2222-4222-8222-222222222222", subject_id: SID, title: "Lab report", notes: null, due_at: "2099-01-01T10:00:00Z", status: "todo", completed_at: null };
    const api = await open("Assignments", {
      "GET /academics/subjects": () => ({ body: { items: [subject] } }),
      "GET /academics/assignments": () => ({ body: { items: [a] } }),
      [`PATCH /academics/assignments/${a.id}/status`]: () => ({ body: { ...a, status: "done", completed_at: "2026-01-01T00:00:00Z" } }),
    });
    await fireEvent.press(await screen.findByRole("button", { name: "Mark done" }));
    await waitFor(() => expect(api.count(`PATCH /academics/assignments/${a.id}/status`)).toBe(1));
    expect(api.body(`PATCH /academics/assignments/${a.id}/status`)).toEqual({ status: "done" });
  });
});

describe("Attendance", () => {
  const summary = { subject_id: SID, name: "Data Structures", colour: "#4f46e5", target: 75, present: 5, absent: 2, cancelled: 0, percent: 71.43, status: "below", can_miss: 0, must_attend: 1 };
  const routes = {
    "GET /academics/attendance/summary": () => ({ body: { items: [summary] } }),
    "PUT /academics/attendance": ({ body }: { body: unknown }) => ({ body: { id: "r", ...(body as object) } }),
  };

  it("shows the percentage with a plain-language reading and records today's mark", async () => {
    const api = await open("Attendance", routes);
    expect(await screen.findByText("71.4%", { exact: false })).toBeTruthy();
    expect(screen.getByText(/Attending the next 1 class in a row/)).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Absent" }));
    await waitFor(() => expect(api.count("PUT /academics/attendance")).toBe(1));
    expect(api.body("PUT /academics/attendance")).toEqual({ subject_id: SID, on_date: localDate(), status: "absent" });
  });

  it("can mark an earlier day but not step into the future", async () => {
    const api = await open("Attendance", routes);
    await screen.findByText("71.4%", { exact: false });
    await fireEvent.press(screen.getByRole("button", { name: "›" })); // disabled today: no effect
    await fireEvent.press(screen.getByRole("button", { name: "‹" }));
    await fireEvent.press(screen.getByRole("button", { name: "Present" }));
    await waitFor(() => expect(api.count("PUT /academics/attendance")).toBe(1));
    expect(api.body("PUT /academics/attendance")).toMatchObject({ on_date: addDays(localDate(), -1), status: "present" });
  });
});
