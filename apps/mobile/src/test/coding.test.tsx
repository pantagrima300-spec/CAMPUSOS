import { fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import * as SecureStore from "expo-secure-store";
import { AuthProvider } from "../features/auth/AuthProvider";
import { RootNavigator } from "../navigation/RootNavigator";
import { mockApi, type Route } from "./mockApi";

const user = { id: "u1", email: "sam@example.com", display_name: "Sam" };
const session = { user, access_token: "acc", expires_in: 900, refresh_token: "ref-2" };
const profile = { user, workspace: { university: { id: "u", name: "Graphic Era University" }, department: null, programme: null, semester: 4, academic_year: "2025-26" } };
const PID = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa";
const SID = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb";
const on = { enabled: true, reason: "", languages: [{ id: "python", label: "Python 3" }] };
const problem = (over: object = {}) => ({
  id: PID, title: "Shout", statement: "Print the input in upper case.", difficulty: 1, time_limit_ms: 2000, memory_mb: 128, test_count: 1, attempts: 0, solved: false,
  tests: [{ id: "t1", position: 1, input: "hi", expected_output: "HI" }], created_at: "2026-03-02T09:00:00Z", ...over,
});
const sub = (over: object = {}) => ({
  id: SID, kind: "submit", problem_id: PID, problem_title: "Shout", language: "python", source: "print(input().upper())", stdin: "", status: "queued", verdict: null,
  passed: 0, total: 1, max_time_ms: 0, error: null, created_at: "2026-03-02T09:00:00Z", finished_at: null, results: [], ...over,
});

const base: Record<string, Route> = {
  "POST /auth/refresh": () => ({ body: session }),
  "GET /me": () => ({ body: profile }),
  "GET /health": () => ({ body: { status: "ok", version: "t" } }),
  "GET /coding/status": () => ({ body: on }),
  "GET /coding/problems": () => ({ body: { items: [problem()] } }),
};

async function open(routes: Record<string, Route> = {}) {
  await SecureStore.setItemAsync("campusos.refresh_token", "ref-1");
  const api = mockApi({ ...base, ...routes });
  await render(
    <AuthProvider>
      <RootNavigator />
    </AuthProvider>,
  );
  await fireEvent.press(await screen.findByRole("button", { name: "Open Coding Arena" }));
  return api;
}

describe("Coding Arena", () => {
  it("validates a new problem on the device before sending it", async () => {
    const api = await open({ "GET /coding/problems": () => ({ body: { items: [] } }) });
    expect(await screen.findByText(/ships none/i)).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Save problem" }));
    expect(await screen.findByText("Enter a title")).toBeTruthy();
    expect(api.count("POST /coding/problems")).toBe(0);
  });

  it("says when code execution is unavailable and disables running", async () => {
    await open({ "GET /coding/status": () => ({ body: { enabled: false, reason: "No code runner is configured.", languages: [] } }), [`GET /coding/problems/${PID}`]: () => ({ body: problem() }) });
    expect(await screen.findByText(/Code execution is not available right now: No code runner is configured/)).toBeTruthy();
    await fireEvent.press(await screen.findByRole("button", { name: "Solve: Shout" }));
    expect(await screen.findByText("Running code is unavailable right now.")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Submit against all tests" }).props.accessibilityState?.disabled).toBe(true);
  });

  it("submits, polls until the worker finishes and shows expected versus actual", async () => {
    let polls = 0;
    const api = await open({
      [`GET /coding/problems/${PID}`]: () => ({ body: problem() }),
      [`POST /coding/problems/${PID}/submissions`]: () => ({ status: 202, body: sub() }),
      [`GET /coding/submissions/${SID}`]: () => {
        polls++;
        return {
          body: sub({ status: "done", verdict: "wrong_answer", passed: 0, max_time_ms: 14, results: [{ position: 1, verdict: "wrong_answer", time_ms: 14, stdout: "hi", stderr: "", input: "hi", expected: "HI" }] }),
        };
      },
    });
    await fireEvent.press(await screen.findByRole("button", { name: "Solve: Shout" }));
    await fireEvent.press(await screen.findByRole("button", { name: "Submit against all tests" }));
    await waitFor(() => expect(api.count(`POST /coding/problems/${PID}/submissions`)).toBe(1));
    expect(api.body(`POST /coding/problems/${PID}/submissions`)).toMatchObject({ language: "python" });
    expect(await screen.findByText(/Wrong answer: Wrong answer · 0\/1 tests · 14 ms/, undefined, { timeout: 4000 })).toBeTruthy();
    expect(screen.getByText("Your output")).toBeTruthy();
    expect(polls).toBeGreaterThanOrEqual(1);
  });

  it("refuses empty code before calling the server", async () => {
    const api = await open({ [`GET /coding/problems/${PID}`]: () => ({ body: problem() }) });
    await fireEvent.press(await screen.findByRole("button", { name: "Solve: Shout" }));
    await fireEvent.changeText(await screen.findByLabelText("Code"), "  ");
    await fireEvent.press(screen.getByRole("button", { name: "Run with my input" }));
    expect(await screen.findByText("Write some code first")).toBeTruthy();
    expect(api.count("POST /coding/runs")).toBe(0);
  });

  it("lists past submissions, including those of a deleted problem", async () => {
    await open({
      "GET /coding/submissions": () => ({ body: { items: [sub({ problem_id: null, status: "done", verdict: "accepted", passed: 1, max_time_ms: 8 })] } }),
    });
    await fireEvent.press(await screen.findByRole("button", { name: "Past submissions" }));
    expect(await screen.findByText(/Accepted · 1\/1 tests · 8 ms/)).toBeTruthy();
  });
});
