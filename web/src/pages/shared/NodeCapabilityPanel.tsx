/**
 * Panel quan ly quyen cua mot nut to chuc.
 *
 * Yeu cau nguoi dung: "O cac cap khong hien cac quyen minh duoc cap hay khong
 * duoc cap ma anh di, chi khi cap tren bat quyen thi moi co quyen do va cap
 * tren co the quyet dinh ca quyen cua cac cap duoi trong cay".
 *
 * Panel nay hien thi 4 trang thai cho moi quyen:
 *   - CHUA CAP   : quyen chua duoc cap o dau ca.
 *   - KE THUA    : quyen do nut cha cap, nhanh con co the doi.
 *   - CAP TAI NUT: quyen duoc gan truc tiep tai nut nay.
 *   - CHAN       : cap tren da chan quyen nay cho nhanh cua nut.
 *
 * Khung thiet ke UI/UX §5.4: cap nhat trang thai ro rang — hien thi ro quyen do
 * tu dau, ke thua hay bi chan, thay vi hoi "ban co quyen nay khong?".
 */
import { useMemo, useState } from "react";
import {
  useNodeCapabilities,
  useSetNodeCapability,
  capabilityLabel,
  capabilityGroup,
  type CapabilityEffect,
  type NodeCapabilityView,
} from "@/entities/org/capability";
import { Badge } from "@/shared/ui/Badge";
import { Button } from "@/shared/ui/Button";
import { Card } from "@/shared/ui/Card";
import { EmptyState } from "@/shared/ui/EmptyState";
import { Icon } from "@/shared/ui/Icon";
import { SkeletonRegion } from "@/shared/ui/Skeleton";

/** Trang thai hien thi cua mot quyen tai nut. */
type CapabilityState = "unset" | "inherited" | "direct" | "denied";

/** Mot quyen kem trang thai da giai quyet. */
interface ResolvedCapability {
  capability: string;
  state: CapabilityState;
  /** Quyen dang hieu luc hay khong. */
  granted: boolean;
  /** Nguon quyet dinh: nut cha hay chinh nut nay. */
  sourceNodeId: number;
}

/**
 * Giai quyet trang thai hien thi cho tung quyen.
 *
 * Ban ghi truc tiep tai nut co uu tien cao hon ban ghi ke thua. Ban ghi DENY o
 * nut cha van hieu luc neu nut nay khong tu quyet dinh.
 */
function resolveStates(view: NodeCapabilityView): ResolvedCapability[] {
  const directByCap = new Map<string, CapabilityEffect>();
  for (const d of view.direct) {
    directByCap.set(d.capability, d.effect);
  }
  const effByCap = new Map<string, { effect: CapabilityEffect; source: number }>();
  for (const g of view.effective) {
    effByCap.set(g.capability, { effect: g.effect, source: g.source_node_id });
  }

  const all = new Set<string>([
    ...view.available,
    ...view.direct.map((d) => d.capability),
    ...view.effective.map((g) => g.capability),
  ]);

  const result: ResolvedCapability[] = [];
  for (const capability of all) {
    const direct = directByCap.get(capability);
    const eff = effByCap.get(capability);

    if (direct === "GRANT") {
      result.push({
        capability,
        state: "direct",
        granted: true,
        sourceNodeId: view.org_node_id,
      });
      continue;
    }
    if (direct === "DENY") {
      result.push({
        capability,
        state: "denied",
        granted: false,
        sourceNodeId: view.org_node_id,
      });
      continue;
    }
    if (eff?.effect === "GRANT") {
      result.push({
        capability,
        state: "inherited",
        granted: true,
        sourceNodeId: eff.source,
      });
      continue;
    }
    if (eff?.effect === "DENY") {
      result.push({
        capability,
        state: "denied",
        granted: false,
        sourceNodeId: eff.source,
      });
      continue;
    }
    result.push({
      capability,
      state: "unset",
      granted: false,
      sourceNodeId: 0,
    });
  }
  return result;
}

/** Gom quyen theo nhom de hien thi thanh muc dung. */
function groupCapabilities(
  items: ResolvedCapability[],
): Map<string, ResolvedCapability[]> {
  const groups = new Map<string, ResolvedCapability[]>();
  for (const item of items) {
    const group = capabilityGroup(item.capability);
    const list = groups.get(group) ?? [];
    list.push(item);
    groups.set(group, list);
  }
  return groups;
}

/** Nhan trang thai cua quyen. */
function stateBadge(state: CapabilityState) {
  switch (state) {
    case "direct":
      return <Badge tone="accent">Cấp tại nút</Badge>;
    case "inherited":
      return <Badge tone="info">Kế thừa</Badge>;
    case "denied":
      return <Badge tone="danger">Đã chặn</Badge>;
    default:
      return <Badge tone="neutral">Chưa cấp</Badge>;
  }
}

export function NodeCapabilityPanel({
  nodeId,
  nodeName,
}: {
  nodeId: number;
  nodeName: string;
}) {
  const viewQuery = useNodeCapabilities(nodeId);
  const setCapability = useSetNodeCapability();
  const [pending, setPending] = useState<string | null>(null);

  const resolved = useMemo(
    () => (viewQuery.data ? resolveStates(viewQuery.data) : []),
    [viewQuery.data],
  );
  const groups = useMemo(() => groupCapabilities(resolved), [resolved]);

  /** So quyen dang hieu luc tren tong so quyen cua danh muc. */
  const grantedCount = resolved.filter((r) => r.granted).length;

  /** Bat/tat mot quyen tai nut hien tai. */
  const toggle = (item: ResolvedCapability) => {
    const effect: CapabilityEffect | "" = item.granted ? "DENY" : "GRANT";
    setPending(item.capability);
    setCapability.mutate(
      { nodeId, capability: item.capability, effect },
      {
        onSettled: () => setPending(null),
      },
    );
  };

  /** Xoa cau hinh tai nut: quyen tro ve ke thua tu nut cha. */
  const clearDirect = (item: ResolvedCapability) => {
    setPending(item.capability);
    setCapability.mutate(
      { nodeId, capability: item.capability, effect: "" },
      {
        onSettled: () => setPending(null),
      },
    );
  };

  if (viewQuery.isPending) {
    return (
      <SkeletonRegion label="Đang tải quyền của nút">
        <div className="flex flex-col gap-2">
          <div className="skeleton-line block h-8 w-48" />
          <div className="skeleton-line block h-24 w-full" />
          <div className="skeleton-line block h-24 w-full" />
        </div>
      </SkeletonRegion>
    );
  }

  if (viewQuery.isError) {
    return (
      <Card>
        <EmptyState
          title="Không tải được quyền của nút"
          description="Bạn có thể chưa có quyền xem cấu hình quyền. Liên hệ quản trị hệ thống nếu cần."
          icon={<Icon name="alert-circle" size={20} />}
        />
      </Card>
    );
  }

  return (
    <div className="flex flex-col gap-4">
      <header className="flex flex-wrap items-center justify-between gap-2">
        <div className="min-w-0">
          <h3 className="text-section text-[var(--text-primary)]">
            Quyền của {nodeName}
          </h3>
          <p className="text-body-compact text-[var(--text-muted)]">
            {grantedCount} / {resolved.length} quyền đang có hiệu lực
          </p>
        </div>
      </header>

      {setCapability.isError ? (
        <Card padding="sm">
          <p className="text-body-compact text-[var(--status-danger)]">
            Không lưu được thay đổi quyền. Thử lại sau ít phút.
          </p>
        </Card>
      ) : null}

      {resolved.length === 0 ? (
        <Card>
          <EmptyState
            title="Chưa có danh mục quyền"
            description="Chưa có quyền nào trong danh mục của hệ thống."
            icon={<Icon name="key" size={20} />}
          />
        </Card>
      ) : (
        <div className="flex flex-col gap-4">
          {[...groups.entries()].map(([group, items]) => (
            <Card key={group} padding="sm">
              <h4 className="text-table-head mb-2 uppercase tracking-wide text-[var(--text-muted)]">
                {group}
              </h4>
              <ul className="flex flex-col">
                {items.map((item) => (
                  <li
                    key={item.capability}
                    className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--border-subtle)] py-2.5 last:border-0"
                  >
                    <div className="min-w-0 flex-1">
                      <p className="text-body-comfortable text-[var(--text-primary)]">
                        {capabilityLabel(item.capability)}
                      </p>
                      <p className="numeric text-body-compact text-[var(--text-muted)]">
                        {item.capability}
                      </p>
                    </div>

                    <div className="flex items-center gap-2">
                      {stateBadge(item.state)}
                      <Button
                        size="sm"
                        variant={item.granted ? "outline" : "secondary"}
                        loading={pending === item.capability}
                        onClick={() => toggle(item)}
                      >
                        {item.granted ? "Tắt" : "Bật"}
                      </Button>
                      {item.state === "direct" || item.state === "denied" ? (
                        <Button
                          size="sm"
                          variant="ghost"
                          title="Xoá cấu hình tại nút, quyền kế thừa từ nút cha"
                          onClick={() => clearDirect(item)}
                        >
                          <Icon name="rotate-ccw" size={14} />
                        </Button>
                      ) : null}
                    </div>
                  </li>
                ))}
              </ul>
            </Card>
          ))}
        </div>
      )}
    </div>
  );
}
