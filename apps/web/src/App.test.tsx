import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import App from "./App";
import { AuthProvider } from "./features/auth/AuthProvider";
import { setSession } from "./lib/session";
import { mockApi, session, unauthorized } from "./test/mockApi";

function renderApp(path: string) {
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

const profileNoWorkspace = { user: session().user, workspace: null };
const profileWithWorkspace = {
  user: session().user,
  workspace: {
    university: { id: "u", name: "Graphic Era University" },
    department: { id: "d", name: "CSE" },
    programme: { id: "p", name: "BTech" },
    semester: 4,
    academic_year: "2025-26",
  },
};

afterEach(() => {
  vi.unstubAllGlobals();
  setSession(null);
});

describe("route guards", () => {
  it("sends anonymous visitors to the login page", async () => {
    mockApi({ "POST /auth/refresh": () => unauthorized });
    renderApp("/");
    expect(await screen.findByRole("heading", { name: "Welcome back" })).toBeInTheDocument();
  });

  it("sends a signed-in student without a workspace to onboarding", async () => {
    mockApi({
      "POST /auth/refresh": () => ({ body: session() }),
      "GET /me": () => ({ body: profileNoWorkspace }),
      "GET /universities": () => ({ body: { items: [] } }),
    });
    renderApp("/");
    expect(await screen.findByRole("heading", { name: "Set up your workspace" })).toBeInTheDocument();
  });

  it("shows the dashboard with a self-reported label once onboarded", async () => {
    mockApi({
      "POST /auth/refresh": () => ({ body: session() }),
      "GET /me": () => ({ body: profileWithWorkspace }),
      "GET /health": () => ({ body: { status: "ok", version: "t" } }),
    });
    renderApp("/");
    expect(await screen.findByRole("heading", { name: /, Sam\./ })).toBeInTheDocument();
    expect(screen.getByText("Graphic Era University")).toBeInTheDocument();
    expect(screen.getByText(/Not an official university record/)).toBeInTheDocument();
  });

  it("flags low attendance on the dashboard instead of saying all clear", async () => {
    const low = { subject_id: "s", name: "DBMS", colour: "#4f46e5", target: 75, present: 0, absent: 1, cancelled: 0, percent: 0, status: "below", can_miss: 0, must_attend: 3 };
    mockApi({
      "POST /auth/refresh": () => ({ body: session() }),
      "GET /me": () => ({ body: profileWithWorkspace }),
      "GET /academics/overview": () => ({ body: { date: "2026-12-26", today_classes: [], assignments: [], exams: [], attendance: [low], subject_count: 3 } }),
      "GET /health": () => ({ body: { status: "ok", version: "t" } }),
    });
    renderApp("/");
    expect(await screen.findByRole("heading", { name: "DBMS attendance is below your target." })).toBeInTheDocument();
    expect(screen.queryByText("Nothing due soon.")).toBeNull();
    expect(screen.getByRole("link", { name: /Active subjects 3/ })).toBeInTheDocument();
  });

  it("keeps signed-in users out of the login page", async () => {
    mockApi({
      "POST /auth/refresh": () => ({ body: session() }),
      "GET /me": () => ({ body: profileWithWorkspace }),
      "GET /health": () => ({ body: { status: "ok", version: "t" } }),
    });
    renderApp("/login");
    expect(await screen.findByRole("heading", { name: /, Sam\./ })).toBeInTheDocument();
  });
});

describe("sign in", () => {
  it("shows client-side validation without calling the API", async () => {
    const api = mockApi({ "POST /auth/refresh": () => unauthorized });
    renderApp("/login");
    await screen.findByRole("heading", { name: "Welcome back" });
    await userEvent.click(screen.getByRole("button", { name: "Sign in" }));
    expect(await screen.findByText("Enter a valid email address")).toBeInTheDocument();
    expect(api.count("POST /auth/login")).toBe(0);
  });

  it("shows a generic error for wrong credentials", async () => {
    mockApi({
      "POST /auth/refresh": () => unauthorized,
      "POST /auth/login": () => ({ status: 401, body: { error: { code: "unauthorized", message: "invalid email or password" } } }),
    });
    renderApp("/login");
    await userEvent.type(await screen.findByLabelText("Email"), "sam@example.com");
    await userEvent.type(screen.getByLabelText("Password"), "wrong-password");
    await userEvent.click(screen.getByRole("button", { name: "Sign in" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("Invalid email or password");
  });

  it("signs in and lands on the dashboard", async () => {
    mockApi({
      "POST /auth/refresh": () => unauthorized,
      "POST /auth/login": ({ body }) => ({ body: (body as { email: string }).email === "sam@example.com" ? session() : {} }),
      "GET /me": () => ({ body: profileWithWorkspace }),
      "GET /health": () => ({ body: { status: "ok", version: "t" } }),
    });
    renderApp("/login");
    await userEvent.type(await screen.findByLabelText("Email"), "  Sam@Example.com ");
    await userEvent.type(screen.getByLabelText("Password"), "a-long-enough-password");
    await userEvent.click(screen.getByRole("button", { name: "Sign in" }));
    expect(await screen.findByRole("heading", { name: /, Sam\./ })).toBeInTheDocument();
  });
});

describe("register", () => {
  it("shows server-side field errors on the matching field", async () => {
    mockApi({
      "POST /auth/refresh": () => unauthorized,
      "POST /auth/register": () => ({
        status: 422,
        body: { error: { code: "validation_failed", message: "some fields are invalid", fields: { email: "enter a valid email address" } } },
      }),
    });
    renderApp("/register");
    await userEvent.type(await screen.findByLabelText("Name"), "Sam");
    await userEvent.type(screen.getByLabelText("Email"), "sam@example.com");
    await userEvent.type(screen.getByLabelText("Password"), "a-long-enough-password");
    await userEvent.click(screen.getByRole("button", { name: "Create account" }));
    expect(await screen.findByText("enter a valid email address")).toBeInTheDocument();
  });

  it("explains a duplicate email and sends the user to onboarding on success", async () => {
    let taken = true;
    mockApi({
      "POST /auth/refresh": () => unauthorized,
      "POST /auth/register": () =>
        taken
          ? { status: 409, body: { error: { code: "email_taken", message: "an account with this email already exists" } } }
          : { status: 201, body: session() },
      "GET /me": () => ({ body: profileNoWorkspace }),
      "GET /universities": () => ({ body: { items: [] } }),
    });
    renderApp("/register");
    await userEvent.type(await screen.findByLabelText("Name"), "Sam");
    await userEvent.type(screen.getByLabelText("Email"), "sam@example.com");
    await userEvent.type(screen.getByLabelText("Password"), "a-long-enough-password");
    await userEvent.click(screen.getByRole("button", { name: "Create account" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("already exists");

    taken = false;
    await userEvent.click(screen.getByRole("button", { name: "Create account" }));
    await waitFor(() => expect(screen.getByRole("heading", { name: "Set up your workspace" })).toBeInTheDocument());
  });
});
