/**
 * Sheet — hop thoai truot tu duoi len tren Mobile.
 *
 * Khung thiet ke UI/UX §2.3: "Loai bo Pop-up giua man hinh, thay bang Bottom
 * Sheet" — moi hop thoai xac nhan, bo loc, menu phu tren Mobile deu truot
 * tu duoi len, co thanh gach ngang nho o dinh (Drag Handle) de vuot xuong
 * dong.
 *
 * tren Desktop, Sheet bien thanh Dialog canh giua (khong phai bottom sheet).
 */

import { useEffect, useRef } from "react";
import type { ReactNode } from "react";
import { createPortal } from "react-dom";

export interface SheetProps {
  open: boolean;
  onClose: () => void;
  title: string;
  /** Mo ta ngan phia duoi tieu de. */
  description?: string;
  children: ReactNode;
  /** Noi dung chan cua sheet (nut hanh dong). */
  footer?: ReactNode;
  /** Do rong tren Desktop (mac dinh 480px). */
  width?: number;
}

export function Sheet({
  open,
  onClose,
  title,
  description,
  children,
  footer,
  width = 480,
}: SheetProps) {
  const panelRef = useRef<HTMLDivElement | null>(null);

  // Escape dong sheet. Trap focus khi mo.
  useEffect(() => {
    if (!open) {
      return;
    }
    const onKeyDown = (event: KeyboardEvent): void => {
      if (event.key === "Escape") {
        event.stopPropagation();
        onClose();
        return;
      }
      if (event.key !== "Tab") {
        return;
      }
      // Trap focus: khong cho tab ra ngoai panel.
      const panel = panelRef.current;
      if (panel === null) {
        return;
      }
      const focusables = panel.querySelectorAll<HTMLElement>(
        'button:not([disabled]), [href], input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])',
      );
      const first = focusables[0];
      const last = focusables[focusables.length - 1];
      if (first === undefined || last === undefined) {
        return;
      }
      if (event.shiftKey && document.activeElement === first) {
        event.preventDefault();
        last.focus();
      } else if (!event.shiftKey && document.activeElement === last) {
        event.preventDefault();
        first.focus();
      }
    };
    document.addEventListener("keydown", onKeyDown);
    return () => {
      document.removeEventListener("keydown", onKeyDown);
    };
  }, [open, onClose]);

  // Khoa cuon trang nen khi sheet mo.
  useEffect(() => {
    if (!open) {
      return;
    }
    const previous = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    return () => {
      document.body.style.overflow = previous;
    };
  }, [open]);

  if (!open) {
    return null;
  }

  return createPortal(
    <div className="fixed inset-0 z-50 flex items-end justify-center sm:items-center">
      <div
        aria-hidden="true"
        onClick={onClose}
        className="scrim animate-fade-in absolute inset-0"
      />

      <div
        ref={panelRef}
        role="dialog"
        aria-modal="true"
        aria-label={title}
        className="animate-sheet-up sm:animate-scale-in relative flex max-h-[88vh] w-full flex-col overflow-hidden border-t border-[var(--border-subtle)] bg-[var(--bg-surface)] sm:max-h-[85vh] sm:rounded-[var(--radius-panel)] sm:border"
        style={{ maxWidth: `${width}px` }}
      >
        {/* Drag Handle — chi hien tren Mobile. */}
        <div aria-hidden="true" className="flex justify-center pt-2.5 sm:hidden">
          <span className="h-1 w-9 rounded-full bg-[var(--border-strong)]" />
        </div>

        <header className="flex items-start justify-between gap-3 px-4 pt-3 pb-2 sm:px-5 sm:pt-4">
          <div className="min-w-0">
            <h2 className="text-section text-[var(--text-primary)]">{title}</h2>
            {description !== undefined ? (
              <p className="text-body-compact mt-0.5 text-[var(--text-muted)]">
                {description}
              </p>
            ) : null}
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label="Dong"
            className="-mr-1 shrink-0 rounded-[var(--radius-control)] p-1.5 text-[var(--text-muted)] transition-colors hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
          >
            <svg
              width="16"
              height="16"
              viewBox="0 0 16 16"
              fill="none"
              aria-hidden="true"
            >
              <path
                d="M3 3l10 10M13 3L3 13"
                stroke="currentColor"
                strokeWidth="1.5"
                strokeLinecap="round"
              />
            </svg>
          </button>
        </header>

        <div className="scrollbar-slim min-h-0 flex-1 overflow-y-auto px-4 py-2 sm:px-5">
          {children}
        </div>

        {footer !== undefined ? (
          <footer className="flex items-center justify-end gap-2 border-t border-[var(--border-subtle)] px-4 py-3 sm:px-5">
            {footer}
          </footer>
        ) : null}
      </div>
    </div>,
    document.body,
  );
}
