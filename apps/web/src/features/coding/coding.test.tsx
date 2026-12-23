import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import App from "../../App";
import { setSession } from "../../lib/session";
import { mockApi, session } from "../../test/mockApi";
import { AuthProvider } from "../auth/AuthProvider";

const PID = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa";
const SID = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb";
const profile = { user: session().user, workspace: { university: { id: "u", name: "Graphic Era University" }, department: null, programme: null, semester: 4, academic_year: "2025-26" } };
const on = { enabled: true, reason: "", languages: [{ id: "python", label: "Python 3" }, { id: "javascript", label: "JavaScript" }] };
const base = {
  "POST /auth/refresh": () => ({ body: session() }),
  "GET /me": () => ({ body: profile }),
  "GET /coding/status": () => ({ body: on }),
};
const problem = (over: object = {}) => ({
  id: PID, title: "Shout", statement: "Print the input in upper case.", difficulty: 1, time_limit_ms: 2000, memory_mb: 128, test_count: 2, attempts: 0, solved: false,
  tests: [{ id: "t1", position: 1, input: "hi", expected_output: "HI" }, { id: "t2", position: 2, input: "yo", expected_output: "YO" }], created_at: "2026-03-02T09:00:00Z", ...over,
});
const sub = (over: object = {}) => ({
  id: SID, kind: "submit", problem_id: PID, problem_title: "Shout", language: "python", source: "print(input().upper())", stdin: "", status: "queued", verdict: null,
  passed: 0, total: 2, max_time_ms: 0, error: null, created_at: "2026-03-02T09:00:00Z", finished_at: null, results: [], ...over,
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

describe("Coding Arena", () => {
  it("says plainly when code execution is not configured, and disables running", async () => {
    mockApi({
      ...base,
      "GET /coding/status": () => ({ body: { enabled: false, reason: "No code runner is configured.", languages: [] } }),
      ["GET /coding/problems/" + PID]: () => ({ body: problem() }),
    });
    renderAt(`/coding/problem/${PID}`);
    expect(await screen.findByText(/Code execution is not available right now: No code runner is configured/)).toBeInTheDocument();
    expect(await screen.findByRole("button", { name: "Submit against all tests" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "Run with my input" })).toBeDisabled();
  });

  it("explains an empty problem list and validates a new problem before sending", async () => {
    const user = userEvent.setup();
    const api = mockApi({ ...base, "GET /coding/problems": () => ({ body: { items: [] } }), "POST /coding/problems": () => ({ status: 201, body: problem() }) });
    renderAt("/coding");
    expect(await screen.findByText(/ships none/i)).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Add a problem" }));
    await user.click(screen.getByRole("button", { name: "Save problem" }));
    expect(await screen.findByText("Enter a title")).toBeInTheDocument();
    expect(api.count("POST /coding/problems")).toBe(0);

    await user.type(screen.getByLabelText("Title"), "Shout");
    await user.type(screen.getByLabelText("Problem statement"), "Upper-case it.");
    await user.type(screen.getByLabelText("Test 1 input"), "hi");
    await user.click(screen.getByRole("button", { name: "Save problem" }));
    expect(await screen.findByText("Enter the expected output")).toBeInTheDocument();
    await user.type(screen.getByLabelText("Test 1 expected output"), "HI");
    await user.click(screen.getByRole("button", { name: "Save problem" }));
    await waitFor(() => expect(api.count("POST /coding/problems")).toBe(1));
    expect(api.calls.find((c) => c.key === "POST /coding/problems")!.body).toEqual({
      title: "Shout", statement: "Upper-case it.", difficulty: 2, time_limit_ms: 2000, memory_mb: 128, tests: [{ input: "hi", expected_output: "HI" }],
    });
  });

  it("submits, polls until the worker finishes, and shows the failing test with expected vs actual", async () => {
    const user = userEvent.setup();
    let polls = 0;
    const api = mockApi({
      ...base,
      ["GET /coding/problems/" + PID]: () => ({ body: problem() }),
      ["POST /coding/problems/" + PID + "/submissions"]: () => ({ status: 202, body: sub() }),
      ["GET /coding/submissions/" + SID]: () => {
        polls++;
        if (polls < 2) return { body: sub({ status: "running" }) };
        return {
          body: sub({
            status: "done", verdict: "wrong_answer", passed: 1, total: 2, max_time_ms: 14,
            results: [
              { position: 1, verdict: "accepted", time_ms: 12, stdout: "HI", stderr: "", input: "hi", expected: "HI" },
              { position: 2, verdict: "wrong_answer", time_ms: 14, stdout: "yo", stderr: "", input: "yo", expected: "YO" },
            ],
          }),
        };
      },
    });
    renderAt(`/coding/problem/${PID}`);
    await user.click(await screen.findByRole("button", { name: "Submit against all tests" }));
    await waitFor(() => expect(api.count("POST /coding/problems/" + PID + "/submissions")).toBe(1));
    expect(api.calls.find((c) => c.key.endsWith("/submissions") && c.key.startsWith("POST"))!.body).toMatchObject({ language: "python" });
    expect(await screen.findByText(/Wrong answer · 1\/2 tests · 14 ms/, undefined, { timeout: 5000 })).toBeInTheDocument();
    expect(screen.getByText("Your output")).toBeInTheDocument();
    expect(screen.getByText(/judging stops|Trailing spaces/i)).toBeInTheDocument();
    expect(polls).toBeGreaterThanOrEqual(2);
  });

  it("refuses to send empty code and sends custom input with a trial run", async () => {
    const user = userEvent.setup();
    const api = mockApi({
      ...base,
      ["GET /coding/problems/" + PID]: () => ({ body: problem() }),
      "POST /coding/runs": () => ({ status: 202, body: sub({ kind: "run", problem_id: null, problem_title: null, status: "done", verdict: "ran", results: [{ position: 1, verdict: "ran", time_ms: 9, stdout: "HELLO\n", stderr: "", input: "", expected: "" }] }) }),
      ["GET /coding/submissions/" + SID]: () => ({ body: sub({ kind: "run", problem_id: null, problem_title: null, status: "done", verdict: "ran", max_time_ms: 9, results: [{ position: 1, verdict: "ran", time_ms: 9, stdout: "HELLO\n", stderr: "", input: "", expected: "" }] }) }),
    });
    renderAt(`/coding/problem/${PID}`);
    const code = await screen.findByLabelText("Code");
    await user.clear(code);
    await user.click(screen.getByRole("button", { name: "Run with my input" }));
    expect(await screen.findByText("Write some code first")).toBeInTheDocument();
    expect(api.count("POST /coding/runs")).toBe(0);

    await user.type(code, "print(1)");
    await user.type(screen.getByLabelText("Custom input for a trial run"), "hello");
    await user.click(screen.getByRole("button", { name: "Run with my input" }));
    await waitFor(() => expect(api.count("POST /coding/runs")).toBe(1));
    expect(api.calls.find((c) => c.key === "POST /coding/runs")!.body).toEqual({ language: "python", source: "print(1)", stdin: "hello" });
    expect(await screen.findByText("HELLO")).toBeInTheDocument();
  });

  it("lists submissions and keeps history for a deleted problem", async () => {
    const user = userEvent.setup();
    mockApi({
      ...base,
      "GET /coding/submissions": () => ({ body: { items: [sub({ problem_id: null, status: "done", verdict: "accepted", passed: 2, max_time_ms: 8 })] } }),
      ["GET /coding/submissions/" + SID]: () => ({ body: sub({ problem_id: null, status: "done", verdict: "accepted", passed: 2, max_time_ms: 8 }) }),
    });
    renderAt("/coding/history");
    expect(await screen.findByText(/Accepted · 2\/2 tests · 8 ms/)).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: /Show details: Shout/ }));
    expect(await screen.findByText("print(input().upper())")).toBeInTheDocument();
  });
});
