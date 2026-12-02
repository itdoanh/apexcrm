/**
 * EmptyState — trang thai rong co dinh huong.
 *
 * Khung thiet ke UI/UX Phan 5.2: "khong duoc chi hien dong chu 'Khong co du
 * lieu'". Phai co 3 thanh phan:
 *   1. Hinh minh hoa tinh te dong bo mau Theme.
 *   2. Mot dong giai thich thanhien.
 *   3. Mot nut hanh dong truc tiep.
 *
 * `icon` la hinh minh hoa. Mac dinh la hinh tron trong — nhung noi dung
 * "chua co du lieu" thi do hoa khong giup ich, chi lam rong.
 */

import type { ReactNode } from "react";
import { Button } from "./Button";

export interface EmptyStateProps {
  /** Tieu de ngan gon, vd "Chua co du lieu nao". */
  title: string;
  /** Giai thich thanhien va huong danh. */
  description?: string;
  /** Hinh minh hoa. Khong bat buoc. */
  icon?: ReactNode;
  /** Chu cua nut hanh dong. Khong bat buoc — trang thai rong "khong co ket qua"
   *  theo khung thiet ke van PHAI co nut xoa bo loc. */
  actionLabel?: string;
  onAction?: () => void;
  /** noi dung nut phu. */
  secondaryAction?: ReactNode;
  className?: string;
}

export function EmptyState({
  title,
  description,
  icon,
  actionLabel,
  onAction,
  secondaryAction,
  className = "",
}: EmptyStateProps) {
  return (
    <div
      className={`flex flex-col items-center justify-center px-6 py-12 text-center ${className}`}
    >
      {icon !== undefined ? (
        <div
          aria-hidden="true"
          className="mb-4 flex size-12 items-center justify-center rounded-full bg-[var(--accent-soft)] text-[var(--accent-text)]"
        >
          {icon}
        </div>
      ) : null}

      <p className="text-section text-[var(--text-primary)]">{title}</p>

      {description !== undefined ? (
        <p className="text-body-comfortable mt-1 max-w-sm text-[var(--text-muted)]">
          {description}
        </p>
      ) : null}

      {actionLabel !== undefined && onAction !== undefined ? (
        <Button variant="primary" size="md" onClick={onAction} className="mt-4">
          {actionLabel}
        </Button>
      ) : null}

      {secondaryAction !== undefined ? (
        <div className="mt-3">{secondaryAction}</div>
      ) : null}
    </div>
  );
}

/**
 * EmptyState cho ket qua tim kiem khong ra — theo khung thiet ke, ban phai
 * cho phep xoa bo loc ngay.
 */
export function NoResultsState({
  query,
  onClearFilters,
}: {
  query: string;
  onClearFilters: () => void;
}) {
  return (
    <EmptyState
      title="Khong tim thay ket qua"
      description={`Khong co ket qua nao khop voi "${query}". Thu xoa bo loc hoac doi tu khoa.`}
      actionLabel="Xoa bo loc"
      onAction={onClearFilters}
    />
  );
}
