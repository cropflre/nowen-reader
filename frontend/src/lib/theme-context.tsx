"use client";

import { createContext, useContext, useState, useEffect, useCallback } from "react";

export type AppTheme = "dark" | "light";
export type ThemePreference = AppTheme | "system";

interface ThemeContextValue {
  theme: AppTheme;
  preference: ThemePreference;
  toggleTheme: () => void;
  setTheme: (theme: ThemePreference) => void;
}

const STORAGE_KEY = "app-theme";

const ThemeContext = createContext<ThemeContextValue>({
  theme: "dark",
  preference: "dark",
  toggleTheme: () => {},
  setTheme: () => {},
});

function readSystemTheme(): AppTheme {
  if (typeof window === "undefined" || typeof window.matchMedia !== "function") {
    return "dark";
  }
  return window.matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light";
}

function readStoredPreference(): ThemePreference {
  if (typeof window === "undefined") return "dark";
  try {
    const saved = localStorage.getItem(STORAGE_KEY);
    if (saved === "light" || saved === "dark" || saved === "system") {
      return saved;
    }
  } catch {
    // Ignore storage access errors
  }
  return "dark";
}

function syncDocumentTheme(preference: ThemePreference, resolved: AppTheme) {
  if (typeof document === "undefined") return;
  const html = document.documentElement;
  html.classList.remove("dark", "light");
  html.classList.add(resolved);

  let meta = document.querySelector<HTMLMetaElement>('meta[name="color-scheme"]');
  if (!meta) {
    meta = document.createElement("meta");
    meta.name = "color-scheme";
    document.head.appendChild(meta);
  }
  meta.content = preference === "system" ? "light dark" : resolved;
}

export function ThemeProvider({ children }: { children: React.ReactNode }) {
  const [preference, setPreference] = useState<ThemePreference>(() => readStoredPreference());
  const [systemTheme, setSystemTheme] = useState<AppTheme>(() => readSystemTheme());

  const theme: AppTheme = preference === "system" ? systemTheme : preference;

  // Keep <meta name="color-scheme"> and root theme class synchronized
  useEffect(() => {
    syncDocumentTheme(preference, theme);
  }, [preference, theme]);

  // Listen for OS color-scheme changes
  useEffect(() => {
    if (typeof window === "undefined" || typeof window.matchMedia !== "function") return;
    const mql = window.matchMedia("(prefers-color-scheme: dark)");
    const onChange = (e: MediaQueryListEvent) => setSystemTheme(e.matches ? "dark" : "light");
    mql.addEventListener("change", onChange);
    return () => mql.removeEventListener("change", onChange);
  }, []);

  // Sync theme override across browser tabs
  useEffect(() => {
    if (typeof window === "undefined") return;
    const onStorage = (e: StorageEvent) => {
      if (e.key === STORAGE_KEY) {
        setPreference(readStoredPreference());
      }
    };
    window.addEventListener("storage", onStorage);
    return () => window.removeEventListener("storage", onStorage);
  }, []);

  const setTheme = useCallback((next: ThemePreference) => {
    setPreference(next);
    try {
      localStorage.setItem(STORAGE_KEY, next);
    } catch {
      // Ignore storage access errors; theme still applies in-memory
    }
  }, []);

  const toggleTheme = useCallback(() => {
    setPreference((prev) => {
      const currentResolved: AppTheme = prev === "system" ? readSystemTheme() : prev;
      const next: AppTheme = currentResolved === "dark" ? "light" : "dark";
      try {
        localStorage.setItem(STORAGE_KEY, next);
      } catch {
        // Ignore storage access errors
      }
      return next;
    });
  }, []);

  return (
    <ThemeContext.Provider value={{ theme, preference, toggleTheme, setTheme }}>
      {children}
    </ThemeContext.Provider>
  );
}

export function useTheme() {
  return useContext(ThemeContext);
}
