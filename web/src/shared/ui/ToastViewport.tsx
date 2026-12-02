/**
 * ToastViewport — noi dung hien thong bao xep chong.
 *
 * Nam o goc duoi ben phai (khung thiet ke UI/UX §3.3). Khi chi co 1 thong
 * bao, hien binh thuong. Khi co nhieu, chung xep chong; hover vao mot thong
 * bao thi cac thong bao khac lui theo (xoe ra thanh danh sach).
 *
 * Mount mot lan o `app` — dung `ToastViewport` trong AppShell va AdminShell.
 */

import { useToastStore } from "./toast-store";
import type { ToastTone } from "./toast-store";

const TONE_CLASS: Record<ToastTone, string> = {
  info: "border-[var(--info-border)] bg-[var(--info-soft)] text-[var(--info)]",
  success:
    "border-[var(--success-border)] bg-[var(--success-soft)] text-[var(--success)]",
  warning:
    "border-[var(--warning-border)] bg-[var(--warning-soft)] text-[var(--warning)]",
  danger:
    "border-[var(--danger-border)] bg-[var(--danger-soft)] text-[var(--danger)]",
};

const ICON: Record<ToastTone, string> = {
  info: "M12 8v.01M11 12h1v4h1",
  success: "M7 12.5l3 3 7-7",
  warning: "M12 9v4m0 3h.01M10.3 3.9L2.4 17.5A2 2 0 004.1 20.5h15.8a2 2 0 001.7-3L13.7 3.9a2 2 0 00-3.4 0z",
  danger: "M12 8v5m0 3h.01M12 3a9 9 0 100 18 9 9 0 000-18z",
};

export function ToastViewport() {
  const toasts = useToastStore((s) => s.toasts);
  const dismiss = useToastStore((s) => s.dismiss);

  return (
    <div
      aria-live="polite"
      aria-atomic="false"
      className="pointer-events-none fixed right-4 bottom-4 z-[60] flex w-[min(24rem,calc(100vw-2rem))] flex-col-reverse gap-2"
    >
      {toasts.map((item) => (
        <div
          key={item.id}
          role="status"
          className="animate-slide-right pointer-events-auto flex items-start gap-2.5 rounded-[var(--radius-card)] border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-3 shadow-[var(--elevation-3)]"
        >
          <span
            aria-hidden="true"
            className={`mt-0.5 flex size-5 shrink-0 items-center justify-center rounded-full border ${TONE_CLASS[item.tone]}`}
          >
            <svg
              width="12"
              height="12"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              strokeWidth="2.5"
              strokeLinecap="round"
              strokeLinejoin="round"
            >
              <path d={ICON[item.tone]} />
            </svg>
          </span>

          <div className="min-w-0 flex-1">
            <p className="text-body-comfortable font-medium text-[var(--text-primary)]">
              {item.title}
            </p>
            {item.description !== undefined ? (
              <p className="text-body-compact mt-0.5 text-[var(--text-muted)]">
                {item.description}
              </p>
            ) : null}
            {item.action !== undefined ? (
              <button
                type="button"
                onClick={() => {
                  item.action?.onClick();
                  dismiss(item.id);
                }}
                className="text-body-compact mt-1.5 font-medium text-[var(--accent-text)] underline underline-offset-2"
              >
                {item.action.label}
              </button>
            ) : null}
          </div>

          <button
            type="button"
            onClick={() => dismiss(item.id)}
            aria-label="Dong thong bao"
            className="-mt-0.5 -mr-0.5 shrink-0 rounded-[var(--radius-control)] p-1 text-[var(--text-muted)] transition-colors hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
          >
            <svg width="12" height="12" viewBox="0 0 16 16" fill="none" aria-hidden="true">
              <path
                d="M3 3l10 10M13 3L3 13"
                stroke="currentColor"
                strokeWidth="1.5"
                strokeLinecap="round"
              />
            </svg>
          </button>
        </div>
      ))}
    </div>
  );
}
