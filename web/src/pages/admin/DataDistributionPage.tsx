import { useMemo, useState } from "react";
import { useOrgNodes, functionLabel } from "@/entities/org/api";
import {
  useDistributionPolicies,
  useEffectivePolicy,
  useSavePolicy,
  useDeletePolicy,
  ROUTING_MODE_LABEL,
  ROUTING_MODE_HINT,
  type RoutingMode,
} from "@/entities/distribution/api";
import { Badge } from "@/shared/ui/Badge";
import { Button } from "@/shared/ui/Button";
import { Card, CardHeader, Inset } from "@/shared/ui/Card";
import { EmptyState } from "@/shared/ui/EmptyState";
import { Icon } from "@/shared/ui/Icon";
import { Input } from "@/shared/ui/Input";
import { SkeletonRegion, SkeletonTable } from "@/shared/ui/Skeleton";
import { toast } from "@/shared/ui/toast-store";

/**
 * Trinh phan bo Data & Khoa xuyen tang (docs/03 muc 2, docs/07 §7.7).
 *
 * Man hinh nay gom hai phan:
 *  - Bang chinh sach: danh sach chinh sach theo nut pham vi va nguon.
 *  - Ban cau hinh: chon che do phan bo, cap dich, cap bi khoa va trong so.
 *
 * Co "khoa xuyen tang" theo nghiaa: cap tren khoa cap cua nguoi goi bang
 * cach liet ke cap do trong `locked_levels`. Khi do nguoi goi chi doc, khong
 * sua duoc, va UI hien thi ro ly do.
 *
 * Khung thiet ke UI/UX Phan 4: dung bo cuc "Bang + Panel cau hinh" voi
 * panel ben phai dinh sticky de luon nhin thay khi cuon bang chinh sach.
 */

/** Cac cap bay toc (L1..L6). */
const LEVELS = [1, 2, 3, 4, 5, 6] as const;

/** Ten hien thi cua tung cap. */
const LEVEL_LABEL: Record<number, string> = {
  1: "L1 · Tong Giam doc",
  2: "L2 · Pho Tong Giam doc",
  3: "L3 · Truong phong",
  4: "L4 · Truong nhom",
  5: "L5 · Nhan vien chinh",
  6: "L6 · Nhan vien",
};

/** Cac che do phan bo theo thu tu hien thi. */
const MODES: RoutingMode[] = [
  "AUTO_ROUND_ROBIN",
  "AUTO_WEIGHTED",
  "MANUAL",
  "DIRECT_PASSTHROUGH",
];

/** Lop chon mau cho cac che do phan bo. */
const MODE_TONE: Record<RoutingMode, "info" | "accent" | "neutral" | "warning"> = {
  AUTO_ROUND_ROBIN: "info",
  AUTO_WEIGHTED: "accent",
  MANUAL: "neutral",
  DIRECT_PASSTHROUGH: "warning",
};

export function DataDistributionPage() {
  const nodesQuery = useOrgNodes();
  const policiesQuery = useDistributionPolicies();
  const save = useSavePolicy();
  const remove = useDeletePolicy();

  const nodes = nodesQuery.data ?? [];

  const [scopeNodeId, setScopeNodeId] = useState<number | null>(null);
  const [sourceId, setSourceId] = useState(0);
  const [mode, setMode] = useState<RoutingMode>("AUTO_ROUND_ROBIN");
  const [targetLevel, setTargetLevel] = useState(5);
  const [lockedLevels, setLockedLevels] = useState<number[]>([]);
  const [allowSubordinate, setAllowSubordinate] = useState(false);
  const [isActive, setIsActive] = useState(true);
  const [weights, setWeights] = useState<Record<number, number>>({});

  // Chinh sach hieu luc cho nguon dang chon. Backend tinh quyen sua theo cap
  // bac, nen frontend khong tu quyet dinh.
  const effectiveQuery = useEffectivePolicy(sourceId);
  const effective = effectiveQuery.data;

  const scopeNode = useMemo(
    () => nodes.find((n) => n.id === scopeNodeId) ?? null,
    [nodes, scopeNodeId],
  );

  // Cac nut con cua nut pham vi, dung lam danh sach nút dich.
  const childNodes = useMemo(() => {
    if (scopeNode === null) return [];
    return nodes.filter(
      (n) =>
        n.org_path !== scopeNode.org_path &&
        n.org_path.startsWith(`${scopeNode.org_path}.`),
    );
  }, [nodes, scopeNode]);

  const policies = policiesQuery.data ?? [];

  const handleSave = () => {
    if (scopeNodeId === null) {
      toast.danger("Chưa đủ thông tin", "Chọn một nút phạm vi trước khi lưu.");
      return;
    }
    const targets =
      mode === "AUTO_WEIGHTED"
        ? childNodes.map((n) => ({
            node_id: n.id,
            weight: weights[n.id] ?? 1,
          }))
        : [];
    save.mutate(
      {
        scope_org_node_id: scopeNodeId,
        source_id: sourceId,
        routing_mode: mode,
        target_level: targetLevel,
        locked_levels: lockedLevels,
        allow_subordinate_auto_mode: allowSubordinate,
        is_active: isActive,
        targets,
      },
      {
        onSuccess: () => toast.success("Đã lưu chính sách phân bổ"),
        onError: (err) =>
          toast.danger(
            "Không lưu được chính sách",
            err instanceof Error ? err.message : "Vui lòng thử lại.",
          ),
      },
    );
  };

  const handleDelete = (id: number) => {
    remove.mutate(id, {
      onSuccess: () => toast.success("Đã xoá chính sách"),
      onError: (err) =>
        toast.danger(
          "Không xoá được chính sách",
          err instanceof Error ? err.message : "Vui lòng thử lại.",
        ),
    });
  };

  /** Nap lai bang cau hinh tu chinh sach dang chon trong bang. */
  const loadIntoForm = (policyId: number) => {
    const p = policies.find((item) => item.id === policyId);
    if (p === undefined) return;
    setScopeNodeId(p.scope_org_node_id);
    setSourceId(p.source_id);
    setMode(p.routing_mode);
    setTargetLevel(p.target_level);
    setLockedLevels(p.locked_levels);
    setAllowSubordinate(p.allow_subordinate_auto_mode);
    setIsActive(p.is_active);
    const next: Record<number, number> = {};
    for (const t of p.targets) next[t.node_id] = t.weight;
    setWeights(next);
  };

  const canEdit = effective?.can_edit ?? true;

  return (
    <div className="flex flex-col gap-4">
      <header>
        <h1 className="text-page-title text-[var(--text-primary)]">
          Phân bổ Data &amp; Khóa Xuyên tầng
        </h1>
        <p className="text-body-comfortable mt-1 text-[var(--text-muted)]">
          Cấu hình nơi data dừng lại và nơi tiếp tục đi. Cấp trên có thể khóa
          cấp của cấp dưới để ngăn sửa cấu hình cục bộ.
        </p>
      </header>

      <div className="grid min-h-0 grid-cols-1 gap-4 xl:grid-cols-[minmax(0,1fr)_26rem]">
        {/* Bang chinh sach */}
        <section aria-labelledby="bang-chinh-sach">
          <Card padding="none">
            <div className="p-4 pb-0">
              <CardHeader
                title={`Chính sách hiện có (${policies.length})`}
                description="Chọn một chính sách để nạp vào bảng cấu hình bên phải"
              />
            </div>

            <div className="mt-4">
              {policiesQuery.isPending ? (
                <SkeletonRegion label="Đang tải danh sách chính sách">
                  <SkeletonTable rows={6} columns={5} />
                </SkeletonRegion>
              ) : policies.length === 0 ? (
                <div className="p-4">
                  <EmptyState
                    title="Chưa có chính sách phân bổ nào"
                    description="Dùng bảng cấu hình bên phải để tạo chính sách đầu tiên cho một nút tổ chức."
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
                          <th className="px-3 py-2 font-medium">Thao tác</th>
                        </tr>
                      </thead>
                      <tbody>
                        {policies.map((p) => {
                          const node = nodes.find((n) => n.id === p.scope_org_node_id);
                          return (
                            <tr
                              key={p.id}
                              className="border-t border-[var(--border-subtle)] hover:bg-[var(--bg-inset)]"
                              style={{ height: "var(--table-row-height)" }}
                            >
                              <td className="px-3 py-2">
                                <span className="block text-[var(--text-primary)]">
                                  {node?.node_name ?? `#${p.scope_org_node_id}`}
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
                                  <Badge tone={MODE_TONE[p.routing_mode]}>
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
                              <td className="px-3 py-2">
                                <span className="flex gap-1.5">
                                  <Button
                                    size="sm"
                                    variant="outline"
                                    onClick={() => loadIntoForm(p.id)}
                                  >
                                    Sửa
                                  </Button>
                                  <Button
                                    size="sm"
                                    variant="ghost"
                                    onClick={() => handleDelete(p.id)}
                                  >
                                    Xoá
                                  </Button>
                                </span>
                              </td>
                            </tr>
                          );
                        })}
                      </tbody>
                    </table>
                  </div>
                </Inset>
              )}
            </div>
          </Card>
        </section>

        {/* Ban cau hinh */}
        <section aria-labelledby="ban-cau-hinh">
          <Card className="xl:sticky xl:top-4">
            <CardHeader
              title="Cấu hình chính sách"
              description="Điều chỉnh rồi lưu — thay đổi có hiệu lực ngay"
            />

            {effective !== undefined ? (
              <div
                className="mt-3 flex items-start gap-2 rounded-[var(--radius-control)] border border-[var(--border-subtle)] bg-[var(--bg-inset)] p-3"
                role={effective.locked_by_ancestor ? "alert" : "status"}
              >
                <Icon
                  name={effective.locked_by_ancestor ? "lock" : "info"}
                  size={16}
                  className={
                    effective.locked_by_ancestor
                      ? "text-[var(--danger)]"
                      : "text-[var(--text-muted)]"
                  }
                />
                <p className="text-body-compact text-[var(--text-secondary)]">
                  {effective.reason}
                </p>
              </div>
            ) : null}

            <div className="mt-4 flex flex-col gap-4">
              <label className="flex flex-col gap-1.5">
                <span className="text-body-compact font-medium text-[var(--text-secondary)]">
                  Nút phạm vi (nơi áp dụng chính sách)
                </span>
                <select
                  value={scopeNodeId ?? ""}
                  onChange={(e) => setScopeNodeId(Number(e.target.value) || null)}
                  className="h-[var(--input-height-md)] rounded-[var(--radius-control)] border border-[var(--border-strong)] bg-[var(--bg-surface)] px-3 text-body-comfortable text-[var(--text-primary)]"
                >
                  <option value="">— Chọn nút —</option>
                  {nodes.map((node) => (
                    <option key={node.id} value={node.id}>
                      {node.node_name} ({functionLabel(node.department_function)}) ·{" "}
                      {node.org_path}
                    </option>
                  ))}
                </select>
              </label>

              <label className="flex flex-col gap-1.5">
                <span className="text-body-compact font-medium text-[var(--text-secondary)]">
                  Nguồn (0 = tất cả nguồn)
                </span>
                <Input
                  type="number"
                  min={0}
                  value={sourceId}
                  onChange={(e) =>
                    setSourceId(Math.max(0, Number(e.target.value) || 0))
                  }
                  className="numeric max-w-[8rem]"
                />
              </label>

              <label className="flex flex-col gap-1.5">
                <span className="text-body-compact font-medium text-[var(--text-secondary)]">
                  Chế độ phân bổ
                </span>
                <select
                  value={mode}
                  onChange={(e) => setMode(e.target.value as RoutingMode)}
                  className="h-[var(--input-height-md)] rounded-[var(--radius-control)] border border-[var(--border-strong)] bg-[var(--bg-surface)] px-3 text-body-comfortable text-[var(--text-primary)]"
                >
                  {MODES.map((m) => (
                    <option key={m} value={m}>
                      {ROUTING_MODE_LABEL[m]}
                    </option>
                  ))}
                </select>
                <span className="text-body-compact text-[var(--text-muted)]">
                  {ROUTING_MODE_HINT[mode]}
                </span>
              </label>

              <label className="flex flex-col gap-1.5">
                <span className="text-body-compact font-medium text-[var(--text-secondary)]">
                  Cấp nhận data
                </span>
                <select
                  value={targetLevel}
                  onChange={(e) => setTargetLevel(Number(e.target.value))}
                  className="h-[var(--input-height-md)] rounded-[var(--radius-control)] border border-[var(--border-strong)] bg-[var(--bg-surface)] px-3 text-body-comfortable text-[var(--text-primary)]"
                >
                  {LEVELS.map((l) => (
                    <option key={l} value={l}>
                      {LEVEL_LABEL[l]}
                    </option>
                  ))}
                </select>
              </label>

              <fieldset className="flex flex-col gap-2">
                <legend className="text-body-compact font-medium text-[var(--text-secondary)]">
                  Khóa cấp (cấp bị cấp trên khóa)
                </legend>
                <div className="flex flex-wrap gap-2">
                  {LEVELS.map((l) => {
                    const checked = lockedLevels.includes(l);
                    return (
                      <button
                        key={l}
                        type="button"
                        aria-pressed={checked}
                        onClick={() =>
                          setLockedLevels((prev) =>
                            checked
                              ? prev.filter((x) => x !== l)
                              : [...prev, l].sort((a, b) => a - b),
                          )
                        }
                        className={[
                          "numeric h-8 min-w-11 rounded-full border px-3 text-body-compact transition-colors",
                          checked
                            ? "border-transparent bg-[var(--accent)] text-white"
                            : "border-[var(--border-strong)] bg-[var(--bg-surface)] text-[var(--text-secondary)] hover:border-[var(--accent)]",
                        ].join(" ")}
                      >
                        L{l}
                      </button>
                    );
                  })}
                </div>
              </fieldset>

              <div className="flex flex-col gap-2.5">
                <label className="flex cursor-pointer items-start gap-2.5">
                  <input
                    type="checkbox"
                    checked={allowSubordinate}
                    onChange={(e) => setAllowSubordinate(e.target.checked)}
                    className="mt-0.5 h-4 w-4 accent-[var(--accent)]"
                  />
                  <span className="text-body-comfortable text-[var(--text-secondary)]">
                    Cho phép cấp đích tự bật chế độ tự động
                  </span>
                </label>

                <label className="flex cursor-pointer items-start gap-2.5">
                  <input
                    type="checkbox"
                    checked={isActive}
                    onChange={(e) => setIsActive(e.target.checked)}
                    className="mt-0.5 h-4 w-4 accent-[var(--accent)]"
                  />
                  <span className="text-body-comfortable text-[var(--text-secondary)]">
                    Chính sách còn hiệu lực
                  </span>
                </label>
              </div>

              {mode === "AUTO_WEIGHTED" ? (
                <fieldset className="flex flex-col gap-2">
                  <legend className="text-body-compact font-medium text-[var(--text-secondary)]">
                    Trọng số nút đích
                  </legend>
                  {childNodes.length === 0 ? (
                    <p className="text-body-compact text-[var(--text-muted)]">
                      Nút phạm vi chưa có nhánh con nào.
                    </p>
                  ) : (
                    childNodes.map((n) => (
                      <label
                        key={n.id}
                        className="flex items-center justify-between gap-2"
                      >
                        <span className="text-body-comfortable text-[var(--text-secondary)]">
                          {n.node_name}
                        </span>
                        <Input
                          type="number"
                          min={1}
                          max={1000}
                          value={weights[n.id] ?? 1}
                          onChange={(e) =>
                            setWeights((prev) => ({
                              ...prev,
                              [n.id]: Math.max(
                                1,
                                Math.min(1000, Number(e.target.value) || 1),
                              ),
                            }))
                          }
                          className="numeric max-w-[6rem]"
                        />
                      </label>
                    ))
                  )}
                </fieldset>
              ) : null}

              <Button
                variant="primary"
                disabled={save.isPending || !canEdit}
                onClick={handleSave}
                className="self-start"
              >
                {save.isPending ? "Đang lưu…" : "Lưu chính sách"}
              </Button>
              {!canEdit ? (
                <p className="text-body-compact text-[var(--text-muted)]">
                  Bạn không có quyền sửa cấu hình này ở cấp hiện tại.
                </p>
              ) : null}
            </div>
          </Card>
        </section>
      </div>
    </div>
  );
}
