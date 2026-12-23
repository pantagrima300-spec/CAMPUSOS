import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import { AuthProvider } from "../features/auth/AuthProvider";
import { setSession } from "../lib/session";
import { ThemeProvider } from "../lib/theme";
import { mockApi, session } from "../test/mockApi";
import { AppShell } from "./AppShell";

const profile = {
  user: { id: "u1", email: "sam@example.com", display_name: "Sam Rao" },
  workspace: { university: { id: "u", name: "Graphic Era University" }, department: null, programme: null, semester: 4, academic_year: "2025-26" },
};

function renderShell(path = "/planner") {
  mockApi({ "POST /auth/refresh": () => ({ body: session() }), "POST /auth/logout": () => ({ status: 204 }) });
  const client = new QueryClient();
  return render(
    <ThemeProvider>
      <QueryClientProvider client={client}>
        <MemoryRouter initialEntries={[path]}>
          <AuthProvider>
            <AppShell profile={profile}>
              <p>page body</p>
            </AppShell>
          </AuthProvider>
        </MemoryRouter>
      </QueryClientProvider>
    </ThemeProvider>,
  );
}

afterEach(() => {
  vi.unstubAllGlobals();
  setSession(null);
  localStorage.clear();
  document.documentElement.className = "";
});

describe("AppShell", () => {
  it("lists only real destinations, marks the current page, and has no placeholder for modules that now exist", () => {
    renderShell("/planner/topics");
    const nav = screen.getByRole("navigation", { name: "Sections" });
    expect(within(nav).getByRole("link", { name: "AI Study Assistant" })).toHaveAttribute("href", "/assistant");
    expect(within(nav).getByRole("link", { name: "Topics" })).toHaveAttribute("aria-current", "page");
    expect(within(nav).getByRole("link", { name: "Career" })).toHaveAttribute("href", "/career");
    expect(within(nav).queryByText("Coming later")).toBeNull(); // every planned module through Phase 9 is built
    expect(within(nav).getByRole("link", { name: "PracticeLab" })).toHaveAttribute("href", "/practice");
    expect(within(nav).getByRole("link", { name: "Document Review" })).toHaveAttribute("href", "/documents");
    expect(within(nav).getByRole("link", { name: "Mistake Review" })).toHaveAttribute("href", "/mistakes");
    expect(within(nav).getByRole("link", { name: "Optimisation Lab" })).toHaveAttribute("href", "/optlab");
    expect(screen.getByRole("navigation", { name: "Primary" })).toBeInTheDocument(); // bottom tabs
    expect(screen.getByText("page body")).toBeInTheDocument();
  });

  it("toggles light and dark from the top bar, and the label says what it will do", async () => {
    renderShell();
    await userEvent.click(screen.getByRole("button", { name: "Switch to dark theme" }));
    expect(document.documentElement).toHaveClass("dark");
    expect(localStorage.getItem("campusos.theme")).toBe("dark");
    await userEvent.click(screen.getByRole("button", { name: "Switch to light theme" }));
    expect(document.documentElement).not.toHaveClass("dark");
  });

  it("opens the drawer and closes it with Escape", async () => {
    renderShell();
    const sidebar = screen.getByLabelText("Main navigation");
    expect(sidebar).toHaveClass("-translate-x-full");
    await userEvent.click(screen.getByRole("button", { name: "Open navigation" }));
    expect(sidebar).toHaveClass("translate-x-0");
    await userEvent.keyboard("{Escape}");
    expect(sidebar).toHaveClass("-translate-x-full");
  });

  it("shows quick actions and the account menu, and closes a menu on Escape", async () => {
    renderShell();
    await userEvent.click(screen.getByRole("button", { name: "Quick actions" }));
    expect(screen.getByRole("menuitem", { name: "Create a study room" })).toHaveAttribute("href", "/rooms");
    await userEvent.keyboard("{Escape}");
    expect(screen.queryByRole("menu")).toBeNull();
    await userEvent.click(screen.getByRole("button", { name: "Account menu" }));
    expect(screen.getByText("sam@example.com")).toBeInTheDocument();
    expect(screen.getByRole("menuitem", { name: "Sign out" })).toBeInTheDocument();
  });
});
