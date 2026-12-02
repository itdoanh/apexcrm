import { useCallback, useEffect, useMemo, useState } from "react";
import {
  adminCreateTreeSlaRule,
  adminCreateTreeStatus,
  adminDeleteTreeNotifyPolicy,
  adminDeleteTreeDistributionPolicy,
  adminGetNodeCapabilities,
  adminGetTreeFunnel,
  adminGetUserCapabilities,
  adminListTreeCommissions,
  adminListTreeDistributionPolicies,
  adminListTreeLeads,
  adminListTreeNodes,
  adminListTreeNotifyPolicies,
  adminListTreeSlaRules,
  adminListTreeStatuses,
  adminListTreeUsers,
  adminSetNodeCapability,
  adminSetNodeFeatureFlag,
  adminSetTreeBootstrap,
  adminSetTreeNotifyPolicy,
  adminSetUserCapability,
  adminUpdateTreeSlaRule,
  adminUpdateTreeStatus,
  adminUpsertTreeDistributionPolicy,
  type AdminDistributionPolicy,
  type AdminTreeCommission,
  type AdminTreeFunnel,
  type AdminTreeLead,
  type AdminTreeNode,
  type AdminTreeNotifyPolicy,
  type AdminTreeSlaRule,
  type AdminTreeStatus,
  type AdminTreeUser,
  type NodeCapabilityView,
  type UserCapabilityView,
} from "@/features/auth/admin-api";
import { capabilityLabel } from "@/entities/org/capability";
import { Badge } from "@/shared/ui/Badge";
import { Button } from "@/shared/ui/Button";
import { Card, CardHeader, Inset } from "@/shared/ui/Card";
import { EmptyState } from "@/shared/ui/EmptyState";
import { Icon } from "@/shared/ui/Icon";
import { Input } from "@/shared/ui/Input";
import { SkeletonRegion } from "@/shared/ui/Skeleton";
import { Tabs } from "@/shared/ui/Tabs";
import { toast } from "@/shared/ui/toast-store";

/**
 * BẢNG QUẢN TRỊ CHI TIẾT TỪNG CÂY TỔ CHỨC (System Admin).
 *
 * Yêu cầu của PO (phiên 37): "admin phải có phần setup tất cả mọi chức năng
 * như tổng giám đốc nhưng còn cần phải đầy đủ, chi tiết, nhiều hơn. Admin cũng
 * tùy chỉnh được mọi cây, thông số như của tổng giám đốc".
 *
 * Khác biệt cốt lõi so với cổng của Tổng Giám Đốc (`/admin/*`):
 *
 *   - Tổng Giám Đốc chỉ thấy và sửa được CÔNG TY CỦA MÌNH, và trong phạm vi
 *     nhánh của mình ở các cấp dưới.
 *   - System Admin thấy và sửa được MỌI CÂY, MỌI NHÁNH, không bị giới hạn.
 *
 * Mọi thao tác ở đây đều ghi nhật ký với `admin_id` là tài khoản quản trị
 * thật, nên nhật ký không ghi sai người thực hiện.
 */

/** Các khoá cờ tính năng hợp lệ (khớp `domain.FeatureKeys` ở backend). */
const FEATURE_KEYS = [
  { key: "INTERNAL_MESSAGING", label: "Nhắn tin nội bộ" },
  { key: "DIRECT_CHAT_BY_CODE", label: "Nhắn tin 1-1 theo mã nhân viên" },
  { key: "CREATE_CUSTOM_GROUP", label: "Tạo nhóm chat đa nhân sự" },
  { key: "OCR_BIEND_LAI", label: "OCR biên lai" },
  { key: "WEBGPU_CHARTS", label: "Biểu đồ tăng tốc WebGPU" },
] as const;

/** Các chế độ phân bổ hợp lệ (khớp `domain.RoutingModes` ở backend). */
const ROUTING_MODES = [
  { value: "MANUAL", label: "Chia tay — giữ ở hộp chờ" },
  { value: "AUTO_ROUND_ROBIN", label: "Tự động chia vòng" },
  { value: "AUTO_WEIGHTED", label: "Tự động chia theo tỷ lệ" },
  { value: "DIRECT_PASSTHROUGH", label: "Xuyên tầng" },
] as const;

type TabKey =
  | "tree"
  | "capability"
  | "distribution"
  | "people"
  | "workflow"
  | "data"
  | "notify";

export function SystemAdminTreePanel({
  treeId,
  treeName,
}: {
  treeId: number;
  treeName: string;
}) {
  const [tab, setTab] = useState<TabKey>("tree");

  return (
    <div className="flex flex-col gap-4">
      <Tabs
        items={[
          { key: "tree", label: "Cây tổ chức" },
          { key: "capability", label: "Ma trận quyền" },
          { key: "distribution", label: "Phân bổ data" },
          { key: "people", label: "Nhân sự" },
          { key: "workflow", label: "Trạng thái & SLA" },
          { key: "data", label: "Lead & Hoa hồng" },
          { key: "notify", label: "Thông báo" },
        ]}
        active={tab}
        onChange={(key) => setTab(key as TabKey)}
      />

      {tab === "tree" ? <TreeStudio treeId={treeId} /> : null}
      {tab === "capability" ? (
        <CapabilityStudio treeId={treeId} treeName={treeName} />
      ) : null}
      {tab === "distribution" ? (
        <DistributionStudio treeId={treeId} treeName={treeName} />
      ) : null}
      {tab === "people" ? <PersonnelStudio treeId={treeId} /> : null}
      {tab === "workflow" ? (
        <WorkflowStudio treeId={treeId} treeName={treeName} />
      ) : null}
      {tab === "data" ? <DataStudio treeId={treeId} treeName={treeName} /> : null}
      {tab === "notify" ? <NotifyStudio treeId={treeId} treeName={treeName} /> : null}
    </div>
  );
}

// ---------------------------------------------------------------------------
// Cây tổ chức: xem toàn cây, bật/tắt cờ tính năng theo nút, chế độ khởi tạo.
// ---------------------------------------------------------------------------

function TreeStudio({ treeId }: { treeId: number }) {
  const [nodes, setNodes] = useState<AdminTreeNode[] | null>(null);
  const [loi, setLoi] = useState<string | null>(null);
  const [nodeIdChon, setNodeIdChon] = useState<number | null>(null);
  const [dangTat, setDangTat] = useState<string | null>(null);
  const [bootstrap, setBootstrap] = useState<boolean | null>(null);
  const [dangDoiBootstrap, setDangDoiBootstrap] = useState(false);

  const nap = useCallback(async (): Promise<void> => {
    try {
      setNodes(await adminListTreeNodes(treeId));
      setLoi(null);
    } catch (err) {
      setLoi(
        err instanceof Error ? err.message : "Không tải được cây tổ chức.",
      );
      setNodes([]);
    }
  }, [treeId]);

  useEffect(() => {
    void nap();
  }, [nap]);

  // Chọn nút gốc mặc định: nút đầu tiên trong danh sách.
  useEffect(() => {
    const dau = nodes?.[0];
    if (dau !== undefined && nodeIdChon === null) {
      setNodeIdChon(dau.id);
    }
  }, [nodes, nodeIdChon]);

  const nodeChon = useMemo(
    () => nodes?.find((n) => n.id === nodeIdChon) ?? null,
    [nodes, nodeIdChon],
  );

  const doiCo = useCallback(
    async (key: string, enabled: boolean): Promise<void> => {
      if (nodeIdChon === null) return;
      setDangTat(key);
      try {
        await adminSetNodeFeatureFlag(treeId, nodeIdChon, key, enabled);
        toast.success(
          enabled
            ? `Đã bật cờ "${key}" cho nhánh đang chọn.`
            : `Đã tắt cờ "${key}" cho nhánh đang chọn.`,
        );
      } catch (err) {
        toast.danger(
          "Không lưu được cờ tính năng",
          err instanceof Error ? err.message : "Vui lòng thử lại.",
        );
      } finally {
        setDangTat(null);
      }
    },
    [treeId, nodeIdChon],
  );

  const doiBootstrap = useCallback(async (): Promise<void> => {
    const next = bootstrap === true ? false : true;
    setDangDoiBootstrap(true);
    try {
      await adminSetTreeBootstrap(treeId, next);
      setBootstrap(next);
      toast.success(
        next
          ? "Đã bật chế độ khởi tạo: CEO tự tạo và tự duyệt cấp dưới khi nhánh còn trống."
          : "Đã tắt chế độ khởi tạo của cây.",
      );
    } catch (err) {
      toast.danger(
        "Không đổi được chế độ khởi tạo",
        err instanceof Error ? err.message : "Vui lòng thử lại.",
      );
    } finally {
      setDangDoiBootstrap(false);
    }
  }, [bootstrap, treeId]);

  if (nodes === null) {
    return (
      <SkeletonRegion label="Đang tải cây tổ chức">
        <div className="flex flex-col gap-3">
          <span className="skeleton-line block h-6 w-56" />
          <span className="skeleton block h-40 w-full" />
        </div>
      </SkeletonRegion>
    );
  }

  return (
    <div className="flex flex-col gap-4">
      {loi !== null ? (
        <p role="alert" className="text-body-compact text-[var(--danger)]">
          {loi}
        </p>
      ) : null}

      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        {/* Cây tổ chức. */}
        <Card>
          <CardHeader
            title="Cây tổ chức"
            description={`${nodes.length} nút. Chọn một nhánh để tùy chỉnh.`}
            action={
              <Button
                size="sm"
                variant="ghost"
                iconLeft={<Icon name="refresh-cw" size={14} />}
                onClick={() => void nap()}
              >
                Tải lại
              </Button>
            }
          />
          {nodes.length === 0 ? (
            <EmptyState
              title="Cây chưa có nút nào"
              description="Cây tổ chức của công ty này còn trống."
              icon={<Icon name="git-branch" size={20} />}
            />
          ) : (
            <ul className="mt-3 flex flex-col gap-1">
              {nodes.map((node) => {
                const selected = node.id === nodeIdChon;
                const sau = node.org_path.split(".").length - 1;
                return (
                  <li key={node.id}>
                    <button
                      type="button"
                      aria-pressed={selected}
                      onClick={() => setNodeIdChon(node.id)}
                      style={{ paddingLeft: `${sau * 14 + 10}px` }}
                      className={[
                        "flex w-full items-center gap-2 rounded-[var(--radius-control)] py-1.5 pr-2.5 text-left",
                        "text-body-compact transition-colors duration-[var(--duration-fast)]",
                        selected
                          ? "bg-[var(--accent-soft)] text-[var(--accent-text)]"
                          : "text-[var(--text-secondary)] hover:bg-[var(--bg-hover)]",
                      ].join(" ")}
                    >
                      <Icon name="git-branch" size={13} />
                      <span className="truncate font-medium">{node.node_name}</span>
                      <span className="numeric ml-auto shrink-0 opacity-70">
                        {node.headcount}
                      </span>
                    </button>
                  </li>
                );
              })}
            </ul>
          )}
        </Card>

        <div className="flex flex-col gap-4">
          {/* Thông tin nhánh đang chọn. */}
          <Card>
            <CardHeader
              title="Nhánh đang chọn"
              description={
                nodeChon === null
                  ? "Chưa chọn nhánh nào."
                  : `${nodeChon.org_path} · ${nodeChon.department_function}`
              }
            />
            {nodeChon === null ? null : (
              <dl className="mt-3 grid grid-cols-2 gap-x-4 gap-y-3">
                <div>
                  <dt className="text-caption text-[var(--text-muted)]">
                    Tên nút
                  </dt>
                  <dd className="text-body-comfortable text-[var(--text-primary)]">
                    {nodeChon.node_name}
                  </dd>
                </div>
                <div>
                  <dt className="text-caption text-[var(--text-muted)]">
                    Nhân sự
                  </dt>
                  <dd className="numeric text-body-comfortable text-[var(--text-primary)]">
                    {nodeChon.headcount}
                  </dd>
                </div>
                <div className="col-span-2">
                  <dt className="text-caption text-[var(--text-muted)]">
                    Người quản lý
                  </dt>
                  <dd className="text-body-comfortable text-[var(--text-primary)]">
                    {nodeChon.manager_full_name ?? "Chưa có người quản lý"}
                    {nodeChon.manager_employee_code !== undefined ? (
                      <span className="numeric ml-2 text-[var(--text-muted)]">
                        {nodeChon.manager_employee_code}
                      </span>
                    ) : null}
                  </dd>
                </div>
              </dl>
            )}
          </Card>

          {/* Cờ tính năng theo nhánh. */}
          <Card>
            <CardHeader
              title="Cờ tính năng theo nhánh"
              description="Bật/tắt chức năng cho nhánh đang chọn và các nhánh con."
            />
            <ul className="mt-3 flex flex-col">
              {FEATURE_KEYS.map((f) => (
                <li
                  key={f.key}
                  className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--border-subtle)] py-2.5 last:border-0"
                >
                  <div className="min-w-0 flex-1">
                    <p className="text-body-comfortable text-[var(--text-primary)]">
                      {f.label}
                    </p>
                    <p className="numeric text-body-compact text-[var(--text-muted)]">
                      {f.key}
                    </p>
                  </div>
                  <div className="flex items-center gap-2">
                    <Badge tone="neutral" compact>
                      Cần bật ở cả hai đầu
                    </Badge>
                    <Button
                      size="sm"
                      variant="outline"
                      disabled={nodeChon === null}
                      loading={dangTat === f.key}
                      onClick={() => void doiCo(f.key, true)}
                    >
                      Bật
                    </Button>
                  </div>
                </li>
              ))}
            </ul>
          </Card>

          {/* Chế độ khởi tạo của cây. */}
          <Card>
            <CardHeader
              title="Chế độ khởi tạo của cây"
              description="Cho phép CEO tự tạo và tự duyệt nhân sự cấp dưới khi nhánh còn trống. Tắt khi cây đã lập xong."
              action={
                <Button
                  size="sm"
                  variant="outline"
                  loading={dangDoiBootstrap}
                  onClick={() => void doiBootstrap()}
                >
                  {bootstrap === true ? "Tắt" : "Bật"}
                </Button>
              }
            />
            <p className="text-body-compact mt-2 text-[var(--text-muted)]">
              Trạng thái hiện tại:{" "}
              <span className="text-[var(--text-primary)]">
                {bootstrap === null
                  ? "Chưa xác định"
                  : bootstrap
                    ? "Đang bật"
                    : "Đang tắt"}
              </span>
            </p>
          </Card>
        </div>
      </div>
    </div>
  );
}

// ---------------------------------------------------------------------------
// Ma trận quyền: tầng nút tổ chức và tầng tài khoản.
// ---------------------------------------------------------------------------

function CapabilityStudio({
  treeId,
  treeName,
}: {
  treeId: number;
  treeName: string;
}) {
  const [nodes, setNodes] = useState<AdminTreeNode[]>([]);
  const [nodeIdChon, setNodeIdChon] = useState<number | null>(null);
  const [view, setView] = useState<NodeCapabilityView | null>(null);
  const [loiNode, setLoiNode] = useState<string | null>(null);
  const [dangTat, setDangTat] = useState<string | null>(null);

  const [users, setUsers] = useState<AdminTreeUser[]>([]);
  const [userIdChon, setUserIdChon] = useState<string | null>(null);
  const [viewUser, setViewUser] = useState<UserCapabilityView | null>(null);
  const [loiUser, setLoiUser] = useState<string | null>(null);
  const [dangTatUser, setDangTatUser] = useState<string | null>(null);

  useEffect(() => {
    void adminListTreeNodes(treeId).then(setNodes).catch(() => setNodes([]));
    void adminListTreeUsers(treeId).then(setUsers).catch(() => setUsers([]));
  }, [treeId]);

  // Tải trạng thái quyền của nút đang chọn.
  useEffect(() => {
    if (nodeIdChon === null) {
      setView(null);
      return;
    }
    let hieuLuc = true;
    void adminGetNodeCapabilities(treeId, nodeIdChon)
      .then((data) => {
        if (hieuLuc) {
          setView(data);
          setLoiNode(null);
        }
      })
      .catch((err: unknown) => {
        if (hieuLuc) {
          setLoiNode(
            err instanceof Error
              ? err.message
              : "Không tải được quyền của nút.",
          );
          setView(null);
        }
      });
    return () => {
      hieuLuc = false;
    };
  }, [treeId, nodeIdChon]);

  // Tải trạng thái quyền của tài khoản đang chọn.
  useEffect(() => {
    if (userIdChon === null) {
      setViewUser(null);
      return;
    }
    let hieuLuc = true;
    void adminGetUserCapabilities(treeId, userIdChon)
      .then((data) => {
        if (hieuLuc) {
          setViewUser(data);
          setLoiUser(null);
        }
      })
      .catch((err: unknown) => {
        if (hieuLuc) {
          setLoiUser(
            err instanceof Error
              ? err.message
              : "Không tải được quyền của tài khoản.",
          );
          setViewUser(null);
        }
      });
    return () => {
      hieuLuc = false;
    };
  }, [treeId, userIdChon]);

  /**
   * Đổi quyền tại nút.
   *
   * Chu kỳ ba trạng thái: chưa cấu hình (kế thừa) → GRANT → DENY → kế thừa.
   */
  const doiQuyenNut = useCallback(
    async (capability: string, hienTai: string): Promise<void> => {
      if (nodeIdChon === null) return;
      const effect = hienTai === "GRANT" ? "DENY" : "GRANT";
      setDangTat(capability);
      try {
        const data = await adminSetNodeCapability(
          treeId,
          nodeIdChon,
          capability,
          effect,
        );
        setView(data);
        toast.success(
          `Đã ${effect === "GRANT" ? "cấp" : "chặn"} quyền tại nút.`,
        );
      } catch (err) {
        // Backend trả về lý do cụ thể, ví dụ "nút cha chưa có quyền X".
        // Giữ nguyên lý do đó trong thông báo để người quản trị biết cần
        // cấp quyền ở nút cha trước, thay vì phải tự đoán.
        toast.danger(
          "Không lưu được quyền",
          err instanceof Error ? err.message : "Vui lòng thử lại.",
        );
      } finally {
        setDangTat(null);
      }
    },
    [treeId, nodeIdChon],
  );

  const doiQuyenTaiKhoan = useCallback(
    async (capability: string, hienTai: string): Promise<void> => {
      if (userIdChon === null) return;
      const effect = hienTai === "GRANT" ? "DENY" : "GRANT";
      setDangTatUser(capability);
      try {
        const data = await adminSetUserCapability(
          treeId,
          userIdChon,
          capability,
          effect,
        );
        setViewUser(data);
        toast.success(
          `Đã ${effect === "GRANT" ? "cấp" : "chặn"} quyền cho tài khoản.`,
        );
      } catch (err) {
        toast.danger(
          "Không lưu được quyền",
          err instanceof Error ? err.message : "Vui lòng thử lại.",
        );
      } finally {
        setDangTatUser(null);
      }
    },
    [treeId, userIdChon],
  );

  /** Quyền gán trực tiếp tại nút, theo mã quyền. */
  const trucTiepNut = useMemo(() => {
    const map = new Map<string, string>();
    for (const d of view?.direct ?? []) {
      map.set(d.capability, d.effect);
    }
    return map;
  }, [view]);

  /** Quyền gán trực tiếp cho tài khoản, theo mã quyền. */
  const trucTiepTaiKhoan = useMemo(() => {
    const map = new Map<string, string>();
    for (const d of viewUser?.direct ?? []) {
      map.set(d.capability, d.effect);
    }
    return map;
  }, [viewUser]);

  return (
    <div className="flex flex-col gap-4">
      <p className="text-body-compact text-[var(--text-muted)]">
        Quyền của công ty <strong>{treeName}</strong>. Ba tầng: toàn cây (nút
        gốc), theo nút tổ chức và theo tài khoản. Tầng cụ thể hơn ghi đè tầng
        rộng hơn.
      </p>

      <div className="grid grid-cols-1 gap-4 xl:grid-cols-2">
        <Card>
          <CardHeader
            title="Quyền theo nút tổ chức"
            description="Cấu hình tại một nút có hiệu lực với nhánh đó và nhánh con."
          />
          <p className="text-body-compact mt-2 rounded-[var(--radius-control)] bg-[var(--bg-subtle)] p-2.5 text-[var(--text-muted)]">
            Nút chỉ được cấp quyền khi nút cha đã có quyền đó. Muốn mở rộng
            xuống nhánh con, hãy cấp ở nút gốc trước rồi cấp tiếp xuống từng
            cấp.
          </p>
          <div className="mt-3 flex flex-wrap gap-2">
            {nodes.length === 0 ? (
              <p className="text-body-compact text-[var(--text-muted)]">
                Cây chưa có nút nào.
              </p>
            ) : (
              nodes.map((n) => (
                <button
                  key={n.id}
                  type="button"
                  aria-pressed={n.id === nodeIdChon}
                  onClick={() => setNodeIdChon(n.id)}
                  className={[
                    "rounded-[var(--radius-control)] border px-2.5 py-1.5 text-body-compact",
                    "transition-colors duration-[var(--duration-fast)]",
                    n.id === nodeIdChon
                      ? "border-[var(--accent)] bg-[var(--accent-soft)] text-[var(--accent-text)]"
                      : "border-[var(--border-subtle)] text-[var(--text-secondary)] hover:bg-[var(--bg-hover)]",
                  ].join(" ")}
                >
                  {n.node_name}
                </button>
              ))
            )}
          </div>

          {loiNode !== null ? (
            <p role="alert" className="mt-3 text-body-compact text-[var(--danger)]">
              {loiNode}
            </p>
          ) : null}

          {view !== null ? (
            <div className="mt-4">
              <p className="text-caption mb-2 text-[var(--text-muted)]">
                {view.node_name} · {view.org_path}
              </p>
              <ul className="flex flex-col">
                {view.available.map((capability) => {
                  const direct = trucTiepNut.get(capability) ?? "";
                  const inherited = view.effective.find(
                    (g) => g.capability === capability,
                  );
                  const keThua = direct === "" && inherited !== undefined;
                  return (
                    <li
                      key={capability}
                      className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--border-subtle)] py-2.5 last:border-0"
                    >
                      <div className="min-w-0 flex-1">
                        <p className="text-body-comfortable text-[var(--text-primary)]">
                          {capabilityLabel(capability)}
                        </p>
                        <p className="numeric text-body-compact text-[var(--text-muted)]">
                          {capability}
                        </p>
                      </div>
                      <div className="flex items-center gap-2">
                        <Badge
                          tone={
                            direct === "GRANT"
                              ? "success"
                              : direct === "DENY"
                                ? "danger"
                                : keThua
                                  ? "info"
                                  : "neutral"
                          }
                          compact
                        >
                          {direct === "GRANT"
                            ? "Cấp tại nút"
                            : direct === "DENY"
                              ? "Đã chặn"
                              : keThua
                                ? "Kế thừa"
                                : "Chưa cấp"}
                        </Badge>
                        <Button
                          size="sm"
                          variant="outline"
                          loading={dangTat === capability}
                          onClick={() =>
                            void doiQuyenNut(capability, direct)
                          }
                        >
                          {direct === "GRANT" ? "Chặn" : "Cấp"}
                        </Button>
                      </div>
                    </li>
                  );
                })}
              </ul>
            </div>
          ) : null}
        </Card>

        <Card>
          <CardHeader
            title="Quyền theo tài khoản"
            description="Ghi đè quyền kế thừa cho một nhân sự cụ thể."
          />
          <div className="mt-3 flex flex-wrap gap-2">
            {users.length === 0 ? (
              <p className="text-body-compact text-[var(--text-muted)]">
                Công ty chưa có nhân sự nào.
              </p>
            ) : (
              users.map((u) => (
                <button
                  key={u.id}
                  type="button"
                  aria-pressed={u.id === userIdChon}
                  onClick={() => setUserIdChon(u.id)}
                  className={[
                    "rounded-[var(--radius-control)] border px-2.5 py-1.5 text-body-compact",
                    "transition-colors duration-[var(--duration-fast)]",
                    u.id === userIdChon
                      ? "border-[var(--accent)] bg-[var(--accent-soft)] text-[var(--accent-text)]"
                      : "border-[var(--border-subtle)] text-[var(--text-secondary)] hover:bg-[var(--bg-hover)]",
                  ].join(" ")}
                >
                  {u.full_name}
                </button>
              ))
            )}
          </div>

          {loiUser !== null ? (
            <p role="alert" className="mt-3 text-body-compact text-[var(--danger)]">
              {loiUser}
            </p>
          ) : null}

          {viewUser !== null ? (
            <div className="mt-4">
              <p className="text-caption mb-2 text-[var(--text-muted)]">
                {viewUser.full_name} · {viewUser.org_path}
              </p>
              <ul className="flex flex-col">
                {viewUser.available.map((capability) => {
                  const direct = trucTiepTaiKhoan.get(capability) ?? "";
                  const hieuLuc = viewUser.effective[capability] === true;
                  const nguon = viewUser.sources[capability] ?? "default";
                  return (
                    <li
                      key={capability}
                      className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--border-subtle)] py-2.5 last:border-0"
                    >
                      <div className="min-w-0 flex-1">
                        <p className="text-body-comfortable text-[var(--text-primary)]">
                          {capabilityLabel(capability)}
                        </p>
                        <p className="numeric text-body-compact text-[var(--text-muted)]">
                          {capability} · {nguon}
                        </p>
                      </div>
                      <div className="flex items-center gap-2">
                        <Badge
                          tone={
                            direct === "GRANT"
                              ? "success"
                              : direct === "DENY"
                                ? "danger"
                                : hieuLuc
                                  ? "info"
                                  : "neutral"
                          }
                          compact
                        >
                          {direct === "GRANT"
                            ? "Cấp riêng"
                            : direct === "DENY"
                              ? "Đã chặn"
                              : hieuLuc
                                ? "Đang có"
                                : "Không có"}
                        </Badge>
                        <Button
                          size="sm"
                          variant="outline"
                          loading={dangTatUser === capability}
                          onClick={() =>
                            void doiQuyenTaiKhoan(capability, direct)
                          }
                        >
                          {direct === "GRANT" ? "Chặn" : "Cấp"}
                        </Button>
                      </div>
                    </li>
                  );
                })}
              </ul>
            </div>
          ) : null}
        </Card>
      </div>
    </div>
  );
}

// ---------------------------------------------------------------------------
// Phân bổ data: chính sách của cây.
// ---------------------------------------------------------------------------

function DistributionStudio({
  treeId,
  treeName,
}: {
  treeId: number;
  treeName: string;
}) {
  const [policies, setPolicies] = useState<AdminDistributionPolicy[]>([]);
  const [nodes, setNodes] = useState<AdminTreeNode[]>([]);
  const [loi, setLoi] = useState<string | null>(null);
  const [dangTat, setDangTat] = useState<number | null>(null);

  const [nodeId, setNodeId] = useState<string>("");
  const [routingMode, setRoutingMode] = useState<string>("MANUAL");
  const [targetLevel, setTargetLevel] = useState<string>("3");
  const [sourceId, setSourceId] = useState<string>("0");
  const [dangLuu, setDangLuu] = useState(false);

  const nap = useCallback(async (): Promise<void> => {
    try {
      const [list, nodeList] = await Promise.all([
        adminListTreeDistributionPolicies(treeId),
        adminListTreeNodes(treeId),
      ]);
      setPolicies(list);
      setNodes(nodeList);
      setLoi(null);
      const dau = nodeList[0];
      if (dau !== undefined && nodeId === "") {
        setNodeId(String(dau.id));
      }
    } catch (err) {
      setLoi(
        err instanceof Error
          ? err.message
          : "Không tải được chính sách phân bổ.",
      );
      setPolicies([]);
    }
    // `nodeId` không nằm trong phụ thuộc: chỉ dùng để khởi tạo lần đầu.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [treeId]);

  useEffect(() => {
    void nap();
  }, [nap]);

  const luu = useCallback(async (): Promise<void> => {
    const scopeId = Number(nodeId);
    const level = Number(targetLevel);
    const source = Number(sourceId);
    if (!Number.isFinite(scopeId) || scopeId <= 0) {
      toast.danger("Chưa chọn nút phạm vi.");
      return;
    }
    if (!Number.isFinite(level) || level < 1 || level > 6) {
      toast.danger("Cấp đích phải từ 1 đến 6.");
      return;
    }
    setDangLuu(true);
    try {
      await adminUpsertTreeDistributionPolicy(treeId, {
        scope_org_node_id: scopeId,
        source_id: Number.isFinite(source) && source >= 0 ? source : 0,
        routing_mode: routingMode,
        target_level: level,
      });
      toast.success("Đã lưu chính sách phân bổ.");
      await nap();
    } catch (err) {
      toast.danger(
        "Không lưu được chính sách",
        err instanceof Error ? err.message : "Vui lòng thử lại.",
      );
    } finally {
      setDangLuu(false);
    }
  }, [nodeId, targetLevel, sourceId, routingMode, treeId, nap]);

  const xoa = useCallback(
    async (id: number): Promise<void> => {
      setDangTat(id);
      try {
        await adminDeleteTreeDistributionPolicy(treeId, id);
        toast.success("Đã xoá chính sách phân bổ.");
        await nap();
      } catch (err) {
        toast.danger(
          "Không xoá được chính sách",
          err instanceof Error ? err.message : "Vui lòng thử lại.",
        );
      } finally {
        setDangTat(null);
      }
    },
    [treeId, nap],
  );

  return (
    <div className="flex flex-col gap-4">
      <p className="text-body-compact text-[var(--text-muted)]">
        Chính sách phân bổ của công ty <strong>{treeName}</strong>: khoảng bốn
        trăm nơi một lead được chia tay, cờ tính năng và SLA đều dùng chung bộ
        quy tắc này.
      </p>

      {loi !== null ? (
        <p role="alert" className="text-body-compact text-[var(--danger)]">
          {loi}
        </p>
      ) : null}

      <Card>
        <CardHeader
          title="Ghi chính sách"
          description="Ghi lại cùng một cặp (nút phạm vi, nguồn) sẽ cập nhật chính sách cũ thay vì tạo bản ghi trùng."
        />
        <div className="mt-4 grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
          <label className="flex flex-col gap-1.5">
            <span className="text-body-compact font-medium text-[var(--text-secondary)]">
              Nút phạm vi
            </span>
            <select
              value={nodeId}
              onChange={(e) => setNodeId(e.target.value)}
              className="h-[var(--input-height-md)] rounded-[var(--radius-control)] border border-[var(--border-strong)] bg-[var(--bg-surface)] px-3 text-body-comfortable text-[var(--text-primary)] outline-none focus:border-[var(--accent)]"
            >
              {nodes.map((n) => (
                <option key={n.id} value={n.id}>
                  {n.node_name} ({n.org_path})
                </option>
              ))}
            </select>
          </label>

          <label className="flex flex-col gap-1.5">
            <span className="text-body-compact font-medium text-[var(--text-secondary)]">
              Chế độ
            </span>
            <select
              value={routingMode}
              onChange={(e) => setRoutingMode(e.target.value)}
              className="h-[var(--input-height-md)] rounded-[var(--radius-control)] border border-[var(--border-strong)] bg-[var(--bg-surface)] px-3 text-body-comfortable text-[var(--text-primary)] outline-none focus:border-[var(--accent)]"
            >
              {ROUTING_MODES.map((m) => (
                <option key={m.value} value={m.value}>
                  {m.label}
                </option>
              ))}
            </select>
          </label>

          <Input
            id="phan-bo-cap-dich"
            label="Cấp đích"
            type="number"
            min={1}
            max={6}
            value={targetLevel}
            onChange={(e) => setTargetLevel(e.target.value)}
            hint="Cấp bậc nhận data sau khi phân bổ (1–6)."
          />

          <Input
            id="phan-bo-nguon"
            label="Nguồn"
            type="number"
            min={0}
            value={sourceId}
            onChange={(e) => setSourceId(e.target.value)}
            hint="0 = áp dụng cho mọi nguồn."
          />
        </div>

        <div className="mt-4 flex justify-end">
          <Button
            variant="primary"
            loading={dangLuu}
            disabled={nodeId === ""}
            iconLeft={<Icon name="check" size={15} />}
            onClick={() => void luu()}
          >
            Lưu chính sách
          </Button>
        </div>
      </Card>

      <Card>
        <CardHeader
          title="Chính sách hiện có"
          description={`${policies.length} chính sách trong cây.`}
        />
        {policies.length === 0 ? (
          <EmptyState
            title="Chưa có chính sách phân bổ"
            description="Cây dùng mặc định của hệ thống. Dùng biểu mẫu phía trên để tạo chính sách riêng cho công ty."
            icon={<Icon name="shuffle" size={20} />}
          />
        ) : (
          <Inset className="mt-3">
            <ul className="flex flex-col">
              {policies.map((p) => (
                <li
                  key={p.id}
                  className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--border-subtle)] p-3 last:border-0"
                >
                  <div className="min-w-0 flex-1">
                    <p className="text-body-comfortable text-[var(--text-primary)]">
                      {p.scope_org_path} ·{" "}
                      {
                        ROUTING_MODES.find((m) => m.value === p.routing_mode)
                          ?.label ?? p.routing_mode
                      }
                    </p>
                    <p className="numeric text-body-compact text-[var(--text-muted)]">
                      Cấp đích L{p.target_level} · nguồn {p.source_id} ·{" "}
                      {p.is_active ? "Đang hiệu lực" : "Đã tắt"}
                    </p>
                  </div>
                  <div className="flex items-center gap-2">
                    <Badge tone={p.is_active ? "success" : "neutral"} compact>
                      {p.is_active ? "Hiệu lực" : "Đã tắt"}
                    </Badge>
                    <Button
                      size="sm"
                      variant="outline"
                      loading={dangTat === p.id}
                      iconLeft={<Icon name="trash-2" size={13} />}
                      onClick={() => void xoa(p.id)}
                    >
                      Xoá
                    </Button>
                  </div>
                </li>
              ))}
            </ul>
          </Inset>
        )}
      </Card>
    </div>
  );
}

// ---------------------------------------------------------------------------
// Nhân sự: danh sách và cấp quyền nhanh cho tài khoản.
// ---------------------------------------------------------------------------

function PersonnelStudio({ treeId }: { treeId: number }) {
  const [users, setUsers] = useState<AdminTreeUser[]>([]);
  const [loi, setLoi] = useState<string | null>(null);
  const [loc, setLoc] = useState("");

  const nap = useCallback(async (): Promise<void> => {
    try {
      setUsers(await adminListTreeUsers(treeId));
      setLoi(null);
    } catch (err) {
      setLoi(
        err instanceof Error ? err.message : "Không tải được danh sách nhân sự.",
      );
      setUsers([]);
    }
  }, [treeId]);

  useEffect(() => {
    void nap();
  }, [nap]);

  const danhSach = useMemo(() => {
    const q = loc.trim().toLowerCase();
    if (q === "") return users;
    return users.filter(
      (u) =>
        u.full_name.toLowerCase().includes(q) ||
        u.email.toLowerCase().includes(q) ||
        (u.employee_code ?? "").toLowerCase().includes(q),
    );
  }, [users, loc]);

  if (loi !== null) {
    return (
      <p role="alert" className="text-body-compact text-[var(--danger)]">
        {loi}
      </p>
    );
  }

  return (
    <div className="flex flex-col gap-4">
      <Input
        id="loc-nhan-su"
        label="Tìm nhân sự"
        value={loc}
        onChange={(e) => setLoc(e.target.value)}
        placeholder="Tên, email hoặc mã nhân viên"
        iconLeft={<Icon name="search" size={14} />}
      />

      {danhSach.length === 0 ? (
        <Card>
          <EmptyState
            title="Không có nhân sự phù hợp"
            description="Thử từ khoá khác, hoặc kiểm tra lại danh sách nhân sự của công ty."
            icon={<Icon name="users" size={20} />}
          />
        </Card>
      ) : (
        <Inset>
          <ul className="flex flex-col">
            {danhSach.map((u) => (
              <li
                key={u.id}
                className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--border-subtle)] p-3 last:border-0"
              >
                <div className="min-w-0 flex-1">
                  <p className="text-body-comfortable text-[var(--text-primary)]">
                    {u.full_name}
                    {u.employee_code !== undefined && u.employee_code !== "" ? (
                      <span className="numeric ml-2 text-[var(--text-muted)]">
                        {u.employee_code}
                      </span>
                    ) : null}
                  </p>
                  <p className="text-body-compact text-[var(--text-muted)]">
                    {u.email} · {u.org_path}
                  </p>
                </div>
                <div className="flex items-center gap-2">
                  {u.level_code !== undefined && u.level_code !== "" ? (
                    <Badge tone="accent" compact>
                      {u.level_code}
                    </Badge>
                  ) : null}
                  <Badge
                    tone={u.status === "ACTIVE" ? "success" : "warning"}
                    compact
                  >
                    {u.status === "ACTIVE" ? "Đang làm việc" : u.status}
                  </Badge>
                </div>
              </li>
            ))}
          </ul>
        </Inset>
      )}
    </div>
  );
}

// ---------------------------------------------------------------------------
// Trạng thái & SLA: danh mục trạng thái và động cơ SLA của cây.
//
// Cấu hình này thuộc sở hữu của service Lead. IAM làm cầu nối qua credential
// nội bộ, nên ở đây chỉ gọi API quản trị của IAM.
// ---------------------------------------------------------------------------

/** Nhóm trạng thái hợp lệ (khớp `domain.StatusGroup*` ở backend). */
const STATUS_GROUPS = [
  { value: "CONTACT_ATTEMPT", label: "Liên hệ" },
  { value: "QUALIFICATION", label: "Chăm sóc" },
  { value: "CONVERSION", label: "Chuyển đổi" },
] as const;

/** Loại hành động SLA hợp lệ (khớp `domain.SLAAction*` ở backend). */
const SLA_ACTIONS = [
  { value: "NOTIFY_OWNER", label: "Nhắc chủ lead" },
  { value: "NOTIFY_MANAGER", label: "Nhắc quản lý" },
  { value: "AUTO_RETURN_TO_POOL", label: "Tự thu hồi về kho" },
  { value: "ADJUST_HIDDEN_SCORE", label: "Điều chỉnh điểm ẩn" },
] as const;

/** Phạm vi kho đích khi thu hồi (khớp `domain.SLAReturnScope*` ở backend). */
const SLA_RETURN_SCOPES = [
  { value: "TEAM", label: "Cùng nhóm" },
  { value: "DEPT", label: "Cùng phòng ban" },
  { value: "BLOCK", label: "Cùng khối" },
  { value: "TREE", label: "Toàn cây" },
  { value: "COMPANY_ROOT", label: "Gốc công ty" },
] as const;

function WorkflowStudio({
  treeId,
  treeName,
}: {
  treeId: number;
  treeName: string;
}) {
  const [statuses, setStatuses] = useState<AdminTreeStatus[]>([]);
  const [rules, setRules] = useState<AdminTreeSlaRule[]>([]);
  const [loi, setLoi] = useState<string | null>(null);
  const [dangLuu, setDangLuu] = useState(false);

  // Biểu mẫu tạo trạng thái mới.
  const [statusCode, setStatusCode] = useState("");
  const [statusName, setStatusName] = useState("");
  const [statusGroup, setStatusGroup] = useState<string>("CONTACT_ATTEMPT");
  const [statusOrder, setStatusOrder] = useState("0");
  const [statusColor, setStatusColor] = useState("");
  const [statusCounter, setStatusCounter] = useState(false);
  const [statusMaxCounter, setStatusMaxCounter] = useState("3");
  const [statusInterval, setStatusInterval] = useState("0");

  // Biểu mẫu tạo luật SLA mới.
  const [ruleStatusCode, setRuleStatusCode] = useState("");
  const [ruleDuration, setRuleDuration] = useState("60");
  const [ruleAction, setRuleAction] = useState<string>("NOTIFY_OWNER");
  const [ruleScope, setRuleScope] = useState<string>("TEAM");
  const [rulePriority, setRulePriority] = useState("0");
  const [ruleBusinessHours, setRuleBusinessHours] = useState(false);

  const nap = useCallback(async (): Promise<void> => {
    try {
      const [s, r] = await Promise.all([
        adminListTreeStatuses(treeId, true),
        adminListTreeSlaRules(treeId, { includeInactive: true }),
      ]);
      setStatuses(s);
      setRules(r);
      setLoi(null);
    } catch (err) {
      setLoi(
        err instanceof Error
          ? err.message
          : "Không tải được cấu hình trạng thái và SLA.",
      );
      setStatuses([]);
      setRules([]);
    }
  }, [treeId]);

  useEffect(() => {
    void nap();
  }, [nap]);

  const taoTrangThai = useCallback(async (): Promise<void> => {
    const code = statusCode.trim().toUpperCase();
    const name = statusName.trim();
    if (code === "" || name === "") {
      toast.danger("Mã và tên trạng thái là bắt buộc.");
      return;
    }
    setDangLuu(true);
    try {
      await adminCreateTreeStatus(treeId, {
        code,
        name,
        group: statusGroup,
        display_order: Number(statusOrder) || 0,
        display_color: statusColor.trim(),
        is_counter_status: statusCounter,
        max_counter: statusCounter
          ? Number(statusMaxCounter) || 3
          : null,
        min_interval_minutes: Number(statusInterval) || 0,
        is_active: true,
      });
      toast.success(`Đã thêm trạng thái "${name}".`);
      setStatusCode("");
      setStatusName("");
      await nap();
    } catch (err) {
      toast.danger(
        "Không tạo được trạng thái",
        err instanceof Error ? err.message : "Vui lòng thử lại.",
      );
    } finally {
      setDangLuu(false);
    }
  }, [
    treeId,
    statusCode,
    statusName,
    statusGroup,
    statusOrder,
    statusColor,
    statusCounter,
    statusMaxCounter,
    statusInterval,
    nap,
  ]);

  const taoLuật = useCallback(async (): Promise<void> => {
    const code = ruleStatusCode.trim().toUpperCase();
    const duration = Number(ruleDuration);
    if (code === "") {
      toast.danger("Chọn trạng thái mà luật SLA theo dõi.");
      return;
    }
    if (!Number.isFinite(duration) || duration <= 0) {
      toast.danger("Thời gian phải là số phút dương.");
      return;
    }
    setDangLuu(true);
    try {
      await adminCreateTreeSlaRule(treeId, {
        status_code: code,
        duration_minutes: duration,
        business_hours_only: ruleBusinessHours,
        timezone: "Asia/Ho_Chi_Minh",
        action_type: ruleAction,
        return_pool_scope:
          ruleAction === "AUTO_RETURN_TO_POOL" ? ruleScope : "TEAM",
        priority: Number(rulePriority) || 0,
        is_active: true,
      });
      toast.success("Đã thêm luật SLA.");
      await nap();
    } catch (err) {
      toast.danger(
        "Không tạo được luật SLA",
        err instanceof Error ? err.message : "Vui lòng thử lại.",
      );
    } finally {
      setDangLuu(false);
    }
  }, [
    treeId,
    ruleStatusCode,
    ruleDuration,
    ruleAction,
    ruleScope,
    rulePriority,
    ruleBusinessHours,
    nap,
  ]);

  const doiTrangThai = useCallback(
    async (row: AdminTreeStatus, isActive: boolean): Promise<void> => {
      try {
        await adminUpdateTreeStatus(treeId, row.code, { is_active: isActive });
        toast.success(
          isActive
            ? `Đã bật trạng thái "${row.name}".`
            : `Đã ẩn trạng thái "${row.name}".`,
        );
        await nap();
      } catch (err) {
        toast.danger(
          "Không đổi được trạng thái",
          err instanceof Error ? err.message : "Vui lòng thử lại.",
        );
      }
    },
    [treeId, nap],
  );

  const doiLuật = useCallback(
    async (row: AdminTreeSlaRule, isActive: boolean): Promise<void> => {
      try {
        await adminUpdateTreeSlaRule(treeId, row.id, { is_active: isActive });
        toast.success(
          isActive
            ? "Đã bật luật SLA."
            : "Đã tắt luật SLA.",
        );
        await nap();
      } catch (err) {
        toast.danger(
          "Không đổi được luật SLA",
          err instanceof Error ? err.message : "Vui lòng thử lại.",
        );
      }
    },
    [treeId, nap],
  );

  return (
    <div className="flex flex-col gap-4">
      <p className="text-body-compact text-[var(--text-muted)]">
        Cấu hình vận hành của công ty <strong>{treeName}</strong>: danh mục
        trạng thái và luật SLA riêng của cây này. Trạng thái và luật của cây khác
        không ảnh hưởng tới đây.
      </p>

      {loi !== null ? (
        <p role="alert" className="text-body-compact text-[var(--danger)]">
          {loi}
        </p>
      ) : null}

      <div className="grid grid-cols-1 gap-4 xl:grid-cols-2">
        {/* Danh mục trạng thái. */}
        <Card>
          <CardHeader
            title="Danh mục trạng thái"
            description={`${statuses.length} trạng thái trong cây.`}
            action={
              <Button
                size="sm"
                variant="ghost"
                iconLeft={<Icon name="refresh-cw" size={14} />}
                onClick={() => void nap()}
              >
                Tải lại
              </Button>
            }
          />

          <div className="mt-4 rounded-[var(--radius-control)] border border-[var(--border-subtle)] p-3">
            <p className="text-caption mb-2 text-[var(--text-muted)]">
              Thêm trạng thái mới
            </p>
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <Input
                id="tt-code"
                label="Mã trạng thái"
                value={statusCode}
                onChange={(e) => setStatusCode(e.target.value)}
                placeholder="VD: GIOI_THIEU_LAN_2"
                hint="Chữ in hoa, không dấu, không khoảng trắng."
              />
              <Input
                id="tt-name"
                label="Tên hiển thị"
                value={statusName}
                onChange={(e) => setStatusName(e.target.value)}
                placeholder="VD: Giới thiệu lần 2"
              />
              <label className="flex flex-col gap-1.5">
                <span className="text-body-compact font-medium text-[var(--text-secondary)]">
                  Nhóm
                </span>
                <select
                  value={statusGroup}
                  onChange={(e) => setStatusGroup(e.target.value)}
                  className="h-[var(--input-height-md)] rounded-[var(--radius-control)] border border-[var(--border-strong)] bg-[var(--bg-surface)] px-3 text-body-comfortable text-[var(--text-primary)] outline-none focus:border-[var(--accent)]"
                >
                  {STATUS_GROUPS.map((g) => (
                    <option key={g.value} value={g.value}>
                      {g.label}
                    </option>
                  ))}
                </select>
              </label>
              <Input
                id="tt-order"
                label="Thứ tự hiển thị"
                type="number"
                value={statusOrder}
                onChange={(e) => setStatusOrder(e.target.value)}
              />
              <Input
                id="tt-color"
                label="Màu hiển thị"
                value={statusColor}
                onChange={(e) => setStatusColor(e.target.value)}
                placeholder="VD: #3B82F6"
                hint="Mã màu HEX. Để trống thì dùng màu mặc định."
              />
              <Input
                id="tt-interval"
                label="Khoảng cách tối thiểu (phút)"
                type="number"
                min={0}
                value={statusInterval}
                onChange={(e) => setStatusInterval(e.target.value)}
                hint="Chống bấm liên tục trạng thái đếm."
              />
            </div>
            <label className="mt-3 flex items-center gap-2 text-body-compact text-[var(--text-secondary)]">
              <input
                type="checkbox"
                checked={statusCounter}
                onChange={(e) => setStatusCounter(e.target.checked)}
                className="size-3.5 accent-[var(--accent)]"
              />
              Trạng thái đếm số lần
            </label>
            {statusCounter ? (
              <div className="mt-3 sm:w-48">
                <Input
                  id="tt-max-counter"
                  label="Trần đếm"
                  type="number"
                  min={1}
                  value={statusMaxCounter}
                  onChange={(e) => setStatusMaxCounter(e.target.value)}
                />
              </div>
            ) : null}
            <div className="mt-3 flex justify-end">
              <Button
                variant="primary"
                loading={dangLuu}
                iconLeft={<Icon name="plus" size={15} />}
                onClick={() => void taoTrangThai()}
              >
                Thêm trạng thái
              </Button>
            </div>
          </div>

          {statuses.length === 0 ? (
            <EmptyState
              title="Chưa có trạng thái nào"
              description="Cây này chưa có danh mục trạng thái riêng. Thêm trạng thái đầu tiên ở biểu mẫu phía trên."
              icon={<Icon name="activity" size={20} />}
            />
          ) : (
            <Inset className="mt-4">
              <ul className="flex flex-col">
                {statuses.map((s) => (
                  <li
                    key={s.code}
                    className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--border-subtle)] p-3 last:border-0"
                  >
                    <div className="min-w-0 flex-1">
                      <p className="text-body-comfortable text-[var(--text-primary)]">
                        {s.name}
                      </p>
                      <p className="numeric text-body-compact text-[var(--text-muted)]">
                        {s.code} ·{" "}
                        {STATUS_GROUPS.find((g) => g.value === s.group)?.label ??
                          s.group}
                        {s.is_counter_status
                          ? ` · đếm tối đa ${s.max_counter ?? 3}`
                          : ""}
                      </p>
                    </div>
                    <div className="flex items-center gap-2">
                      {s.is_conversion_status ? (
                        <Badge tone="accent" compact>
                          Chuyển đổi
                        </Badge>
                      ) : null}
                      <Badge
                        tone={s.is_active ? "success" : "neutral"}
                        compact
                      >
                        {s.is_active ? "Hiệu lực" : "Đã ẩn"}
                      </Badge>
                      <Button
                        size="sm"
                        variant="outline"
                        onClick={() => void doiTrangThai(s, !s.is_active)}
                      >
                        {s.is_active ? "Ẩn" : "Bật"}
                      </Button>
                    </div>
                  </li>
                ))}
              </ul>
            </Inset>
          )}
        </Card>

        {/* Luật SLA. */}
        <Card>
          <CardHeader
            title="Luật SLA"
            description={`${rules.length} luật theo dõi trạng thái trong cây.`}
          />

          <div className="mt-4 rounded-[var(--radius-control)] border border-[var(--border-subtle)] p-3">
            <p className="text-caption mb-2 text-[var(--text-muted)]">
              Thêm luật SLA mới
            </p>
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <label className="flex flex-col gap-1.5">
                <span className="text-body-compact font-medium text-[var(--text-secondary)]">
                  Theo dõi trạng thái
                </span>
                <select
                  value={ruleStatusCode}
                  onChange={(e) => setRuleStatusCode(e.target.value)}
                  className="h-[var(--input-height-md)] rounded-[var(--radius-control)] border border-[var(--border-strong)] bg-[var(--bg-surface)] px-3 text-body-comfortable text-[var(--text-primary)] outline-none focus:border-[var(--accent)]"
                >
                  <option value="">— Chọn trạng thái —</option>
                  {statuses
                    .filter((s) => s.is_active)
                    .map((s) => (
                      <option key={s.code} value={s.code}>
                        {s.name} ({s.code})
                      </option>
                    ))}
                </select>
              </label>
              <Input
                id="sla-duration"
                label="Sau bao nhiêu phút"
                type="number"
                min={1}
                value={ruleDuration}
                onChange={(e) => setRuleDuration(e.target.value)}
              />
              <label className="flex flex-col gap-1.5">
                <span className="text-body-compact font-medium text-[var(--text-secondary)]">
                  Hành động
                </span>
                <select
                  value={ruleAction}
                  onChange={(e) => setRuleAction(e.target.value)}
                  className="h-[var(--input-height-md)] rounded-[var(--radius-control)] border border-[var(--border-strong)] bg-[var(--bg-surface)] px-3 text-body-comfortable text-[var(--text-primary)] outline-none focus:border-[var(--accent)]"
                >
                  {SLA_ACTIONS.map((a) => (
                    <option key={a.value} value={a.value}>
                      {a.label}
                    </option>
                  ))}
                </select>
              </label>
              <Input
                id="sla-priority"
                label="Độ ưu tiên"
                type="number"
                value={rulePriority}
                onChange={(e) => setRulePriority(e.target.value)}
                hint="Số nhỏ hơn được kiểm tra trước."
              />
            </div>
            {ruleAction === "AUTO_RETURN_TO_POOL" ? (
              <label className="mt-3 flex flex-col gap-1.5">
                <span className="text-body-compact font-medium text-[var(--text-secondary)]">
                  Thu hồi về kho ở phạm vi
                </span>
                <select
                  value={ruleScope}
                  onChange={(e) => setRuleScope(e.target.value)}
                  className="h-[var(--input-height-md)] rounded-[var(--radius-control)] border border-[var(--border-strong)] bg-[var(--bg-surface)] px-3 text-body-comfortable text-[var(--text-primary)] outline-none focus:border-[var(--accent)]"
                >
                  {SLA_RETURN_SCOPES.map((s) => (
                    <option key={s.value} value={s.value}>
                      {s.label}
                    </option>
                  ))}
                </select>
              </label>
            ) : null}
            <label className="mt-3 flex items-center gap-2 text-body-compact text-[var(--text-secondary)]">
              <input
                type="checkbox"
                checked={ruleBusinessHours}
                onChange={(e) => setRuleBusinessHours(e.target.checked)}
                className="size-3.5 accent-[var(--accent)]"
              />
              Chỉ tính trong giờ hành chính
            </label>
            <div className="mt-3 flex justify-end">
              <Button
                variant="primary"
                loading={dangLuu}
                disabled={ruleStatusCode === ""}
                iconLeft={<Icon name="plus" size={15} />}
                onClick={() => void taoLuật()}
              >
                Thêm luật SLA
              </Button>
            </div>
          </div>

          {rules.length === 0 ? (
            <EmptyState
              title="Chưa có luật SLA nào"
              description="Cây này chưa gắn luật hạn cho trạng thái nào. Thêm luật để hệ thống tự nhắc hoặc thu hồi lead quá hạn."
              icon={<Icon name="clock" size={20} />}
            />
          ) : (
            <Inset className="mt-4">
              <ul className="flex flex-col">
                {rules.map((r) => (
                  <li
                    key={r.id}
                    className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--border-subtle)] p-3 last:border-0"
                  >
                    <div className="min-w-0 flex-1">
                      <p className="text-body-comfortable text-[var(--text-primary)]">
                        {r.status_code}
                      </p>
                      <p className="numeric text-body-compact text-[var(--text-muted)]">
                        {r.duration_minutes} phút ·{" "}
                        {SLA_ACTIONS.find((a) => a.value === r.action_type)
                          ?.label ?? r.action_type}
                        {r.action_type === "AUTO_RETURN_TO_POOL"
                          ? ` → ${
                              SLA_RETURN_SCOPES.find(
                                (s) => s.value === r.return_pool_scope,
                              )?.label ?? r.return_pool_scope
                            }`
                          : ""}
                        {r.business_hours_only ? " · giờ hành chính" : ""}
                      </p>
                    </div>
                    <div className="flex items-center gap-2">
                      <Badge
                        tone={r.is_active ? "success" : "neutral"}
                        compact
                      >
                        {r.is_active ? "Hiệu lực" : "Đã tắt"}
                      </Badge>
                      <Button
                        size="sm"
                        variant="outline"
                        onClick={() => void doiLuật(r, !r.is_active)}
                      >
                        {r.is_active ? "Tắt" : "Bật"}
                      </Button>
                    </div>
                  </li>
                ))}
              </ul>
            </Inset>
          )}
        </Card>
      </div>
    </div>
  );
}

// ---------------------------------------------------------------------------
// Lead & Hoa hồng: dữ liệu vận hành của cây.
//
// Ranh giới PII: số điện thoại luôn ở dạng đã che. Tầng quản trị chỉ đọc,
// không có thao tác ghi dữ liệu khách hàng.
// ---------------------------------------------------------------------------

function DataStudio({
  treeId,
  treeName,
}: {
  treeId: number;
  treeName: string;
}) {
  const [funnel, setFunnel] = useState<AdminTreeFunnel | null>(null);
  const [leads, setLeads] = useState<AdminTreeLead[]>([]);
  const [total, setTotal] = useState(0);
  const [commissions, setCommissions] = useState<AdminTreeCommission[]>([]);
  const [loi, setLoi] = useState<string | null>(null);
  const [dangTai, setDangTai] = useState(false);

  const [loc, setLoc] = useState("");
  const [locLead, setLocLead] = useState("");

  const nap = useCallback(async (): Promise<void> => {
    setDangTai(true);
    try {
      const [f, page, c] = await Promise.all([
        adminGetTreeFunnel(treeId),
        adminListTreeLeads(treeId, { limit: 100 }),
        adminListTreeCommissions(treeId),
      ]);
      setFunnel(f);
      setLeads(page.leads);
      setTotal(page.total);
      setCommissions(c);
      setLoi(null);
    } catch (err) {
      setLoi(
        err instanceof Error
          ? err.message
          : "Không tải được dữ liệu vận hành của cây.",
      );
      setFunnel(null);
      setLeads([]);
      setCommissions([]);
    } finally {
      setDangTai(false);
    }
  }, [treeId]);

  useEffect(() => {
    void nap();
  }, [nap]);

  const danhSachLead = useMemo(() => {
    const q = locLead.trim().toLowerCase();
    if (q === "") return leads;
    return leads.filter(
      (l) =>
        l.phone_masked.toLowerCase().includes(q) ||
        l.alias_name.toLowerCase().includes(q) ||
        l.status.toLowerCase().includes(q) ||
        l.owner_org_path.toLowerCase().includes(q),
    );
  }, [leads, locLead]);

  const danhSachHoaHong = useMemo(() => {
    const q = loc.trim().toLowerCase();
    if (q === "") return commissions;
    return commissions.filter(
      (c) =>
        c.reference.toLowerCase().includes(q) ||
        c.description.toLowerCase().includes(q) ||
        c.user_id.toLowerCase().includes(q) ||
        c.status.toLowerCase().includes(q),
    );
  }, [commissions, loc]);

  const buocPho = useMemo(() => {
    if (funnel === null) return [];
    return [
      { label: "Tổng data", value: funnel.total_leads },
      { label: "Đã liên hệ", value: funnel.reached_out },
      { label: "Đã tìm hiểu", value: funnel.learned },
      { label: "Đã gửi tiền", value: funnel.deposited },
      { label: "Chuyển đổi", value: funnel.converted },
      { label: "Mở tài khoản", value: funnel.opened_account },
      { label: "Giao dịch", value: funnel.traded },
    ];
  }, [funnel]);

  return (
    <div className="flex flex-col gap-4">
      <p className="text-body-compact text-[var(--text-muted)]">
        Dữ liệu vận hành của công ty <strong>{treeName}</strong>. Số điện
        thoại hiển thị ở dạng đã che; tầng quản trị chỉ đọc, không sửa dữ liệu
        khách hàng.
      </p>

      {loi !== null ? (
        <p role="alert" className="text-body-compact text-[var(--danger)]">
          {loi}
        </p>
      ) : null}

      {/* Phễu chuyển đổi. */}
      <Card>
        <CardHeader
          title="Phễu chuyển đổi"
          description="Số liệu tích luỹ của toàn cây, không lọc theo thời gian."
          action={
            <Button
              size="sm"
              variant="ghost"
              iconLeft={<Icon name="refresh-cw" size={14} />}
              loading={dangTai}
              onClick={() => void nap()}
            >
              Tải lại
            </Button>
          }
        />
        {funnel === null ? (
          <EmptyState
            title="Chưa có số liệu phễu"
            description="Cây này chưa có lead nào, hoặc dữ liệu chưa được nạp."
            icon={<Icon name="trending-up" size={20} />}
          />
        ) : (
          <>
            <div className="mt-4 grid grid-cols-2 gap-3 sm:grid-cols-4 xl:grid-cols-7">
              {buocPho.map((b) => (
                <div
                  key={b.label}
                  className="rounded-[var(--radius-control)] bg-[var(--bg-subtle)] p-3"
                >
                  <p className="numeric text-section text-[var(--text-primary)]">
                    {b.value}
                  </p>
                  <p className="text-body-compact mt-0.5 text-[var(--text-muted)]">
                    {b.label}
                  </p>
                </div>
              ))}
            </div>
            <dl className="mt-4 grid grid-cols-1 gap-x-4 gap-y-3 sm:grid-cols-2">
              <div>
                <dt className="text-caption text-[var(--text-muted)]">
                  Tổng chi tiêu
                </dt>
                <dd className="numeric text-body-comfortable text-[var(--text-primary)]">
                  {funnel.total_spend}
                </dd>
              </div>
              <div>
                <dt className="text-caption text-[var(--text-muted)]">
                  Tổng doanh thu
                </dt>
                <dd className="numeric text-body-comfortable text-[var(--text-primary)]">
                  {funnel.total_revenue}
                </dd>
              </div>
            </dl>
          </>
        )}
      </Card>

      <div className="grid grid-cols-1 gap-4 xl:grid-cols-2">
        {/* Danh sách lead. */}
        <Card>
          <CardHeader
            title="Data khách hàng"
            description={`${total} lead trong cây. Đang hiển thị ${danhSachLead.length} dòng đầu.`}
          />
          <Input
            id="loc-lead"
            label="Tìm trong danh sách"
            value={locLead}
            onChange={(e) => setLocLead(e.target.value)}
            placeholder="SĐT đã che, tên gọi, trạng thái hoặc nhánh"
            iconLeft={<Icon name="search" size={14} />}
          />
          {danhSachLead.length === 0 ? (
            <EmptyState
              title="Không có lead phù hợp"
              description="Thử từ khoá khác, hoặc kiểm tra lại danh sách lead của công ty."
              icon={<Icon name="inbox" size={20} />}
            />
          ) : (
            <Inset className="mt-3">
              <ul className="flex flex-col">
                {danhSachLead.map((l) => (
                  <li
                    key={l.id}
                    className="border-b border-[var(--border-subtle)] p-3 last:border-0"
                  >
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <p className="text-body-comfortable text-[var(--text-primary)]">
                        {l.alias_name !== "" ? l.alias_name : "Chưa đặt tên"}
                      </p>
                      <span className="numeric text-body-compact text-[var(--text-muted)]">
                        {l.phone_masked}
                      </span>
                    </div>
                    <p className="numeric text-body-compact mt-1 text-[var(--text-muted)]">
                      {l.status} · {l.owner_org_path}
                      {l.source_code !== "" ? ` · ${l.source_code}` : ""}
                    </p>
                    <div className="mt-1.5 flex flex-wrap gap-1.5">
                      {l.is_in_pool ? (
                        <Badge tone="info" compact>
                          Trong kho số
                        </Badge>
                      ) : null}
                      {l.is_converted_customer ? (
                        <Badge tone="success" compact>
                          Đã chuyển đổi
                        </Badge>
                      ) : null}
                      {l.is_orphan_hold ? (
                        <Badge tone="warning" compact>
                          Giữ treo
                        </Badge>
                      ) : null}
                    </div>
                  </li>
                ))}
              </ul>
            </Inset>
          )}
        </Card>

        {/* Sổ cái hoa hồng. */}
        <Card>
          <CardHeader
            title="Sổ cái hoa hồng"
            description={`${commissions.length} bút toán trong cây.`}
          />
          <Input
            id="loc-hoa-hong"
            label="Tìm trong sổ cái"
            value={loc}
            onChange={(e) => setLoc(e.target.value)}
            placeholder="Mã bút toán, mô tả, mã nhân sự"
            iconLeft={<Icon name="search" size={14} />}
          />
          {danhSachHoaHong.length === 0 ? (
            <EmptyState
              title="Không có bút toán phù hợp"
              description="Cây này chưa ghi nhận hoa hồng, hoặc bộ lọc không khớp."
              icon={<Icon name="wallet" size={20} />}
            />
          ) : (
            <Inset className="mt-3">
              <ul className="flex flex-col">
                {danhSachHoaHong.map((c) => (
                  <li
                    key={c.id}
                    className="border-b border-[var(--border-subtle)] p-3 last:border-0"
                  >
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <p className="text-body-comfortable text-[var(--text-primary)]">
                        {c.description}
                      </p>
                      <span className="numeric text-body-comfortable text-[var(--text-primary)]">
                        {c.amount} {c.currency}
                      </span>
                    </div>
                    <p className="numeric text-body-compact mt-1 text-[var(--text-muted)]">
                      {c.reference} · {c.stream} · {c.period} · {c.status}
                    </p>
                  </li>
                ))}
              </ul>
            </Inset>
          )}
        </Card>
      </div>
    </div>
  );
}

// ---------------------------------------------------------------------------
// Thông báo: chính sách giao thông báo cấp cây.
//
// Thứ tự ưu tiên: GLOBAL_ADMIN → TREE → ORG_NODE_ANCESTOR → USER_PERSONAL.
// Tầng cây khoá được thì cấp trong cây và cá nhân không ghi đè được.
// ---------------------------------------------------------------------------

/** Mã sự kiện thông báo chuẩn (khớp `domain.Event*` ở service Thông báo). */
const NOTIFY_EVENTS = [
  { code: "MANUAL_DATA_ARRIVED", label: "Có data mới chờ chia" },
  { code: "AUTO_DATA_DISTRIBUTED", label: "Đã tự động chia data" },
  { code: "LEAD_ASSIGNED_TO_ME", label: "Bạn vừa được giao data" },
  { code: "COMMISSION_RECORDED", label: "Có bút toán hoa hồng" },
  { code: "PAYROLL_LOCKED", label: "Bảng lương đã chốt" },
  { code: "USER_PENDING_APPROVAL", label: "Hồ sơ nhân sự chờ duyệt" },
  { code: "COMPANY_ANNOUNCEMENT", label: "Thông báo nội bộ" },
  { code: "SLA_COMPLIANCE_ALERT", label: "Cảnh báo vượt hạn SLA" },
  { code: "LEAD_RECLAIMED_TO_POOL", label: "Data bị thu hồi về kho" },
  { code: "POOL_COOLDOWN_ENDED", label: "Hết thời gian chờ ở kho" },
  { code: "PASSWORD_SETUP_REQUIRED", label: "Cần đặt mật khẩu" },
] as const;

/** Chế độ giao hợp lệ (khớp `domain.Delivery*` ở service Thông báo). */
const NOTIFY_DELIVERY_MODES = [
  { value: "REALTIME", label: "Tức thời" },
  { value: "DIGEST_5M", label: "Gom 5 phút" },
  { value: "DIGEST_15M", label: "Gom 15 phút" },
  { value: "DIGEST_HOURLY", label: "Gom 1 giờ" },
  { value: "OFF", label: "Tắt" },
] as const;

/**
 * Sự kiện bắt buộc: luôn giao tức thời và bật, không thể tắt.
 *
 * Khớp `domain.MandatoryEventCodes` ở service Thông báo.
 */
const MANDATORY_EVENTS = new Set<string>([
  "LEAD_ASSIGNED_TO_ME",
  "PAYROLL_LOCKED",
  "SLA_COMPLIANCE_ALERT",
  "LEAD_RECLAIMED_TO_POOL",
  "PASSWORD_SETUP_REQUIRED",
]);

function NotifyStudio({
  treeId,
  treeName,
}: {
  treeId: number;
  treeName: string;
}) {
  const [policies, setPolicies] = useState<AdminTreeNotifyPolicy[]>([]);
  const [loi, setLoi] = useState<string | null>(null);
  const [dangLuu, setDangLuu] = useState(false);

  const [eventCode, setEventCode] = useState<string>("MANUAL_DATA_ARRIVED");
  const [deliveryMode, setDeliveryMode] = useState<string>("REALTIME");
  const [enabled, setEnabled] = useState(true);
  const [lockSub, setLockSub] = useState(false);

  const nap = useCallback(async (): Promise<void> => {
    try {
      setPolicies(await adminListTreeNotifyPolicies(treeId));
      setLoi(null);
    } catch (err) {
      setLoi(
        err instanceof Error
          ? err.message
          : "Không tải được chính sách thông báo của cây.",
      );
      setPolicies([]);
    }
  }, [treeId]);

  useEffect(() => {
    void nap();
  }, [nap]);

  /** Chính sách đang có cho mã sự kiện đang chọn. */
  const hienTai = useMemo(
    () => policies.find((p) => p.event_code === eventCode) ?? null,
    [policies, eventCode],
  );

  // Khi đổi mã sự kiện, nạp lại giá trị của chính sách tương ứng.
  useEffect(() => {
    if (hienTai === null) return;
    setDeliveryMode(hienTai.delivery_mode);
    setEnabled(hienTai.is_enabled);
    setLockSub(hienTai.lock_subordinate_override);
  }, [hienTai]);

  const luu = useCallback(async (): Promise<void> => {
    if (eventCode === "") {
      toast.danger("Chọn mã sự kiện.");
      return;
    }
    setDangLuu(true);
    try {
      await adminSetTreeNotifyPolicy(treeId, {
        event_code: eventCode,
        is_enabled: enabled,
        delivery_mode: deliveryMode,
        lock_subordinate_override: lockSub,
      });
      toast.success("Đã lưu chính sách thông báo của cây.");
      await nap();
    } catch (err) {
      toast.danger(
        "Không lưu được chính sách thông báo",
        err instanceof Error ? err.message : "Vui lòng thử lại.",
      );
    } finally {
      setDangLuu(false);
    }
  }, [treeId, eventCode, enabled, deliveryMode, lockSub, nap]);

  const xoa = useCallback(
    async (id: number): Promise<void> => {
      try {
        await adminDeleteTreeNotifyPolicy(treeId, id);
        toast.success("Đã xoá chính sách. Nhân sự trở về mặc định.");
        await nap();
      } catch (err) {
        toast.danger(
          "Không xoá được chính sách",
          err instanceof Error ? err.message : "Vui lòng thử lại.",
        );
      }
    },
    [treeId, nap],
  );

  const batBuoc = MANDATORY_EVENTS.has(eventCode);

  return (
    <div className="flex flex-col gap-4">
      <p className="text-body-compact text-[var(--text-muted)]">
        Chính sách thông báo của công ty <strong>{treeName}</strong>, áp dụng
        cho toàn bộ nhân sự trong cây. Cấu hình toàn hệ thống vẫn thắng; nếu
        bật khoá thì cấp trong cây và cá nhân không ghi đè được.
      </p>

      {loi !== null ? (
        <p role="alert" className="text-body-compact text-[var(--danger)]">
          {loi}
        </p>
      ) : null}

      <div className="grid grid-cols-1 gap-4 xl:grid-cols-2">
        <Card>
          <CardHeader
            title="Cấu hình chính sách"
            description="Chọn một mã sự kiện để đặt hoặc sửa chính sách của cây."
          />
          <div className="mt-4 flex flex-col gap-3">
            <label className="flex flex-col gap-1.5">
              <span className="text-body-compact font-medium text-[var(--text-secondary)]">
                Mã sự kiện
              </span>
              <select
                value={eventCode}
                onChange={(e) => setEventCode(e.target.value)}
                className="h-[var(--input-height-md)] rounded-[var(--radius-control)] border border-[var(--border-strong)] bg-[var(--bg-surface)] px-3 text-body-comfortable text-[var(--text-primary)] outline-none focus:border-[var(--accent)]"
              >
                {NOTIFY_EVENTS.map((e) => (
                  <option key={e.code} value={e.code}>
                    {e.label} ({e.code})
                  </option>
                ))}
              </select>
            </label>

            <label className="flex flex-col gap-1.5">
              <span className="text-body-compact font-medium text-[var(--text-secondary)]">
                Chế độ giao
              </span>
              <select
                value={deliveryMode}
                disabled={batBuoc}
                onChange={(e) => setDeliveryMode(e.target.value)}
                className="h-[var(--input-height-md)] rounded-[var(--radius-control)] border border-[var(--border-strong)] bg-[var(--bg-surface)] px-3 text-body-comfortable text-[var(--text-primary)] outline-none focus:border-[var(--accent)] disabled:cursor-not-allowed disabled:opacity-50"
              >
                {NOTIFY_DELIVERY_MODES.map((m) => (
                  <option key={m.value} value={m.value}>
                    {m.label}
                  </option>
                ))}
              </select>
            </label>

            <label className="flex items-center gap-2 text-body-compact text-[var(--text-secondary)]">
              <input
                type="checkbox"
                checked={enabled}
                disabled={batBuoc}
                onChange={(e) => setEnabled(e.target.checked)}
                className="size-3.5 accent-[var(--accent)] disabled:cursor-not-allowed disabled:opacity-50"
              />
              Bật thông báo cho sự kiện này
            </label>

            <label className="flex items-center gap-2 text-body-compact text-[var(--text-secondary)]">
              <input
                type="checkbox"
                checked={lockSub}
                onChange={(e) => setLockSub(e.target.checked)}
                className="size-3.5 accent-[var(--accent)]"
              />
              Khoá cấp dưới (nhánh và cá nhân không tự đổi được)
            </label>

            {batBuoc ? (
              <p className="rounded-[var(--radius-control)] bg-[var(--warning-soft)] p-2.5 text-body-compact text-[var(--warning)]">
                Đây là sự kiện bắt buộc: luôn giao tức thời và không thể tắt.
              </p>
            ) : null}

            <div className="flex justify-end">
              <Button
                variant="primary"
                loading={dangLuu}
                iconLeft={<Icon name="check" size={15} />}
                onClick={() => void luu()}
              >
                Lưu chính sách
              </Button>
            </div>
          </div>
        </Card>

        <Card>
          <CardHeader
            title="Chính sách hiện có"
            description={`${policies.length} dòng cấu hình của cây.`}
          />
          {policies.length === 0 ? (
            <EmptyState
              title="Chưa có chính sách cấp cây"
              description="Nhân sự trong cây đang dùng mặc định của hệ thống và cấu hình cá nhân. Dùng biểu mẫu phía trên để đặt chính sách cho cả cây."
              icon={<Icon name="bell" size={20} />}
            />
          ) : (
            <Inset className="mt-3">
              <ul className="flex flex-col">
                {policies.map((p) => (
                  <li
                    key={p.id}
                    className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--border-subtle)] p-3 last:border-0"
                  >
                    <div className="min-w-0 flex-1">
                      <p className="text-body-comfortable text-[var(--text-primary)]">
                        {
                          NOTIFY_EVENTS.find((e) => e.code === p.event_code)
                            ?.label ?? p.event_code
                        }
                      </p>
                      <p className="numeric text-body-compact text-[var(--text-muted)]">
                        {p.event_code} ·{" "}
                        {NOTIFY_DELIVERY_MODES.find(
                          (m) => m.value === p.delivery_mode,
                        )?.label ?? p.delivery_mode}
                        {p.lock_subordinate_override ? " · đã khoá cấp dưới" : ""}
                      </p>
                    </div>
                    <div className="flex items-center gap-2">
                      <Badge
                        tone={p.is_enabled ? "success" : "neutral"}
                        compact
                      >
                        {p.is_enabled ? "Bật" : "Tắt"}
                      </Badge>
                      {p.lock_subordinate_override ? (
                        <Badge tone="accent" compact>
                          Khoá
                        </Badge>
                      ) : null}
                      <Button
                        size="sm"
                        variant="outline"
                        iconLeft={<Icon name="trash-2" size={13} />}
                        onClick={() => void xoa(p.id)}
                      >
                        Xoá
                      </Button>
                    </div>
                  </li>
                ))}
              </ul>
            </Inset>
          )}
        </Card>
      </div>
    </div>
  );
}
