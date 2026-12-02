/**
 * Kieu du lieu va ham goi API cho trang Quan ly Tai khoan.
 *
 * Nguon su that: `services/iam/internal/transport/httpapi/users.go` va
 * `handler.go` (endpoint lien quan toi link moi).
 *
 * Yeu cau nguoi dung: "Thieu trang quan ly tai khoan (phai lam chi tiet),
 * (Phai co phan chia se link dang ky cua tai khoan do)".
 */
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { apiFetch } from "@/shared/api/client";

/** Trang thai vong doi cua mot ho so nhan su. */
export type AccountStatus =
  | "NEW"
  | "PENDING_DEPT_APPROVAL"
  | "PENDING_HR_APPROVAL"
  | "ACTIVE"
  | "INACTIVE"
  | "TERMINATED";

/** Mot ho so nhan su trong pham vi nguoi goi. */
export interface AccountUser {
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

/** Ket qua tao link moi. */
export interface InviteLink {
  /** Token cua link moi. Token chi duoc tra ve mot lan. */
  token: string;
  node_id: number;
  department_function: string;
  level: number;
  max_uses?: number | null;
  expires_at: string;
}

export const ACCOUNTS_QUERY_KEY = ["iam", "accounts"] as const;
export const INVITES_QUERY_KEY = ["iam", "invites"] as const;

/**
 * Tai danh sach tai khoan trong pham vi nguoi goi.
 *
 * Backend da lo pham vi theo quyen, nen frontend khong tu loc theo cap bac.
 */
export function useAccounts(status?: string) {
  return useQuery({
    queryKey: [...ACCOUNTS_QUERY_KEY, status ?? "all"],
    queryFn: () =>
      apiFetch<{ data: AccountUser[] }>(
        status ? `/users?status=${encodeURIComponent(status)}` : "/users",
      ).then((r) => r.data),
    staleTime: 30_000,
  });
}

/**
 * Tao link moi de chia se cho nguoi moi.
 *
 * Token duoc tra ve mot lan, nen frontend phai luu ngay va hien thi cho
 * nguoi quan ly copy.
 */
export function useCreateInvite() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input: {
      node_id: number;
      department_function: string;
      level: number;
      ttl_hours?: number;
      max_uses?: number | null;
    }) =>
      apiFetch<InviteLink>("/invitations", {
        method: "POST",
        body: JSON.stringify(input),
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: INVITES_QUERY_KEY });
    },
  });
}

/** Duyet buoc 1: xac nhan nguoi moi thuoc ve don vi cua nguoi duyet. */
export function useApproveStep1() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input: {
      id: string;
      level: number;
      activate_directly?: boolean;
    }) =>
      apiFetch<AccountUser>(`/users/${input.id}/approve-step1`, {
        method: "POST",
        body: JSON.stringify({
          level: input.level,
          activate_directly: input.activate_directly ?? false,
        }),
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ACCOUNTS_QUERY_KEY });
    },
  });
}

/** Kich hoat ho so: cap ma nhan vien va dua tai khoan sang ACTIVE. */
export function useActivateAccount() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input: { id: string }) =>
      apiFetch<AccountUser>(`/users/${input.id}/activate`, {
        method: "POST",
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ACCOUNTS_QUERY_KEY });
    },
  });
}

/** Vo hieu hoa ho so: thu hoi ngay moi phien dang dang. */
export function useDeactivateAccount() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input: { id: string }) =>
      apiFetch<AccountUser>(`/users/${input.id}/deactivate`, {
        method: "POST",
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ACCOUNTS_QUERY_KEY });
    },
  });
}

/** Tai tuyeng dung: tra tai khoan ve ACTIVE, giu nguyen ma nhan vien. */
export function useReactivateAccount() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input: {
      id: string;
      level: number;
      department_function: string;
      node_id?: number;
    }) =>
      apiFetch<AccountUser>(`/users/${input.id}/reactivate`, {
        method: "POST",
        body: JSON.stringify({
          level: input.level,
          department_function: input.department_function,
          node_id: input.node_id ?? 0,
        }),
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ACCOUNTS_QUERY_KEY });
    },
  });
}

/** Chuyen nhan su sang don vi khac trong cung cay. */
export function useTransferAccount() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input: {
      id: string;
      node_id: number;
      department_function: string;
      level: number;
    }) =>
      apiFetch<AccountUser>(`/users/${input.id}/transfer`, {
        method: "POST",
        body: JSON.stringify({
          node_id: input.node_id,
          department_function: input.department_function,
          level: input.level,
        }),
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ACCOUNTS_QUERY_KEY });
    },
  });
}

/**
 * Duong dan dang ky qua link moi.
 *
 * Backend chi tra token, nhan su ghep thanh duong dan day du de chia se.
 * Token la secret: chi gui cho nguoi duoc moi, khong ghi ra log.
 *
 * Duong dan phai co **tien to cong** (`/crm` hoac `/admin`) vi hai cong la
 * hai bundle rieng — trinh duyet mo `/signup` se khong tim thay trang.
 *
 * Mac dinh la cong CRM: link moi duoc gui cho nhan su (khong phai quan tri
 * he thong), va nhan su sau khi duyet vao cong CRM.
 */
export function registrationPath(token: string, portal: "crm" | "admin" = "crm"): string {
  return `/${portal}/signup?invite=${encodeURIComponent(token)}`;
}

/** Ten hien thi cua trang thai ho so. */
export const ACCOUNT_STATUS_LABEL: Record<string, string> = {
  NEW: "Mới",
  PENDING_DEPT_APPROVAL: "Chờ duyệt bước 1",
  PENDING_HR_APPROVAL: "Chờ duyệt bước 2",
  ACTIVE: "Đang hoạt động",
  INACTIVE: "Đã vô hiệu hóa",
  TERMINATED: "Đã nghỉ việc",
};

/** Ten hien thi cua trang thai ho so, fallback sang ma goc. */
export function accountStatusLabel(status: string): string {
  return ACCOUNT_STATUS_LABEL[status] ?? status;
}

/**
 * Mau sac cua trang thai ho so.
 *
 * Dung token mau cua bang mau nen khong hard-code gia tri mau hex.
 */
export function accountStatusTone(
  status: string,
): "success" | "warning" | "danger" | "neutral" | "info" {
  switch (status) {
    case "ACTIVE":
      return "success";
    case "PENDING_DEPT_APPROVAL":
    case "PENDING_HR_APPROVAL":
      return "warning";
    case "NEW":
      return "info";
    case "INACTIVE":
    case "TERMINATED":
      return "danger";
    default:
      return "neutral";
  }
}
