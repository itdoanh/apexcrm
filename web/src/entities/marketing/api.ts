/**
 * Kieu du lieu va ham goi API cho module Marketing (docs/07 §7.6).
 *
 * Nguon su that: `services/leads/internal/transport/httpapi/marketing.go`.
 *
 * Module gom 3 phan:
 *  1. Chien dich va chi phi quang cao (de tinh CPL, CAC, ROI).
 *  2. Phieu chuyen doi (Tong Lead → ... → Giao dich Lot).
 *  3. So cai Hoa hong 3 nguon (Tuyen dung, CPA, Doanh so).
 */
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { apiFetch } from "@/shared/api/client";

/** Mot chien dich marketing. */
export interface MarketingCampaign {
  id: string;
  source_id: number;
  name: string;
  channel: string;
  tracking_code: string;
  status: string;
  budget: string;
  started_at: string;
  ended_at: string;
}

/** Mot dong chi phi quang cao theo ngay. */
export interface AdSpend {
  id: string;
  source_id: number;
  spend_date: string;
  amount: string;
  currency: string;
  channel: string;
}

/** Nguon hoa hong. */
export type CommissionStream = "RECRUIT" | "CPA" | "REVENUE";

/** Trang thai doi soat cua but toan. */
export type CommissionStatus = "PENDING" | "APPROVED" | "PAID";

/** Mot but toan hoa hong. */
export interface CommissionEntry {
  id: string;
  user_id: string;
  stream: CommissionStream;
  reference: string;
  description: string;
  amount: string;
  currency: string;
  formula: string;
  status: CommissionStatus;
  period: string;
  occurred_at: string;
  approved_by_user_id: string;
  approved_at: string;
}

/** So lieu phieu chuyen doi kem chi so phan tich. */
export interface MarketingFunnel {
  source_id: number;
  total_leads: number;
  reached_out: number;
  learned: number;
  deposited: number;
  converted: number;
  opened_account: number;
  traded: number;
  total_spend: string;
  total_revenue: string;
  cpl: string;
  cac: string;
  roi: string;
}

/** Du lieu gui khi tao chien dich. */
export interface CampaignInput {
  source_id: number;
  name: string;
  channel: string;
  tracking_code: string;
  status: string;
  budget: string;
}

/** Du lieu gui khi nhap chi phi quang cao. */
export interface AdSpendInput {
  source_id: number;
  spend_date: string;
  amount: string;
  currency: string;
  channel: string;
}

/** Du lieu gui khi ghi but toan hoa hong. */
export interface CommissionInput {
  user_id: string;
  stream: CommissionStream;
  reference: string;
  description: string;
  amount: string;
  currency: string;
  formula: string;
  period: string;
}

export const MARKETING_CAMPAIGNS_KEY = ["leads", "marketing", "campaigns"] as const;
export const AD_SPEND_KEY = ["leads", "marketing", "ad-spend"] as const;
export const COMMISSION_KEY = ["leads", "marketing", "commissions"] as const;
export const FUNNEL_KEY = ["leads", "marketing", "funnel"] as const;

/** Tai danh sach chien dich. */
export function useCampaigns(sourceId?: number) {
  const query = sourceId ? `?source_id=${sourceId}` : "";
  return useQuery({
    queryKey: [...MARKETING_CAMPAIGNS_KEY, sourceId ?? 0],
    queryFn: () =>
      apiFetch<{ data: MarketingCampaign[] }>(
        `/marketing/campaigns${query}`,
      ).then((r) => r.data),
    staleTime: 60_000,
  });
}

/** Tai chi phi quang cao trong khoang ngay. */
export function useAdSpend(sourceId?: number, from?: string, to?: string) {
  const params = new URLSearchParams();
  if (sourceId) params.set("source_id", String(sourceId));
  if (from) params.set("from", from);
  if (to) params.set("to", to);
  const qs = params.toString();
  return useQuery({
    queryKey: [...AD_SPEND_KEY, sourceId ?? 0, from ?? "", to ?? ""],
    queryFn: () =>
      apiFetch<{ data: AdSpend[] }>(
        `/marketing/ad-spend${qs ? `?${qs}` : ""}`,
      ).then((r) => r.data),
    staleTime: 60_000,
  });
}

/** Tai so cai hoa hong. */
export function useCommissions(filter?: {
  userId?: string;
  stream?: CommissionStream | "";
  period?: string;
}) {
  const params = new URLSearchParams();
  if (filter?.userId) params.set("user_id", filter.userId);
  if (filter?.stream) params.set("stream", filter.stream);
  if (filter?.period) params.set("period", filter.period);
  const qs = params.toString();
  return useQuery({
    queryKey: [...COMMISSION_KEY, filter?.userId ?? "", filter?.stream ?? "", filter?.period ?? ""],
    queryFn: () =>
      apiFetch<{ data: CommissionEntry[] }>(
        `/marketing/commissions${qs ? `?${qs}` : ""}`,
      ).then((r) => r.data),
    staleTime: 60_000,
  });
}

/** Tai so lieu phieu chuyen doi. */
export function useFunnel(sourceId?: number, from?: string, to?: string) {
  const params = new URLSearchParams();
  if (sourceId) params.set("source_id", String(sourceId));
  if (from) params.set("from", from);
  if (to) params.set("to", to);
  const qs = params.toString();
  return useQuery({
    queryKey: [...FUNNEL_KEY, sourceId ?? 0, from ?? "", to ?? ""],
    queryFn: () =>
      apiFetch<MarketingFunnel>(`/marketing/funnel${qs ? `?${qs}` : ""}`),
    staleTime: 60_000,
  });
}

/** Tao chien dich moi. */
export function useCreateCampaign() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: CampaignInput) =>
      apiFetch<MarketingCampaign>("/marketing/campaigns", {
        method: "POST",
        body: JSON.stringify(input),
      }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: MARKETING_CAMPAIGNS_KEY });
    },
  });
}

/** Nhap chi phi quang cao. */
export function useCreateAdSpend() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: AdSpendInput) =>
      apiFetch<AdSpend>("/marketing/ad-spend", {
        method: "POST",
        body: JSON.stringify(input),
      }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: AD_SPEND_KEY });
      void qc.invalidateQueries({ queryKey: FUNNEL_KEY });
    },
  });
}

/** Ghi but toan hoa hong moi. */
export function useCreateCommission() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: CommissionInput) =>
      apiFetch<CommissionEntry>("/marketing/commissions", {
        method: "POST",
        body: JSON.stringify(input),
      }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: COMMISSION_KEY });
    },
  });
}

/** Chuyen but toan sang trang thai doi soat ke tiep. */
export function useAdvanceCommission() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, status }: { id: string; status: CommissionStatus }) =>
      apiFetch<CommissionEntry>(`/marketing/commissions/${id}/advance`, {
        method: "POST",
        body: JSON.stringify({ status }),
      }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: COMMISSION_KEY });
    },
  });
}

/** Ten hien thi cua nguon hoa hong. */
export const COMMISSION_STREAM_LABEL: Record<CommissionStream, string> = {
  RECRUIT: "Tuyển dụng nội bộ",
  CPA: "Khách đạt điều kiện (CPA)",
  REVENUE: "Doanh số (Revenue Share)",
};

/** Ten hien thi cua trang thai doi soat. */
export const COMMISSION_STATUS_LABEL: Record<CommissionStatus, string> = {
  PENDING: "Tạm tính",
  APPROVED: "Đã duyệt",
  PAID: "Đã chi trả",
};

/** Mau hien thi cua trang thai doi soat. */
export const COMMISSION_STATUS_COLOR: Record<CommissionStatus, string> = {
  PENDING: "var(--status-warning)",
  APPROVED: "var(--status-info)",
  PAID: "var(--status-success)",
};

/** Ten hien thi cua trang thai chien dich. */
export const CAMPAIGN_STATUS_LABEL: Record<string, string> = {
  DRAFT: "Bản nháp",
  RUNNING: "Đang chạy",
  PAUSED: "Tạm dừng",
  ENDED: "Đã kết thúc",
};
