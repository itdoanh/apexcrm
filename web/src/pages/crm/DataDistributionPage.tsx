import { useMemo } from "react";
import { useOrgNodes } from "@/entities/org/api";
import {
  useDistributionPolicies,
  useEffectivePolicy,
  ROUTING_MODE_LABEL,
} from "@/entities/distribution/api";
import { Badge } from "@/shared/ui/Badge";
import { Card, CardHeader, Inset } from "@/shared/ui/Card";
import { EmptyState } from "@/shared/ui/EmptyState";
import { Icon } from "@/shared/ui/Icon";
import { SkeletonRegion, SkeletonTable } from "@/shared/ui/Skeleton";

/**
 * Trinh Phan bo data cho nhan vien CRM (docs/03 muc 2, docs/07 §7.3).
 *
 * Man hinh nay CHI DOC. Cau hinh chinh sach phan bo thuoc ve System Admin
 * Portal (`/admin/distribution`) — nguyen tac tach cong, nhan vien CRM khong
 * sua cau hinh cua toan he thong.
 *
 * Nhan vien can biet data cua minh se duoc chia nhu the nao, nen man hinh
 * nay trang ban "chinh sach hieu luc" cho pham vi cua nguoi goi: che do phan
 * bo, cap nhan data, va cac cap bi cap tren khoa.
 */

/** Ten hien thi cua tung cap. */
const LEVEL_LABEL: Record<number, string> = {
  1: "L1 · Tổng Giám đốc",
  2: "L2 · Phó Tổng Giám đốc",
  3: "L3 · Trưởng phòng",
  4: "L4 · Trưởng nhóm",
  5: "L5 · Nhân viên chính",
  6: "L6 · Nhân viên",
};

export function DataDistributionPage() {
  const nodesQuery = useOrgNodes();
  const policiesQuery = useDistributionPolicies();

  const nodes = nodesQuery.data ?? [];
  const policies = policiesQuery.data ?? [];

  // Chinh sach hieu luc cho nguon 0 (tất cả nguồn) — đây là chinh sach
  // áp dụng chung, dung cho nhan vien xem "data cua toi se di dau".
  const effectiveQuery = useEffectivePolicy(0);
  const effective = effectiveQuery.data;

  const nodeName = useMemo(() => {
    const map = new Map<number, string>();
    for (const n of nodes) {
      map.set(n.id, n.node_name);
    }
    return map;
  }, [nodes]);

  return (
    <div className="flex flex-col gap-4">
      <header>
        <h1 className="text-page-title text-[var(--text-primary)]">
          Phân bổ data
        </h1>
        <p className="text-body-comfortable mt-1 text-[var(--text-muted)]">
          Cách data được chia trong nhánh của bạn. Cấu hình chính sách do
          quản trị hệ thống thực hiện.
        </p>
      </header>

      {/* Chinh sach hieu luc cho pham vi nguoi goi */}
      <section aria-labelledby="chinh-sach-hieu-luc">
        <Card>
          <CardHeader
            title="Chính sách đang áp dụng"
            description="Chính sách hiệu lực cho phạm vi của bạn"
          />

          <div className="mt-4">
            {effectiveQuery.isPending ? (
              <SkeletonRegion label="Đang tải chính sách">
                <div className="flex flex-col gap-3">
                  {Array.from({ length: 4 }, (_, i) => (
                    <div
                      key={i}
                      className="flex justify-between gap-3 border-b border-[var(--border-subtle)] pb-3 last:border-0"
                    >
                      <span className="skeleton-line block h-3 w-24" />
                      <span className="skeleton-line block h-3 w-32" />
                    </div>
                  ))}
                </div>
              </SkeletonRegion>
            ) : effective === undefined ? (
              <EmptyState
                title="Không đọc được chính sách"
                description="Chưa đọc được chính sách đang áp dụng. Thử tải lại trang hoặc liên hệ quản trị hệ thống."
                icon={<Icon name="alert-circle" size={20} />}
              />
            ) : effective.policy === null ? (
              <EmptyState
                title="Chưa có chính sách phân bổ"
                description="Chưa có chính sách phân bổ nào cho phạm vi của bạn. Data được giữ nguyên ở cấp hiện tại."
                icon={<Icon name="git-branch" size={20} />}
              />
            ) : (
              <dl className="flex flex-col">
                <div className="flex items-center justify-between gap-3 border-b border-[var(--border-subtle)] py-3 first:pt-0">
                  <dt className="text-body-comfortable text-[var(--text-muted)]">
                    Chế độ
                  </dt>
                  <dd className="text-body-comfortable text-[var(--text-primary)]">
                    <Badge tone="info">
                      {ROUTING_MODE_LABEL[effective.policy.routing_mode]}
                    </Badge>
                  </dd>
                </div>
                <div className="flex items-center justify-between gap-3 border-b border-[var(--border-subtle)] py-3">
                  <dt className="text-body-comfortable text-[var(--text-muted)]">
                    Cấp nhận data
                  </dt>
                  <dd className="numeric text-body-comfortable text-[var(--text-primary)]">
                    L{effective.policy.target_level} ·{" "}
                    {LEVEL_LABEL[effective.policy.target_level] ?? ""}
                  </dd>
                </div>
                <div className="flex items-center justify-between gap-3 border-b border-[var(--border-subtle)] py-3">
                  <dt className="text-body-comfortable text-[var(--text-muted)]">
                    Cấp bị khóa
                  </dt>
                  <dd className="numeric text-body-comfortable text-[var(--text-primary)]">
                    {effective.policy.locked_levels.length === 0
                      ? "—"
                      : effective.policy.locked_levels
                          .map((l) => `L${l}`)
                          .join(", ")}
                  </dd>
                </div>
                <div className="flex items-center justify-between gap-3 py-3 last:pb-0">
                  <dt className="text-body-comfortable text-[var(--text-muted)]">
                    Tình trạng
                  </dt>
                  <dd className="text-body-comfortable text-[var(--text-primary)]">
                    <span
                      className={
                        effective.locked_by_ancestor
                          ? "text-[var(--danger)]"
                          : "text-[var(--text-secondary)]"
                      }
                    >
                      {effective.locked_by_ancestor
                        ? `Bị cấp trên khóa (${effective.reason})`
                        : effective.reason}
                    </span>
                  </dd>
                </div>
              </dl>
            )}
          </div>
        </Card>
      </section>

      {/* Bang chinh sach trong pham vi */}
      <section aria-labelledby="bang-chinh-sach">
        <Card padding="none">
          <div className="p-4 pb-0">
            <CardHeader
              title={`Chính sách trong phạm vi bạn thấy (${policies.length})`}
              description="Chỉ đọc — quyền cấu hình thuộc System Admin Portal"
            />
          </div>

          <div className="mt-4">
            {policiesQuery.isPending ? (
              <SkeletonRegion label="Đang tải danh sách chính sách">
                <SkeletonTable rows={5} columns={5} />
              </SkeletonRegion>
            ) : policies.length === 0 ? (
              <div className="p-4">
                <EmptyState
                  title="Không có chính sách phân bổ"
                  description="Không có chính sách phân bổ nào trong phạm vi của bạn."
                  icon={<Icon name="git-branch" size={20} />}
                />
              </div>
            ) : (
              <Inset className="rounded-none border-x-0 border-b-0">
                <div className="overflow-x-auto">
                  <table className="w-full border-collapse text-body-compact">
                    <thead>
                      <tr className="bg-[var(--bg-inset)] text-left text-[var(--text-muted)]">
                        <th className="px-3 py-2 font-medium">Phạm vi</th>
                        <th className="px-3 py-2 font-medium">Nguồn</th>
                        <th className="px-3 py-2 font-medium">Chế độ</th>
                        <th className="px-3 py-2 font-medium">Cấp đích</th>
                        <th className="px-3 py-2 font-medium">Cấp bị khóa</th>
                      </tr>
                    </thead>
                    <tbody>
                      {policies.map((p) => (
                        <tr
                          key={p.id}
                          className="border-t border-[var(--border-subtle)] hover:bg-[var(--bg-inset)]"
                          style={{ height: "var(--table-row-height)" }}
                        >
                          <td className="px-3 py-2">
                            <span className="block text-[var(--text-primary)]">
                              {nodeName.get(p.scope_org_node_id) ??
                                `#${p.scope_org_node_id}`}
                            </span>
                            <span className="numeric block text-[var(--text-muted)]">
                              {p.scope_org_path}
                            </span>
                          </td>
                          <td className="numeric px-3 py-2">
                            {p.source_id === 0 ? "Tất cả" : p.source_id}
                          </td>
                          <td className="px-3 py-2">
                            <span className="flex flex-wrap items-center gap-1.5">
                              <Badge tone="info">
                                {ROUTING_MODE_LABEL[p.routing_mode]}
                              </Badge>
                              {!p.is_active ? (
                                <Badge tone="neutral">Đã tắt</Badge>
                              ) : null}
                            </span>
                          </td>
                          <td className="numeric px-3 py-2">L{p.target_level}</td>
                          <td className="numeric px-3 py-2">
                            {p.locked_levels.length === 0
                              ? "—"
                              : p.locked_levels.map((l) => `L${l}`).join(", ")}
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
  );
}
