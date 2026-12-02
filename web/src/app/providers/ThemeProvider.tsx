/**
 * Theme — quan ly che do sang / toi / theo he thong.
 *
 * Khung thiet ke UI/UX §1.2: 3 che do chuan — Light (Daylight), Dark
 * (Obsidian/Carbon), va "Tu dong theo he thong". Che do duoc luu trong
 * `localStorage` va ap dung bang class `.dark` tren phan tu goc.
 *
 * Portal Admin luon dark-first: `admin-portal` class du gan them, khong phu
 * thuoc vao che do nguoi dung chon. Nguoi dung quyet dinh Light/Dark
 * chi ap dung cho CRM Portal.
 */

import { createContext, useCallback, useContext, useEffect, useState } from "react";
import type { ReactNode } from "react";

export type ThemeMode = "light" | "dark" | "system";

const STORAGE_KEY = "apex.theme";

interface ThemeContextValue {
  /** Che do da phan giai (system → light hoac dark). */
  resolved: "light" | "dark";
  /** Che do nguoi dung chon. */
  mode: ThemeMode;
  setMode: (mode: ThemeMode) => void;
  /** Lat nhanh sang toi. */
  toggle: () => void;
}

const ThemeContext = createContext<ThemeContextValue | null>(null);

/** Doc che do luu trong localStorage. Mac dinh "system". */
function readStoredMode(): ThemeMode {
  try {
    const stored = window.localStorage.getItem(STORAGE_KEY);
    if (stored === "light" || stored === "dark" || stored === "system") {
      return stored;
    }
  } catch {
    // localStorage bi chan (private mode) — dung mac dinh.
  }
  return "system";
}

/** Che do he thong: uu tien `prefers-color-scheme`. */
function prefersDark(): boolean {
  return (
    typeof window.matchMedia === "function" &&
    window.matchMedia("(prefers-color-scheme: dark)").matches
  );
}

export function ThemeProvider({ children }: { children: ReactNode }) {
  const [mode, setModeState] = useState<ThemeMode>(readStoredMode);
  const [resolved, setResolved] = useState<"light" | "dark">(() =>
    mode === "system" ? (prefersDark() ? "dark" : "light") : mode,
  );

  // Ap dung class `.dark` tren goc tai lieu.
  useEffect(() => {
    const apply = (): void => {
      const next = mode === "system" ? (prefersDark() ? "dark" : "light") : mode;
      setResolved(next);
      const root = document.documentElement;
      root.classList.toggle("dark", next === "dark");
      // Cho trinh duyet biet mau thanh trinh duyet theo theme.
      root.style.colorScheme = next;
    };
    apply();

    if (mode !== "system") {
      return;
    }
    // Nghe thay doi che do he thong khi dang o trang thai "system".
    const media = window.matchMedia("(prefers-color-scheme: dark)");
    const onChange = (): void => apply();
    media.addEventListener("change", onChange);
    return () => {
      media.removeEventListener("change", onChange);
    };
  }, [mode]);

  const setMode = useCallback((next: ThemeMode): void => {
    setModeState(next);
    try {
      window.localStorage.setItem(STORAGE_KEY, next);
    } catch {
      // Bo qua: khong giu duoc thi dung mode hien tai.
    }
  }, []);

  const toggle = useCallback((): void => {
    setMode(resolved === "dark" ? "light" : "dark");
  }, [resolved, setMode]);

  return (
    <ThemeContext.Provider value={{ resolved, mode, setMode, toggle }}>
      {children}
    </ThemeContext.Provider>
  );
}

/** Dung hook de doc trang thai theme. */
export function useTheme(): ThemeContextValue {
  const context = useContext(ThemeContext);
  if (context === null) {
    throw new Error("useTheme phai nam trong <ThemeProvider>");
  }
  return context;
}
