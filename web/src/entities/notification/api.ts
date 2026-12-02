/**
 * Kieu du lieu va ham goi API cho Trung tam Thong bao (docs/07 §7.8).
 *
 * Nguon su that: `services/notify/internal/transport/httpapi/notification.go`.
 */
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { apiFetch } from "@/shared/api/client";

export interface Notification {
  id: string;
  category: string;
  event_code: string;
  priority: string;
  title: string;
  summary: string;
  payload: Record<string, unknown>;
  is_read: boolean;
  read_at?: string;
  is_pinned: boolean;
  created_at: string;
}

export interface NotificationPage {
  items: Notification[];
  next_cursor: string;
}

export interface Broadcast {
  id: string;
  category: string;
  target_scope: string;
  target_org_path?: string;
  target_department_function?: string;
  title: string;
  body_markdown: string;
  attachments: Record<string, unknown>;
  priority: string;
  starts_at: string;
  expires_at?: string;
  created_by_admin_id: string;
  created_at: string;
  is_read: boolean;
}

export interface UnreadCounts {
  total: number;
  [category: string]: number | NotificationGroup[] | undefined;
}

/**
 * Nhóm danh mục thông báo.
 *
 * Backend là nguồn sự thật: `GET /notifications/unread-count` trả kèm `groups`
 * với mã danh mục chuẩn của từng nhóm. Giao diện không tự đoán danh mục, vì
 * nhóm `system` và `hr_sla` mỗi nhóm gộp 2 mã danh mục chuẩn.
 */
export interface NotificationGroup {
  key: string;
  label: string;
  count: number;
  categories: string[];
}

export interface UnreadCountsResponse extends UnreadCounts {
  groups?: NotificationGroup[];
}

export const NOTIFICATION_QUERY_KEY = ["notify", "notifications"] as const;
export const BROADCAST_QUERY_KEY = ["notify", "broadcasts"] as const;

/** Tai mot trang thong bao theo loc. */
export function useNotifications(options: {
  limit?: number;
  cursor?: string;
  category?: string;
  unread?: boolean;
  search?: string;
}) {
  const query = new URLSearchParams();
  if (options.limit) query.set("limit", String(options.limit));
  if (options.cursor) query.set("cursor", options.cursor);
  if (options.category) query.set("category", options.category);
  if (options.unread) query.set("unread", "true");
  if (options.search) query.set("search", options.search);

  const key = query.toString();
  return useQuery({
    queryKey: [...NOTIFICATION_QUERY_KEY, key],
    queryFn: () => apiFetch<NotificationPage>(`/notifications?${key}`),
    staleTime: 15_000,
  });
}

/**
 * Tai chi tiet mot thong bao.
 *
 * Dung cho trang doc thong bao rieng (`/notifications/:id`). Trang danh sach
 * chi lay phan tieu de va tom tat, nen khong du du lieu de doc.
 */
export function useNotification(id: string | undefined) {
  return useQuery({
    queryKey: [...NOTIFICATION_QUERY_KEY, "detail", id ?? ""],
    queryFn: () => apiFetch<Notification>(`/notifications/${id ?? ""}`),
    enabled: typeof id === "string" && id !== "",
    staleTime: 15_000,
  });
}

/** Tai so thong bao chua doc theo nhom. */
export function useUnreadCounts() {
  return useQuery({
    queryKey: [...NOTIFICATION_QUERY_KEY, "unread-count"],
    queryFn: () =>
      apiFetch<UnreadCountsResponse>("/notifications/unread-count"),
    staleTime: 15_000,
  });
}

/** Tai danh sach thong bao hanh loat. */
export function useBroadcasts() {
  return useQuery({
    queryKey: BROADCAST_QUERY_KEY,
    queryFn: () => apiFetch<{ items: Broadcast[] }>("/notifications/broadcasts").then((r) => r.items),
    staleTime: 30_000,
  });
}

/** Danh dau mot thong bao da doc hoac chua doc. */
export function useMarkNotificationRead() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ id, isRead }: { id: string; isRead: boolean }) =>
      apiFetch<Notification>(`/notifications/${id}/read`, {
        method: "POST",
        body: JSON.stringify({ is_read: isRead }),
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: NOTIFICATION_QUERY_KEY });
    },
  });
}

/** Ghim hoac bo ghim mot thong bao. */
export function usePinNotification() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ id, isPinned }: { id: string; isPinned: boolean }) =>
      apiFetch<Notification>(`/notifications/${id}/pin`, {
        method: "POST",
        body: JSON.stringify({ is_pinned: isPinned }),
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: NOTIFICATION_QUERY_KEY });
    },
  });
}

/** Xoa mot thong bao khoi hop thu. */
export function useDeleteNotification() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ id }: { id: string }) =>
      apiFetch<void>(`/notifications/${id}`, { method: "DELETE" }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: NOTIFICATION_QUERY_KEY });
    },
  });
}

/**
 * Ten hien thi cua danh muc thong bao.
 *
 * Khoa la ma danh muc chuan cua backend (`services/notify/internal/domain/catalog.go`).
 * Backend tra ve ma danh muc chuan trong truong `category`, nen frontend phai
 * dung chinh danh muc do, khong phai ten rut gon.
 */
export const NOTIFICATION_CATEGORY_LABEL: Record<string, string> = {
  DATA_DISTRIBUTION: "Data & Phân bổ",
  PAYROLL_COMMISSION: "Lương & Hoa hồng",
  COMPANY_ANNOUNCEMENT: "Công ty",
  HR_APPROVAL: "Nhân sự",
  SLA_COMPLIANCE: "SLA",
  SYSTEM_GLOBAL: "Hệ thống",
  SYSTEM_MAINTENANCE: "Bảo trì",
};

/** Ten hien thi cua danh muc thong bao. */
export function categoryLabel(category: string): string {
  return NOTIFICATION_CATEGORY_LABEL[category] ?? category;
}

/** Mau theo muc do uu tien. */
export function priorityColor(priority: string): string {
  switch (priority) {
    case "critical":
    case "urgent":
      return "var(--status-danger)";
    case "high":
      return "var(--status-warning)";
    case "low":
      return "var(--text-muted)";
    default:
      return "var(--status-info)";
  }
}

/**
 * Duong dan hanh dong cua mot thong bao.
 *
 * Backend luu duong dan vao payload (`action_url`). Vi du thong bao "dat mat
 * khau" tro toi `/crm/setup-password?token=...` — dung link do thi nguoi dung
 * mo duoc trang dat mat khau cua chinh minh.
 *
 * Chi nhan duong dan noi bo: duong dan bat dau bang `/` va khong phai `//`
 * (truong hop sau trinh duyet hieu la URL tuyet doi, tuc ra ngoai he thong).
 */
export function notificationActionUrl(
  payload: Record<string, unknown>,
): string | null {
  const raw = payload.action_url;
  if (typeof raw !== "string") {
    return null;
  }
  const trimmed = raw.trim();
  if (!trimmed.startsWith("/") || trimmed.startsWith("//")) {
    return null;
  }
  return trimmed;
}

/**
 * Nhan hien thi cua nut hanh dong theo loai thong bao.
 *
 * Mot so thong bao co bam vao trang rieng (dat mat khau), nen can nhan ro
 * de nguoi dung hieu bam se ra trang gi.
 */
export function notificationActionLabel(eventCode: string): string {
  switch (eventCode.toUpperCase()) {
    case "PASSWORD_SETUP_REQUIRED":
      return "Đặt mật khẩu ngay";
    case "LEAD_CREATED":
    case "LEAD_ASSIGNED":
      return "Mở hồ sơ khách hàng";
    default:
      return "Mở";
  }
}
