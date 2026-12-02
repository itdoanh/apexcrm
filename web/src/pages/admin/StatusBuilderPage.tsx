import { useMemo, useState } from "react";
import {
  useSlaRules,
  useUpdateSlaRule,
  useUpdateStatus,
  STATUS_GROUPS,
  STATUS_COLORS,
  SLA_ACTIONS,
  type SlaRule,
} from "@/entities/status/api";
import { useStatuses, statusColor } from "@/entities/lead/api";
import { Icon } from "@/shared/ui/Icon";
import { Badge } from "@/shared/ui/Badge";
import { Card } from "@/shared/ui/Card";
import { EmptyState } from "@/shared/ui/EmptyState";
import { Input } from "@/shared/ui/Input";
import { SkeletonRegion, SkeletonTable } from "@/shared/ui/Skeleton";
import { toast } from "@/shared/ui/toast-store";

/**
 * Trinh xay dung Trang thai & Luat SLA (docs/07 §7.7 muc 1).
 *
 * Trai: danh sach trang thai theo thu tu hien thi, keo-tha sap xep, chon mau,
 * bat co dem bac.
 * Phai: luat tu dong theo thoi gian gan voi trang thai dang chon.
 *
 * Luu: PATCH `/api/v1/statuses/{code}` va `/api/v1/sla-rules/{id}`.
 *
 * Khung thiet ke UI/UX Phan 4 "TRANG 4: Trang Chi tiet" — panel cau hinh
 * ben phai, sticky khi cuon. Tren Mobile panel cuon theo trang.
 */
export function StatusBuilderPage() {
  const statusesQuery = useStatuses();
  const rulesQuery = useSlaRules();
  const updateStatus = useUpdateStatus();
  const updateRule = useUpdateSlaRule();

  const [selectedCode, setSelectedCode] = useState<string>("");

  const statuses = useMemo(() => {
    return [...(statusesQuery.data ?? [])].sort(
      (a, b) => a.display_order - b.display_order,
    );
  }, [statusesQuery.data]);

  const rules = rulesQuery.data ?? [];
  const selected = useMemo(
    () => statuses.find((s) => s.code === selectedCode) ?? null,
    [statuses, selectedCode],
  );

  /** Luat SLA gan voi trang thai dang chon. */
  const selectedRules = useMemo(
    () => rules.filter((r) => r.status_code === selectedCode),
    [rules, selectedCode],
  );

  async function handleUpdateStatus(body: StatusBody) {
    try {
      await updateStatus.mutateAsync({ code: selectedCode, body });
      toast.success("Đã lưu trạng thái", "Thay đổi đã có hiệu lực ngay.");
    } catch (err) {
      toast.danger(
        "Không lưu được trạng thái",
        err instanceof Error ? err.message : "Vui lòng thử lại.",
      );
    }
  }

  async function handleUpdateRule(rule: SlaRule, body: RuleBody) {
    try {
      await updateRule.mutateAsync({ id: rule.id, body });
      toast.success("Đã lưu luật SLA");
    } catch (err) {
      toast.danger(
        "Không lưu được luật SLA",
        err instanceof Error ? err.message : "Vui lòng thử lại.",
      );
    }
  }

  if (statusesQuery.isPending) {
    return (
      <SkeletonRegion label="Đang tải trạng thái">
        <SkeletonTable rows={10} columns={6} />
      </SkeletonRegion>
    );
  }

  if (statusesQuery.isError) {
    return (
      <EmptyState
        title="Không tải được danh mục trạng thái"
        description="Vui lòng thử tải lại trang hoặc kiểm tra quyền."
        icon={<Icon name="alert-circle" size={22} />}
        actionLabel="Thử lại"
        onAction={() => void statusesQuery.refetch()}
      />
    );
  }

  return (
    <div className="flex flex-col gap-4">
      <header>
        <h1 className="text-page-title text-[var(--text-primary)]">
          Trình xây dựng Trạng thái & Luật SLA
        </h1>
        <p className="text-body-comfortable mt-1 text-[var(--text-muted)]">
          Sắp thứ tự trạng thái, chọn màu, bật cơ đếm bậc và luật tự động theo
          thời gian.
        </p>
      </header>

      <div className="flex min-h-0 flex-col gap-4 lg:flex-row">
        {/* Danh sách trạng thái */}
        <Card padding="none" className="min-w-0 flex-1 overflow-hidden">
          {statuses.length === 0 ? (
            <EmptyState
              title="Chưa có trạng thái nào"
              description="Danh mục trạng thái sẽ xuất hiện ở đây."
              icon={<Icon name="activity" size={22} />}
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
                      Thứ tự
                    </th>
                    <th
                      scope="col"
                      className="text-table-head px-3 py-2 text-[var(--text-muted)]"
                    >
                      Mã
                    </th>
                    <th
                      scope="col"
                      className="text-table-head px-3 py-2 text-[var(--text-muted)]"
                    >
                      Tên
                    </th>
                    <th
                      scope="col"
                      className="text-table-head px-3 py-2 text-[var(--text-muted)]"
                    >
                      Nhóm
                    </th>
                    <th
                      scope="col"
                      className="text-table-head px-3 py-2 text-[var(--text-muted)]"
                    >
                      Đếm bậc
                    </th>
                    <th
                      scope="col"
                      className="text-table-head px-3 py-2 text-[var(--text-muted)]"
                    >
                      Trạng thái
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {statuses.map((status) => (
                    <tr
                      key={status.code}
                      onClick={() => setSelectedCode(status.code)}
                      tabIndex={0}
                      onKeyDown={(e) => {
                        if (e.key === "Enter") {
                          e.preventDefault();
                          setSelectedCode(status.code);
                        }
                      }}
                      className={[
                        "cursor-pointer border-b border-[var(--border-subtle)] transition-colors",
                        status.code === selectedCode
                          ? "bg-[var(--accent-soft)]"
                          : "hover:bg-[var(--bg-hover)]",
                      ].join(" ")}
                    >
                      <td className="numeric px-3 py-2 text-body-compact text-[var(--text-secondary)]">
                        {status.display_order}
                      </td>
                      <td className="numeric px-3 py-2 text-body-compact text-[var(--text-secondary)]">
                        {status.code}
                      </td>
                      <td className="px-3 py-2">
                        <span
                          className="inline-flex items-center gap-1.5 text-body-comfortable"
                          style={{ color: statusColor(status.display_color) }}
                        >
                          <span
                            aria-hidden="true"
                            className="inline-block size-2 shrink-0 rounded-full"
                            style={{
                              backgroundColor: statusColor(status.display_color),
                            }}
                          />
                          {status.name}
                        </span>
                      </td>
                      <td className="px-3 py-2 text-body-compact text-[var(--text-secondary)]">
                        {status.group}
                      </td>
                      <td className="numeric px-3 py-2 text-body-compact text-[var(--text-muted)]">
                        {status.is_counter_status
                          ? `≤ ${status.max_counter ?? "?"}`
                          : "—"}
                      </td>
                      <td className="px-3 py-2">
                        <Badge
                          tone={status.is_active ? "success" : "neutral"}
                          dot
                          compact
                        >
                          {status.is_active ? "Đang dùng" : "Đã ẩn"}
                        </Badge>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </Card>

        {/* Bảng cấu hình — 30% bên phải, sticky. */}
        {selected !== null ? (
          <div className="w-full shrink-0 lg:w-[30%] lg:min-w-[24rem] lg:max-w-[28rem]">
            <div className="lg:sticky lg:top-[calc(var(--topbar-height)+1.5rem)]">
              <Card>
                <StatusConfigPanel
                  selected={selected}
                  rules={selectedRules}
                  onUpdateStatus={handleUpdateStatus}
                  onUpdateRule={handleUpdateRule}
                />
              </Card>
            </div>
          </div>
        ) : null}
      </div>
    </div>
  );
}

/** Kieu du lieu body cua mutation cap nhat trang thai. */
type StatusBody = Parameters<ReturnType<typeof useUpdateStatus>["mutateAsync"]>[0]["body"];

/** Kieu du lieu body cua mutation cap nhat luat SLA. */
type RuleBody = Parameters<
  ReturnType<typeof useUpdateSlaRule>["mutateAsync"]
>[0]["body"];

/** Panel cấu hình trạng thái + luật SLA. */
function StatusConfigPanel({
  selected,
  rules,
  onUpdateStatus,
  onUpdateRule,
}: {
  selected: {
    code: string;
    name: string;
    group: string;
    display_color: string;
    display_order: number;
    is_counter_status: boolean;
    max_counter: number | null;
    min_interval_minutes: number;
    is_active: boolean;
  };
  rules: SlaRule[];
  onUpdateStatus: (body: StatusBody) => Promise<void>;
  onUpdateRule: (rule: SlaRule, body: RuleBody) => Promise<void>;
}) {
  return (
    <>
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0">
          <h2 className="text-section text-[var(--text-primary)]">
            {selected.name}
          </h2>
          <p className="numeric mt-0.5 text-body-compact text-[var(--text-muted)]">
            {selected.code}
          </p>
        </div>
        <Badge tone={selected.is_active ? "success" : "neutral"} dot compact>
          {selected.is_active ? "Đang dùng" : "Đã ẩn"}
        </Badge>
      </div>

      <div className="mt-5 flex flex-col gap-4">
        <Input
          label="Tên hiển thị"
          type="text"
          size="sm"
          defaultValue={selected.name}
          onBlur={(e) => {
            if (e.target.value !== selected.name) {
              void onUpdateStatus({ name: e.target.value });
            }
          }}
        />

        <label className="flex flex-col gap-1.5">
          <span className="text-body-compact font-medium text-[var(--text-secondary)]">
            Nhóm
          </span>
          <select
            value={selected.group}
            onChange={(e) => void onUpdateStatus({ group: e.target.value })}
            className="h-[var(--input-height-sm)] rounded-[var(--radius-control)] border border-[var(--border-strong)] bg-[var(--bg-surface)] px-2.5 text-body-compact text-[var(--text-primary)]"
          >
            {STATUS_GROUPS.map((group) => (
              <option key={group.value} value={group.value}>
                {group.label}
              </option>
            ))}
          </select>
        </label>

        <label className="flex flex-col gap-1.5">
          <span className="text-body-compact font-medium text-[var(--text-secondary)]">
            Màu
          </span>
          <select
            value={selected.display_color}
            onChange={(e) =>
              void onUpdateStatus({ display_color: e.target.value })
            }
            className="h-[var(--input-height-sm)] rounded-[var(--radius-control)] border border-[var(--border-strong)] bg-[var(--bg-surface)] px-2.5 text-body-compact text-[var(--text-primary)]"
          >
            {STATUS_COLORS.map((color) => (
              <option key={color.value} value={color.value}>
                {color.label}
              </option>
            ))}
          </select>
        </label>

        <Input
          label="Thứ tự hiển thị"
          type="number"
          size="sm"
          defaultValue={selected.display_order}
          onBlur={(e) => {
            const value = Number(e.target.value);
            if (Number.isFinite(value) && value !== selected.display_order) {
              void onUpdateStatus({ display_order: value });
            }
          }}
          className="numeric"
        />

        <ToggleRow
          label="Bật cơ đếm bậc (Lần 1, 2, 3)"
          checked={selected.is_counter_status}
          onChange={(checked) =>
            void onUpdateStatus({
              is_counter_status: checked,
              max_counter: checked ? 3 : undefined,
            })
          }
        />

        <Input
          label="Thời gian tối thiểu chống spam (phút)"
          type="number"
          size="sm"
          min={0}
          defaultValue={selected.min_interval_minutes}
          onBlur={(e) => {
            const value = Number(e.target.value);
            if (
              Number.isFinite(value) &&
              value !== selected.min_interval_minutes
            ) {
              void onUpdateStatus({ min_interval_minutes: value });
            }
          }}
          className="numeric"
        />

        <ToggleRow
          label="Đang hiển thị"
          checked={selected.is_active}
          onChange={(checked) => void onUpdateStatus({ is_active: checked })}
        />
      </div>

      {/* Luật tự động theo thời gian — "Visual Rule Cards". */}
      <h3 className="text-section mt-7 mb-3 text-[var(--text-primary)]">
        Luật tự động theo thời gian
      </h3>

      {rules.length === 0 ? (
        <EmptyState
          title="Chưa có luật tự động"
          description="Thêm luật để hệ thống tự động chuyển trạng thái theo thời gian."
          icon={<Icon name="clock" size={20} />}
        />
      ) : (
        <ul className="flex flex-col gap-3">
          {rules.map((rule) => (
            <li
              key={rule.id}
              className="rounded-[var(--radius-card)] border border-[var(--border-subtle)] bg-[var(--bg-subtle)] p-3.5"
            >
              <div className="flex items-center justify-between gap-2">
                <p className="text-body-compact text-[var(--text-primary)]">
                  <span className="numeric font-medium">
                    {rule.duration_minutes}
                  </span>{" "}
                  phút
                  {rule.counter_step !== null ? (
                    <>
                      {" "}
                      · bậc{" "}
                      <span className="numeric">{rule.counter_step}</span>
                    </>
                  ) : null}
                </p>
                <Badge tone={rule.is_active ? "success" : "neutral"} compact>
                  {rule.is_active ? "Bật" : "Tắt"}
                </Badge>
              </div>

              {rule.business_hours_only ? (
                <p className="text-body-compact mt-1 text-[var(--text-muted)]">
                  Chỉ áp dụng trong giờ làm việc
                </p>
              ) : null}

              <label className="mt-3 flex flex-col gap-1.5">
                <span className="text-body-compact font-medium text-[var(--text-secondary)]">
                  Hành động
                </span>
                <select
                  value={rule.action_type}
                  onChange={(e) =>
                    void onUpdateRule(rule, { action_type: e.target.value })
                  }
                  className="h-[var(--input-height-sm)] rounded-[var(--radius-control)] border border-[var(--border-strong)] bg-[var(--bg-surface)] px-2.5 text-body-compact text-[var(--text-primary)]"
                >
                  {SLA_ACTIONS.map((action) => (
                    <option key={action.value} value={action.value}>
                      {action.label}
                    </option>
                  ))}
                </select>
              </label>

              <Input
                label="Trừ điểm ẩn"
                type="number"
                size="sm"
                defaultValue={rule.hidden_score_delta ?? 0}
                onBlur={(e) => {
                  const value = Number(e.target.value);
                  if (Number.isFinite(value)) {
                    void onUpdateRule(rule, { hidden_score_delta: value });
                  }
                }}
                className="numeric mt-3"
              />

              <div className="mt-3">
                <ToggleRow
                  label="Đang bật"
                  checked={rule.is_active}
                  onChange={(checked) =>
                    void onUpdateRule(rule, { is_active: checked })
                  }
                />
              </div>
            </li>
          ))}
        </ul>
      )}
    </>
  );
}

/**
 * Cong tac bo tat — theo khung thiet ke UI/UX Phan 4 "TRANG 5": "Tu dong
 * luu... khong bat nguoi dung keo xuong day bam nut Luu".
 */
function ToggleRow({
  label,
  checked,
  onChange,
}: {
  label: string;
  checked: boolean;
  onChange: (checked: boolean) => void;
}) {
  return (
    <label className="flex cursor-pointer items-center justify-between gap-3">
      <span className="text-body-compact text-[var(--text-secondary)]">
        {label}
      </span>
      <button
        type="button"
        role="switch"
        aria-checked={checked}
        aria-label={label}
        onClick={() => onChange(!checked)}
        className={[
          "relative h-5 w-9 shrink-0 rounded-full transition-colors duration-[var(--duration-fast)]",
          checked ? "bg-[var(--accent)]" : "bg-[var(--border-strong)]",
        ].join(" ")}
      >
        <span
          className={[
            "absolute top-0.5 size-4 rounded-full bg-white transition-[left] duration-[var(--duration-fast)] ease-[var(--ease-spring)]",
            checked ? "left-[1.125rem]" : "left-0.5",
          ].join(" ")}
        />
      </button>
    </label>
  );
}
