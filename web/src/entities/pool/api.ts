/**
 * Kieu du lieu va ham goi API cho Kho so Zero-Leakage (docs/07 §7.5).
 *
 * Nguon su that: `services/leads/internal/transport/httpapi/pool.go`.
 *
 * Nguyen tac zero-leakage: danh sach kho chi tra `phone_masked`. SĐT tho
 * chi xuat hien trong phan hoi cua thao tac Nhan, sau khi nhan thanh cong.
 */
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { apiFetch } from "@/shared/api/client";

export interface PoolItem {
  pool_item_id: string;
  phone_masked: string;
  alias_name: string;
  source_code: string;
  status: string;
  returned_count: number;
  entered_pool_at: string;
}

export interface PoolPage {
  items: PoolItem[];
  next_cursor: string;
}

export interface PoolQuota {
  used: number;
  limit: number;
  cooldown_remaining_seconds: number;
  max_active_leads_cap: number;
  active_leads: number;
}

export interface ClaimedLead {
  lead_id: string;
  phone: string;
  alias_name: string;
  source_code: string;
  status: string;
}

export const POOL_QUERY_KEY = ["leads", "pool"] as const;
export const POOL_QUOTA_QUERY_KEY = ["leads", "pool", "quota"] as const;

/** Tai mot trang kho so theo pham vi nguoi goi. */
export function usePool(cursor?: string) {
  const query = cursor ? `?cursor=${encodeURIComponent(cursor)}` : "";
  return useQuery({
    queryKey: [...POOL_QUERY_KEY, cursor ?? "first"],
    queryFn: () => apiFetch<PoolPage>(`/pool${query}`),
    staleTime: 10_000,
  });
}

/** Tai trang thai han muc nhan so. */
export function usePoolQuota() {
  return useQuery({
    queryKey: POOL_QUOTA_QUERY_KEY,
    queryFn: () => apiFetch<PoolQuota>("/pool/quota"),
    staleTime: 10_000,
  });
}

/**
 * Nhan mot so tu kho.
 *
 * Tra ve lead vua nhan kem SĐT tho. Backend tra loi 409 khi het han muc
 * hoac co nguoi khac da nhan muc do.
 */
export function useClaimPool() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (poolItemId: string) =>
      apiFetch<ClaimedLead>("/pool/claim", {
        method: "POST",
        body: JSON.stringify({ pool_item_id: poolItemId }),
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: POOL_QUERY_KEY });
      void queryClient.invalidateQueries({ queryKey: POOL_QUOTA_QUERY_KEY });
    },
  });
}

/** Tra lead da nhan ve kho so. */
export function useReturnPool() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (leadId: string) =>
      apiFetch<{ success: boolean }>("/pool/return", {
        method: "POST",
        body: JSON.stringify({ lead_id: leadId }),
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: POOL_QUERY_KEY });
      void queryClient.invalidateQueries({ queryKey: POOL_QUOTA_QUERY_KEY });
    },
  });
}

/**
 * Dinh dem nguoc cua thoi gian cho.
 *
 * Input la giay, output la chuoi `MM:SS`. Backend gui thoi gian cho con
 * lai, nen frontend khong tu tinh lai tu dong ho cua may.
 */
export function formatCountdown(seconds: number): string {
  if (seconds <= 0) {
    return "00:00";
  }
  const minutes = Math.floor(seconds / 60);
  const rest = seconds % 60;
  return `${String(minutes).padStart(2, "0")}:${String(rest).padStart(2, "0")}`;
}
