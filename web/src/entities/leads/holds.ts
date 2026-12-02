/**
 * Kieu du lieu va ham goi API cho Hop thu cho chia thu cong (docs/03 muc 3.3).
 *
 * Nguon su that: `services/leads/internal/transport/httpapi/hold.go`.
 *
 * Hop thu chua data ma o cap nao KHONG bat tu dong chia. Quan ly cap do
 * chon data trong hop thu va giao cho cap duoi hoac nhan vien.
 */
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { apiFetch } from "@/shared/api/client";

/** Mot muc trong hop thu cho chia. */
export interface LeadHold {
  /** Ma lead dang cho chia. */
  lead_id: string;
  /** Nhanh to chuc giu hop thu. */
  holder_org_path: string;
  /** Nguon cua data. */
  source_code: string;
  /** Trang thai muc hop thu. */
  status: string;
  /** Trang thai cham soc hien tai cua lead. */
  lead_status: string;
  /** Trang thai cua lead truoc khi vao hop thu. */
  original_status: string;
  /** Ten go nho cua lead. */
  alias_name: string;
  /** So dien thoai da che. Hop thu khong bao gio tra so dien thoai tho. */
  phone_masked: string;
  /** Thoi diem data vao hop thu. */
  created_at: string;
}

/** Mot trang hop thu. */
export interface LeadHoldPage {
  items: LeadHold[];
  /** Con tro trang ke. Rong nghia la da het du lieu. */
  next_cursor: string;
  /** Tong so muc trong hop thu. */
  total: number;
}

export const LEAD_HOLDS_QUERY_KEY = ["leads", "holds"] as const;

/**
 * Tai hop thu cho chia trong pham vi cua nguoi goi.
 *
 * Backend loc theo phamvi cay, nen frontend khong tu loc.
 */
export function useLeadHolds(sourceId?: number) {
  return useQuery({
    queryKey: [...LEAD_HOLDS_QUERY_KEY, sourceId ?? "all"],
    queryFn: () => {
      const q = sourceId !== undefined ? `?source_id=${encodeURIComponent(sourceId)}` : "";
      return apiFetch<LeadHoldPage>(`/holds${q}`);
    },
    staleTime: 15_000,
  });
}

/** Du lieu gui khi chia data tu hop thu. */
export interface AssignHoldInput {
  /** Danh sach lead trong hop thu can chia. */
  lead_ids: string[];
  /** Nguoi nhan. */
  to_user_id: string;
  /** Ma nut cua nguoi nhan trong cay to chuc. */
  to_org_node_id: number;
  /** Nhanh cua nguoi nhan trong cay to chuc. */
  to_org_path: string;
  /** Ly do chia, ghi vao lich su. */
  reason?: string;
}

/** Ket qua chia data tu hop thu. */
export interface AssignHoldResult {
  /** So data da chia thanh cong. */
  assigned: number;
  /** Danh sach lead da chia. */
  lead_ids: string[];
  /** Nguoi nhan. */
  to_user_id: string;
}

/** Chia data tu hop thu cho mot nguoi nhan. */
export function useAssignLeadHolds() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: AssignHoldInput) =>
      apiFetch<AssignHoldResult>("/holds/assign", {
        method: "POST",
        body: JSON.stringify(input),
      }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: LEAD_HOLDS_QUERY_KEY });
    },
  });
}

/** Ten hien thi tieng Viet co dau cua trang thai muc hop thu. */
export const HOLD_STATUS_LABEL: Record<string, string> = {
  PENDING: "Đang chờ chia",
  ASSIGNED: "Đã chia",
  EXPIRED: "Đã hết hạn",
};
