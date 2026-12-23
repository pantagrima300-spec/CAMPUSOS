import { fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import * as SecureStore from "expo-secure-store";
import { AuthProvider } from "../features/auth/AuthProvider";
import { LoginScreen, RegisterScreen } from "../features/auth/AuthScreens";
import { RootNavigator } from "../navigation/RootNavigator";
import { mockApi } from "./mockApi";

const user = { id: "u1", email: "sam@example.com", display_name: "Sam" };
const session = { user, access_token: "acc", expires_in: 900, refresh_token: "ref-1" };
const unauthorized = { status: 401, body: { error: { code: "unauthorized", message: "invalid session" } } };
const navigation = { navigate: jest.fn() } as never;
const route = {} as never;

const withAuth = (ui: React.ReactElement) => render(<AuthProvider>{ui}</AuthProvider>);

describe("LoginScreen", () => {
  it("validates on the device without calling the API", async () => {
    const api = mockApi({});
    await withAuth(<LoginScreen navigation={navigation} route={route} />);
    await fireEvent.press(screen.getByText("Sign in"));
    expect(await screen.findByText("Enter a valid email address")).toBeTruthy();
    expect(api.count("POST /auth/login")).toBe(0);
  });

  it("shows one generic message for wrong credentials and stores nothing", async () => {
    mockApi({ "POST /auth/login": () => ({ status: 401, body: { error: { code: "unauthorized", message: "invalid email or password" } } }) });
    await withAuth(<LoginScreen navigation={navigation} route={route} />);
    await fireEvent.changeText(screen.getByLabelText("Email"), "sam@example.com");
    await fireEvent.changeText(screen.getByLabelText("Password"), "wrong-password");
    await fireEvent.press(screen.getByText("Sign in"));
    expect(await screen.findByText("invalid email or password")).toBeTruthy();
    expect(SecureStore.setItemAsync).not.toHaveBeenCalled();
  });

  it("saves the refresh token in secure storage on success", async () => {
    mockApi({ "POST /auth/login": () => ({ body: session }) });
    await withAuth(<LoginScreen navigation={navigation} route={route} />);
    await fireEvent.changeText(screen.getByLabelText("Email"), "  Sam@Example.com ");
    await fireEvent.changeText(screen.getByLabelText("Password"), "a-long-enough-password");
    await fireEvent.press(screen.getByText("Sign in"));
    await waitFor(() => expect(SecureStore.setItemAsync).toHaveBeenCalledWith("campusos.refresh_token", "ref-1", expect.anything()));
  });
});

describe("RegisterScreen", () => {
  it("maps server field errors onto the matching field", async () => {
    mockApi({
      "POST /auth/register": () => ({
        status: 422,
        body: { error: { code: "validation_failed", message: "some fields are invalid", fields: { email: "enter a valid email address" } } },
      }),
    });
    await withAuth(<RegisterScreen navigation={navigation} route={route} />);
    await fireEvent.changeText(screen.getByLabelText("Name"), "Sam");
    await fireEvent.changeText(screen.getByLabelText("Email"), "sam@example.com");
    await fireEvent.changeText(screen.getByLabelText("Password"), "a-long-enough-password");
    await fireEvent.press(screen.getByText("Create account"));
    expect(await screen.findByText("enter a valid email address")).toBeTruthy();
  });

  it("explains a duplicate email in a banner", async () => {
    mockApi({ "POST /auth/register": () => ({ status: 409, body: { error: { code: "email_taken", message: "an account with this email already exists" } } }) });
    await withAuth(<RegisterScreen navigation={navigation} route={route} />);
    await fireEvent.changeText(screen.getByLabelText("Name"), "Sam");
    await fireEvent.changeText(screen.getByLabelText("Email"), "sam@example.com");
    await fireEvent.changeText(screen.getByLabelText("Password"), "a-long-enough-password");
    await fireEvent.press(screen.getByText("Create account"));
    expect(await screen.findByText("an account with this email already exists")).toBeTruthy();
  });

  it("rejects a short password before calling the API", async () => {
    const api = mockApi({});
    await withAuth(<RegisterScreen navigation={navigation} route={route} />);
    await fireEvent.changeText(screen.getByLabelText("Name"), "Sam");
    await fireEvent.changeText(screen.getByLabelText("Email"), "sam@example.com");
    await fireEvent.changeText(screen.getByLabelText("Password"), "short");
    await fireEvent.press(screen.getByText("Create account"));
    expect(await screen.findByText("Use at least 10 characters")).toBeTruthy();
    expect(api.count("POST /auth/register")).toBe(0);
  });
});

describe("RootNavigator", () => {
  const renderRoot = () =>
    render(
      <AuthProvider>
        <RootNavigator />
      </AuthProvider>,
    );

  it("shows login when no session is stored", async () => {
    mockApi({});
    await renderRoot();
    expect(await screen.findByText("Welcome back")).toBeTruthy();
  });

  it("restores a stored session on launch and sends a student without a workspace to onboarding", async () => {
    await SecureStore.setItemAsync("campusos.refresh_token", "ref-1");
    mockApi({
      "POST /auth/refresh": ({ body }) => ((body as { refresh_token: string }).refresh_token === "ref-1" ? { body: { ...session, refresh_token: "ref-2" } } : unauthorized),
      "GET /me": ({ auth }) => (auth === "Bearer acc" ? { body: { user, workspace: null } } : unauthorized),
      "GET /universities": () => ({ body: { items: [] } }),
    });
    await renderRoot();
    expect(await screen.findByText("Set up your workspace")).toBeTruthy();
    expect(SecureStore.setItemAsync).toHaveBeenCalledWith("campusos.refresh_token", "ref-2", expect.anything());
  });

  it("shows the dashboard with the self-reported label once onboarded", async () => {
    await SecureStore.setItemAsync("campusos.refresh_token", "ref-1");
    mockApi({
      "POST /auth/refresh": () => ({ body: { ...session, refresh_token: "ref-2" } }),
      "GET /me": () => ({
        body: {
          user,
          workspace: { university: { id: "u", name: "Graphic Era University" }, department: { id: "d", name: "CSE" }, programme: { id: "p", name: "BTech" }, semester: 4, academic_year: "2025-26" },
        },
      }),
      "GET /health": () => ({ body: { status: "ok", version: "t" } }),
    });
    await renderRoot();
    expect(await screen.findByText("Hello, Sam")).toBeTruthy();
    expect(screen.getByText("Graphic Era University")).toBeTruthy();
    expect(screen.getByText(/Not an official university record/)).toBeTruthy();
  });

  it("returns to login and clears the keystore when the stored token is rejected", async () => {
    await SecureStore.setItemAsync("campusos.refresh_token", "revoked");
    mockApi({ "POST /auth/refresh": () => unauthorized });
    await renderRoot();
    expect(await screen.findByText("Welcome back")).toBeTruthy();
    expect(SecureStore.deleteItemAsync).toHaveBeenCalled();
  });

  it("stays signed in and offers a retry when the server is unreachable", async () => {
    await SecureStore.setItemAsync("campusos.refresh_token", "ref-1");
    global.fetch = jest.fn(async () => {
      throw new TypeError("Network request failed");
    }) as unknown as typeof fetch;
    await renderRoot();
    expect(await screen.findByText(/You are still signed in/)).toBeTruthy();
    expect(SecureStore.deleteItemAsync).not.toHaveBeenCalled();
  });
});
