/**
 * Trang Ma tran quyen & Tinh nang.
 *
 * Yeu cau nguoi dung: "Admin co the bat tat moi chuc nang chi tiet toan cay hay
 * tung acc. Vi du co the tat phan kinh doanh thi ca cap do hoac ca cay hoac
 * nhung cap duoc chon hoac nhung acc duoc chon se khong thay phan do nua,
 * tuong tu voi moi phan".
 *
 * Trang nay gom ba pham vi:
 *   - TOAN CAY (TREE): ap dung cho toan bo cay, ghi vao nut goc.
 *   - THEO NUT (NODE): ap dung cho mot nut va nhanh con.
 *   - THEO TAI KHOAN (USERS): ap dung cho danh sach tai khoan duoc chon.
 *
 * Moi module (chuc nang lon) co cong tac bat/tat rieng. Tat module se dong
 * cac quyen hanh dong thuoc module do o moi pham vi: o giao dien menu bien mat,
 * o gateway API tra 403, o service nghiep vu tra 403.
 *
 * Backend: `GET /api/v1/capabilities/catalog`, `GET|POST /api/v1/capabilities/scope`,
 * `GET|PUT /api/v1/user-capabilities/{id}`.
 */
import { useMemo, useState } from "react";
import {
  useApplyCapabilityScope,
  useCapabilityCatalog,
  useScopeCapabilities,
  useSetUserCapability,
  useUserCapabilities,
  type CapabilityScope,
} from "@/entities/capability/api";
import { useOrgNodes, useUsers } from "@/entities/org/api";
import { capabilityLabel } from "@/entities/org/capability";
import { Badge } from "@/shared/ui/Badge";
import { Button } from "@/shared/ui/Button";
import { Card, CardHeader } from "@/shared/ui/Card";
import { EmptyState } from "@/shared/ui/EmptyState";
import { Icon } from "@/shared/ui/Icon";
import { SkeletonRegion } from "@/shared/ui/Skeleton";
import { toast } from "@/shared/ui/toast-store";

/** Cac pham vi ap dung quyen. */
const SCOPES: { id: CapabilityScope; label: string; hint: string }[] = [
  {
    id: "TREE",
    label: "Toan cay",
    hint: "Moi tai khoan trong cay deu bi ap dung.",
  },
  {
    id: "NODE",
    label: "Theo nut to chuc",
    hint: "Ap dung cho nut da chon va nhanh con cua no.",
  },
  {
    id: "USERS",
    label: "Theo tai khoan",
    hint: "Ap dung rieng cho tung tai khoan duoc chon.",
  },
];

/** Nguon quyet dinh cua mot quyen. */
const SOURCE_LABEL: Record<string, string> = {
  user: "Tai khoan",
  node: "Nut to chuc",
  tree: "Toan cay",
  default: "Mac dinh theo cap bac",
};

/** Ten hien thi cua nguon quyet dinh. */
function sourceLabel(source: string): string {
  return SOURCE_LABEL[source] ?? source;
}

/**
 * Trang thai cua mot quyen o pham vi dang chon.
 *
 * "GRANT" la dang bat, "DENY" la dang tat, rong la pham vi khong tu quyet
 * dinh quyen do (nguoi dung ke thua tu cap tren hoac mac dinh theo cap bac).
 */
type ScopeEffect = "GRANT" | "DENY" | "";

export function CapabilityMatrixPage() {
  const catalogQuery = useCapabilityCatalog();
  const nodesQuery = useOrgNodes();
  const usersQuery = useUsers();
  const applyScope = useApplyCapabilityScope();
  const setUserCapability = useSetUserCapability();

  const [scope, setScope] = useState<CapabilityScope>("TREE");
  const [selectedNodeIds, setSelectedNodeIds] = useState<number[]>([]);
  const [selectedUserIds, setSelectedUserIds] = useState<string[]>([]);
  const [pendingCapability, setPendingCapability] = useState<string | null>(null);

  const modules = catalogQuery.data?.modules ?? [];
  const capabilities = catalogQuery.data?.capabilities ?? [];

  const scopeReady =
    scope === "TREE" ||
    (scope === "NODE" && selectedNodeIds.length > 0) ||
    (scope === "USERS" && selectedUserIds.length > 0);

  const scopeQuery = useScopeCapabilities(
    scope,
    scope === "NODE" ? selectedNodeIds : [],
    scope === "USERS" ? selectedUserIds : [],
    scopeReady,
  );

  /**
   * Trang thai hieu luc cua mot quyen o pham vi dang chon.
   *
   * Khi pham vi co nhieu muc (nhieu nut hoac nhieu tai khoan), quyen dang
   * "GRANT" o it nhat mot muc va "DENY" o tat ca cac muc con lai thì dang
   * tat o pham vi do. Quyen khong co ban ghi o muc nao thi chua duoc quyet
   * dinh o pham vi nay.
   */
  const scopeEffects = useMemo(() => {
    const map = new Map<string, ScopeEffect>();
    const entries = scopeQuery.data?.entries ?? [];
    if (entries.length === 0) {
      return map;
    }
    const all = new Set<string>();
    for (const entry of entries) {
      for (const c of entry.capabilities) {
        all.add(c.capability);
      }
    }
    for (const capability of all) {
      const effects = entries.map((entry) => {
        const found = entry.capabilities.find((c) => c.capability === capability);
        return found?.effect ?? "";
      });
      const hasGrant = effects.some((e) => e === "GRANT");
      const allDeny = effects.every((e) => e === "DENY");
      if (hasGrant && !allDeny) {
        map.set(capability, "GRANT");
      } else if (allDeny) {
        map.set(capability, "DENY");
      } else {
        map.set(capability, "");
      }
    }
    return map;
  }, [scopeQuery.data]);

  /**
   * Tat hoac bat mot quyen theo pham vi dang chon.
   *
   * Quyen dang GRANT o pham vi thi tat (DENY). Nguoc lai thi bat (GRANT).
   */
  const toggleScope = (capability: string) => {
    const current = scopeEffects.get(capability) ?? "";
    const effect = current === "GRANT" ? "DENY" : "GRANT";
    setPendingCapability(capability);
    applyScope.mutate(
      {
        scope,
        orgNodeIds: scope === "NODE" ? selectedNodeIds : undefined,
        userIds: scope === "USERS" ? selectedUserIds : undefined,
        capability,
        effect,
      },
      {
        onSuccess: (data) => {
          toast.success(
            `Da ${effect === "DENY" ? "tat" : "bat"} quyen cho ${data.affected_count} tai khoan`,
          );
        },
        onError: (err) =>
          toast.danger(
            "Khong luu duoc thay doi quyen",
            err instanceof Error ? err.message : "Vui long thu lai.",
          ),
        onSettled: () => setPendingCapability(null),
      },
    );
  };

  /** Bat/tat quyen rieng cho mot tai khoan. */
  const toggleForUser = (
    userId: string,
    capability: string,
    currentlyOn: boolean,
  ) => {
    const effect = currentlyOn ? "DENY" : "GRANT";
    setPendingCapability(capability);
    setUserCapability.mutate(
      { userId, capability, effect },
      {
        onSuccess: () => toast.success("Da cap nhat quyen tai khoan"),
        onError: (err) =>
          toast.danger(
            "Khong luu duoc thay doi quyen",
            err instanceof Error ? err.message : "Vui long thu lai.",
          ),
        onSettled: () => setPendingCapability(null),
      },
    );
  };

  const nodes = nodesQuery.data ?? [];
  const users = usersQuery.data ?? [];

  /** Quyen khong thuoc module nao. */
  const sharedCapabilities = capabilities.filter(
    (c) =>
      !c.startsWith("module.") &&
      !modules.some((m) => m.capabilities.includes(c)),
  );

  return (
    <div className="flex flex-col gap-4">
      <header>
        <h1 className="text-page-title text-[var(--text-primary)]">
          Ma tran quyen & Tinh nang
        </h1>
        <p className="text-body-comfortable mt-1 text-[var(--text-muted)]">
          Bat hoac tat tung chuc nang chi tiet theo toan cay, theo nut to chuc
          hoac theo tung tai khoan. Quyen bi tat thi menu bien mat va API tra
          403.
        </p>
      </header>

      {/* Chon pham vi */}
      <Card>
        <CardHeader
          title="Pham vi ap dung"
          description="Chon noi quyet dinh se ap dung. Pham vi cu the hon duoc uu tien cao hon."
        />
        <div className="mt-3 flex flex-wrap gap-2">
          {SCOPES.map((s) => (
            <button
              key={s.id}
              type="button"
              onClick={() => setScope(s.id)}
              aria-pressed={scope === s.id}
              className={[
                "rounded-[var(--radius-control)] border px-3 py-2 text-left",
                "transition-colors duration-[var(--duration-fast)]",
                scope === s.id
                  ? "border-[var(--accent)] bg-[var(--accent-soft)]"
                  : "border-[var(--border-subtle)] hover:bg-[var(--bg-hover)]",
              ].join(" ")}
            >
              <span className="block text-body-comfortable font-medium text-[var(--text-primary)]">
                {s.label}
              </span>
              <span className="block text-body-compact text-[var(--text-muted)]">
                {s.hint}
              </span>
            </button>
          ))}
        </div>

        {scope === "NODE" ? (
          <ScopePicker
            label="Nut to chuc duoc chon"
            items={nodes.map((n) => ({
              id: String(n.id),
              label: n.node_name,
              selected: selectedNodeIds.includes(n.id),
            }))}
            emptyText="Khong co nut to chuc nao trong pham vi quan ly."
            onToggle={(id) => {
              const nodeId = Number(id);
              setSelectedNodeIds((prev) =>
                prev.includes(nodeId)
                  ? prev.filter((x) => x !== nodeId)
                  : [...prev, nodeId],
              );
            }}
          />
        ) : null}

        {scope === "USERS" ? (
          <ScopePicker
            label="Tai khoan duoc chon"
            items={users.map((u) => ({
              id: u.id,
              label: u.full_name,
              hint: u.employee_code,
              selected: selectedUserIds.includes(u.id),
            }))}
            emptyText="Khong co tai khoan nao trong pham vi quan ly."
            onToggle={(id) =>
              setSelectedUserIds((prev) =>
                prev.includes(id)
                  ? prev.filter((x) => x !== id)
                  : [...prev, id],
              )
            }
          />
        ) : null}

        {!scopeReady ? (
          <p className="mt-3 text-body-compact text-[var(--status-warning)]">
            Chua chon muc nao de ap dung. Hay chon it nhat mot muc o truoc khi
            bat hoac tat.
          </p>
        ) : null}
      </Card>

      {/* Ma tran module */}
      {catalogQuery.isPending ? (
        <SkeletonRegion label="Dang tai danh muc quyen">
          <div className="flex flex-col gap-2">
            <div className="skeleton-line block h-8 w-56" />
            <div className="skeleton-line block h-24 w-full" />
          </div>
        </SkeletonRegion>
      ) : catalogQuery.isError ? (
        <Card>
          <EmptyState
            title="Khong tai duoc danh muc quyen"
            description="Ban co the chua co quyen quan tri ma tran quyen. Lien he quan tri he thong neu can."
            icon={<Icon name="alert-circle" size={20} />}
          />
        </Card>
      ) : (
        <div className="flex flex-col gap-4">
          {modules.map((module) => (
            <ModuleCard
              key={module.code}
              module={module}
              effects={scopeEffects}
              scopeReady={scopeReady}
              pending={pendingCapability}
              onToggle={toggleScope}
            />
          ))}

          {sharedCapabilities.length > 0 ? (
            <Card>
              <CardHeader
                title="Quyen dung chung"
                description="Cac quyen doc duoc dung chung, khong thuoc module nao."
              />
              <ul className="mt-3 flex flex-col">
                {sharedCapabilities.map((capability) => (
                  <CapabilityRow
                    key={capability}
                    capability={capability}
                    effect={scopeEffects.get(capability) ?? ""}
                    scopeReady={scopeReady}
                    pending={pendingCapability === capability}
                    onToggle={() => toggleScope(capability)}
                  />
                ))}
              </ul>
            </Card>
          ) : null}
        </div>
      )}

      {/* Quyen chi tiet theo tung tai khoan */}
      <UserCapabilitySection
        users={users}
        onToggle={toggleForUser}
        pending={pendingCapability}
      />
    </div>
  );
}

/** Bo chon muc theo pham vi. */
function ScopePicker({
  label,
  items,
  emptyText,
  onToggle,
}: {
  label: string;
  items: { id: string; label: string; hint?: string; selected: boolean }[];
  emptyText: string;
  onToggle: (id: string) => void;
}) {
  return (
    <div className="mt-4">
      <p className="text-table-head mb-2 uppercase tracking-wide text-[var(--text-muted)]">
        {label}
      </p>
      <div className="flex flex-wrap gap-2">
        {items.length === 0 ? (
          <p className="text-body-compact text-[var(--text-muted)]">{emptyText}</p>
        ) : (
          items.map((item) => (
            <button
              key={item.id}
              type="button"
              aria-pressed={item.selected}
              onClick={() => onToggle(item.id)}
              className={[
                "rounded-[var(--radius-control)] border px-2.5 py-1.5",
                "text-body-compact transition-colors duration-[var(--duration-fast)]",
                item.selected
                  ? "border-[var(--accent)] bg-[var(--accent-soft)] text-[var(--accent-text)]"
                  : "border-[var(--border-subtle)] hover:bg-[var(--bg-hover)] text-[var(--text-secondary)]",
              ].join(" ")}
            >
              {item.label}
              {item.hint ? (
                <span className="numeric ml-1 opacity-70">{item.hint}</span>
              ) : null}
            </button>
          ))
        )}
      </div>
    </div>
  );
}

/** Mot module voi cong tac bat/tat va danh sach quyen chi tiet. */
function ModuleCard({
  module,
  effects,
  scopeReady,
  pending,
  onToggle,
}: {
  module: {
    code: string;
    label: string;
    description: string;
    capabilities: string[];
  };
  effects: Map<string, ScopeEffect>;
  scopeReady: boolean;
  pending: string | null;
  onToggle: (capability: string) => void;
}) {
  return (
    <Card>
      <CardHeader
        title={module.label}
        description={module.description}
        action={
          <Button
            size="sm"
            variant="outline"
            disabled={!scopeReady}
            loading={pending === module.code}
            onClick={() => onToggle(module.code)}
          >
            {(effects.get(module.code) ?? "") === "GRANT" ? "Tat module" : "Bat module"}
          </Button>
        }
      />
      <ul className="mt-3 flex flex-col">
        {module.capabilities.map((capability) => (
          <CapabilityRow
            key={capability}
            capability={capability}
            effect={effects.get(capability) ?? ""}
            scopeReady={scopeReady}
            pending={pending === capability}
            onToggle={() => onToggle(capability)}
          />
        ))}
      </ul>
    </Card>
  );
}

/** Mot dong quyen: ten quyen, trang thai pham vi va nut bat/tat. */
function CapabilityRow({
  capability,
  effect,
  scopeReady,
  pending,
  onToggle,
}: {
  capability: string;
  effect: ScopeEffect;
  scopeReady: boolean;
  pending: boolean;
  onToggle: () => void;
}) {
  return (
    <li className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--border-subtle)] py-2.5 last:border-0">
      <div className="min-w-0 flex-1">
        <p className="text-body-comfortable text-[var(--text-primary)]">
          {capabilityLabel(capability)}
        </p>
        <p className="numeric text-body-compact text-[var(--text-muted)]">
          {capability}
        </p>
      </div>
      <div className="flex items-center gap-2">
        <ScopeBadge effect={effect} />
        <Button
          size="sm"
          variant="outline"
          disabled={!scopeReady}
          loading={pending}
          onClick={onToggle}
        >
          {effect === "GRANT" ? "Tat" : "Bat"}
        </Button>
      </div>
    </li>
  );
}

/** Nhan trang thai quyen o pham vi dang chon. */
function ScopeBadge({ effect }: { effect: ScopeEffect }) {
  switch (effect) {
    case "GRANT":
      return <Badge tone="success">Dang bat</Badge>;
    case "DENY":
      return <Badge tone="danger">Dang tat</Badge>;
    default:
      return <Badge tone="neutral">Ke thua</Badge>;
  }
}

/** Phan quyen chi tiet theo tung tai khoan. */
function UserCapabilitySection({
  users,
  onToggle,
  pending,
}: {
  users: { id: string; full_name: string; employee_code?: string }[];
  onToggle: (
    userId: string,
    capability: string,
    currentlyOn: boolean,
  ) => void;
  pending: string | null;
}) {
  const [activeUserId, setActiveUserId] = useState<string | null>(null);
  const viewQuery = useUserCapabilities(activeUserId);

  return (
    <Card>
      <CardHeader
        title="Quyen chi tiet theo tai khoan"
        description="Xem va bat tat tung quyen cua mot tai khoan. Muc nay ghi de quyen ke thua tu nut to chuc."
      />
      <div className="mt-3 flex flex-wrap gap-2">
        {users.length === 0 ? (
          <p className="text-body-compact text-[var(--text-muted)]">
            Khong co tai khoan nao trong pham vi quan ly.
          </p>
        ) : (
          users.map((u) => (
            <button
              key={u.id}
              type="button"
              aria-pressed={activeUserId === u.id}
              onClick={() => setActiveUserId(u.id === activeUserId ? null : u.id)}
              className={[
                "rounded-[var(--radius-control)] border px-2.5 py-1.5",
                "text-body-compact transition-colors duration-[var(--duration-fast)]",
                activeUserId === u.id
                  ? "border-[var(--accent)] bg-[var(--accent-soft)] text-[var(--accent-text)]"
                  : "border-[var(--border-subtle)] hover:bg-[var(--bg-hover)] text-[var(--text-secondary)]",
              ].join(" ")}
            >
              {u.full_name}
            </button>
          ))
        )}
      </div>

      {activeUserId === null ? null : viewQuery.isPending ? (
        <SkeletonRegion label="Dang tai quyen tai khoan">
          <div className="skeleton-line block h-24 w-full" />
        </SkeletonRegion>
      ) : viewQuery.isError ? (
        <p className="mt-3 text-body-compact text-[var(--status-danger)]">
          Khong tai duoc quyen cua tai khoan nay.
        </p>
      ) : viewQuery.data ? (
        <div className="mt-4">
          <div className="mb-2 flex flex-wrap items-center gap-2">
            <h4 className="text-section text-[var(--text-primary)]">
              {viewQuery.data.full_name}
            </h4>
            {viewQuery.data.employee_code ? (
              <Badge tone="neutral">{viewQuery.data.employee_code}</Badge>
            ) : null}
            <Badge tone="info">{viewQuery.data.org_path}</Badge>
          </div>
          <ul className="flex flex-col">
            {viewQuery.data.available.map((capability) => {
              const effective = viewQuery.data?.effective[capability] === true;
              const source = viewQuery.data?.sources[capability] ?? "default";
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
                      {capability} · {sourceLabel(source)}
                    </p>
                  </div>
                  <div className="flex items-center gap-2">
                    <Badge tone={effective ? "success" : "danger"}>
                      {effective ? "Co quyen" : "Khong co quyen"}
                    </Badge>
                    <Button
                      size="sm"
                      variant="outline"
                      loading={pending === capability}
                      onClick={() =>
                        onToggle(activeUserId, capability, effective)
                      }
                    >
                      {effective ? "Tat" : "Bat"}
                    </Button>
                  </div>
                </li>
              );
            })}
          </ul>
        </div>
      ) : null}
    </Card>
  );
}
