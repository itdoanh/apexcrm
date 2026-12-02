/**
 * Kieu du lieu va ham goi API cho Lead (docs/07 §7.4).
 *
 * Nguon su that: `services/leads/internal/transport/httpapi/dto.go`.
 * Danh sach chi tra SĐT da che. Chi lead chi tiet moi co `phone` (SĐT tho)
 * khi nguoi goi la chu lead — do backend quyet dinh.
 */
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { apiFetch } from "@/shared/api/client";

export interface LeadListItem {
  id: string;
  phone_masked: string;
  alias_name: string;
  info: Record<string, unknown>;
  source_code: string;
  status: string;
  owner_user_id: string;
  owner_org_path: string;
  created_by_user_id: string;
  version: number;
  created_at: string;
  updated_at: string;
}

export interface LeadDetail extends LeadListItem {
  /** SĐT tho. Chi co khi backend quyet dinh nguoi goi duoc xem. */
  phone?: string;
}

export interface LeadPage {
  items: LeadListItem[];
  next_cursor: string;
}

export interface Activity {
  action: string;
  actor_user_id: string;
  detail: Record<string, unknown>;
  created_at: string;
}

export interface Status {
  id: number;
  code: string;
  name: string;
  group: string;
  display_order: number;
  display_color: string;
  is_conversion_status: boolean;
  is_counter_status: boolean;
  max_counter: number | null;
  min_interval_minutes: number;
  is_active: boolean;
  counter_step: number;
  counter_label: string;
}

/** Mot nguon data trong pham vi nguoi goi. */
export interface LeadSource {
  id: number;
  name: string;
  source_type: string;
  owner_user_id: string;
  owner_org_path: string;
  is_active: boolean;
}

export const LEADS_QUERY_KEY = ["leads", "list"] as const;
export const LEAD_SOURCES_KEY = ["leads", "sources"] as const;

/** Tai mot trang danh sach lead trong pham vi nguoi goi. */
export function useLeads(limit = 50, cursor?: string) {
  const query = new URLSearchParams({ limit: String(limit) });
  if (cursor) {
    query.set("cursor", cursor);
  }
  return useQuery({
    queryKey: [...LEADS_QUERY_KEY, limit, cursor ?? ""],
    queryFn: () =>
      apiFetch<LeadPage>(`/leads?${query.toString()}`).then((r) => r.items),
    staleTime: 15_000,
  });
}

/** Tai chi tiet mot lead. */
export function useLead(id: string | null) {
  return useQuery({
    queryKey: ["leads", "detail", id],
    queryFn: () => apiFetch<LeadDetail>(`/leads/${id}`),
    enabled: id !== null,
    staleTime: 15_000,
  });
}

/** Tai lich su cham soc (append-only) cua mot lead. */
export function useLeadActivities(id: string | null) {
  return useQuery({
    queryKey: ["leads", "activities", id],
    queryFn: () =>
      apiFetch<{ data: Activity[] }>(`/leads/${id}/activities`).then((r) => r.data),
    enabled: id !== null,
    staleTime: 15_000,
  });
}

/**
 * Tai danh muc trang thai dong.
 *
 * Backend tra `{ items: [...] }` (co phan trang), khong phai mang truc tiep.
 */
export function useStatuses() {
  return useQuery({
    queryKey: ["leads", "statuses"],
    queryFn: () =>
      apiFetch<{ items: Status[] }>("/statuses").then((r) => r.items),
    staleTime: 60_000,
  });
}

/**
 * Doi trang thai cua mot lead.
 *
 * Backend tu tinh bac dem "Khong nghe may" theo chu ky so huu hien tai, va tra
 * ve nhan dong "Khong nghe may - Lan N". Neu sale bam qua som so voi khoang
 * cach toi thieu Admin cau hinh, backend tra 409 — day la co che chong gian
 * luan.
 */
export function useChangeLeadStatus() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: { leadId: string; statusCode: string }) =>
      apiFetch<StatusChange>(`/leads/${input.leadId}/status`, {
        method: "PUT",
        body: JSON.stringify({ status_code: input.statusCode }),
      }),
    onSuccess: (_data, input) => {
      void qc.invalidateQueries({ queryKey: ["leads", "detail", input.leadId] });
      void qc.invalidateQueries({ queryKey: ["leads", "activities", input.leadId] });
      void qc.invalidateQueries({ queryKey: LEADS_QUERY_KEY });
    },
  });
}

/** Ket qua doi trang thai, kem nhan dong bac dem. */
export interface StatusChange {
  lead_id: string;
  status_code: string;
  status_name: string;
  counter_step: number;
  counter_label: string;
  status_version: number;
}

/**
 * Sua ten goi nho cua lead.
 *
 * Chi truong khac nil moi duoc ap dung, nen gui mot doi tuong chi con
 * `alias_name` va `version` cua lead.
 */
export function useUpdateLead() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: {
      leadId: string;
      version: number;
      alias_name?: string;
      info?: Record<string, unknown>;
    }) =>
      apiFetch<LeadDetail>(`/leads/${input.leadId}`, {
        method: "PATCH",
        body: JSON.stringify({
          version: input.version,
          alias_name: input.alias_name,
          info: input.info,
        }),
      }),
    onSuccess: (_data, input) => {
      void qc.invalidateQueries({ queryKey: ["leads", "detail", input.leadId] });
      void qc.invalidateQueries({ queryKey: ["leads", "activities", input.leadId] });
      void qc.invalidateQueries({ queryKey: LEADS_QUERY_KEY });
    },
  });
}

/**
 * Ghi chu cham soc len lead.
 *
 * Ghi chu la append-only: khong sua duoc, xoa duoc. No khong doi trang thai
 * lead, nen `status_version` khong tang va worker SLA khong bi nhieu.
 */
export function useAddNote() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: { leadId: string; note: string }) =>
      apiFetch<{ lead_id: string; action: string; note: string; created_at: string }>(
        `/leads/${input.leadId}/notes`,
        {
          method: "POST",
          body: JSON.stringify({ note: input.note }),
        },
      ),
    onSuccess: (_data, input) => {
      void qc.invalidateQueries({ queryKey: ["leads", "activities", input.leadId] });
    },
  });
}

/**
 * Tai danh sach nguon data.
 *
 * Nhan vien cap 6 khong duoc xem danh sach nay (backend tra 403), nen hook
 * tra danh sach rong thay vi lam loi man hinh.
 */
export function useLeadSources() {
  return useQuery({
    queryKey: LEAD_SOURCES_KEY,
    queryFn: () =>
      apiFetch<{ data: LeadSource[] }>("/lead-sources")
        .then((r) => r.data)
        .catch(() => [] as LeadSource[]),
    staleTime: 60_000,
  });
}

/**
 * Mau hien thi cua trang thai.
 *
 * Backend tra `display_color` la ten mau ("danger", "info", ...), frontend
 * doi sang bien CSS tuong ung.
 */
export function statusColor(name: string): string {
  switch (name) {
    case "danger":
      return "var(--status-danger)";
    case "warning":
      return "var(--status-warning)";
    case "success":
      return "var(--status-success)";
    case "info":
      return "var(--status-info)";
    default:
      return "var(--status-neutral)";
  }
}

/**
 * Thoi gian tuong doi dang "5 phu truoc", "3 gio truoc".
 *
 * Backend luon tra ISO-8601 UTC. Frontend chuyen sang gio dia phuong cua
 * nguoi dung truoc khi hien thi de so sanh doc duoc.
 */
export function relativeTime(iso: string): string {
  const then = new Date(iso).getTime();
  if (Number.isNaN(then)) {
    return "";
  }
  const diffSeconds = Math.round((Date.now() - then) / 1000);
  if (diffSeconds < 60) {
    return "vừa xong";
  }
  const minutes = Math.round(diffSeconds / 60);
  if (minutes < 60) {
    return `${minutes} phút trước`;
  }
  const hours = Math.round(minutes / 60);
  if (hours < 24) {
    return `${hours} giờ trước`;
  }
  const days = Math.round(hours / 24);
  return `${days} ngày trước`;
}

/** Dinh dang ngay gio theo gio dia phuong. */
export function formatDateTime(iso: string): string {
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) {
    return "";
  }
  return date.toLocaleString("vi-VN", {
    dateStyle: "short",
    timeStyle: "short",
  });
}
