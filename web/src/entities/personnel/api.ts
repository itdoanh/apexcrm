/**
 * API quản lý hồ sơ nhân sự.
 *
 * Nguồn sự thật: `services/iam/internal/transport/httpapi/password.go`
 * (`/api/v1/personnel`, `/api/v1/users/{id}`, `/api/v1/users/{id}/profile`,
 * `/api/v1/users/{id}/password`).
 *
 * Yêu cầu người dùng: "Admin có thể xem mọi thông tin về mọi nhân sự và có
 * thể đổi thông tin, mật khẩu của mọi tài khoản nhân sự".
 *
 * Backend đã lọc phạm vi theo nhánh quản lý, nên frontend không tự lọc.
 */
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { apiFetch } from "@/shared/api/client";

/** Hồ sơ đầy đủ của một tài khoản nhân sự. */
export interface PersonnelDetail {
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
  activated_at?: string;
  deactivated_at?: string;
  reactivated_at?: string;
  /** Tài khoản đã có mật khẩu hay chưa. */
  has_password: boolean;
  password_set_at?: string;
  /** Hồ sơ đã gắn Google ID hay chưa. */
  google_bound: boolean;
}

export const PERSONNEL_QUERY_KEY = ["iam", "personnel"] as const;

/**
 * Danh sách nhân sự trong phạm vi quản lý, kèm cờ "đã đặt mật khẩu".
 */
export function usePersonnelList(status?: string) {
  return useQuery({
    queryKey: [...PERSONNEL_QUERY_KEY, status ?? "all"],
    queryFn: () =>
      apiFetch<{ personnel: PersonnelDetail[] }>(
        status ? `/personnel?status=${encodeURIComponent(status)}` : "/personnel",
      ).then((r) => r.personnel),
    staleTime: 30_000,
  });
}

/** Đọc hồ sơ chi tiết của một tài khoản nhân sự. */
export function usePersonnelDetail(id: string | null) {
  return useQuery({
    queryKey: [...PERSONNEL_QUERY_KEY, "detail", id],
    queryFn: () => apiFetch<PersonnelDetail>(`/users/${id}`),
    enabled: id !== null,
    staleTime: 30_000,
  });
}

/**
 * Cập nhật thông tin hồ sơ nhân sự.
 *
 * Trường để trống nghĩa là giữ nguyên.
 */
export function useUpdatePersonnelProfile() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input: {
      id: string;
      full_name?: string;
      level?: number;
      level_code?: string;
      department_function?: string;
      org_node_id?: number;
    }) =>
      apiFetch<PersonnelDetail>(`/users/${input.id}/profile`, {
        method: "PUT",
        body: JSON.stringify({
          full_name: input.full_name ?? "",
          level: input.level ?? 0,
          level_code: input.level_code ?? "",
          department_function: input.department_function ?? "",
          org_node_id: input.org_node_id ?? 0,
        }),
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: PERSONNEL_QUERY_KEY });
    },
  });
}

/**
 * Đặt lại mật khẩu cho một tài khoản nhân sự.
 *
 * Mọi phiên đang mở của tài khoản đó bị thu hồi ngay (backend tăng số thứ tự
 * phiên).
 */
export function useResetPersonnelPassword() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input: { id: string; new_password: string }) =>
      apiFetch<{ success: boolean }>(`/users/${input.id}/password`, {
        method: "PUT",
        body: JSON.stringify({ new_password: input.new_password }),
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: PERSONNEL_QUERY_KEY });
    },
  });
}
