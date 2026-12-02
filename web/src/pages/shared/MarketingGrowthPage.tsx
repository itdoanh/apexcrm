import { useMemo, useState } from "react";
import {
  useCampaigns,
  useAdSpend,
  useCommissions,
  useFunnel,
  useCreateCampaign,
  useCreateAdSpend,
  useCreateCommission,
  useAdvanceCommission,
  COMMISSION_STREAM_LABEL,
  COMMISSION_STATUS_LABEL,
  CAMPAIGN_STATUS_LABEL,
  type CommissionStream,
  type CommissionStatus,
} from "@/entities/marketing/api";
import { useLeadSources } from "@/entities/lead/api";
import { formatVND } from "@/entities/customer/api";
import { Badge } from "@/shared/ui/Badge";
import { Button } from "@/shared/ui/Button";
import { Card, CardHeader, Inset } from "@/shared/ui/Card";
import { EmptyState } from "@/shared/ui/EmptyState";
import { Icon } from "@/shared/ui/Icon";
import { Input } from "@/shared/ui/Input";
import { Tabs } from "@/shared/ui/Tabs";
import { SkeletonRegion, SkeletonTable } from "@/shared/ui/Skeleton";
import { toast } from "@/shared/ui/toast-store";

/**
 * Man hinh Marketing Growth & So cai Hoa hong 3 nguon (docs/07 §7.6).
 *
 * Ba tab, dung theo dac ta:
 *  1. Nguon, chien dich & Ad Spend: quan ly chien dich va chi phi quang cao.
 *  2. Phieu chuyen doi: Tong Lead → ... → Giao dich Lot, kem CPL/CAC/ROI.
 *  3. So cai Hoa hong 3 nguon: but toan va trang thai doi soat.
 *
 * Chi so phan tich do backend tinh, frontend chi hien thi. Khong tinh lai o
 * frontend de tranh lech so voi so cai cua backend.
 *
 * Khung thiet ke UI/UX Phan 4: chia thanh tab phan tang, moi tab la mot
 * "trang chi tiet" rieng co the khoi (card) va bang du lieu.
 */

type Tab = "campaigns" | "funnel" | "commission";

/** Cac buoc cua phieu chuyen doi, theo thu tu. */
const FUNNEL_STEPS = [
  { key: "total_leads", label: "Tổng Lead" },
  { key: "reached_out", label: "Nghe máy" },
  { key: "learned", label: "Học BMDTHH" },
  { key: "deposited", label: "Cọc / Mua chuyên sau" },
  { key: "converted", label: "Chuyển khách" },
  { key: "opened_account", label: "Mở TK MXV" },
  { key: "traded", label: "Nạp tiền & Giao dịch Lot" },
] as const;

/** Lop mau cho trang thai doi soat hoa hong. */
const COMMISSION_TONE: Record<CommissionStatus, "warning" | "info" | "success"> =
  {
    PENDING: "warning",
    APPROVED: "info",
    PAID: "success",
  };

/** Lop mau cho trang thai chien dich. */
const CAMPAIGN_TONE: Record<string, "neutral" | "info" | "warning" | "success"> = {
  DRAFT: "neutral",
  RUNNING: "info",
  PAUSED: "warning",
  ENDED: "success",
};

export function MarketingGrowthPage() {
  const [tab, setTab] = useState<Tab>("campaigns");
  const [period, setPeriod] = useState("");
  const [stream, setStream] = useState<CommissionStream | "">("");

  const campaignsQuery = useCampaigns();
  const adSpendQuery = useAdSpend();
  const funnelQuery = useFunnel();
  const sourcesQuery = useLeadSources();
  const commissionsQuery = useCommissions({
    stream: stream === "" ? undefined : stream,
    period: period === "" ? undefined : period,
  });

  const createCampaign = useCreateCampaign();
  const createAdSpend = useCreateAdSpend();
  const createCommission = useCreateCommission();
  const advance = useAdvanceCommission();

  const [campaignName, setCampaignName] = useState("");
  const [campaignSourceId, setCampaignSourceId] = useState(0);
  const [campaignChannel, setCampaignChannel] = useState("");
  const [campaignBudget, setCampaignBudget] = useState("0");

  const [spendSourceId, setSpendSourceId] = useState(0);
  const [spendDate, setSpendDate] = useState("");
  const [spendAmount, setSpendAmount] = useState("0");
  const [spendChannel, setSpendChannel] = useState("");

  const [commissionUserId, setCommissionUserId] = useState("");
  const [commissionStream, setCommissionStream] = useState<CommissionStream>("CPA");
  const [commissionAmount, setCommissionAmount] = useState("0");
  const [commissionDescription, setCommissionDescription] = useState("");
  const [commissionFormula, setCommissionFormula] = useState("");

  const funnel = funnelQuery.data;
  const campaigns = campaignsQuery.data ?? [];
  const adSpends = adSpendQuery.data ?? [];
  const commissions = commissionsQuery.data ?? [];
  const sources = sourcesQuery.data ?? [];

  /** Ten nguon theo ma, de hien thi trong bang. */
  const tenNguon = useMemo(() => {
    const map = new Map<number, string>();
    for (const s of sources) {
      map.set(s.id, s.name);
    }
    return map;
  }, [sources]);

  // Tong chi phi quang cao trong danh sach, dung de hien thi canh bao neu
  // chi phi tang nhung khong co lead nao.
  const totalSpend = useMemo(
    () =>
      adSpends.reduce(
        (sum, item) => sum + (Number(item.amount) || 0),
        0,
      ),
    [adSpends],
  );

  const handleCreateCampaign = () => {
    if (campaignSourceId <= 0) {
      toast.danger("Chưa đủ thông tin", "Chọn nguồn data cho chiến dịch.");
      return;
    }
    createCampaign.mutate(
      {
        source_id: campaignSourceId,
        name: campaignName.trim(),
        channel: campaignChannel.trim(),
        tracking_code: "",
        status: "DRAFT",
        budget: campaignBudget,
      },
      {
        onSuccess: () => {
          toast.success("Đã tạo chiến dịch");
          setCampaignName("");
        },
        onError: (err) =>
          toast.danger(
            "Không tạo được chiến dịch",
            err instanceof Error ? err.message : "Vui lòng thử lại.",
          ),
      },
    );
  };

  const handleCreateAdSpend = () => {
    if (spendSourceId <= 0) {
      toast.danger("Chưa đủ thông tin", "Chọn nguồn data cho chi phí quảng cáo.");
      return;
    }
    if (spendDate === "") {
      toast.danger("Chưa đủ thông tin", "Chọn ngày áp dụng chi phí.");
      return;
    }
    createAdSpend.mutate(
      {
        source_id: spendSourceId,
        spend_date: spendDate,
        amount: spendAmount,
        currency: "VND",
        channel: spendChannel.trim(),
      },
      {
        onSuccess: () => toast.success("Đã ghi chi phí quảng cáo"),
        onError: (err) =>
          toast.danger(
            "Không ghi được chi phí quảng cáo",
            err instanceof Error ? err.message : "Vui lòng thử lại.",
          ),
      },
    );
  };

  const handleCreateCommission = () => {
    createCommission.mutate(
      {
        user_id: commissionUserId.trim(),
        stream: commissionStream,
        reference: "",
        description: commissionDescription.trim(),
        amount: commissionAmount,
        currency: "VND",
        formula: commissionFormula.trim(),
        period,
      },
      {
        onSuccess: () => {
          toast.success("Đã ghi bút toán hoa hồng ở trạng thái Tạm tính");
          setCommissionDescription("");
        },
        onError: (err) =>
          toast.danger(
            "Không ghi được bút toán",
            err instanceof Error ? err.message : "Vui lòng thử lại.",
          ),
      },
    );
  };

  const handleAdvance = (id: string, current: string) => {
    const next = current === "PENDING" ? "APPROVED" : "PAID";
    advance.mutate(
      { id, status: next as "APPROVED" | "PAID" },
      {
        onSuccess: () => toast.success("Đã chuyển trạng thái đối soát"),
        onError: (err) =>
          toast.danger(
            "Không chuyển được trạng thái đối soát",
            err instanceof Error ? err.message : "Vui lòng thử lại.",
          ),
      },
    );
  };

  return (
    <div className="flex flex-col gap-4">
      <header>
        <h1 className="text-page-title text-[var(--text-primary)]">
          Marketing Growth &amp; Sổ cái Hoa hồng
        </h1>
        <p className="text-body-comfortable mt-1 text-[var(--text-muted)]">
          Quản lý chiến dịch, chi phí quảng cáo và sổ cái hoa hồng 3 nguồn của
          khối Marketing.
        </p>
      </header>

      <Tabs
        active={tab}
        onChange={(k) => setTab(k as Tab)}
        items={[
          { key: "campaigns", label: "Nguồn, Chiến dịch & Ad Spend" },
          { key: "funnel", label: "Phiếu chuyển đổi" },
          { key: "commission", label: "Sổ cái Hoa hồng 3 nguồn", count: commissions.length },
        ]}
      />

      {/* Tab 1: Chien dich & Ad Spend */}
      {tab === "campaigns" ? (
        <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
          <section aria-labelledby="tao-chien-dich">
            <Card>
              <CardHeader
                title="Tạo chiến dịch"
                description="Chiến dịch mới bắt đầu ở trạng thái Bản nháp"
              />
              <div className="mt-4 flex flex-col gap-3">
                <Input
                  label="Tên chiến dịch"
                  value={campaignName}
                  onChange={(e) => setCampaignName(e.target.value)}
                />
                <label className="flex flex-col gap-1.5">
                  <span className="text-body-compact font-medium text-[var(--text-secondary)]">
                    Nguồn data
                  </span>
                  <select
                    value={campaignSourceId}
                    onChange={(e) =>
                      setCampaignSourceId(Number(e.target.value) || 0)
                    }
                    className="h-[var(--input-height-md)] rounded-[var(--radius-control)] border border-[var(--border-strong)] bg-[var(--bg-surface)] px-3 text-body-comfortable text-[var(--text-primary)]"
                  >
                    <option value={0}>— Chọn nguồn —</option>
                    {sources.map((s) => (
                      <option key={s.id} value={s.id}>
                        {s.name}
                      </option>
                    ))}
                  </select>
                </label>
                <Input
                  label="Kênh chạy"
                  placeholder="Facebook, Zalo OA, Google Forms..."
                  value={campaignChannel}
                  onChange={(e) => setCampaignChannel(e.target.value)}
                />
                <Input
                  label="Ngân sách dự kiến"
                  inputMode="decimal"
                  value={campaignBudget}
                  onChange={(e) => setCampaignBudget(e.target.value)}
                  className="numeric"
                />
                <Button
                  variant="primary"
                  disabled={createCampaign.isPending || campaignName.trim() === ""}
                  loading={createCampaign.isPending}
                  onClick={handleCreateCampaign}
                  className="self-start"
                >
                  Tạo chiến dịch
                </Button>
              </div>
            </Card>
          </section>

          <section aria-labelledby="nhap-ad-spend">
            <Card>
              <CardHeader
                title="Nhập chi phí quảng cáo"
                description="Ghi nhận chi phí theo ngày để tính CPL/CAC/ROI"
              />
              <div className="mt-4 flex flex-col gap-3">
                <label className="flex flex-col gap-1.5">
                  <span className="text-body-compact font-medium text-[var(--text-secondary)]">
                    Nguồn data
                  </span>
                  <select
                    value={spendSourceId}
                    onChange={(e) => setSpendSourceId(Number(e.target.value) || 0)}
                    className="h-[var(--input-height-md)] rounded-[var(--radius-control)] border border-[var(--border-strong)] bg-[var(--bg-surface)] px-3 text-body-comfortable text-[var(--text-primary)]"
                  >
                    <option value={0}>— Chọn nguồn —</option>
                    {sources.map((s) => (
                      <option key={s.id} value={s.id}>
                        {s.name}
                      </option>
                    ))}
                  </select>
                </label>
                <Input
                  label="Ngày"
                  type="date"
                  value={spendDate}
                  onChange={(e) => setSpendDate(e.target.value)}
                />
                <Input
                  label="Số tiền (VND)"
                  inputMode="decimal"
                  value={spendAmount}
                  onChange={(e) => setSpendAmount(e.target.value)}
                  className="numeric"
                />
                <Input
                  label="Kênh"
                  value={spendChannel}
                  onChange={(e) => setSpendChannel(e.target.value)}
                />
                <Button
                  variant="primary"
                  disabled={createAdSpend.isPending}
                  loading={createAdSpend.isPending}
                  onClick={handleCreateAdSpend}
                  className="self-start"
                >
                  Ghi chi phí
                </Button>
              </div>
            </Card>
          </section>

          <section aria-labelledby="bang-chien-dich" className="lg:col-span-2">
            <Card padding="none">
              <div className="p-4 pb-0">
                <CardHeader
                  title={`Chiến dịch (${campaigns.length})`}
                  description="Danh sách chiến dịch theo nguồn data"
                />
              </div>
              <div className="mt-4">
                {campaignsQuery.isPending ? (
                  <SkeletonRegion label="Đang tải chiến dịch">
                    <SkeletonTable rows={5} columns={5} />
                  </SkeletonRegion>
                ) : campaigns.length === 0 ? (
                  <div className="p-4">
                    <EmptyState
                      title="Chưa có chiến dịch nào"
                      description="Tạo chiến dịch đầu tiên ở bảng bên trái để bắt đầu theo dõi hiệu quả nguồn data."
                      icon={<Icon name="megaphone" size={20} />}
                    />
                  </div>
                ) : (
                  <Inset className="rounded-none border-x-0 border-b-0">
                    <div className="overflow-x-auto">
                      <table className="w-full border-collapse text-body-compact">
                        <thead>
                          <tr className="bg-[var(--bg-inset)] text-left text-[var(--text-muted)]">
                            <th className="px-3 py-2 font-medium">Tên</th>
                            <th className="px-3 py-2 font-medium">Kênh</th>
                            <th className="px-3 py-2 font-medium">Nguồn</th>
                            <th className="px-3 py-2 font-medium">Trạng thái</th>
                            <th className="px-3 py-2 font-medium">Ngân sách</th>
                          </tr>
                        </thead>
                        <tbody>
                          {campaigns.map((c) => (
                            <tr
                              key={c.id}
                              className="border-t border-[var(--border-subtle)] hover:bg-[var(--bg-inset)]"
                              style={{ height: "var(--table-row-height)" }}
                            >
                              <td className="px-3 py-2 text-[var(--text-primary)]">
                                {c.name}
                              </td>
                              <td className="px-3 py-2">{c.channel || "—"}</td>
                              <td className="px-3 py-2">
                                {tenNguon.get(c.source_id) ?? `#${c.source_id}`}
                              </td>
                              <td className="px-3 py-2">
                                <Badge
                                  tone={CAMPAIGN_TONE[c.status] ?? "neutral"}
                                >
                                  {CAMPAIGN_STATUS_LABEL[c.status] ?? c.status}
                                </Badge>
                              </td>
                              <td className="numeric px-3 py-2">
                                {formatVND(c.budget)}
                              </td>
                            </tr>
                          ))}
                        </tbody>
                      </table>
                    </div>
                  </Inset>
                )}
              </div>

              <div className="p-4 pt-6">
                <CardHeader
                  title={`Chi phí quảng cáo (${adSpends.length})`}
                  description={`Tổng chi phí đã ghi: ${formatVND(totalSpend)}`}
                />
                <div className="mt-4">
                  {adSpends.length === 0 ? (
                    <EmptyState
                      title="Chưa có chi phí quảng cáo nào"
                      description="Ghi chi phí quảng cáo để hệ thống tính CPL, CAC và ROI chính xác."
                      icon={<Icon name="wallet" size={20} />}
                    />
                  ) : (
                    <Inset>
                      <div className="overflow-x-auto">
                        <table className="w-full border-collapse text-body-compact">
                          <thead>
                            <tr className="bg-[var(--bg-inset)] text-left text-[var(--text-muted)]">
                              <th className="px-3 py-2 font-medium">Ngày</th>
                              <th className="px-3 py-2 font-medium">Nguồn</th>
                              <th className="px-3 py-2 font-medium">Kênh</th>
                              <th className="px-3 py-2 font-medium">Số tiền</th>
                            </tr>
                          </thead>
                          <tbody>
                            {adSpends.map((s) => (
                              <tr
                                key={s.id}
                                className="border-t border-[var(--border-subtle)] hover:bg-[var(--bg-inset)]"
                                style={{ height: "var(--table-row-height)" }}
                              >
                                <td className="numeric px-3 py-2">
                                  {s.spend_date}
                                </td>
                                <td className="px-3 py-2">
                                  {tenNguon.get(s.source_id) ?? `#${s.source_id}`}
                                </td>
                                <td className="px-3 py-2">{s.channel || "—"}</td>
                                <td className="numeric px-3 py-2">
                                  {formatVND(s.amount)}
                                </td>
                              </tr>
                            ))}
                          </tbody>
                        </table>
                      </div>
                    </Inset>
                  )}
                </div>
              </div>
            </Card>
          </section>
        </div>
      ) : null}

      {/* Tab 2: Phieu chuyen doi */}
      {tab === "funnel" ? (
        <section aria-labelledby="phieu-chuyen-doi">
          <Card>
            <CardHeader
              title="Phiếu chuyển đổi (30 ngày gần nhất)"
              description="Số liệu do backend tổng hợp — không tính lại ở frontend"
            />

            <div className="mt-4">
              {funnelQuery.isPending ? (
                <SkeletonRegion label="Đang tải số liệu phễu">
                  <div className="grid grid-cols-2 gap-3 md:grid-cols-4">
                    {Array.from({ length: 4 }, (_, i) => (
                      <div
                        key={i}
                        className="skeleton-line block h-20 rounded-[var(--radius-card)]"
                      />
                    ))}
                  </div>
                </SkeletonRegion>
              ) : funnel === undefined ? (
                <EmptyState
                  title="Không tải được số liệu phễu"
                  description="Thử tải lại trang. Nếu vẫn lỗi, liên hệ quản trị hệ thống."
                  icon={<Icon name="alert-circle" size={20} />}
                />
              ) : (
                <>
                  {/* Chi so phan tich - Bento KPI */}
                  <div className="grid grid-cols-2 gap-3 md:grid-cols-4">
                    <KpiTile label="CPL" value={formatVND(funnel.cpl)} />
                    <KpiTile label="CAC" value={formatVND(funnel.cac)} />
                    <KpiTile label="ROI" value={`${funnel.roi}%`} />
                    <KpiTile
                      label="Tổng chi phí"
                      value={formatVND(funnel.total_spend)}
                    />
                  </div>

                  {/* Thang phieu chuyen doi */}
                  <ol className="mt-6 flex flex-col gap-3">
                    {FUNNEL_STEPS.map((step, index) => {
                      const value = funnel[step.key];
                      const max = Math.max(
                        1,
                        ...FUNNEL_STEPS.map((s) => funnel[s.key]),
                      );
                      const ratio = value / max;
                      return (
                        <li key={step.key} className="flex items-center gap-3">
                          <span className="numeric w-5 shrink-0 text-body-compact text-[var(--text-muted)]">
                            {index + 1}
                          </span>
                          <span className="w-44 shrink-0 text-body-compact text-[var(--text-secondary)]">
                            {step.label}
                          </span>
                          <span className="h-2.5 flex-1 overflow-hidden rounded-full bg-[var(--bg-inset)]">
                            <span
                              className="block h-full rounded-full bg-[var(--accent)] transition-[width] duration-[var(--duration-slow)]"
                              style={{ width: `${Math.round(ratio * 100)}%` }}
                            />
                          </span>
                          <span className="numeric w-12 shrink-0 text-right text-body-compact text-[var(--text-primary)]">
                            {value}
                          </span>
                        </li>
                      );
                    })}
                  </ol>

                  <div className="mt-6 flex items-center justify-between gap-3 rounded-[var(--radius-control)] border border-[var(--border-subtle)] bg-[var(--bg-inset)] px-4 py-3">
                    <span className="text-body-comfortable text-[var(--text-secondary)]">
                      Doanh thu từ các khách của nguồn
                    </span>
                    <span className="numeric text-body-comfortable font-medium text-[var(--text-primary)]">
                      {formatVND(funnel.total_revenue)}
                    </span>
                  </div>
                </>
              )}
            </div>
          </Card>
        </section>
      ) : null}

      {/* Tab 3: So cai hoa hong 3 nguon */}
      {tab === "commission" ? (
        <div className="flex flex-col gap-4">
          <section aria-labelledby="loc-doi-soat">
            <Card padding="sm">
              <div className="flex flex-wrap items-end gap-3">
                <Input
                  label="Kỳ (YYYY-MM)"
                  placeholder="2026-11"
                  value={period}
                  onChange={(e) => setPeriod(e.target.value)}
                  className="numeric max-w-[10rem]"
                />
                <label className="flex flex-col gap-1.5">
                  <span className="text-body-compact font-medium text-[var(--text-secondary)]">
                    Nguồn hoa hồng
                  </span>
                  <select
                    value={stream}
                    onChange={(e) =>
                      setStream(e.target.value as CommissionStream | "")
                    }
                    className="h-[var(--input-height-md)] rounded-[var(--radius-control)] border border-[var(--border-strong)] bg-[var(--bg-surface)] px-3 text-body-comfortable text-[var(--text-primary)]"
                  >
                    <option value="">Tất cả</option>
                    {(
                      Object.keys(COMMISSION_STREAM_LABEL) as CommissionStream[]
                    ).map((s) => (
                      <option key={s} value={s}>
                        {COMMISSION_STREAM_LABEL[s]}
                      </option>
                    ))}
                  </select>
                </label>
              </div>
            </Card>
          </section>

          <section aria-labelledby="ghi-but-toan">
            <Card>
              <CardHeader
                title="Ghi bút toán hoa hồng"
                description="Bút toán mới luôn bắt đầu ở trạng thái Tạm tính"
              />
              <div className="mt-4 grid grid-cols-1 gap-3 md:grid-cols-2 xl:grid-cols-3">
                <Input
                  label="Mã nhân sự (UUID)"
                  value={commissionUserId}
                  onChange={(e) => setCommissionUserId(e.target.value)}
                  placeholder="Để trống = chính mình"
                />
                <label className="flex flex-col gap-1.5">
                  <span className="text-body-compact font-medium text-[var(--text-secondary)]">
                    Nguồn
                  </span>
                  <select
                    value={commissionStream}
                    onChange={(e) =>
                      setCommissionStream(e.target.value as CommissionStream)
                    }
                    className="h-[var(--input-height-md)] rounded-[var(--radius-control)] border border-[var(--border-strong)] bg-[var(--bg-surface)] px-3 text-body-comfortable text-[var(--text-primary)]"
                  >
                    {(
                      Object.keys(COMMISSION_STREAM_LABEL) as CommissionStream[]
                    ).map((s) => (
                      <option key={s} value={s}>
                        {COMMISSION_STREAM_LABEL[s]}
                      </option>
                    ))}
                  </select>
                </label>
                <Input
                  label="Số tiền"
                  inputMode="decimal"
                  value={commissionAmount}
                  onChange={(e) => setCommissionAmount(e.target.value)}
                  className="numeric"
                />
                <Input
                  label="Mô tả"
                  value={commissionDescription}
                  onChange={(e) => setCommissionDescription(e.target.value)}
                />
                <Input
                  label="Công thức"
                  placeholder="VD: 15% x doanh thu"
                  value={commissionFormula}
                  onChange={(e) => setCommissionFormula(e.target.value)}
                />
                <div className="flex items-end">
                  <Button
                    variant="primary"
                    disabled={createCommission.isPending}
                    loading={createCommission.isPending}
                    onClick={handleCreateCommission}
                  >
                    Ghi bút toán
                  </Button>
                </div>
              </div>
            </Card>
          </section>

          <section aria-labelledby="bang-but-toan">
            <Card padding="none">
              <div className="p-4 pb-0">
                <CardHeader
                  title={`Sổ cái hoa hồng (${commissions.length})`}
                  description="Duyệt rồi chi trả để chốt đối soát"
                />
              </div>
              <div className="mt-4">
                {commissionsQuery.isPending ? (
                  <SkeletonRegion label="Đang tải sổ cái hoa hồng">
                    <SkeletonTable rows={6} columns={6} />
                  </SkeletonRegion>
                ) : commissions.length === 0 ? (
                  <div className="p-4">
                    <EmptyState
                      title="Chưa có bút toán hoa hồng nào"
                      description="Ghi bút toán đầu tiên để bắt đầu theo dõi hoa hồng theo 3 nguồn."
                      icon={<Icon name="wallet" size={20} />}
                    />
                  </div>
                ) : (
                  <Inset className="rounded-none border-x-0 border-b-0">
                    <div className="overflow-x-auto">
                      <table className="w-full border-collapse text-body-compact">
                        <thead>
                          <tr className="bg-[var(--bg-inset)] text-left text-[var(--text-muted)]">
                            <th className="px-3 py-2 font-medium">Nguồn</th>
                            <th className="px-3 py-2 font-medium">Mô tả</th>
                            <th className="px-3 py-2 font-medium">Công thức</th>
                            <th className="px-3 py-2 font-medium">Kỳ</th>
                            <th className="px-3 py-2 font-medium">Số tiền</th>
                            <th className="px-3 py-2 font-medium">Trạng thái</th>
                            <th className="px-3 py-2 font-medium">Thao tác</th>
                          </tr>
                        </thead>
                        <tbody>
                          {commissions.map((c) => (
                            <tr
                              key={c.id}
                              className="border-t border-[var(--border-subtle)] hover:bg-[var(--bg-inset)]"
                              style={{ height: "var(--table-row-height)" }}
                            >
                              <td className="px-3 py-2 text-[var(--text-primary)]">
                                {COMMISSION_STREAM_LABEL[c.stream]}
                              </td>
                              <td className="px-3 py-2">
                                {c.description || "—"}
                              </td>
                              <td className="px-3 py-2">{c.formula || "—"}</td>
                              <td className="numeric px-3 py-2">{c.period}</td>
                              <td className="numeric px-3 py-2">
                                {formatVND(c.amount)}
                              </td>
                              <td className="px-3 py-2">
                                <Badge tone={COMMISSION_TONE[c.status]}>
                                  {COMMISSION_STATUS_LABEL[c.status]}
                                </Badge>
                              </td>
                              <td className="px-3 py-2">
                                {c.status !== "PAID" ? (
                                  <Button
                                    size="sm"
                                    variant="outline"
                                    onClick={() => handleAdvance(c.id, c.status)}
                                  >
                                    {c.status === "PENDING" ? "Duyệt" : "Đã chi"}
                                  </Button>
                                ) : (
                                  <span className="text-[var(--text-muted)]">—</span>
                                )}
                              </td>
                            </tr>
                          ))}
                        </tbody>
                      </table>
                    </div>
                  </Inset>
                )}
              </div>
            </Card>
          </section>
        </div>
      ) : null}
    </div>
  );
}

/** The KPI nho cho bộ chi so phan tich (Bento Zone). */
function KpiTile({ label, value }: { label: string; value: string }) {
  return (
    <div className="rounded-[var(--radius-card)] border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-4">
      <p className="text-body-compact text-[var(--text-muted)]">{label}</p>
      <p className="numeric mt-1 text-body-comfortable font-medium text-[var(--text-primary)]">
        {value}
      </p>
    </div>
  );
}
