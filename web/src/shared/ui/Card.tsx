/**
 * Card — the thong tin nen tang cua bo cuc Bento.
 *
 * Theo khung thiet ke UI/UX §3.2.1: moi o Bento chi giai quyet MOT nhieu vu
 * hoac MOT nhom so lieu. Do do Card co kich thuoc linh hoat va khong ep
 * noi dung vao mot luoi cua.
 *
 * Quy tac bo goc dong tam (§1.3): khi Card nam trong mot Card, bo goc cua
 * Card trong = bo goc Card ngoai - khoang dem. Component `Inset` lo chieu
 * nay.
 */

import type { ReactNode } from "react";

export interface CardProps {
  children: ReactNode;
  className?: string;
  /** Khoang dem ben trong. Mac dinh 16px. */
  padding?: "none" | "sm" | "md" | "lg";
  /** Do cao noi bat: dung cho panel nhung. */
  elevated?: boolean;
}

const PADDING_CLASS = {
  none: "",
  sm: "p-3",
  md: "p-4",
  lg: "p-6",
} as const;

export function Card({
  children,
  className = "",
  padding = "md",
  elevated = false,
}: CardProps) {
  return (
    <section
      className={[
        "rounded-[var(--radius-card)] bg-[var(--bg-surface)]",
        elevated
          ? "border border-[var(--border-subtle)] shadow-[var(--elevation-2)]"
          : "border border-[var(--border-subtle)]",
        PADDING_CLASS[padding],
        className,
      ]
        .filter(Boolean)
        .join(" ")}
    >
      {children}
    </section>
  );
}

export interface CardHeaderProps {
  title: ReactNode;
  /** Chu phu canh title. */
  description?: ReactNode;
  /** Nut hanh dong canh phai (keo sang phai). */
  action?: ReactNode;
  className?: string;
}

export function CardHeader({
  title,
  description,
  action,
  className = "",
}: CardHeaderProps) {
  return (
    <header
      className={`flex items-start justify-between gap-3 ${className}`}
    >
      <div className="min-w-0">
        <h2 className="text-section text-[var(--text-primary)]">{title}</h2>
        {description !== undefined ? (
          <p className="text-body-compact mt-0.5 text-[var(--text-muted)]">
            {description}
          </p>
        ) : null}
      </div>
      {action !== undefined ? (
        <div className="flex shrink-0 items-center gap-1.5">{action}</div>
      ) : null}
    </header>
  );
}

/**
 * Vung lon nam trong Card, dung cho bang, bieu do, danh sach.
 *
 * Bo goc dong tam (§1.3): bo goc = bo goc Card - khoang dem. Voi Card
 * padding 16px, bo goc la 12px - 4px = 8px.
 */
export function Inset({
  children,
  className = "",
}: {
  children: ReactNode;
  className?: string;
}) {
  return (
    <div
      className={`overflow-hidden rounded-[var(--radius-control)] border border-[var(--border-subtle)] ${className}`}
    >
      {children}
    </div>
  );
}
