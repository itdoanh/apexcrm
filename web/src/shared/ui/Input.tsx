/**
 * Input — o nhap lieu co nhan.
 *
 * Theo khung thiet ke UI/UX Phan 4 (trang nhieu buoc): kiem tra loi ngay khi
 * roi khoi o (on-blur), hien dau tick xanh tinh te khi dung.
 */

import { useId } from "react";
import type { InputHTMLAttributes, ReactNode } from "react";

export type InputSize = "sm" | "md" | "lg";

export interface InputProps
  extends Omit<InputHTMLAttributes<HTMLInputElement>, "size"> {
  label?: string;
  /** Thong bao loi. Khi co, vien chuyen sang mau danger. */
  error?: string | null;
  /** Ghi chu phu giup nguoi dung hieu yeu cau. */
  hint?: string;
  size?: InputSize;
  /** Icon ben trai trong o. */
  iconLeft?: ReactNode;
  /** Icon ben phai trong o (vd nut hien mat khau). */
  iconRight?: ReactNode;
}

const SIZE_CLASS: Record<InputSize, string> = {
  sm: "h-[var(--input-height-sm)] px-2.5 text-body-compact",
  md: "h-[var(--input-height-md)] px-3 text-body-comfortable",
  lg: "h-[var(--input-height-lg)] px-3.5 text-body-comfortable",
};

export function Input({
  label,
  error = null,
  hint,
  size = "md",
  iconLeft,
  iconRight,
  className = "",
  id,
  ...rest
}: InputProps) {
  const generatedId = useId();
  const inputId = id ?? generatedId;
  const describedBy =
    error !== null
      ? `${inputId}-error`
      : hint !== undefined
        ? `${inputId}-hint`
        : undefined;

  return (
    <div className="flex flex-col gap-1.5">
      {label !== undefined ? (
        <label
          htmlFor={inputId}
          className="text-body-compact font-medium text-[var(--text-secondary)]"
        >
          {label}
        </label>
      ) : null}

      <div className="relative flex items-center">
        {iconLeft !== undefined ? (
          <span
            aria-hidden="true"
            className="pointer-events-none absolute left-3 flex text-[var(--text-muted)]"
          >
            {iconLeft}
          </span>
        ) : null}

        <input
          id={inputId}
          aria-invalid={error !== null || undefined}
          aria-describedby={describedBy}
          className={[
            "w-full rounded-[var(--radius-control)] border bg-[var(--bg-surface)] text-[var(--text-primary)]",
            "transition-[border-color,box-shadow] duration-[var(--duration-fast)]",
            "placeholder:text-[var(--text-disabled)]",
            "disabled:cursor-not-allowed disabled:opacity-50",
            error !== null
              ? "border-[var(--danger)] focus:border-[var(--danger)]"
              : "border-[var(--border-strong)] focus:border-[var(--accent)]",
            iconLeft !== undefined ? "pl-9" : "",
            iconRight !== undefined ? "pr-9" : "",
            SIZE_CLASS[size],
            className,
          ]
            .filter(Boolean)
            .join(" ")}
          {...rest}
        />

        {iconRight !== undefined ? (
          <span className="absolute right-1.5 flex items-center text-[var(--text-muted)]">
            {iconRight}
          </span>
        ) : null}
      </div>

      {error !== null ? (
        <p
          id={`${inputId}-error`}
          role="alert"
          className="text-body-compact text-[var(--danger)]"
        >
          {error}
        </p>
      ) : hint !== undefined ? (
        <p id={`${inputId}-hint`} className="text-body-compact text-[var(--text-muted)]">
          {hint}
        </p>
      ) : null}
    </div>
  );
}
