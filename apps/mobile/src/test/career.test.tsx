import { fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import * as SecureStore from "expo-secure-store";
import { AuthProvider } from "../features/auth/AuthProvider";
import { RootNavigator } from "../navigation/RootNavigator";
import { mockApi, type Route } from "./mockApi";

const user = { id: "u1", email: "sam@example.com", display_name: "Sam" };
const session = { user, access_token: "acc", expires_in: 900, refresh_token: "ref-2" };
const profile = { user, workspace: { university: { id: "u", name: "Graphic Era University" }, department: null, programme: null, semester: 4, academic_year: "2025-26" } };
const OPP = "44444444-4444-4444-8444-444444444444";

const overview = {
  generated_at: "2026-03-10T12:00:00Z",
  dsa: { total: 2, solved: 1, covered_topics: 1, target_per_topic: 5, topics: [{ topic: "arrays", total: 2, todo: 1, attempted: 0, solved: 1, revisit: 0 }] },
  projects: { total: 1, shipped: 0, featured: 0, with_gaps: 1 },
  opportunities: { total: 1, by_status: { applied: 1 }, open: 1, deadlines: [], overdue: [], follow_ups: [], events: [] },
  checklist: [{ key: "resume", done: false }],
  recommendations: [{ id: "dsa:start", kind: "dsa_uncovered", score: 45, title: "Solve your first problem in Trees", reason: "No solved problem in this topic yet.", action: { type: "dsa", topic: "trees", id: "", key: "" } }],
  notes: ["CampusOS does not list, verify or recommend jobs. Everything here is what you entered."],
};
const opp = (over: object = {}) => ({ id: OPP, kind: "internship", title: "SDE Intern", organisation: "Acme", url: null, source_label: "Placement cell notice", location: null, deadline: null, status: "saved", applied_at: null, notes: null, events: [], created_at: "2026-03-01T00:00:00Z", ...over });

const base: Record<string, Route> = {
  "POST /auth/refresh": () => ({ body: session }),
  "GET /me": () => ({ body: profile }),
  "GET /health": () => ({ body: { status: "ok", version: "t" } }),
  "GET /career/overview": () => ({ body: overview }),
};

async function open(routes: Record<string, Route> = {}, to = "Open Career") {
  await SecureStore.setItemAsync("campusos.refresh_token", "ref-1");
  const api = mockApi({ ...base, ...routes });
  await render(
    <AuthProvider>
      <RootNavigator />
    </AuthProvider>,
  );
  await fireEvent.press(await screen.findByRole("button", { name: "Open Career" }));
  if (to !== "Open Career") await fireEvent.press(await screen.findByRole("button", { name: to }));
  return api;
}

describe("Career", () => {
  it("shows the honest overview and toggles the checklist", async () => {
    const api = await open({ "PUT /career/checklist/resume": () => ({ status: 204 }) });
    expect(await screen.findByText("No solved problem in this topic yet.")).toBeTruthy();
    expect(screen.getByText(/does not list, verify or recommend jobs/)).toBeTruthy();
    expect(screen.getByText(/rule of thumb, not a standard/)).toBeTruthy();
    await fireEvent.press(await screen.findByRole("checkbox", { name: "Resume written and proofread" }));
    await waitFor(() => expect(api.body("PUT /career/checklist/resume")).toEqual({ done: true }));
  });

  it("will not add an opportunity without a source", async () => {
    const api = await open({ "GET /career/opportunities": () => ({ body: { items: [] } }), "POST /career/opportunities": () => ({ status: 201, body: opp() }) }, "Opportunities");
    await fireEvent.press(await screen.findByRole("button", { name: "Add opportunity" }));
    await fireEvent.changeText(await screen.findByLabelText("Title"), "SDE Intern");
    await fireEvent.press(await screen.findByRole("button", { name: "Add opportunity" }));
    expect(await screen.findByText(/Say where you found this/)).toBeTruthy();
    expect(api.count("POST /career/opportunities")).toBe(0);
    await fireEvent.changeText(screen.getByLabelText("Where did you find this?"), "Placement cell notice");
    await fireEvent.press(screen.getByRole("button", { name: "Add opportunity" }));
    await waitFor(() => expect(api.body("POST /career/opportunities")).toMatchObject({ title: "SDE Intern", source_label: "Placement cell notice", status: "saved" }));
  });

  it("changes an opportunity's status and confirms before deleting", async () => {
    const api = await open({
      "GET /career/opportunities": () => ({ body: { items: [opp()] } }),
      [`PUT /career/opportunities/${OPP}/status`]: () => ({ body: opp({ status: "applied" }) }),
      [`DELETE /career/opportunities/${OPP}`]: () => ({ status: 204 }),
    }, "Opportunities");
    const group = await screen.findByLabelText("Status of SDE Intern");
    expect(group).toBeTruthy();
    await fireEvent.press(await screen.findByRole("radio", { name: "Applied" }));
    await waitFor(() => expect(api.body(`PUT /career/opportunities/${OPP}/status`)).toEqual({ status: "applied", note: "" }));
    await fireEvent.press(await screen.findByRole("button", { name: "Delete SDE Intern" }));
    expect(api.count(`DELETE /career/opportunities/${OPP}`)).toBe(0);
    await fireEvent.press(await screen.findByRole("button", { name: "Confirm delete SDE Intern" }));
    await waitFor(() => expect(api.count(`DELETE /career/opportunities/${OPP}`)).toBe(1));
  });

  it("rejects non-http links when adding a DSA problem", async () => {
    const api = await open({ "GET /career/dsa": () => ({ body: { items: [] } }), "POST /career/dsa": () => ({ status: 201, body: {} }) }, "DSA practice log");
    await fireEvent.press(await screen.findByRole("button", { name: "Add problem" }));
    await fireEvent.changeText(await screen.findByLabelText("Problem title"), "Two Sum");
    await fireEvent.changeText(screen.getByLabelText("Link (optional)"), "javascript:alert(1)");
    await fireEvent.press(screen.getByRole("button", { name: "Add problem" }));
    expect(await screen.findByText(/full http:\/\/ or https:\/\/ link/)).toBeTruthy();
    expect(api.count("POST /career/dsa")).toBe(0);
  });
});
