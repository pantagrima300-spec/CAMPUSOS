import { fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import * as SecureStore from "expo-secure-store";
import { Share } from "react-native";
import { AuthProvider } from "../features/auth/AuthProvider";
import { RootNavigator } from "../navigation/RootNavigator";
import { mockApi, type Route } from "./mockApi";

const user = { id: "u1", email: "sam@example.com", display_name: "Sam" };
const session = { user, access_token: "acc", expires_in: 900, refresh_token: "ref-2" };
const profile = { user, workspace: { university: { id: "u", name: "Graphic Era University" }, department: null, programme: null, semester: 4, academic_year: "2025-26" } };

async function open(extra: Record<string, Route> = {}) {
  await SecureStore.setItemAsync("campusos.refresh_token", "ref-1");
  const api = mockApi({
    "POST /auth/refresh": () => ({ body: session }),
    "GET /me": () => ({ body: profile }),
    "GET /health": () => ({ body: { status: "ok", version: "t" } }),
    ...extra,
  });
  await render(
    <AuthProvider>
      <RootNavigator />
    </AuthProvider>,
  );
  await fireEvent.press(await screen.findByRole("button", { name: "Your data" }));
  return api;
}


describe("Your data", () => {
  it("requires a password before deleting and shows the server's field error", async () => {
    const api = await open({ "DELETE /me": () => ({ status: 422, body: { error: { code: "validation_failed", message: "invalid", fields: { password: "that password is not correct" } } } }) });
    await fireEvent.press(await screen.findByRole("button", { name: "I want to delete my account" }));
    expect(await screen.findByRole("button", { name: "Permanently delete my account" })).toBeDisabled();
    expect(api.count("DELETE /me")).toBe(0);
    await fireEvent.changeText(screen.getByLabelText("Enter your password to confirm"), "wrong-one-here");
    await fireEvent.press(screen.getByRole("button", { name: "Permanently delete my account" }));
    await waitFor(() => expect(api.count("DELETE /me")).toBe(1), { timeout: 5000 });
    expect(await screen.findByText("That password is not correct", {}, { timeout: 5000 })).toBeTruthy();
    expect(api.count("DELETE /me")).toBe(1);
  });

  it("shares the export as JSON", async () => {
    const share = jest.spyOn(Share, "share").mockResolvedValue({ action: "sharedAction" } as never);
    await open({ "GET /me/export": () => ({ body: { schema_version: 1, tables: {} } }) });
    await fireEvent.press(await screen.findByRole("button", { name: "Download my data" }));
    await waitFor(() => expect(share).toHaveBeenCalled(), { timeout: 5000 });
    expect(JSON.parse(share.mock.calls[0]![0].message as string).schema_version).toBe(1);
  });
});
