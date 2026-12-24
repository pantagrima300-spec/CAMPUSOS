import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import App from "../../App";
import { setSession } from "../../lib/session";
import { mockApi, session } from "../../test/mockApi";
import { AuthProvider } from "../auth/AuthProvider";

const UID = "77777777-7777-4777-8777-777777777777";
const DID = "88888888-8888-4888-8888-888888888888";
const PID = "99999999-9999-4999-8999-999999999999";
const taxonomy = {
  levels: [
    { key: "undergraduate", label: "Undergraduate", programmes: [{ name: "B.Tech", group: "engineering" }, { name: "BA", group: "arts" }] },
    { key: "postgraduate", label: "Postgraduate", programmes: [{ name: "M.Tech", group: "engineering" }] },
  ],
  groups: { engineering: ["Computer Science & Engineering", "Mechanical Engineering"], arts: ["English"] },
  statement: "Common names, not an official register.",
};
const profile = { user: session().user, workspace: null };
const saved = { user: session().user, workspace: { university: { id: UID, name: "Graphic Era University" }, department: null, programme: null, semester: 2, academic_year: "2025-26" } };
const base = {
  "POST /auth/refresh": () => ({ body: session() }),
  "GET /me": () => ({ body: profile }),
  "GET /taxonomy": () => ({ body: taxonomy }),
  "GET /countries": () => ({ body: { items: [{ name: "India", count: 2 }, { name: "Japan", count: 1 }] } }),
  "GET /states": () => ({ body: { items: [{ name: "Uttarakhand", count: 1 }, { name: "Kerala", count: 1 }] } }),
  "GET /universities": () => ({ body: { items: [{ id: UID, name: "Graphic Era University", slug: "g", source: "seed", verified: true }] } }),
  [`POST /universities/${UID}/departments`]: () => ({ status: 201, body: { id: DID, university_id: UID, name: "x" } }),
  [`POST /departments/${DID}/programmes`]: () => ({ status: 201, body: { id: PID, university_id: UID, department_id: DID, name: "x" } }),
  "PUT /me/workspace": () => ({ body: saved }),
  "GET /health": () => ({ body: { status: "ok", version: "t" } }),
};
function renderApp() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={client}>
      <MemoryRouter initialEntries={["/onboarding"]}>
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

describe("Onboarding course pickers", () => {
  it("offers programmes by level and the matching branches, and saves the chosen names", async () => {
    const user = userEvent.setup();
    const api = mockApi(base);
    renderApp();
    await user.click(await screen.findByRole("button", { name: /Graphic Era University/ }, T));
    await user.selectOptions(await screen.findByLabelText("Level", undefined, T), "undergraduate");
    const programme = screen.getByLabelText("Programme");
    expect(within(programme).getAllByRole("option").map((o) => o.textContent)).toEqual(["Not selected", "B.Tech", "BA", "Other (type your own)"]);
    await user.selectOptions(programme, "B.Tech");
    const branch = screen.getByLabelText("Branch / field of study");
    expect(within(branch).getByRole("option", { name: "Computer Science & Engineering" })).toBeInTheDocument();
    expect(within(branch).queryByRole("option", { name: "English" })).not.toBeInTheDocument();
    await user.selectOptions(branch, "Computer Science & Engineering");
    await user.click(screen.getByRole("button", { name: "Save and continue" }));
    await waitFor(() => expect(api.count("PUT /me/workspace")).toBe(1), T);
    expect(api.calls.find((c) => c.key === `POST /universities/${UID}/departments`)?.body).toEqual({ name: "Computer Science & Engineering" });
    expect(api.calls.find((c) => c.key === `POST /departments/${DID}/programmes`)?.body).toEqual({ name: "B.Tech" });
    expect(api.calls.find((c) => c.key === "PUT /me/workspace")?.body).toMatchObject({ university_id: UID, department_id: DID, programme_id: PID, semester: 1 });
  });

  it("lets the student type their own programme and branch, and requires text for Other", async () => {
    const user = userEvent.setup();
    const api = mockApi(base);
    renderApp();
    await user.click(await screen.findByRole("button", { name: /Graphic Era University/ }, T));
    await user.selectOptions(await screen.findByLabelText("Level", undefined, T), "postgraduate");
    await user.selectOptions(screen.getByLabelText("Programme"), "__other");
    expect(screen.getByRole("button", { name: "Save and continue" })).toBeDisabled();
    await user.type(screen.getByLabelText("Your programme"), "M.Sc Aviation");
    await user.selectOptions(screen.getByLabelText("Branch / field of study"), "__other");
    await user.type(screen.getByLabelText("Your branch"), "Flight Safety");
    await user.click(screen.getByRole("button", { name: "Save and continue" }));
    await waitFor(() => expect(api.count("PUT /me/workspace")).toBe(1), T);
    expect(api.calls.find((c) => c.key === `POST /universities/${UID}/departments`)?.body).toEqual({ name: "Flight Safety" });
    expect(api.calls.find((c) => c.key === `POST /departments/${DID}/programmes`)?.body).toEqual({ name: "M.Sc Aviation" });
  });

  it("narrows universities by country then state and shows the state when browsing a country", async () => {
    const user = userEvent.setup();
    mockApi(base);
    renderApp();
    await screen.findByRole("option", { name: "India (2)" }, T);
    await user.selectOptions(screen.getByLabelText("Country"), "India");
    expect(await screen.findByLabelText("State / region", undefined, T)).toBeInTheDocument();
    await user.selectOptions(screen.getByLabelText("State / region"), "Uttarakhand");
    await waitFor(() => {
      const urls = vi.mocked(fetch).mock.calls.map((c) => String(c[0]));
      expect(urls.some((u) => u.includes("/universities?") && u.includes("country=India") && u.includes("state=Uttarakhand"))).toBe(true);
    }, T);
    await user.selectOptions(screen.getByLabelText("Country"), "");
    expect(screen.queryByLabelText("State / region")).not.toBeInTheDocument();
  });

  it("saves a typed university name without searching, with the optional state", async () => {
    const user = userEvent.setup();
    const api = mockApi({ ...base, "POST /universities": () => ({ status: 201, body: { id: UID, name: "Private Test University", slug: "p", source: "student", verified: false } }), });
    renderApp();
    await screen.findByRole("button", { name: /Graphic Era University/ }, T);
    expect(screen.getByRole("button", { name: "Save my university" })).toBeDisabled();
    await user.type(screen.getByLabelText("Your university's name"), "Private Test University");
    await user.type(screen.getByLabelText("State (optional)"), "Uttarakhand");
    await user.click(screen.getByRole("button", { name: "Save my university" }));
    await waitFor(() => expect(api.count("POST /universities")).toBe(1), T);
    expect(api.calls.find((c) => c.key === "POST /universities")?.body).toEqual({ name: "Private Test University", state: "Uttarakhand" });
    expect(await screen.findByText("Private Test University", undefined, T)).toBeInTheDocument();
  });
});
