/**
 * Kieu du lieu va ham goi API cho danh sach khach hang (docs/07 §7.4).
 *
 * Nguon su that: `services/leads/internal/transport/httpapi/directory.go`.
 * Danh sách chi tra SĐT da che (`phone_masked`), khong bao gio tra SĐT tho.
 */
import { useQuery } from "@tanstack/react-query";
import { apiFetch } from "@/shared/api/client";

export interface Customer {
  id: string;
  customer_code: string;
  full_name: string;
  phone_masked: string;
  mxv_account_code?: string;
  cqg_account_code?: string;
  primary_sales_user_id?: string;
  marketing_owner_id?: string;
  total_course_revenue: string;
  total_margin_deposited: string;
  total_lots_traded: string;
  customer_tier?: string;
  converted_at: string;
}

export interface CustomerPage {
  items: Customer[];
  next_cursor: string;
}

export const CUSTOMERS_QUERY_KEY = ["leads", "customers"] as const;

/** Tai mot trang danh sach khach hang trong pham vi nguoi goi. */
export function useCustomers(limit = 50, cursor?: string) {
  const query = new URLSearchParams({ limit: String(limit) });
  if (cursor) {
    query.set("cursor", cursor);
  }
  return useQuery({
    queryKey: [...CUSTOMERS_QUERY_KEY, limit, cursor ?? ""],
    queryFn: () =>
      apiFetch<CustomerPage>(`/customers?${query.toString()}`).then((r) => r.items),
    staleTime: 30_000,
  });
}

/**
 * Dinh dang tien VND cho so lieu tai chinh.
 *
 * So tien trong DB la chuoi decimal. Frontend chi hien thi, khong tinh toan
 * lai de tranh lech so voi so cai cua backend.
 */
export function formatVND(raw: string | number | undefined | null): string {
  if (raw === undefined || raw === null || raw === "") {
    return "0";
  }
  const value = typeof raw === "number" ? raw : Number(raw);
  if (!Number.isFinite(value)) {
    return "0";
  }
  return value.toLocaleString("vi-VN", { maximumFractionDigits: 2 });
}
