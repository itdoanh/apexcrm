import { useState } from "react";
import {
  usePool,
  usePoolQuota,
  useClaimPool,
  useReturnPool,
  formatCountdown,
  type PoolItem,
  type ClaimedLead,
} from "@/entities/pool/api";
import { Icon } from "@/shared/ui/Icon";
import { Button } from "@/shared/ui/Button";
import { Card } from "@/shared/ui/Card";
import { EmptyState } from "@/shared/ui/EmptyState";
import { SkeletonRegion, SkeletonTable } from "@/shared/ui/Skeleton";
import { toast } from "@/shared/ui/toast-store";

/**
 * Kho so Zero-Leakage (docs/07 §7.5).
 *
 * Banner han muc luon ghim o dau man hinh. Cot SĐT luon la `phone_masked`
 * tu backend. Nut "Nhan so ngay" chi tra SĐT tho sau khi nhan thanh cong.
 *
 * Backend van chan 429 khi vuot han muc — khoa nut o UI chi la lop phong
 * thu thu hai, khong phai lop bao mat.
 *
 * Khung thiet ke UI/UX Phan 4 "TRANG 3: Trang Danh sach": thanh cong cu +
 * the du lieu + trang thai rong co dinh huong.
 */
export function PoolArenaPage() {
  const poolQuery = usePool();
  const quotaQuery = usePoolQuota();
  const claim = useClaimPool();
  const returnPool = useReturnPool();

  // So vừa nhận. Giữ lại để người dùng trả về kho ngay tại màn hình này,
  // không phải đi qua slide-over của Workspace Sales.
  const [claimed, setClaimed] = useState<ClaimedLead | null>(null);

  const quota = quotaQuery.data;
  const items = poolQuery.data?.items ?? [];

  const cooldownActive = (quota?.cooldown_remaining_seconds ?? 0) > 0;
  const quotaFull = quota !== undefined && quota.limit > 0 && quota.used >= quota.limit;
  const blocked = cooldownActive || quotaFull;

  async function handleClaim(item: PoolItem) {
    try {
      const lead = await claim.mutateAsync(item.pool_item_id);
      setClaimed(lead);
      toast.success(
        `Đã nhận số ${lead.phone}`,
        "Mở ngay để gọi — số sẽ được giữ cho bạn.",
      );
    } catch (err) {
      toast.danger(
        "Không nhận được số",
        err instanceof Error
          ? err.message
          : "Có thể đã đạt hạn mức hoặc có người khác nhận trước.",
      );
    }
  }

  async function handleReturn(leadId: string) {
    try {
      await returnPool.mutateAsync(leadId);
      setClaimed(null);
      toast.success("Đã trả số về kho", "Số đã trở lại phạm vi kho của bạn.");
    } catch (err) {
      toast.danger(
        "Không trả được số về kho",
        err instanceof Error ? err.message : "Vui lòng thử lại.",
      );
    }
  }

  return (
    <div className="flex flex-col gap-4">
      <header>
        <h1 className="text-page-title text-[var(--text-primary)]">
          Kho số Zero-Leakage
        </h1>
        <p className="text-body-comfortable mt-1 text-[var(--text-muted)]">
          Số điện thoại trong bảng luôn ở dạng đã che. Số thật chỉ mở sau khi
          bạn nhận thành công.
        </p>
      </header>

      {/* Banner hạn mức — ghim cố định ở đầu. */}
      <PoolQuotaBanner
        used={quota?.used ?? 0}
        limit={quota?.limit ?? 0}
        cooldownSeconds={quota?.cooldown_remaining_seconds ?? 0}
        activeLeads={quota?.active_leads ?? 0}
        maxActiveLeadsCap={quota?.max_active_leads_cap ?? 0}
        blocked={blocked}
      />

      {/* Lead đang giữ — thanh hành động dính. */}
      {claimed !== null ? (
        <div
          role="status"
          className="flex flex-wrap items-center gap-3 rounded-[var(--radius-card)] border border-[var(--success-border)] bg-[var(--success-soft)] px-4 py-3"
        >
          <span
            aria-hidden="true"
            className="flex size-8 shrink-0 items-center justify-center rounded-full bg-[var(--success)] text-white"
          >
            <Icon name="phone" size={15} />
          </span>
          <span className="text-body-comfortable text-[var(--text-primary)]">
            Đang giữ số{" "}
            <span className="numeric font-semibold">{claimed.phone}</span> (
            {claimed.alias_name})
          </span>
          <Button
            size="sm"
            variant="outline"
            onClick={() => void handleReturn(claimed.lead_id)}
            loading={returnPool.isPending}
            className="ml-auto"
          >
            Trả số về kho
          </Button>
        </div>
      ) : null}

      <Card padding="none" className="overflow-hidden">
        {poolQuery.isPending ? (
          <SkeletonRegion label="Đang tải kho số">
            <SkeletonTable rows={8} columns={5} />
          </SkeletonRegion>
        ) : poolQuery.isError ? (
          <EmptyState
            title="Không tải được kho số"
            description="Bạn có thể chưa được cấp phạm vi kho, hoặc phiên đăng nhập đã hết hạn."
            icon={<Icon name="alert-circle" size={22} />}
            actionLabel="Thử lại"
            onAction={() => void poolQuery.refetch()}
          />
        ) : items.length === 0 ? (
          <EmptyState
            title="Kho số hiện không có số nào"
            description="Khi có dữ liệu mới trong phạm vi của bạn, các số sẽ xuất hiện tại đây."
            icon={<Icon name="inbox" size={22} />}
          />
        ) : (
          <div className="scrollbar-slim overflow-auto">
            <table className="w-full border-collapse text-left">
              <thead className="bg-subtle sticky top-0 z-10">
                <tr className="border-b border-[var(--border-subtle)]">
                  <th
                    scope="col"
                    className="text-table-head px-3 py-2 text-[var(--text-muted)]"
                  >
                    Tên gọi nhớ
                  </th>
                  <th
                    scope="col"
                    className="text-table-head px-3 py-2 text-[var(--text-muted)]"
                  >
                    SĐT (đã che)
                  </th>
                  <th
                    scope="col"
                    className="text-table-head px-3 py-2 text-[var(--text-muted)]"
                  >
                    Nguồn
                  </th>
                  <th
                    scope="col"
                    className="text-table-head px-3 py-2 text-[var(--text-muted)]"
                  >
                    Đã trả
                  </th>
                  <th
                    scope="col"
                    className="text-table-head px-3 py-2 text-right text-[var(--text-muted)]"
                  >
                    Thao tác
                  </th>
                </tr>
              </thead>
              <tbody>
                {items.map((item) => (
                  <tr
                    key={item.pool_item_id}
                    className="border-b border-[var(--border-subtle)] transition-colors hover:bg-[var(--bg-hover)]"
                  >
                    <td className="px-3 py-2 text-body-comfortable text-[var(--text-primary)]">
                      {item.alias_name}
                    </td>
                    <td className="numeric px-3 py-2 text-[var(--text-secondary)]">
                      {item.phone_masked}
                    </td>
                    <td className="px-3 py-2 text-body-compact text-[var(--text-secondary)]">
                      {item.source_code}
                    </td>
                    <td className="numeric px-3 py-2 text-body-compact text-[var(--text-muted)]">
                      {item.returned_count}
                    </td>
                    <td className="px-3 py-2 text-right">
                      <Button
                        size="sm"
                        variant="primary"
                        onClick={() => void handleClaim(item)}
                        disabled={blocked || claim.isPending}
                      >
                        Nhận số ngay
                      </Button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Card>

      {poolQuery.data !== undefined && poolQuery.data.next_cursor !== "" ? (
        <p className="text-body-compact text-[var(--text-muted)]">
          Còn trang sau. Dùng con trỏ phân trang{" "}
          <span className="numeric">{poolQuery.data.next_cursor}</span>
        </p>
      ) : null}
    </div>
  );
}

/**
 * Banner han muc (docs/07 §7.5).
 *
 * Thanh tien do khi con du han muc. Khi cham han muc, dong ho dem nguoc do
 * server dem chay, khong phai dong ho cua may.
 */
export function PoolQuotaBanner({
  used,
  limit,
  cooldownSeconds,
  activeLeads,
  maxActiveLeadsCap,
  blocked,
}: {
  used: number;
  limit: number;
  cooldownSeconds: number;
  activeLeads: number;
  maxActiveLeadsCap: number;
  blocked: boolean;
}) {
  const ratio = limit > 0 ? Math.min(1, used / limit) : 0;
  const barColor = blocked ? "var(--warning)" : "var(--success)";

  return (
    <div
      role="status"
      className="sticky top-[var(--topbar-height)] z-10 flex flex-wrap items-center gap-5 rounded-[var(--radius-card)] border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-4"
    >
      <div className="min-w-56 flex-1">
        <div className="flex items-baseline justify-between">
          <span className="text-body-compact font-medium text-[var(--text-primary)]">
            Hạn mức nhận số
          </span>
          <span className="numeric text-body-compact text-[var(--text-secondary)]">
            {used} / {limit}
          </span>
        </div>
        <div
          className="mt-2 h-2 w-full overflow-hidden rounded-full bg-[var(--bg-subtle)]"
          role="progressbar"
          aria-valuenow={used}
          aria-valuemin={0}
          aria-valuemax={limit}
          aria-label="Hạn mức nhận số đã dùng"
        >
          <div
            className="h-full rounded-full transition-[width] duration-[var(--duration-slow)] ease-[var(--ease-spring)]"
            style={{ width: `${ratio * 100}%`, backgroundColor: barColor }}
          />
        </div>
      </div>

      {maxActiveLeadsCap > 0 ? (
        <div className="text-body-compact text-[var(--text-secondary)]">
          <span className="text-[var(--text-muted)]">Lead đang mở: </span>
          <span className="numeric">
            {activeLeads} / {maxActiveLeadsCap}
          </span>
        </div>
      ) : null}

      {cooldownSeconds > 0 ? (
        <div className="inline-flex items-center gap-1.5 rounded-[var(--radius-pill)] border border-[var(--warning-border)] bg-[var(--warning-soft)] px-3 py-1 text-body-compact text-[var(--warning)]">
          <Icon name="clock" size={13} />
          Đã chạm hạn mức — mở khóa sau{" "}
          <span className="numeric font-medium">
            {formatCountdown(cooldownSeconds)}
          </span>
        </div>
      ) : null}
    </div>
  );
}
