/**
 * Icon — bo icon nhung, ve bang SVG tay.
 *
 * Khung thiet ke UI/UX §1.4 khuyen dung Lucide Icons / Phosphor Icons: net
 * manh, hien dai, dong bo. Tai day dung mot bo nho dung chung cho ca 2
 * portal, ve theo dung luong Lucide (stroke 1.5, 16/20px, bo goc tron).
 *
 * Khong dung thu vien ngoai de giu bundle nho va tranh phu thuoc.
 *
 * Quy tac a11y (docs/07 §8.1): icon chi co nghia phai co `aria-label` o
 * nut cha; icon trong noi dung trang thai thi co `aria-hidden` va kem TEXT.
 */

import type { SVGProps } from "react";

export type IconName =
  | "layout-dashboard"
  | "users"
  | "inbox"
  | "shuffle"
  | "user-round"
  | "building-2"
  | "megaphone"
  | "bell"
  | "search"
  | "settings"
  | "log-out"
  | "menu"
  | "chevron-down"
  | "chevron-right"
  | "chevron-left"
  | "x"
  | "plus"
  | "check"
  | "minus"
  | "alert-circle"
  | "alert-triangle"
  | "info"
  | "sun"
  | "moon"
  | "command"
  | "filter"
  | "download"
  | "refresh-cw"
  | "trending-up"
  | "trending-down"
  | "clock"
  | "phone"
  | "target"
  | "activity"
  | "file-text"
  | "lock"
  | "eye"
  | "eye-off"
  | "arrow-left"
  | "arrow-right"
  | "copy"
  | "external-link"
  | "grip-vertical"
  | "panel-left"
  | "sparkles"
  | "shield-check"
  | "git-branch"
  | "wallet"
  | "mail"
  | "mail-open"
  | "trash-2"
  | "calendar"
  | "link"
  | "user-plus"
  | "key"
  | "send"
  | "rotate-ccw";

/** Duong dan SVG cho tung icon. Toa do trong khung 24x24. */
const PATHS: Record<IconName, string[]> = {
  "layout-dashboard": [
    "M3 3h7v9H3z",
    "M14 3h7v5h-7z",
    "M14 12h7v9h-7z",
    "M3 16h7v5H3z",
  ],
  users: [
    "M16 21v-2a4 4 0 00-4-4H6a4 4 0 00-4 4v2",
    "M9 11a4 4 0 100-8 4 4 0 000 8z",
    "M22 21v-2a4 4 0 00-3-3.87",
    "M16 3.13a4 4 0 010 7.75",
  ],
  inbox: [
    "M22 12h-6l-2 3h-4l-2-3H2",
    "M5.45 5.11L2 12v6a2 2 0 002 2h16a2 2 0 002-2v-6l-3.45-6.89A2 2 0 0016.76 4H7.24a2 2 0 00-1.79 1.11z",
  ],
  shuffle: [
    "M16 3h5v5",
    "M4 20L21 3",
    "M21 16v5h-5",
    "M15 15l6 6",
    "M4 4l5 5",
  ],
  "user-round": [
    "M18 20a6 6 0 00-12 0",
    "M12 10a4 4 0 100-8 4 4 0 000 8z",
  ],
  "building-2": [
    "M6 22V4a2 2 0 012-2h8a2 2 0 012 2v18z",
    "M6 12H4a2 2 0 00-2 2v6a2 2 0 002 2h2",
    "M18 9h2a2 2 0 012 2v9a2 2 0 01-2 2h-2",
    "M10 6h4M10 10h4M10 14h4M10 18h4",
  ],
  megaphone: [
    "m3 11 18-5v12L3 14v-3z",
    "M11.6 16.8a3 3 0 11-5.8-1.6",
  ],
  bell: [
    "M18 8A6 6 0 006 8c0 7-3 9-3 9h18s-3-2-3-9",
    "M13.73 21a2 2 0 01-3.46 0",
  ],
  search: ["M11 19a8 8 0 100-16 8 8 0 000 16z", "M21 21l-4.35-4.35"],
  settings: [
    "M12 15a3 3 0 100-6 3 3 0 000 6z",
    "M19.4 15a1.65 1.65 0 00.33 1.82l.06.06a2 2 0 11-2.83 2.83l-.06-.06a1.65 1.65 0 00-1.82-.33 1.65 1.65 0 00-1 1.51V21a2 2 0 11-4 0v-.09A1.65 1.65 0 009 19.4a1.65 1.65 0 00-1.82.33l-.06.06a2 2 0 11-2.83-2.83l.06-.06a1.65 1.65 0 00.33-1.82 1.65 1.65 0 00-1.51-1H3a2 2 0 110-4h.09A1.65 1.65 0 004.6 9a1.65 1.65 0 00-.33-1.82l-.06-.06a2 2 0 112.83-2.83l.06.06a1.65 1.65 0 001.82.33H9a1.65 1.65 0 001-1.51V3a2 2 0 114 0v.09a1.65 1.65 0 001 1.51 1.65 1.65 0 001.82-.33l.06-.06a2 2 0 112.83 2.83l-.06.06a1.65 1.65 0 00-.33 1.82V9a1.65 1.65 0 001.51 1H21a2 2 0 110 4h-.09a1.65 1.65 0 00-1.51 1z",
  ],
  "log-out": [
    "M9 21H5a2 2 0 01-2-2V5a2 2 0 012-2h4",
    "M16 17l5-5-5-5",
    "M21 12H9",
  ],
  menu: ["M3 12h18M3 6h18M3 18h18"],
  "chevron-down": ["m6 9 6 6 6-6"],
  "chevron-right": ["m9 18 6-6-6-6"],
  "chevron-left": ["m15 18-6-6 6-6"],
  x: ["M18 6L6 18M6 6l12 12"],
  plus: ["M12 5v14M5 12h14"],
  check: ["M20 6L9 17l-5-5"],
  minus: ["M5 12h14"],
  "alert-circle": [
    "M12 22a10 10 0 100-20 10 10 0 000 20z",
    "M12 8v4M12 16h.01",
  ],
  "alert-triangle": [
    "M10.29 3.86L1.82 18a2 2 0 001.71 3h16.94a2 2 0 001.71-3L13.71 3.86a2 2 0 00-3.42 0z",
    "M12 9v4M12 17h.01",
  ],
  info: ["M12 22a10 10 0 100-20 10 10 0 000 20z", "M12 16v-4M12 8h.01"],
  sun: [
    "M12 17a5 5 0 100-10 5 5 0 000 10z",
    "M12 1v2M12 21v2M4.22 4.22l1.42 1.42M18.36 18.36l1.42 1.42M1 12h2M21 12h2M4.22 19.78l1.42-1.42M18.36 5.64l1.42-1.42",
  ],
  moon: ["M21 12.79A9 9 0 1111.21 3 7 7 0 0021 12.79z"],
  command: [
    "M15 6a3 3 0 106 0 3 3 0 00-6 0z",
    "M15 12a3 3 0 106 0 3 3 0 00-6 0z",
    "M15 18a3 3 0 106 0 3 3 0 00-6 0z",
    "M9 6a3 3 0 106 0 3 3 0 00-6 0z",
    "M9 12a3 3 0 106 0 3 3 0 00-6 0z",
    "M9 18a3 3 0 106 0 3 3 0 00-6 0z",
    "M3 9h18M3 15h18",
  ],
  filter: ["M22 3H2l8 9.46V19l4 2v-8.54L22 3z"],
  download: ["M21 15v4a2 2 0 01-2 2H5a2 2 0 01-2-2v-4", "M7 10l5 5 5-5", "M12 15V3"],
  "refresh-cw": [
    "M23 4v6h-6M1 20v-6h6",
    "M3.51 9a9 9 0 0114.85-3.36L23 10M1 14l4.64 4.36A9 9 0 0020.49 15",
  ],
  "trending-up": ["M23 6l-9.5 9.5-5-5L1 18", "M17 6h6v6"],
  "trending-down": ["M23 18l-9.5-9.5-5 5L1 6", "M17 18h6v-6"],
  clock: ["M12 22a10 10 0 100-20 10 10 0 000 20z", "M12 6v6l4 2"],
  phone: [
    "M22 16.92v3a2 2 0 01-2.18 2 19.79 19.79 0 01-8.63-3.07 19.5 19.5 0 01-6-6 19.79 19.79 0 01-3.07-8.67A2 2 0 012.08 4h3a2 2 0 012 1.72c.13.96.36 1.9.7 2.81a2 2 0 01-.45 2.11L8.09 9.91a16 16 0 006 6l1.27-1.27a2 2 0 012.11-.45c.9.34 1.85.57 2.81.7A2 2 0 0122 16.92z",
  ],
  target: [
    "M12 22a10 10 0 100-20 10 10 0 000 20z",
    "M12 18a6 6 0 100-12 6 6 0 000 12z",
    "M12 14a2 2 0 100-4 2 2 0 000 4z",
  ],
  activity: ["M22 12h-4l-3 9L9 3l-3 9H2"],
  "file-text": [
    "M14 2H6a2 2 0 00-2 2v16a2 2 0 002 2h12a2 2 0 002-2V8z",
    "M14 2v6h6M16 13H8M16 17H8M10 9H8",
  ],
  lock: [
    "M5 11h14a2 2 0 012 2v7a2 2 0 01-2 2H5a2 2 0 01-2-2v-7a2 2 0 012-2z",
    "M7 11V7a5 5 0 0110 0v4",
  ],
  eye: [
    "M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z",
    "M12 15a3 3 0 100-6 3 3 0 000 6z",
  ],
  "eye-off": [
    "M17.94 17.94A10.07 10.07 0 0112 20c-7 0-11-8-11-8a18.45 18.45 0 015.06-5.94",
    "M9.9 4.24A9.12 9.12 0 0112 4c7 0 11 8 11 8a18.5 18.5 0 01-2.16 3.19m-6.72-1.07a3 3 0 11-4.24-4.24",
    "M1 1l22 22",
  ],
  "arrow-left": ["M19 12H5M12 19l-7-7 7-7"],
  "arrow-right": ["M5 12h14M12 5l7 7-7 7"],
  copy: [
    "M9 9h10a2 2 0 012 2v10a2 2 0 01-2 2H9a2 2 0 01-2-2V11a2 2 0 012-2z",
    "M5 15H4a2 2 0 01-2-2V3a2 2 0 012-2h10a2 2 0 012 2v1",
  ],
  "external-link": [
    "M18 13v6a2 2 0 01-2 2H5a2 2 0 01-2-2V8a2 2 0 012-2h6",
    "M15 3h6v6M10 14L21 3",
  ],
  "grip-vertical": [
    "M9 5h.01M9 12h.01M9 19h.01M15 5h.01M15 12h.01M15 19h.01",
  ],
  "panel-left": ["M3 3h18v18H3z", "M9 3v18"],
  sparkles: [
    "M12 3l1.9 5.1L19 10l-5.1 1.9L12 17l-1.9-5.1L5 10l5.1-1.9L12 3z",
    "M19 15l.9 2.1L22 18l-2.1.9L19 21l-.9-2.1L16 18l2.1-.9L19 15z",
  ],
  "shield-check": [
    "M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z",
    "M9 12l2 2 4-4",
  ],
  "git-branch": [
    "M6 3v12",
    "M18 9a3 3 0 100-6 3 3 0 000 6z",
    "M6 21a3 3 0 100-6 3 3 0 000 6z",
    "M18 9a9 9 0 01-9 9",
  ],
  wallet: [
    "M20 12V8H6a2 2 0 010-4h12v4",
    "M4 6v12a2 2 0 002 2h14v-4",
    "M18 12a2 2 0 000 4h4v-4z",
  ],
  mail: [
    "M4 4h16a2 2 0 012 2v12a2 2 0 01-2 2H4a2 2 0 01-2-2V6a2 2 0 012-2z",
    "m22 6-10 7L2 6",
  ],
  "mail-open": [
    "M22 10v10a2 2 0 01-2 2H4a2 2 0 01-2-2V10l10-6 10 6z",
    "m22 10-10 6L2 10",
  ],
  "trash-2": [
    "M3 6h18",
    "M8 6V4a1 1 0 011-1h6a1 1 0 011 1v2",
    "M19 6l-1 14a2 2 0 01-2 2H8a2 2 0 01-2-2L5 6",
    "M10 11v6M14 11v6",
  ],
  calendar: [
    "M8 2v4M16 2v4",
    "M3 10h18",
    "M5 4h14a2 2 0 012 2v14a2 2 0 01-2 2H5a2 2 0 01-2-2V6a2 2 0 012-2z",
  ],
  link: [
    "M10 13a5 5 0 007.54.54l3-3a5 5 0 00-7.07-7.07l-1.72 1.71",
    "M14 11a5 5 0 00-7.54-.54l-3 3a5 5 0 007.07 7.07l1.71-1.71",
  ],
  "user-plus": [
    "M16 21v-2a4 4 0 00-4-4H6a4 4 0 00-4 4v2",
    "M9 11a4 4 0 100-8 4 4 0 000 8z",
    "M20 8v6M23 11h-6",
  ],
  key: [
    "M21 2l-2 2m-7.61 7.61a5.5 5.5 0 11-7.778 7.778 5.5 5.5 0 017.777-7.777zm0 0L15.5 7.5m0 0l3 3L22 7l-3-3",
  ],
  send: [
    "M22 2L11 13",
    "M22 2l-7 20-4-9-9-4 20-7z",
  ],
  "rotate-ccw": [
    "M1 4v6h6",
    "M3.51 15a9 9 0 102.13-9.36L1 10",
  ],
};

export interface IconProps extends Omit<SVGProps<SVGSVGElement>, "name"> {
  name: IconName;
  size?: number;
  /** Khi true (mac dinh) icon bi an khoi doc man hinh. */
  decorative?: boolean;
  /** Label khi icon mang y nghia doc lap. */
  label?: string;
}

export function Icon({
  name,
  size = 16,
  decorative = true,
  label,
  ...rest
}: IconProps) {
  const paths = PATHS[name];
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth={1.5}
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden={decorative ? true : undefined}
      role={decorative ? undefined : "img"}
      aria-label={decorative ? undefined : label}
      {...rest}
    >
      {paths.map((d, i) => (
        <path key={i} d={d} />
      ))}
    </svg>
  );
}
