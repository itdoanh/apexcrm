/**
 * Skeleton — khung xuong giao dien thay cho vong xoay tai.
 *
 * Khung thiet ke UI/UX Phan 5.1: "khong bao gio dung vong xoay tai, phai
 * hien skeleton co hinh dang giong he bo cuc se hien". Cac skeleton o day
 * DUNG dung cau truc cua bang/cai dat de nguoi dung thay khung hinh se
 * chay ngay.
 */

import type { ReactNode } from "react";

/** Mot duong gach tron dung trong skeleton. */
export function SkeletonLine({
  width = "100%",
  height = "0.75rem",
  className = "",
}: {
  width?: string;
  height?: string;
  className?: string;
}) {
  return (
    <span
      aria-hidden="true"
      className={`skeleton-line block ${className}`}
      style={{ width, height }}
    />
  );
}

/** Mot khoi dat, dung cho the, o input. */
export function SkeletonBlock({
  width = "100%",
  height = "1rem",
  className = "",
}: {
  width?: string;
  height?: string;
  className?: string;
}) {
  return (
    <span
      aria-hidden="true"
      className={`skeleton block ${className}`}
      style={{ width, height }}
    />
  );
}

/**
 * Skeleton bang du lieu.
 *
 * `rows` la so dong se xuat hien. Tieu de giong he bang that.
 */
export function SkeletonTable({
  rows = 8,
  columns = 5,
}: {
  rows?: number;
  columns?: number;
}) {
  return (
    <div aria-hidden="true" className="flex flex-col">
      <div className="border-hairline bg-subtle flex border-b px-3 py-2">
        {Array.from({ length: columns }, (_, i) => (
          <SkeletonLine
            key={i}
            width={i === 0 ? "30%" : "18%"}
            height="0.625rem"
            className="mr-4"
          />
        ))}
      </div>
      {Array.from({ length: rows }, (_, r) => (
        <div
          key={r}
          className="border-hairline flex items-center border-b px-3"
          style={{ height: "var(--table-row-height)" }}
        >
          {Array.from({ length: columns }, (_, c) => (
            <SkeletonLine
              key={c}
              width={c === 0 ? "30%" : "18%"}
              height="0.75rem"
              className="mr-4"
            />
          ))}
        </div>
      ))}
    </div>
  );
}

/**
 * Skeleton the KPI (Bento).
 *
 * Khoang trong giong he the that: so lon + nhan + duong sparkline.
 */
export function SkeletonStat() {
  return (
    <div
      aria-hidden="true"
      className="flex flex-col gap-3 rounded-[var(--radius-card)] border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-4"
    >
      <SkeletonLine width="45%" height="0.6875rem" />
      <SkeletonLine width="35%" height="1.75rem" />
      <SkeletonLine width="100%" height="2rem" />
    </div>
  );
}

/** Wrapper bao quanh skeleton, co thong bao cho nguoi dung. */
export function SkeletonRegion({
  label = "Đang tải dữ liệu",
  children,
}: {
  label?: string;
  children: ReactNode;
}) {
  return (
    <div role="status" aria-live="polite" aria-busy="true">
      <span className="sr-only">{label}</span>
      {children}
    </div>
  );
}
