/**
 * Design tokens for the mobile app, mirroring apps/web/src/index.css (CampusOS Student Workspace
 * design). Keep the two in sync. Screens never import colours directly: they call `makeStyles`
 * or `useTheme`, so light and dark mode apply everywhere.
 */
import * as SecureStore from "expo-secure-store";
import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import { StyleSheet, useColorScheme } from "react-native";

export interface Palette {
  brand600: string; // filled buttons, spinners (white text on top)
  brand700: string; // brand-coloured text and links
  brand50: string; // tinted backgrounds (selected rows, active items)
  ink: string;
  inkMuted: string;
  surface: string; // cards and panels
  soft: string; // input and subtle fills
  canvas: string; // screen background
  line: string;
  onBrand: string;
  hero: string; // dark violet hero card
  onHero: string;
  ok: string;
  okBg: string;
  warn: string;
  warnBg: string;
  danger: string;
  dangerBg: string;
}

export const lightPalette: Palette = {
  brand600: "#6948d8",
  brand700: "#6141ce",
  brand50: "#eee9ff",
  ink: "#19172a",
  inkMuted: "#625e75",
  surface: "#ffffff",
  soft: "#f5f4f9",
  canvas: "#f8f8fc",
  line: "#eae8f0",
  onBrand: "#ffffff",
  hero: "#231847",
  onHero: "#f5f1ff",
  ok: "#047857",
  okBg: "#e3f6ef",
  warn: "#a8480d",
  warnBg: "#fff0e5",
  danger: "#b91c1c",
  dangerBg: "#fef2f2",
};

export const darkPalette: Palette = {
  brand600: "#6948d8",
  brand700: "#bba8ff",
  brand50: "#342750",
  ink: "#f5f1ff",
  inkMuted: "#bcb5d1",
  surface: "#1c1928",
  soft: "#272238",
  canvas: "#13111c",
  line: "#363044",
  onBrand: "#ffffff",
  hero: "#231847",
  onHero: "#f5f1ff",
  ok: "#5eead4",
  okBg: "#12332e",
  warn: "#fdba74",
  warnBg: "#3a2616",
  danger: "#fca5a5",
  dangerBg: "#3d1d24",
};

export const spacing = { xs: 4, sm: 8, md: 16, lg: 24, xl: 32 } as const;
export const radius = { card: 16, pill: 999 } as const;

export type ThemeMode = "light" | "dark";
type Preference = ThemeMode | "system";

interface ThemeValue {
  mode: ThemeMode;
  colors: Palette;
  toggle: () => void;
}

const STORE_KEY = "campusos.theme";

const ThemeContext = createContext<ThemeValue>({ mode: "light", colors: lightPalette, toggle: () => undefined });

/** Follows the device setting until the student picks a theme; the choice is then remembered. */
export function ThemeProvider({ children }: { children: ReactNode }) {
  const system = useColorScheme();
  const [pref, setPref] = useState<Preference>("system");

  useEffect(() => {
    let live = true;
    SecureStore.getItemAsync(STORE_KEY)
      .then((v) => {
        if (live && (v === "light" || v === "dark")) setPref(v);
      })
      .catch(() => undefined); // an unreadable preference just means "follow the device"
    return () => {
      live = false;
    };
  }, []);

  const mode: ThemeMode = pref === "system" ? (system === "dark" ? "dark" : "light") : pref;

  const toggle = useCallback(() => {
    const next: ThemeMode = mode === "dark" ? "light" : "dark";
    setPref(next);
    SecureStore.setItemAsync(STORE_KEY, next).catch(() => undefined);
  }, [mode]);

  const value = useMemo<ThemeValue>(() => ({ mode, colors: mode === "dark" ? darkPalette : lightPalette, toggle }), [mode, toggle]);
  return <ThemeContext.Provider value={value}>{children}</ThemeContext.Provider>;
}

export function useTheme(): ThemeValue {
  return useContext(ThemeContext);
}

type StyleInput = Parameters<typeof StyleSheet.create>[0];

/** Like StyleSheet.create, but the factory receives the active palette; the hook re-creates styles when the theme changes. */
export function makeStyles<S extends StyleInput>(factory: (colors: Palette) => S & StyleInput): () => Readonly<S> {
  const cache = new Map<Palette, Readonly<S>>();
  return function useStyles() {
    const { colors } = useTheme();
    const hit = cache.get(colors);
    if (hit) return hit;
    const created = StyleSheet.create(factory(colors)) as Readonly<S>;
    cache.set(colors, created);
    return created;
  };
}
