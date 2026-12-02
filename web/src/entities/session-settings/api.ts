/**
 * API cho cấu hình thời gian lưu trữ đăng nhập.
 *
 * Nguồn sự thật: `services/iam/internal/transport/httpapi/password.go`.
 *
 * Yêu cầu người dùng: "sửa ở admin có phần cài cho tất cả các tài khoản
 * nhân viên (bao gồm giám đốc và ở phần riêng là admin) lưu trạng thái đăng
 * nhập trong bao nhiêu ngày (Tối đa 360 ngày)".
 *
 * Vì vậy có hai hạn độc lập:
 *   - `staff_session_days`: hạn cho mọi tài khoản nhân sự (kể cả giám đốc).
 *   - `admin_session_days`: hạn riêng cho tài khoản System Admin.
 */
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { apiFetch } from "@/shared/api/client";

/** Cấu hình thời gian lưu trữ đăng nhập của toàn hệ thống. */
export interface SessionSettings {
  /** Số ngày lưu trữ đăng nhập cho tài khoản nhân sự (kể cả giám đốc). */
  staff_session_days: number;
  /** Số ngày lưu trữ đăng nhập cho tài khoản quản trị hệ thống. */
  admin_session_days: number;
  /** Khoảng hợp lệ nhỏ nhất. */
  min_session_days: number;
  /** Khoảng hợp lệ lớn nhất (360 ngày). */
  max_session_days: number;
  updated_at?: string;
}

export const SESSION_SETTINGS_QUERY_KEY = ["iam", "session-settings"] as const;

/**
 * Đọc cấu hình thời gian lưu trữ đăng nhập.
 *
 * Route đọc là công khai ở tầng IAM, nhưng frontend vẫn dùng token đang có
 * để đồng nhất với phần còn lại của client.
 */
export function useSessionSettings() {
  return useQuery({
    queryKey: SESSION_SETTINGS_QUERY_KEY,
    queryFn: () => apiFetch<SessionSettings>("/session-settings"),
    staleTime: 60_000,
  });
}

/**
 * Lưu cấu hình thời gian lưu trữ đăng nhập.
 *
 * Cấp quản lý trong cây (CEO/HR) chỉ đổi được hạn của tài khoản nhân sự.
 * Hạn của tài khoản quản trị do System Admin đổi riêng.
 */
export function useSaveSessionSettings() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input: {
      staff_session_days: number;
      admin_session_days: number;
    }) =>
      apiFetch<SessionSettings>("/session-settings", {
        method: "PUT",
        body: JSON.stringify(input),
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({
        queryKey: SESSION_SETTINGS_QUERY_KEY,
      });
    },
  });
}
