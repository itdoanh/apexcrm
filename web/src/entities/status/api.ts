/**
 * Kieu du lieu va ham goi API cho man hinh Trang thai & Luat SLA (docs/07 §7.7).
 *
 * Nguon su that: `services/leads/internal/transport/httpapi/status.go` va
 * `sla_rule.go`.
 */
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { apiFetch } from "@/shared/api/client";
import type { Status } from "@/entities/lead/api";

export interface SlaRule {
  id: number;
  status_code: string;
  counter_step: number | null;
  duration_minutes: number;
  business_hours_only: boolean;
  timezone: string;
  action_type: string;
  return_pool_scope: string;
  hidden_score_delta: number | null;
  priority: number;
  is_active: boolean;
}

export const SLA_RULES_QUERY_KEY = ["leads", "sla-rules"] as const;

/** Tai danh sach luat SLA. */
export function useSlaRules() {
  return useQuery({
    queryKey: SLA_RULES_QUERY_KEY,
    queryFn: () =>
      apiFetch<{ items: SlaRule[] }>("/sla-rules").then((r) => r.items),
    staleTime: 30_000,
  });
}

/** Cap nhat mot luat SLA. */
export function useUpdateSlaRule() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({
      id,
      body,
    }: {
      id: number;
      body: Partial<{
        duration_minutes: number;
        action_type: string;
        return_pool_scope: string;
        hidden_score_delta: number;
        priority: number;
        is_active: boolean;
      }>;
    }) =>
      apiFetch<SlaRule>(`/sla-rules/${id}`, {
        method: "PATCH",
        body: JSON.stringify(body),
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: SLA_RULES_QUERY_KEY });
    },
  });
}

/** Cap nhat mot trang thai. */
export function useUpdateStatus() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({
      code,
      body,
    }: {
      code: string;
      body: Partial<{
        name: string;
        group: string;
        display_order: number;
        display_color: string;
        is_counter_status: boolean;
        max_counter: number;
        min_interval_minutes: number;
        is_active: boolean;
      }>;
    }) =>
      apiFetch<Status>(`/statuses/${code}`, {
        method: "PATCH",
        body: JSON.stringify(body),
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["leads", "statuses"] });
      void queryClient.invalidateQueries({ queryKey: SLA_RULES_QUERY_KEY });
    },
  });
}

/** Tao trang thai moi. */
export function useCreateStatus() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (body: {
      code: string;
      name: string;
      group: string;
      display_order: number;
      display_color: string;
      is_counter_status: boolean;
      max_counter?: number;
      min_interval_minutes: number;
    }) =>
      apiFetch<Status>("/statuses", {
        method: "POST",
        body: JSON.stringify(body),
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["leads", "statuses"] });
    },
  });
}

/** Cac nhom trang thai hop le (khoa CHECK trong DB). */
export const STATUS_GROUPS = [
  { value: "CONTACT_ATTEMPT", label: "Tiếp xúc" },
  { value: "QUALIFICATION", label: "Chấm điểm" },
  { value: "CONVERSION", label: "Chuyển đổi" },
] as const;

/** Cac mau trang thai. */
export const STATUS_COLORS = [
  { value: "info", label: "Thông tin" },
  { value: "success", label: "Thành công" },
  { value: "warning", label: "Cảnh báo" },
  { value: "danger", label: "Nguy hiểm" },
  { value: "neutral", label: "Trung tính" },
] as const;

/** Hanh dong cua luat SLA. */
export const SLA_ACTIONS = [
  { value: "NOTIFY_SALES", label: "Gửi thông báo nhắc Sales" },
  { value: "RETURN_POOL", label: "Tự động đẩy về Kho" },
  { value: "ESCALATE", label: "Nâng bậc" },
  { value: "NONE", label: "Không làm gì" },
] as const;
