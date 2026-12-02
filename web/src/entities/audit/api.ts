/**
 * Kieu du lieu va ham goi API cho Trinh kham pha Nhat ky Audit (docs/07 §7.7).
 *
 * Nguon su that: `services/leads/internal/service/audit_query.go` (Go).
 * Du lieu doc tu ClickHouse qua Lead service, khong doc truc tiep tu frontend.
 */
import { useQuery } from "@tanstack/react-query";
import { apiFetch } from "@/shared/api/client";

export interface AuditEntry {
  occurred_at: string;
  event_id: string;
  event_type: string;
  tree_id: number;
  actor_type: string;
  actor_id: string;
  actor_email: string;
  actor_org_path: string;
  action: string;
  resource_type: string;
  resource_id: string;
  http_method: string;
  http_path: string;
  http_status: number;
  ip_address: string;
  user_agent: string;
  device_id: string;
  before_json: string;
  after_json: string;
  changed_fields: string[];
  risk_flag: number;
  latency_ms: number;
}

export interface AuditPage {
  items: AuditEntry[];
  total: number;
}

/** Bo loc tra cuu nhat ky. Moi truong rong nghia la khong loc theo chieu do. */
export interface AuditFilter {
  from?: string;
  to?: string;
  actor_email?: string;
  employee_code?: string;
  tree_id?: number;
  action?: string;
  resource_id?: string;
  ip_address?: string;
  only_security?: boolean;
  limit?: number;
}

export const AUDIT_QUERY_KEY = ["leads", "audit-logs"] as const;

/** Tai mot trang nhat ky kiem toan theo bo loc. */
export function useAuditLogs(filter: AuditFilter) {
  const query = new URLSearchParams();
  if (filter.from) query.set("from", filter.from);
  if (filter.to) query.set("to", filter.to);
  if (filter.actor_email) query.set("actor_email", filter.actor_email);
  if (filter.employee_code) query.set("employee_code", filter.employee_code);
  if (filter.tree_id) query.set("tree_id", String(filter.tree_id));
  if (filter.action) query.set("action", filter.action);
  if (filter.resource_id) query.set("resource_id", filter.resource_id);
  if (filter.ip_address) query.set("ip_address", filter.ip_address);
  if (filter.only_security) query.set("only_security", "true");
  if (filter.limit) query.set("limit", String(filter.limit));

  const key = query.toString();
  return useQuery({
    queryKey: [...AUDIT_QUERY_KEY, key],
    queryFn: () => apiFetch<AuditPage>(`/audit-logs?${key}`),
    staleTime: 30_000,
    // Query tra cuu nhat ky khong nen tu dong thu lai: nguoi dung dang
    // dieu tra, thu lai lap lai chi lam nhieu request ma khong doi ket qua.
    retry: false,
  });
}
