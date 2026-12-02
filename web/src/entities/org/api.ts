/**
 * Kieu du lieu va ham goi API cho Cay To chuc Studio (docs/07 §7.2).
 *
 * Nguon su that: `services/iam/internal/transport/httpapi/org_nodes.go` va
 * `users.go`. Backend da lo pham vi theo quyen, nen frontend khong tu loc.
 */
import { useQuery } from "@tanstack/react-query";
import { apiFetch } from "@/shared/api/client";

/** Mot nut to chuc kem thong tin nhan su. */
export interface OrgNode {
  id: number;
  tree_id: number;
  org_path: string;
  node_name: string;
  department_function: string;
  headcount: number;
  manager_user_id?: string;
  manager_full_name?: string;
  manager_employee_code?: string;
}

/** Mot ho so nhan su trong pham vi nguoi goi. */
export interface StaffUser {
  id: string;
  email: string;
  full_name: string;
  employee_code?: string;
  tree_id: number;
  org_node_id: number;
  org_path: string;
  level: number;
  level_code: string;
  department_function: string;
  status: string;
}

export const ORG_NODES_QUERY_KEY = ["iam", "org-nodes"] as const;
export const USERS_QUERY_KEY = ["iam", "users"] as const;

/**
 * Tai cay to chuc trong pham vi nguoi goi.
 *
 * Backend tra 403 cho nhan vien cap 6, nen trang phai kiem tra `manifest`
 * truoc khi bat query (khong dung `enabled` o day vi pham vi con phu thuoc
 * token).
 */
export function useOrgNodes() {
  return useQuery({
    queryKey: ORG_NODES_QUERY_KEY,
    queryFn: () =>
      apiFetch<{ data: OrgNode[] }>("/org-nodes").then((r) => r.data),
    staleTime: 60_000,
  });
}

/** Tai danh sach nhan su trong pham vi nguoi goi. */
export function useUsers(status?: string) {
  return useQuery({
    queryKey: [...USERS_QUERY_KEY, status ?? "all"],
    queryFn: () =>
      apiFetch<{ data: StaffUser[] }>(
        status ? `/users?status=${encodeURIComponent(status)}` : "/users",
      ).then((r) => r.data),
    staleTime: 60_000,
  });
}

/**
 * Mau theo chuc nang.
 *
 * Khop voi quy uoc mau trong `docs/07` §7.2: Sales xanh, Marketing tim,
 * HR xanh ngoc, Vận hành cam, Hành chinh xam.
 */
export const FUNCTION_COLOR: Record<string, string> = {
  SALES: "#10b981",
  MARKETING: "#a855f7",
  HR: "#06b6d4",
  OPERATIONS: "#f59e0b",
  EXECUTIVE: "#6366f1",
  ADMIN: "#64748b",
};

/** Mau theo chuc nang, có gia tri mac dinh khi chuc nang la chua biet. */
export function functionColor(department: string): string {
  return FUNCTION_COLOR[department] ?? "#64748b";
}

/** Ten hien thi tieng Viet co dau cua chuc nang. */
export const FUNCTION_LABEL: Record<string, string> = {
  SALES: "Kinh doanh",
  MARKETING: "Marketing",
  HR: "Nhân sự",
  OPERATIONS: "Vận hành",
  EXECUTIVE: "Điều hành",
  ADMIN: "Hành chính",
};

/** Ten hien thi tieng Viet co dau cua chuc nang. */
export function functionLabel(department: string): string {
  return FUNCTION_LABEL[department] ?? department;
}
