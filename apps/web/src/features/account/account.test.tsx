import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import App from "../../App";
import { setSession } from "../../lib/session";
import { mockApi, session } from "../../test/mockApi";
import { AuthProvider } from "../auth/AuthProvider";

const profileMe = { user: session().user, workspace: { university: { id: "u", name: "Graphic Era University" }, department: null, programme: null, semester: 4, academic_year: "2025-26" } };
const base = { "POST /auth/refresh": () => ({ body: session() }), "GET /me": () => ({ body: profileMe }), "POST /auth/logout": () => ({ status: 204 }) };
const T = { timeout: 5000 };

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

describe("Profile and password", () => {
  it("saves a new name through PATCH /me", async () => {
    const api = mockApi({ ...base, "PATCH /me": ({ body }) => ({ body: { ...profileMe, user: { ...profileMe.user, ...(body as object) } } }) });
    renderAt("/account");
    const name = await screen.findByLabelText("Name", undefined, T);
    await userEvent.clear(name);
    await userEvent.type(name, "Agrima P");
    await userEvent.click(screen.getByRole("button", { name: "Save name" }));
    await waitFor(() => expect(api.count("PATCH /me")).toBe(1));
    expect(api.calls.find((c) => c.key === "PATCH /me")?.body).toEqual({ display_name: "Agrima P" });
  }, 20000);

  it("changes the password and shows a wrong current password next to its field", async () => {
    let n = 0;
    const api = mockApi({
      ...base,
      "POST /auth/password": () =>
        ++n === 1
          ? { status: 422, body: { error: { code: "validation_failed", message: "invalid", fields: { current_password: "is not correct" } } } }
          : { body: session() },
    });
    renderAt("/account");
    await userEvent.type(await screen.findByLabelText("Current password", undefined, T), "wrong-one-here");
    await userEvent.type(screen.getByLabelText("New password"), "a-better-password-9");
    await userEvent.click(screen.getByRole("button", { name: "Change password" }));
    expect(await screen.findByText("Is not correct", undefined, T)).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Change password" }));
    expect(await screen.findByText("Password changed.", undefined, T)).toBeInTheDocument();
    expect(api.calls.filter((c) => c.key === "POST /auth/password")[1]?.body).toEqual({ current_password: "wrong-one-here", new_password: "a-better-password-9" });
  }, 20000);
});

describe("Your data", () => {
  it("makes deletion deliberate: nothing is sent until the password is entered and confirmed", async () => {
    const api = mockApi({ ...base, "DELETE /me": () => ({ status: 200, body: { deleted: true, rooms_handed_over: 1, rooms_deleted: 0, statement: "Your account and study data were deleted." } }) });
    renderAt("/account");
    await userEvent.click(await screen.findByRole("button", { name: "I want to delete my account" }, T));
    const go = screen.getByRole("button", { name: "Permanently delete my account" });
    expect(go).toBeDisabled();
    expect(api.calls.some((c) => c.key === "DELETE /me")).toBe(false);
    await userEvent.type(screen.getByLabelText("Enter your password to confirm"), "correct-password-1");
    await userEvent.click(go);
    expect(await screen.findByText("Your account and study data were deleted.", undefined, T)).toBeInTheDocument();
    expect(api.calls.find((c) => c.key === "DELETE /me")?.body).toEqual({ password: "correct-password-1" });
  }, 20000);

  it("shows a wrong password as a field error and keeps the account", async () => {
    mockApi({ ...base, "DELETE /me": () => ({ status: 422, body: { error: { code: "validation_failed", message: "invalid", fields: { password: "that password is not correct" } } } }) });
    renderAt("/account");
    await userEvent.click(await screen.findByRole("button", { name: "I want to delete my account" }, T));
    await userEvent.type(screen.getByLabelText("Enter your password to confirm"), "wrong-one-here");
    await userEvent.click(screen.getByRole("button", { name: "Permanently delete my account" }));
    expect(await screen.findByText("That password is not correct", undefined, T)).toBeInTheDocument();
    expect(screen.queryByText("Account deleted")).toBeNull();
  }, 20000);

  it("lets the student cancel, and offers the download", async () => {
    const api = mockApi(base);
    renderAt("/account");
    expect(await screen.findByRole("button", { name: "Download my data" }, T)).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "I want to delete my account" }));
    await userEvent.click(screen.getByRole("button", { name: "Cancel" }));
    await waitFor(() => expect(screen.getByRole("button", { name: "I want to delete my account" })).toBeInTheDocument());
    expect(api.calls.some((c) => c.key === "DELETE /me")).toBe(false);
  }, 20000);
});
