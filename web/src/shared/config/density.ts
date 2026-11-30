/**
 * Che do mat do bang (docs/07 §2.4).
 *
 * Luu trong `localStorage` va dong bo len `user.preferences` o backend. Ban
 * nay chi doc tu `localStorage` de dat ngay lap tuc, khong cho nhay voi
 * may chay lai.
 */

export const DENSITY_ROW_HEIGHT = {
  compact: 36,
  comfortable: 46,
} as const;

export const DENSITY_FONT_SIZE = {
  compact: 13,
  comfortable: 14,
} as const;

export type DensityMode = keyof typeof DENSITY_ROW_HEIGHT;

const STORAGE_KEY = "apex.density";

/** Doc che do mat do hien tai. Mac dinh `comfortable` khi chua luu. */
export function readDensity(): DensityMode {
  const raw = localStorage.getItem(STORAGE_KEY);
  if (raw === "compact" || raw === "comfortable") {
    return raw;
  }
  return "comfortable";
}

/** Luu che do mat do. */
export function writeDensity(mode: DensityMode): void {
  localStorage.setItem(STORAGE_KEY, mode);
}
