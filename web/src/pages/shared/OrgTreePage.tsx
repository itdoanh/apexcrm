import { useMemo, useState } from "react";
import {
  useOrgNodes,
  useUsers,
  functionColor,
  functionLabel,
  type OrgNode,
} from "@/entities/org/api";
import { Badge } from "@/shared/ui/Badge";
import { Button } from "@/shared/ui/Button";
import { Card } from "@/shared/ui/Card";
import { EmptyState } from "@/shared/ui/EmptyState";
import { Icon } from "@/shared/ui/Icon";
import { Input } from "@/shared/ui/Input";
import { Tabs } from "@/shared/ui/Tabs";
import { SkeletonRegion, SkeletonTable } from "@/shared/ui/Skeleton";
import { NodeCapabilityPanel } from "./NodeCapabilityPanel";

/**
 * Studio Cay To chuc 6 cap (docs/07 §7.2).
 *
 * Bo cuc 3 phan:
 *  1. Thanh cong cu: tim theo ten / Ma NV, loc theo chuc nang, chuyen doi
 *     giua che do Cay va Bang phan cap.
 *  2. Canvas: cay to chuc duoc ve bang CSS (khong dung React Flow de khong
 *     them phu thuoc ngoai). Moi the la mot nut, canh la quan he cha-con.
 *  3. Panel cau hinh nhanh: mo khi chon mot nut.
 *
 * Backend da lo pham vi theo quyen (`GET /api/v1/org-nodes`), nen frontend
 * khong tu loc theo cap bac.
 *
 * Khung thiet ke UI/UX §3.4: bo cuc 70/30 voi panel chi tiet ben phai.
 */

/** Muc cua cay, tach bang dau cham. */
interface TreeLevel {
  level: number;
  nodes: OrgNode[];
}

/** Tim nut theo ten hoac Ma NV cua quan ly truc tiep. */
function matches(
  node: OrgNode,
  needle: string,
  managers: Map<string, string>,
): boolean {
  if (needle === "") {
    return true;
  }
  const lower = needle.toLowerCase();
  if (node.node_name.toLowerCase().includes(lower)) {
    return true;
  }
  if (node.org_path.toLowerCase().includes(lower)) {
    return true;
  }
  const manager = node.manager_user_id
    ? managers.get(node.manager_user_id)
    : undefined;
  return manager !== undefined && manager.toLowerCase().includes(lower);
}

/** Chieu sau cua duong dan ltree: so doan. */
function depthOf(orgPath: string): number {
  return orgPath.split(".").length;
}

/** Muc cha cua mot duong dan ltree. */
function parentOf(orgPath: string): string {
  const parts = orgPath.split(".");
  parts.pop();
  return parts.join(".");
}

export function OrgTreePage() {
  const nodesQuery = useOrgNodes();
  const usersQuery = useUsers();

  const [needle, setNeedle] = useState("");
  const [department, setDepartment] = useState("");
  const [view, setView] = useState<"tree" | "table">("tree");
  const [selectedId, setSelectedId] = useState<number | null>(null);
  // Tab trong panel ben phai: thong tin nut hay quyen cua nut.
  const [panelTab, setPanelTab] = useState<"info" | "permissions">("info");

  const nodes = useMemo(() => nodesQuery.data ?? [], [nodesQuery.data]);

  /** Ten quan ly theo user id, dung cho tim kiem theo Ma NV. */
  const managers = useMemo(() => {
    const map = new Map<string, string>();
    for (const user of usersQuery.data ?? []) {
      map.set(user.id, `${user.full_name} ${user.employee_code ?? ""}`);
    }
    return map;
  }, [usersQuery.data]);

  const departments = useMemo(() => {
    return [...new Set(nodes.map((n) => n.department_function))].sort();
  }, [nodes]);

  /** Cac nut khong con nam duoc sau khi loc. */
  const visibleNodes = useMemo(() => {
    return nodes.filter((node) => {
      if (department !== "" && node.department_function !== department) {
        return false;
      }
      return matches(node, needle.trim(), managers);
    });
  }, [nodes, department, needle, managers]);

  const visibleIds = useMemo(
    () => new Set(visibleNodes.map((n) => n.id)),
    [visibleNodes],
  );

  /** Cac nut duoc giu lai de ve duong lien he khong bi "bay" trong khung. */
  const visibleWithAncestors = useMemo(() => {
    const keep = new Set<number>();
    for (const node of visibleNodes) {
      let path = node.org_path;
      while (path !== "") {
        const parent = nodes.find((n) => n.org_path === path);
        if (parent === undefined) {
          break;
        }
        keep.add(parent.id);
        path = parentOf(path);
      }
    }
    return keep;
  }, [visibleNodes, nodes]);

  /** Nhom nut theo cap, dung de ve cay theo hang. */
  const levels = useMemo(() => {
    const grouped = new Map<number, OrgNode[]>();
    for (const node of nodes) {
      if (!visibleWithAncestors.has(node.id)) {
        continue;
      }
      const level = depthOf(node.org_path);
      const list = grouped.get(level) ?? [];
      list.push(node);
      grouped.set(level, list);
    }
    const result: TreeLevel[] = [];
    for (const level of [...grouped.keys()].sort((a, b) => a - b)) {
      result.push({ level, nodes: grouped.get(level) ?? [] });
    }
    return result;
  }, [nodes, visibleWithAncestors]);

  const selected = useMemo(
    () => nodes.find((n) => n.id === selectedId) ?? null,
    [nodes, selectedId],
  );

  /** Nhan su thuoc nhanh dang chon. */
  const branchUsers = useMemo(() => {
    if (selected === null) return [];
    return (usersQuery.data ?? []).filter((u) =>
      u.org_path.startsWith(selected.org_path),
    );
  }, [usersQuery.data, selected]);

  if (nodesQuery.isPending) {
    return (
      <SkeletonRegion label="Đang tải cây tổ chức">
        <div className="flex flex-col gap-4">
          <div className="skeleton-line block h-8 w-64" />
          <SkeletonTable rows={8} columns={5} />
        </div>
      </SkeletonRegion>
    );
  }

  if (nodesQuery.isError) {
    return (
      <Card>
        <EmptyState
          title="Không tải được cây tổ chức"
          description="Bạn có thể chưa có quyền xem cây tổ chức. Liên hệ quản trị hệ thống nếu cần."
          icon={<Icon name="alert-circle" size={20} />}
        />
      </Card>
    );
  }

  return (
    <div className="flex flex-col gap-4">
      <header className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="text-page-title text-[var(--text-primary)]">
            Studio Cây Tổ chức
          </h1>
          <p className="text-body-comfortable mt-1 text-[var(--text-muted)]">
            Cây 6 cấp. Chọn một thẻ để xem chi tiết và thao tác nhanh.
          </p>
        </div>
        <Tabs
          variant="segmented"
          active={view}
          onChange={(v) => setView(v as "tree" | "table")}
          items={[
            { key: "tree", label: "Cây" },
            { key: "table", label: "Bảng phân cấp" },
          ]}
        />
      </header>

      {/* Thanh cong cu */}
      <Card padding="sm">
        <div className="flex flex-wrap items-center gap-3">
          <div className="min-w-[16rem] flex-1">
            <label className="sr-only" htmlFor="org-tree-search">
              Tìm nút tổ chức
            </label>
            <Input
              id="org-tree-search"
              type="search"
              value={needle}
              onChange={(e) => setNeedle(e.target.value)}
              placeholder="Tên phòng ban hoặc mã nhân viên quản lý"
              iconLeft={<Icon name="search" size={16} />}
            />
          </div>

          <label className="flex items-center gap-2">
            <span className="text-body-compact text-[var(--text-muted)]">
              Khối chức năng
            </span>
            <select
              value={department}
              onChange={(e) => setDepartment(e.target.value)}
              className="h-[var(--input-height-md)] rounded-[var(--radius-control)] border border-[var(--border-strong)] bg-[var(--bg-surface)] px-3 text-body-comfortable text-[var(--text-primary)]"
            >
              <option value="">Tất cả</option>
              {departments.map((dept) => (
                <option key={dept} value={dept}>
                  {functionLabel(dept)}
                </option>
              ))}
            </select>
          </label>

          <Badge tone="neutral" className="ml-auto">
            {visibleNodes.length} / {nodes.length} nút
          </Badge>
        </div>
      </Card>

      <div className="grid min-h-0 grid-cols-1 gap-4 lg:grid-cols-[minmax(0,1fr)_24rem]">
        {/* Canvas */}
        <Card padding="none">
          <div className="p-4">
            {nodes.length === 0 ? (
              <EmptyState
                title="Chưa có nút tổ chức nào"
                description="Chưa có nút tổ chức nào trong phạm vi quyền của bạn."
                icon={<Icon name="building-2" size={20} />}
              />
            ) : view === "tree" ? (
              <div className="flex flex-col gap-6">
                {levels.map((tier) => (
                  <section key={tier.level} aria-label={`Cấp ${tier.level}`}>
                    <h2 className="text-table-head mb-2 uppercase tracking-wide text-[var(--text-muted)]">
                      Cấp {tier.level}
                    </h2>
                    <div className="flex flex-wrap gap-3">
                      {tier.nodes.map((node) => (
                        <OrgNodeCard
                          key={node.id}
                          node={node}
                          dimmed={!visibleIds.has(node.id)}
                          selected={node.id === selectedId}
                          onSelect={() => setSelectedId(node.id)}
                        />
                      ))}
                    </div>
                  </section>
                ))}
              </div>
            ) : (
              <OrgTable
                nodes={visibleNodes}
                selectedId={selectedId}
                onSelect={setSelectedId}
              />
            )}
          </div>
        </Card>

        {/* Panel cấu hình nhanh */}
        {selected !== null ? (
          <aside aria-label="Cấu hình nhanh" className="lg:sticky lg:top-4">
            <Card>
              <div className="flex items-start justify-between gap-2">
                <div className="min-w-0">
                  <h2 className="text-section text-[var(--text-primary)]">
                    {selected.node_name}
                  </h2>
                  <p className="numeric text-body-compact text-[var(--text-muted)]">
                    {selected.org_path}
                  </p>
                </div>
                <Button
                  size="sm"
                  variant="ghost"
                  onClick={() => setSelectedId(null)}
                  aria-label="Đóng panel"
                >
                  <Icon name="x" size={16} />
                </Button>
              </div>

              <div className="mt-4">
                <Tabs
                  variant="segmented"
                  active={panelTab}
                  onChange={(v) => setPanelTab(v as "info" | "permissions")}
                  items={[
                    { key: "info", label: "Thông tin" },
                    { key: "permissions", label: "Quyền" },
                  ]}
                />
              </div>

              {panelTab === "permissions" ? (
                <div className="mt-4">
                  <NodeCapabilityPanel
                    nodeId={selected.id}
                    nodeName={selected.node_name}
                  />
                </div>
              ) : (
                <>
                  <dl className="mt-4 flex flex-col text-body-comfortable">
                    <Row label="Khối chức năng">
                      <span
                        className="inline-flex items-center gap-2"
                        style={{
                          color: functionColor(selected.department_function),
                        }}
                      >
                        <span
                          aria-hidden="true"
                          className="inline-block h-2 w-2 rounded-full"
                          style={{
                            backgroundColor: functionColor(
                              selected.department_function,
                            ),
                          }}
                        />
                        {functionLabel(selected.department_function)}
                      </span>
                    </Row>
                    <Row label="Cấp bậc">
                      <span className="numeric">L{depthOf(selected.org_path)}</span>
                    </Row>
                    <Row label="Nhân sự">
                      <span className="numeric">{selected.headcount}</span> người
                    </Row>
                    <Row label="Quản lý trực tiếp">
                      {selected.manager_full_name ? (
                        <span>
                          {selected.manager_full_name}
                          {selected.manager_employee_code ? (
                            <span className="numeric text-[var(--text-muted)]">
                              {" "}
                              · {selected.manager_employee_code}
                            </span>
                          ) : null}
                        </span>
                      ) : (
                        <span className="text-[var(--text-muted)]">Chưa gán</span>
                      )}
                    </Row>
                  </dl>

                  <h3 className="text-section mt-6 mb-2 text-[var(--text-primary)]">
                    Nhân sự trong nhánh
                  </h3>
                  {branchUsers.length === 0 ? (
                    <p className="text-body-compact text-[var(--text-muted)]">
                      Chưa có dữ liệu.
                    </p>
                  ) : (
                    <ul className="flex flex-col">
                      {branchUsers.slice(0, 20).map((u) => (
                        <li
                          key={u.id}
                          className="flex justify-between gap-2 border-b border-[var(--border-subtle)] py-2 text-body-compact last:border-0"
                        >
                          <span className="text-[var(--text-primary)]">
                            {u.full_name}
                          </span>
                          <span className="numeric text-[var(--text-muted)]">
                            {u.level_code}
                          </span>
                        </li>
                      ))}
                    </ul>
                  )}
                </>
              )}
            </Card>
          </aside>
        ) : null}
      </div>
    </div>
  );
}

/** Mot dong nhan ho dong ban. */
function Row({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="flex items-baseline justify-between gap-3 border-b border-[var(--border-subtle)] py-2.5 last:border-0">
      <dt className="text-[var(--text-muted)]">{label}</dt>
      <dd className="text-right text-[var(--text-primary)]">{children}</dd>
    </div>
  );
}

/** The mot nut to chuc (docs/07 §7.2). */
function OrgNodeCard({
  node,
  selected,
  dimmed,
  onSelect,
}: {
  node: OrgNode;
  selected: boolean;
  dimmed: boolean;
  onSelect: () => void;
}) {
  const accent = functionColor(node.department_function);
  return (
    <button
      type="button"
      onClick={onSelect}
      aria-pressed={selected}
      className={[
        "min-w-52 rounded-[var(--radius-card)] border bg-[var(--bg-surface)] p-3 text-left transition-all",
        selected
          ? "border-[var(--accent)] shadow-[var(--elevation-2)]"
          : "border-[var(--border-subtle)] hover:border-[var(--border-strong)]",
      ].join(" ")}
      style={{
        borderLeft: `3px solid ${accent}`,
        opacity: dimmed ? 0.4 : 1,
      }}
    >
      <div className="flex items-center justify-between gap-2">
        <span className="text-body-comfortable font-medium text-[var(--text-primary)]">
          {node.node_name}
        </span>
        <span
          className="numeric rounded-full px-1.5 py-0.5 text-body-compact text-white"
          style={{ backgroundColor: accent }}
        >
          L{depthOf(node.org_path)}
        </span>
      </div>
      <p className="mt-1 truncate text-body-compact text-[var(--text-muted)]">
        {node.manager_full_name ?? "Chưa gán quản lý"}
      </p>
      <p className="text-body-compact text-[var(--text-muted)]">
        {node.manager_employee_code ? (
          <span className="numeric">{node.manager_employee_code}</span>
        ) : null}
        {node.manager_employee_code ? " · " : ""}
        <span className="numeric">{node.headcount}</span> người
      </p>
    </button>
  );
}

/** Bang phan cap, theo dang expandable list. */
function OrgTable({
  nodes,
  selectedId,
  onSelect,
}: {
  nodes: OrgNode[];
  selectedId: number | null;
  onSelect: (id: number) => void;
}) {
  const rows = useMemo(
    () => [...nodes].sort((a, b) => a.org_path.localeCompare(b.org_path)),
    [nodes],
  );
  return (
    <div className="overflow-x-auto">
      <table className="w-full border-collapse text-left">
        <thead>
          <tr className="bg-[var(--bg-inset)]">
            <th className="text-table-head px-3 py-2 text-[var(--text-muted)]">
              Cấp
            </th>
            <th className="text-table-head px-3 py-2 text-[var(--text-muted)]">
              Đơn vị
            </th>
            <th className="text-table-head px-3 py-2 text-[var(--text-muted)]">
              Khối
            </th>
            <th className="text-table-head px-3 py-2 text-[var(--text-muted)]">
              Quản lý
            </th>
            <th className="text-table-head px-3 py-2 text-right text-[var(--text-muted)]">
              Nhân sự
            </th>
          </tr>
        </thead>
        <tbody>
          {rows.map((node) => (
            <tr
              key={node.id}
              onClick={() => onSelect(node.id)}
              className="cursor-pointer border-t border-[var(--border-subtle)] hover:bg-[var(--bg-inset)]"
              style={{
                height: "var(--table-row-height)",
                backgroundColor:
                  node.id === selectedId
                    ? "var(--bg-inset)"
                    : undefined,
              }}
            >
              <td className="numeric px-3 py-2">L{depthOf(node.org_path)}</td>
              <td className="px-3 py-2">
                <span className="text-body-comfortable text-[var(--text-primary)]">
                  {node.node_name}
                </span>
                <span className="numeric ml-2 text-body-compact text-[var(--text-muted)]">
                  {node.org_path}
                </span>
              </td>
              <td className="px-3 py-2">
                <span
                  className="inline-flex items-center gap-1.5 text-body-compact"
                  style={{ color: functionColor(node.department_function) }}
                >
                  <span
                    aria-hidden="true"
                    className="inline-block h-2 w-2 rounded-full"
                    style={{
                      backgroundColor: functionColor(node.department_function),
                    }}
                  />
                  {functionLabel(node.department_function)}
                </span>
              </td>
              <td className="px-3 py-2 text-body-compact text-[var(--text-secondary)]">
                {node.manager_full_name ?? "—"}
              </td>
              <td className="numeric px-3 py-2 text-right">
                {node.headcount}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
