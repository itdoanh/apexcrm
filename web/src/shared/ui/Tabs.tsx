/**
 * Tabs — thanh chuyen tab phan tang (Segmented Tabs).
 *
 * Khung thiet ke UI/UX Phan 4 (trang chi tiet): dung Thanh chuyen tab de
 * chia nho noi dung thay vi do het len mot trang dai.
 */

import type { ReactNode } from "react";

export interface TabItem {
  key: string;
  label: string;
  /** So luong nho canh phai (vd so thong bao chua doc). */
  count?: number;
  disabled?: boolean;
}

export interface TabsProps {
  items: TabItem[];
  active: string;
  onChange: (key: string) => void;
  /** "underline" mac dinh; "segmented" dung cho nhom nut nho. */
  variant?: "underline" | "segmented";
  className?: string;
  /** Canh phai, vd nut hanh dong. */
  action?: ReactNode;
}

export function Tabs({
  items,
  active,
  onChange,
  variant = "underline",
  className = "",
  action,
}: TabsProps) {
  if (variant === "segmented") {
    return (
      <div
        role="tablist"
        className={`inline-flex items-center gap-0.5 rounded-[var(--radius-control)] bg-[var(--bg-subtle)] p-0.5 ${className}`}
      >
        {items.map((item) => {
          const selected = item.key === active;
          return (
            <button
              key={item.key}
              type="button"
              role="tab"
              aria-selected={selected}
              disabled={item.disabled === true}
              onClick={() => onChange(item.key)}
              className={[
                "inline-flex items-center gap-1.5 rounded-[calc(var(--radius-control)-2px)] px-2.5 py-1",
                "text-body-compact font-medium transition-colors duration-[var(--duration-fast)]",
                "disabled:pointer-events-none disabled:opacity-40",
                selected
                  ? "bg-[var(--bg-surface)] text-[var(--text-primary)] shadow-[var(--elevation-1)]"
                  : "text-[var(--text-muted)] hover:text-[var(--text-secondary)]",
              ].join(" ")}
            >
              {item.label}
              {item.count !== undefined ? (
                <span className="numeric text-[11px] opacity-70">{item.count}</span>
              ) : null}
            </button>
          );
        })}
      </div>
    );
  }

  return (
    <div
      className={`flex items-center justify-between gap-3 border-b border-[var(--border-subtle)] ${className}`}
    >
      <div role="tablist" className="flex items-center gap-1 overflow-x-auto">
        {items.map((item) => {
          const selected = item.key === active;
          return (
            <button
              key={item.key}
              type="button"
              role="tab"
              aria-selected={selected}
              disabled={item.disabled === true}
              onClick={() => onChange(item.key)}
              className={[
                "relative -mb-px border-b-2 px-3 py-2 text-body-comfortable font-medium",
                "transition-colors duration-[var(--duration-fast)]",
                "disabled:pointer-events-none disabled:opacity-40",
                selected
                  ? "border-[var(--accent)] text-[var(--accent-text)]"
                  : "border-transparent text-[var(--text-muted)] hover:text-[var(--text-secondary)]",
              ].join(" ")}
            >
              {item.label}
              {item.count !== undefined ? (
                <span className="numeric ml-1.5 text-[11px] opacity-70">
                  {item.count}
                </span>
              ) : null}
            </button>
          );
        })}
      </div>
      {action !== undefined ? <div className="flex shrink-0">{action}</div> : null}
    </div>
  );
}
