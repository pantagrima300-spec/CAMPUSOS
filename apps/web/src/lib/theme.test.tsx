import { act, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ThemeProvider, resolveTheme, useTheme } from "./theme";

function Probe() {
  const { theme, toggle } = useTheme();
  return (
    <button type="button" onClick={toggle}>
      theme:{theme}
    </button>
  );
}

function stubSystem(dark: boolean) {
  const listeners = new Set<() => void>();
  const mq = { matches: dark, addEventListener: (_: string, f: () => void) => listeners.add(f), removeEventListener: (_: string, f: () => void) => listeners.delete(f) };
  vi.stubGlobal("matchMedia", () => mq);
  return {
    change: (d: boolean) => {
      mq.matches = d;
      act(() => listeners.forEach((f) => f()));
    },
  };
}

beforeEach(() => {
  localStorage.clear();
  document.documentElement.className = "";
  document.head.insertAdjacentHTML("beforeend", '<meta name="theme-color" content="#f8f8fc">');
});
afterEach(() => {
  vi.unstubAllGlobals();
  document.querySelector('meta[name="theme-color"]')?.remove();
});

describe("theme", () => {
  it("resolves a saved choice over the system setting, and ignores junk", () => {
    expect(resolveTheme("dark", "light")).toBe("dark");
    expect(resolveTheme("light", "dark")).toBe("light");
    expect(resolveTheme(null, "dark")).toBe("dark");
    expect(resolveTheme("purple", "light")).toBe("light");
  });

  it("starts from the system setting and marks the page dark", () => {
    stubSystem(true);
    render(<ThemeProvider><Probe /></ThemeProvider>);
    expect(screen.getByRole("button")).toHaveTextContent("theme:dark");
    expect(document.documentElement).toHaveClass("dark");
    expect(document.querySelector('meta[name="theme-color"]')).toHaveAttribute("content", "#13111c");
  });

  it("toggles, remembers the choice, and stops following the system once chosen", async () => {
    const sys = stubSystem(false);
    render(<ThemeProvider><Probe /></ThemeProvider>);
    expect(document.documentElement).not.toHaveClass("dark");
    sys.change(true); // no choice yet: follows the system
    expect(screen.getByRole("button")).toHaveTextContent("theme:dark");
    await userEvent.click(screen.getByRole("button")); // student picks light
    expect(screen.getByRole("button")).toHaveTextContent("theme:light");
    expect(localStorage.getItem("campusos.theme")).toBe("light");
    expect(document.documentElement).not.toHaveClass("dark");
    sys.change(true); // explicit choice wins
    expect(screen.getByRole("button")).toHaveTextContent("theme:light");
  });

  it("uses the saved choice on the next visit", () => {
    stubSystem(false);
    localStorage.setItem("campusos.theme", "dark");
    render(<ThemeProvider><Probe /></ThemeProvider>);
    expect(screen.getByRole("button")).toHaveTextContent("theme:dark");
  });

  it("still works when storage is blocked", async () => {
    stubSystem(false);
    vi.spyOn(Storage.prototype, "getItem").mockImplementation(() => {
      throw new Error("blocked");
    });
    vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
      throw new Error("blocked");
    });
    render(<ThemeProvider><Probe /></ThemeProvider>);
    await userEvent.click(screen.getByRole("button"));
    expect(screen.getByRole("button")).toHaveTextContent("theme:dark");
    vi.restoreAllMocks();
  });
});
