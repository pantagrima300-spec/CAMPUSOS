import { fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import * as SecureStore from "expo-secure-store";
import { AuthProvider } from "../features/auth/AuthProvider";
import { RootNavigator } from "../navigation/RootNavigator";
import { mockApi, type Route } from "./mockApi";

const user = { id: "u1", email: "sam@example.com", display_name: "Sam" };
const session = { user, access_token: "acc", expires_in: 900, refresh_token: "ref-2" };
const UID = "77777777-7777-4777-8777-777777777777";
const DID = "88888888-8888-4888-8888-888888888888";
const PID = "99999999-9999-4999-8999-999999999999";
const taxonomy = {
  levels: [{ key: "undergraduate", label: "Undergraduate", programmes: [{ name: "B.Tech", group: "engineering" }, { name: "BA", group: "arts" }] }],
  groups: { engineering: ["Computer Science & Engineering", "Mechanical Engineering"], arts: ["English"] },
  statement: "Common names, not an official register.",
};
const base: Record<string, Route> = {
  "POST /auth/refresh": () => ({ body: session }),
  "GET /me": () => ({ body: { user, workspace: null } }),
  "GET /taxonomy": () => ({ body: taxonomy }),
  "GET /countries": () => ({ body: { items: [{ name: "India", count: 2 }, { name: "Japan", count: 1 }] } }),
  "GET /states": () => ({ body: { items: [{ name: "Uttarakhand", count: 1 }] } }),
  "GET /universities": () => ({ body: { items: [{ id: UID, name: "Graphic Era University", slug: "g", source: "seed", verified: true }] } }),
  [`POST /universities/${UID}/departments`]: () => ({ status: 201, body: { id: DID, university_id: UID, name: "x" } }),
  [`POST /departments/${DID}/programmes`]: () => ({ status: 201, body: { id: PID, university_id: UID, department_id: DID, name: "x" } }),
  "PUT /me/workspace": () => ({ body: { user, workspace: { university: { id: UID, name: "Graphic Era University" }, department: null, programme: null, semester: 1, academic_year: "2025-26" } } }),
  "GET /health": () => ({ body: { status: "ok", version: "t" } }),
};

async function open() {
  await SecureStore.setItemAsync("campusos.refresh_token", "ref-1");
  const api = mockApi(base);
  await render(
    <AuthProvider>
      <RootNavigator />
    </AuthProvider>,
  );
  await fireEvent.press(await screen.findByRole("button", { name: /Graphic Era University/ }));
  return api;
}

describe("Onboarding course pickers (mobile)", () => {
  it("shows programmes for the level and only the matching branches, then saves the chosen names", async () => {
    const api = await open();
    await fireEvent.press(await screen.findByRole("radio", { name: "Undergraduate" }));
    await fireEvent.press(await screen.findByRole("radio", { name: "B.Tech" }));
    expect(await screen.findByRole("radio", { name: "Computer Science & Engineering" })).toBeTruthy();
    expect(screen.queryByRole("radio", { name: "English" })).toBeNull();
    await fireEvent.press(screen.getByRole("radio", { name: "Computer Science & Engineering" }));
    await fireEvent.press(screen.getByRole("button", { name: "Save and continue" }));
    await waitFor(() => expect(api.count("PUT /me/workspace")).toBe(1));
    expect(api.body(`POST /universities/${UID}/departments`)).toEqual({ name: "Computer Science & Engineering" });
    expect(api.body(`POST /departments/${DID}/programmes`)).toEqual({ name: "B.Tech" });
    expect(api.body("PUT /me/workspace")).toMatchObject({ university_id: UID, department_id: DID, programme_id: PID });
  });

  it("accepts a typed programme and branch under Other", async () => {
    const api = await open();
    await fireEvent.press(await screen.findByRole("radio", { name: "Undergraduate" }));
    await fireEvent.press(await screen.findByRole("radio", { name: "Other (type your own)" }));
    await fireEvent.changeText(await screen.findByLabelText("Your programme"), "B.Sc Aviation");
    const others = await screen.findAllByRole("radio", { name: "Other (type your own)" });
    await fireEvent.press(others[others.length - 1] as never);
    await fireEvent.changeText(await screen.findByLabelText("Your branch"), "Flight Safety");
    await fireEvent.press(screen.getByRole("button", { name: "Save and continue" }));
    await waitFor(() => expect(api.count("PUT /me/workspace")).toBe(1));
    expect(api.body(`POST /universities/${UID}/departments`)).toEqual({ name: "Flight Safety" });
    expect(api.body(`POST /departments/${DID}/programmes`)).toEqual({ name: "B.Sc Aviation" });
  });

  it("filters countries by typing, then offers that country's states", async () => {
    await SecureStore.setItemAsync("campusos.refresh_token", "ref-1");
    const api = mockApi(base);
    await render(
      <AuthProvider>
        <RootNavigator />
      </AuthProvider>,
    );
    await fireEvent.changeText(await screen.findByLabelText("Country (type to filter)"), "ind");
    expect(screen.queryByRole("button", { name: "Country Japan" })).toBeNull();
    await fireEvent.press(await screen.findByRole("button", { name: "Country India" }));
    expect(await screen.findByRole("radio", { name: "Uttarakhand (1)" })).toBeTruthy();
    expect(api.count("GET /states")).toBe(1);
  });

  it("saves a typed university name without searching", async () => {
    await SecureStore.setItemAsync("campusos.refresh_token", "ref-1");
    const api = mockApi({ ...base, "POST /universities": () => ({ status: 201, body: { id: UID, name: "Private Test University", slug: "p", source: "student", verified: false } }), });
    await render(
      <AuthProvider>
        <RootNavigator />
      </AuthProvider>,
    );
    await fireEvent.changeText(await screen.findByLabelText("Your university's name"), "Private Test University");
    await fireEvent.changeText(screen.getByLabelText("State (optional)"), "Uttarakhand");
    await fireEvent.press(screen.getByRole("button", { name: "Save my university" }));
    await waitFor(() => expect(api.count("POST /universities")).toBe(1));
    expect(api.body("POST /universities")).toEqual({ name: "Private Test University", state: "Uttarakhand" });
  });
});
