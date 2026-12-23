import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import App from "../../App";
import { setSession } from "../../lib/session";
import { mockApi, session } from "../../test/mockApi";
import { AuthProvider } from "../auth/AuthProvider";

const OPP = "44444444-4444-4444-8444-444444444444";
const profile = { user: session().user, workspace: { university: { id: "u", name: "Graphic Era University" }, department: null, programme: null, semester: 4, academic_year: "2025-26" } };
const base = { "POST /auth/refresh": () => ({ body: session() }), "GET /me": () => ({ body: profile }) };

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

const topics = ["arrays", "trees"].map((topic) => ({ topic, total: topic === "arrays" ? 2 : 0, todo: 0, attempted: 0, solved: topic === "arrays" ? 2 : 0, revisit: 0 }));
const overview = (over: object = {}) => ({
  generated_at: "2026-03-10T12:00:00Z",
  dsa: { total: 2, solved: 2, covered_topics: 1, target_per_topic: 5, topics },
  projects: { total: 1, shipped: 0, featured: 0, with_gaps: 1 },
  opportunities: { total: 1, by_status: { applied: 1 }, open: 1, deadlines: [], overdue: [], follow_ups: [{ id: OPP, title: "SDE Intern", organisation: "Acme", days_since: 16 }], events: [] },
  checklist: [{ key: "resume", done: false }, { key: "github", done: true }],
  recommendations: [{ id: "followup:" + OPP, kind: "follow_up", score: 40, title: "Follow up or update: SDE Intern", reason: "Applied 16 days ago with no update.", action: { type: "opportunity", topic: "", id: OPP, key: "" } }],
  notes: ["CampusOS does not list, verify or recommend jobs. Everything here is what you entered."],
  ...over,
});
const opp = (over: object = {}) => ({ id: OPP, kind: "internship", title: "SDE Intern", organisation: "Acme", url: "https://acme.example/1", source_label: "Placement cell notice", location: null, deadline: null, status: "applied", applied_at: "2026-02-20T00:00:00Z", notes: null, events: [{ id: "e1", kind: "status_change", at: "2026-02-20T00:00:00Z", note: null, status_to: "applied" }], created_at: "2026-02-19T00:00:00Z", ...over });

describe("Career", () => {
  it("shows recommendations with reasons, honest notes and a working checklist", async () => {
    const api = mockApi({ ...base, "GET /career/overview": () => ({ body: overview() }), "PUT /career/checklist/resume": () => ({ status: 204 }) });
    renderAt("/career");
    expect(await screen.findByText("Follow up or update: SDE Intern")).toBeInTheDocument();
    expect(screen.getByText("Applied 16 days ago with no update.")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Follow up or update: SDE Intern" })).toHaveAttribute("href", `/career/opportunities?open=${OPP}`);
    expect(screen.getByText(/does not list, verify or recommend jobs/)).toBeInTheDocument();
    expect(screen.getByText(/rule of thumb, not a standard/)).toBeInTheDocument();
    await userEvent.click(screen.getByRole("checkbox", { name: "Resume written and proofread" }));
    await waitFor(() => expect(api.calls.find((c) => c.key === "PUT /career/checklist/resume")?.body).toEqual({ done: true }));
  });

  it("requires a source before sending a new opportunity", async () => {
    const api = mockApi({ ...base, "GET /career/opportunities": () => ({ body: { items: [] } }), "POST /career/opportunities": () => ({ status: 201, body: opp({ status: "saved", events: [] }) }) });
    renderAt("/career/opportunities");
    await userEvent.click(await screen.findByRole("button", { name: "Add opportunity" }));
    const form = await screen.findByRole("form", { name: "Add opportunity" });
    await userEvent.type(within(form).getByLabelText("Title"), "SDE Intern");
    await userEvent.click(within(form).getByRole("button", { name: "Add opportunity" }));
    expect(await within(form).findByText(/Say where you found this/)).toBeInTheDocument();
    expect(api.count("POST /career/opportunities")).toBe(0);
    await userEvent.type(within(form).getByLabelText("Where did you find this?"), "Placement cell notice");
    await userEvent.click(within(form).getByRole("button", { name: "Add opportunity" }));
    await waitFor(() => expect(api.calls.find((c) => c.key === "POST /career/opportunities")?.body).toMatchObject({ title: "SDE Intern", source_label: "Placement cell notice", status: "saved" }));
  });

  it("rejects non-http links in the DSA form without calling the API", async () => {
    const api = mockApi({ ...base, "GET /career/dsa": () => ({ body: { items: [] } }), "POST /career/dsa": () => ({ status: 201, body: {} }) });
    renderAt("/career/dsa");
    await userEvent.click(await screen.findByRole("button", { name: "Add problem" }));
    const form = await screen.findByRole("form", { name: "Add problem" });
    await userEvent.type(within(form).getByLabelText("Problem title"), "Two Sum");
    await userEvent.type(within(form).getByLabelText("Link (optional)"), "javascript:alert(1)");
    await userEvent.click(within(form).getByRole("button", { name: "Add problem" }));
    expect(await within(form).findByText(/full http:\/\/ or https:\/\/ link/)).toBeInTheDocument();
    expect(api.count("POST /career/dsa")).toBe(0);
  });

  it("opens an opportunity, shows its history and changes status", async () => {
    const api = mockApi({
      ...base,
      "GET /career/opportunities": () => ({ body: { items: [opp({ events: [] })] } }),
      [`GET /career/opportunities/${OPP}`]: () => ({ body: opp() }),
      [`PUT /career/opportunities/${OPP}/status`]: () => ({ body: opp({ status: "interview" }) }),
    });
    renderAt(`/career/opportunities?open=${OPP}`);
    expect(await screen.findByText("Status: Applied", { selector: "h3" })).toBeInTheDocument();
    expect(screen.getByText(/entered by you, not verified/)).toBeInTheDocument();
    const link = screen.getByRole("link", { name: "Open the link you saved" });
    expect(link).toHaveAttribute("rel", "noopener noreferrer");
    expect(screen.queryByRole("button", { name: /^Remove Status change/ })).not.toBeInTheDocument(); // history is not editable
    await userEvent.selectOptions(screen.getByLabelText("Move to"), "interview");
    await userEvent.click(screen.getByRole("button", { name: "Update status" }));
    await waitFor(() => expect(api.calls.find((c) => c.key === `PUT /career/opportunities/${OPP}/status`)?.body).toEqual({ status: "interview", note: "" }));
  });

  it("flags project gaps without scoring the project", async () => {
    mockApi({ ...base, "GET /career/projects": () => ({ body: { items: [{ id: "p1", title: "CampusOS", summary: "", role: null, tech: ["Go"], repo_url: null, demo_url: null, status: "shipped", highlights: [], featured: true, started_on: null, gaps: ["Add a repository link"], created_at: "2026-01-01T00:00:00Z" }] } }) });
    renderAt("/career/projects");
    expect(await screen.findByText("Ways to strengthen")).toBeInTheDocument();
    expect(screen.getByText("Add a repository link")).toBeInTheDocument();
    expect(screen.getByText("Featured")).toBeInTheDocument();
  });
});
