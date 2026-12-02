/**
 * Kieu du lieu va ham goi API cho chinh sach phan bo data (docs/03, muc 2).
 *
 * Nguon su that: `services/iam/internal/transport/httpapi/distribution.go`.
 */
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { apiFetch } from "@/shared/api/client";

/** Che do phan bo duoc ho tro. */
export type RoutingMode =
  | "AUTO_ROUND_ROBIN"
  | "AUTO_WEIGHTED"
  | "MANUAL"
  | "DIRECT_PASSTHROUGH";

/** Mot nut dich kem trong so. */
export interface PolicyTarget {
  node_id: number;
  weight: number;
}

/** Mot chinh sach phan bo. */
export interface DistributionPolicy {
  id: number;
  tree_id: number;
  scope_org_node_id: number;
  scope_org_path: string;
  source_id: number;
  defined_by_user_id: string;
  defined_by_level: number;
  routing_mode: RoutingMode;
  target_level: number;
  locked_levels: number[];
  allow_subordinate_auto_mode: boolean;
  is_active: boolean;
  targets: PolicyTarget[];
}

/** Chinh sach hieu luc cho nguoi goi, kem quyen sua. */
export interface EffectivePolicy {
  policy: DistributionPolicy | null;
  can_edit: boolean;
  locked_by_ancestor: boolean;
  locked_level: number;
  reason: string;
}

export const DISTRIBUTION_POLICIES_QUERY_KEY = [
  "iam",
  "distribution",
  "policies",
] as const;
export const EFFECTIVE_POLICY_QUERY_KEY = [
  "iam",
  "distribution",
  "effective",
] as const;

/** Tai danh sach chinh sach phan bo trong pham vi nguoi goi. */
export function useDistributionPolicies() {
  return useQuery({
    queryKey: DISTRIBUTION_POLICIES_QUERY_KEY,
    queryFn: () =>
      apiFetch<{ data: DistributionPolicy[] }>("/distribution/policies").then(
        (r) => r.data,
      ),
    staleTime: 60_000,
  });
}

/** Tai chinh sach hieu luc cho mot nguon. */
export function useEffectivePolicy(sourceId: number) {
  return useQuery({
    queryKey: [...EFFECTIVE_POLICY_QUERY_KEY, sourceId],
    queryFn: () =>
      apiFetch<EffectivePolicy>(
        `/distribution/config?source_id=${encodeURIComponent(sourceId)}`,
      ),
    staleTime: 60_000,
  });
}

/** Du lieu gui khi luu chinh sach. */
export interface UpsertPolicyInput {
  scope_org_node_id: number;
  source_id: number;
  routing_mode: RoutingMode;
  target_level: number;
  locked_levels: number[];
  allow_subordinate_auto_mode: boolean;
  is_active: boolean;
  targets: PolicyTarget[];
}

/** Luu chinh sach phan bo. */
export function useSavePolicy() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: UpsertPolicyInput) =>
      apiFetch<DistributionPolicy>("/distribution/policies", {
        method: "POST",
        body: JSON.stringify(input),
      }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["iam", "distribution"] });
    },
  });
}

/** Xoa chinh sach phan bo. */
export function useDeletePolicy() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: number) =>
      apiFetch(`/distribution/policies/${id}`, { method: "DELETE" }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["iam", "distribution"] });
    },
  });
}

/** Ten hien thi tieng Viet co dau cua che do phan bo. */
export const ROUTING_MODE_LABEL: Record<RoutingMode, string> = {
  AUTO_ROUND_ROBIN: "Chia vong tron (Auto Round-Robin)",
  AUTO_WEIGHTED: "Chia theo ty le (Weighted)",
  MANUAL: "Chia tay (Manual)",
  DIRECT_PASSTHROUGH: "Xuyen tang (Passthrough)",
};

/** Mo ta ngan gon ve hanh vi cua che do. */
export const ROUTING_MODE_HINT: Record<RoutingMode, string> = {
  AUTO_ROUND_ROBIN: "Moi vong chia deu cho cac nhanh con du dieu kien.",
  AUTO_WEIGHTED: "Chia theo trong so gan voi nhanh con, dung Smooth Weighted Round-Robin.",
  MANUAL: "Giu data o hop cho cap hien tai de chia tay.",
  DIRECT_PASSTHROUGH: "Bo qua cap trung gian, chuyen thang xuong cap nhan.",
};
