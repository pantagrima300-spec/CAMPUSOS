import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import App from "../../App";
import { setSession } from "../../lib/session";
import { mockApi, session } from "../../test/mockApi";
import { AuthProvider } from "../auth/AuthProvider";

const SUB = "11111111-1111-4111-8111-111111111111";
const SID = "22222222-2222-4222-8222-222222222222";
const Q1 = "33333333-3333-4333-8333-333333333333";
const profile = { user: session().user, workspace: { university: { id: "u", name: "Graphic Era University" }, department: null, programme: null, semester: 4, academic_year: "2025-26" } };
const subject = { id: SUB, name: "Data Structures", code: null, semester: 4, credits: null, colour: "#4f46e5", attendance_target: 75 };
const facets = { total: 3, subjects: [{ subject_id: SUB, name: "Data Structures", colour: "#4f46e5", total: 3, units: [] }], years: [], tags: [], needs_revision: 2 };
const base = {
  "POST /auth/refresh": () => ({ body: session() }),
  "GET /me": () => ({ body: profile }),
  "GET /academics/subjects": () => ({ body: { items: [subject] } }),
  "GET /planner/topics": () => ({ body: { items: [], weights: {} } }),
  "GET /practice/facets": () => ({ body: facets }),
  "GET /practice/sessions": () => ({ body: { items: [] } }),
};
const sq = { id: Q1, position: 1, kind: "short", prompt: "Define deadlock", difficulty: 2, subject_name: "Data Structures", subject_colour: "#4f46e5", unit: null, source_kind: "own", source_year: null, source_label: null, tags: [], marks: null, estimated_minutes: null, hint_count: 0, options: [], bookmarked: false, result: null };
const view = (over: object) => ({
  id: SID, status: "active", created_at: "2026-03-02T09:00:00Z", completed_at: null, filters: { count: 1 }, questions: [sq], summary: { total: 1, answered: 0, correct: 0, seconds: 0 },
  time_limit_seconds: null, deadline: null, server_time: "2026-03-02T09:00:00Z", expired: false, ...over,
});
const progress = (over: object = {}) => ({
  overall: { attempts: 5, correct: 3, accuracy: 60, questions_attempted: 4, currently_right: 3, needs_revision: 1, avg_seconds: 12, timed_attempts: 5, active_days: 1 },
  daily: Array.from({ length: 30 }, (_, i) => ({ date: `2026-03-${String(i + 1).padStart(2, "0")}`, attempts: i === 29 ? 5 : 0, correct: i === 29 ? 3 : 0 })),
  subjects: [{ subject_id: SUB, name: "Data Structures", colour: "#4f46e5", bank: 4, attempted: 4, attempts: 5, correct: 3, accuracy: 60, needs_revision: 1 }],
  kinds: [{ kind: "short", attempts: 5, correct: 3, accuracy: 60 }],
  weak_units: [{ subject_id: SUB, subject_name: "Data Structures", unit: "Unit 1", attempts: 4, correct: 2, accuracy: 50 }],
  window_days: 30, statement: "Estimated from your own practice answers. This is not a measure of verified knowledge.", ...over,
});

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
const T = { timeout: 5000 };

describe("Timed practice, revision and progress", () => {
  it("starts a timed revision session from the start form", async () => {
    const user = userEvent.setup();
    const api = mockApi({ ...base, "POST /practice/sessions": () => ({ status: 201, body: view({}) }), [`GET /practice/sessions/${SID}`]: () => ({ body: view({}) }) });
    renderAt("/practice");
    const box = await screen.findByLabelText(/Only questions I last got wrong \(2\)/, undefined, T);
    await user.click(box);
    const limit = screen.getByLabelText(/Time limit in minutes/);
    await user.clear(limit);
    await user.type(limit, "15");
    await user.click(screen.getByRole("button", { name: "Start practising" }));
    await waitFor(() => expect(api.count("POST /practice/sessions")).toBe(1));
    expect(api.calls.find((c) => c.key === "POST /practice/sessions")!.body).toMatchObject({ needs_revision: true, time_limit_minutes: 15 });
  }, 20000);

  it("counts down from the server's clock", async () => {
    mockApi({
      ...base,
      [`GET /practice/sessions/${SID}`]: () => ({ body: view({ time_limit_seconds: 90, deadline: "2026-03-02T09:01:30Z", server_time: "2026-03-02T09:00:00Z" }) }),
    });
    renderAt(`/practice/session/${SID}`);
    const timer = await screen.findByRole("timer", undefined, T);
    expect(timer.textContent).toMatch(/Time left 1:(30|29)/);
  });

  it("stops accepting answers once the time is up", async () => {
    mockApi({
      ...base,
      [`GET /practice/sessions/${SID}`]: () => ({ body: view({ time_limit_seconds: 60, deadline: "2026-03-02T09:01:00Z", server_time: "2026-03-02T09:30:00Z", expired: true }) }),
    });
    renderAt(`/practice/session/${SID}`);
    expect(await screen.findByRole("alert", undefined, T)).toHaveTextContent(/Time is up/);
    expect(screen.queryByRole("button", { name: "Show model answer" })).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Finish session" })).toBeInTheDocument();
  });

  it("shows progress with its caveat, and starts a revision session", async () => {
    const user = userEvent.setup();
    const api = mockApi({
      ...base,
      "GET /practice/progress": () => ({ body: progress() }),
      "POST /practice/sessions": () => ({ status: 201, body: view({}) }),
      [`GET /practice/sessions/${SID}`]: () => ({ body: view({}) }),
    });
    renderAt("/practice/progress");
    expect(await screen.findByRole("note", undefined, T)).toHaveTextContent("not a measure of verified knowledge");
    expect(screen.getByText("60%")).toBeInTheDocument();
    expect(screen.getByText(/Unit 1: 50% right over 4 answers/)).toBeInTheDocument();
    expect(screen.getByText(/1 question you got wrong last time/)).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Practise what I got wrong" }));
    await waitFor(() => expect(api.count("POST /practice/sessions")).toBe(1));
    expect(api.calls.find((c) => c.key === "POST /practice/sessions")!.body).toMatchObject({ needs_revision: true, time_limit_minutes: 0 });
  }, 20000);

  it("says so when there is nothing to show yet", async () => {
    mockApi({ ...base, "GET /practice/progress": () => ({ body: progress({ overall: { attempts: 0, correct: 0, accuracy: null, questions_attempted: 0, currently_right: 0, needs_revision: 0, avg_seconds: null, timed_attempts: 0, active_days: 0 } }) }) });
    renderAt("/practice/progress");
    expect(await screen.findByText(/No practice answers yet/, undefined, T)).toBeInTheDocument();
  });
});
