/**
 * Button — thanh phan co ban nhat.
 *
 * Theo khung thiet ke UI/UX §1.3 (luoi 8px), §1.4 va Phan 5.4 (spring motion).
 * Moi bien theo he thong deu dung token, khong hard-code mau.
 */

import type { ButtonHTMLAttributes, ReactNode } from "react";

export type ButtonVariant =
  | "primary"
  | "secondary"
  | "ghost"
  | "outline"
  | "danger";

export type ButtonSize = "sm" | "md" | "lg";

export interface ButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: ButtonVariant;
  size?: ButtonSize;
  /** Hien con loading: khoa nut va hien vong xoay nho. */
  loading?: boolean;
  iconLeft?: ReactNode;
  iconRight?: ReactNode;
  /** Do rong day du phu hop voi vung "vung xanh" (CTA) tren mobile. */
  block?: boolean;
}

const VARIANT_CLASS: Record<ButtonVariant, string> = {
  primary:
    "bg-[var(--accent)] text-[var(--accent-contrast)] hover:bg-[var(--accent-hover)] border border-transparent",
  secondary:
    "bg-[var(--bg-subtle)] text-[var(--text-primary)] hover:bg-[var(--bg-hover)] border border-[var(--border-subtle)]",
  ghost:
    "bg-transparent text-[var(--text-secondary)] hover:bg-[var(--bg-hover)] border border-transparent",
  outline:
    "bg-transparent text-[var(--text-primary)] hover:bg-[var(--bg-hover)] border border-[var(--border-strong)]",
  danger:
    "bg-[var(--danger)] text-white hover:opacity-90 border border-transparent",
};

const SIZE_CLASS: Record<ButtonSize, string> = {
  sm: "h-[var(--button-height-sm)] px-2.5 text-body-compact gap-1.5",
  md: "h-[var(--button-height-md)] px-3.5 text-body-comfortable gap-2",
  lg: "h-[var(--button-height-lg)] px-5 text-body-comfortable gap-2",
};

export function Button({
  variant = "secondary",
  size = "md",
  loading = false,
  iconLeft,
  iconRight,
  block = false,
  className = "",
  children,
  disabled,
  type = "button",
  ...rest
}: ButtonProps) {
  return (
    <button
      type={type}
      disabled={disabled === true || loading}
      aria-busy={loading || undefined}
      className={[
        "inline-flex shrink-0 items-center justify-center rounded-[var(--radius-control)] font-medium",
        "transition-[background-color,opacity,transform] duration-[var(--duration-fast)]",
        "active:scale-[0.97] disabled:pointer-events-none disabled:opacity-50",
        VARIANT_CLASS[variant],
        SIZE_CLASS[size],
        block ? "w-full" : "",
        className,
      ]
        .filter(Boolean)
        .join(" ")}
      {...rest}
    >
      {loading ? <Spinner /> : iconLeft}
      {children}
      {loading ? null : iconRight}
    </button>
  );
}

/** Vong xoay nho dung trong nut. Day la phu thu khong phai loading du nhat. */
function Spinner() {
  return (
    <span
      aria-hidden="true"
      className="size-3.5 shrink-0 animate-spin rounded-full border-2 border-current border-t-transparent"
    />
  );
}
