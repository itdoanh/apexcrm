/**
 * Badge — nhan trang thai nho.
 *
 * Quy tac WCAG (docs/07 §8.1): mau KHONG bao gio la tin hieu duy nhat — moi
 * badge luon co text, mau chi la lop ho tro. Do do khong thiet ke badge chi
 * co mau ma khong co chu.
 */

import type { ReactNode } from "react";

export type BadgeTone =
  | "neutral"
  | "success"
  | "warning"
  | "danger"
  | "info"
  | "accent";

export interface BadgeProps {
  tone?: BadgeTone;
  children: ReactNode;
  /** Dot mau nho truoc chu (chi them, khong thay the text). */
  dot?: boolean;
  className?: string;
  /** Viet tat hon, dung cho badge trong bang dong. */
  compact?: boolean;
}

const TONE_CLASS: Record<BadgeTone, string> = {
  neutral:
    "bg-[var(--neutral-soft)] text-[var(--text-secondary)] border-[var(--neutral-border)]",
  success:
    "bg-[var(--success-soft)] text-[var(--success)] border-[var(--success-border)]",
  warning:
    "bg-[var(--warning-soft)] text-[var(--warning)] border-[var(--warning-border)]",
  danger: "bg-[var(--danger-soft)] text-[var(--danger)] border-[var(--danger-border)]",
  info: "bg-[var(--info-soft)] text-[var(--info)] border-[var(--info-border)]",
  accent:
    "bg-[var(--accent-soft)] text-[var(--accent-text)] border-[var(--accent-soft-border)]",
};

const DOT_CLASS: Record<BadgeTone, string> = {
  neutral: "bg-[var(--neutral)]",
  success: "bg-[var(--success)]",
  warning: "bg-[var(--warning)]",
  danger: "bg-[var(--danger)]",
  info: "bg-[var(--info)]",
  accent: "bg-[var(--accent)]",
};

export function Badge({
  tone = "neutral",
  children,
  dot = false,
  className = "",
  compact = false,
}: BadgeProps) {
  return (
    <span
      className={[
        "inline-flex max-w-full items-center gap-1.5 rounded-[var(--radius-pill)] border",
        "font-medium whitespace-nowrap",
        compact ? "px-1.5 py-0 text-[11px]" : "px-2 py-0.5 text-body-compact",
        TONE_CLASS[tone],
        className,
      ]
        .filter(Boolean)
        .join(" ")}
    >
      {dot ? (
        <span
          aria-hidden="true"
          className={`size-1.5 shrink-0 rounded-full ${DOT_CLASS[tone]}`}
        />
      ) : null}
      <span className="truncate">{children}</span>
    </span>
  );
}
