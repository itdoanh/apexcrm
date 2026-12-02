import { useMemo, useState } from "react";
import { useOrgNodes, useUsers } from "@/entities/org/api";
import {
  useAssignLeadHolds,
  useLeadHolds,
  HOLD_STATUS_LABEL,
} from "@/entities/leads/holds";
import { Badge } from "@/shared/ui/Badge";
import { Button } from "@/shared/ui/Button";
import { Card, CardHeader, Inset } from "@/shared/ui/Card";
import { EmptyState } from "@/shared/ui/EmptyState";
import { Icon } from "@/shared/ui/Icon";
import { SkeletonRegion, SkeletonTable } from "@/shared/ui/Skeleton";

/**
 * Hop thu cho chia thu cong (docs/03 muc 3.3, yeucau.md §3.2.A).
 *
 * Khi mot cap trong cay KHONG bat tu dong chia, data moi dung lai o cap do,
 * he thong thong bao cho quan ly cap do va data nam trong hop thu nay. Quan ly
 * chon data va giao cho cap duoi hoac nhan vien.
 *
 * Nguoi nhan duoc chon theo hai dang:
 *   1. Cap duoi — mot nut trong cay (vd "Quan ly Ban"). Data se do chinh do
 *      phan bo tiep theo chinh sach cua cap do.
 *   2. Nhan vien — mot nguoi cu the. Data duoc giao thang cho nguoi do.
 */

/** Mot muc trong danh sach chon nguoi nhan. */
interface MucChon {
  /** Nhanh to chuc cua muc. */
  orgPath: string;
  /** Ma nut to chuc (bang 0 neu la nhan vien khong co nut rieng). */
  orgNodeId: number;
  /** Ten hien thi. */
  ten: string;
  /** Mo ta phu (chuc danh, cap). */
  moTa: string;
  /**
   * Ma nguoi dung nhan data.
   *
   * Khi chon CAP DUOI, day la quan ly truc tiep cua nut do: data duoc giao
   * cho nguoi quan ly do de no chay tiep phan bo theo chinh sach cua cap do.
   * Khi chon NHAN VIEN, day chinh nguoi do nhan data.
   */
  userId: string;
}

export function HoldQueuePage() {
  const holdsQuery = useLeadHolds();
  const nodesQuery = useOrgNodes();
  const usersQuery = useUsers();
  const assign = useAssignLeadHolds();

  const [selected, setSelected] = useState<Set<string>>(new Set());
  const [recipient, setRecipient] = useState<MucChon | null>(null);
  const [filter, setFilter] = useState<"cap-duoi" | "nhan-vien">("cap-duoi");
  const [error, setError] = useState<string | null>(null);

  const holds = holdsQuery.data?.items ?? [];
  const nodes = nodesQuery.data ?? [];
  const users = usersQuery.data ?? [];

  // Muc chon duoc gioi han trong nhanh cua nguoi goi: chi dung nut va nguoi
  // duoc gan vao nhanh do. Backend cung kiem tra lai khi chia.
  const mucChon = useMemo<MucChon[]>(() => {
    if (filter === "cap-duoi") {
      return nodes
        .filter((n) => n.manager_user_id !== undefined && n.manager_user_id !== "")
        .map((n) => ({
          orgPath: n.org_path,
          orgNodeId: n.id,
          ten: n.node_name,
          moTa: "Cấp quản lý",
          // Data giao cho quan ly truc tiep cua nut nay de cap do chay tiep
          // phan bo theo chinh sach cua ho.
          userId: n.manager_user_id as string,
        }));
    }
    return users
      .filter((u) => u.status === "ACTIVE")
      .map((u) => ({
        orgPath: u.org_path,
        orgNodeId: u.org_node_id,
        ten: u.full_name,
        moTa: u.level_code,
        userId: u.id,
      }));
  }, [filter, nodes, users]);

  const toggle = (leadId: string) => {
    setSelected((prev) => {
      const next = new Set(prev);
      if (next.has(leadId)) {
        next.delete(leadId);
      } else {
        next.add(leadId);
      }
      return next;
    });
  };

  const toggleAll = () => {
    setSelected((prev) => {
      if (prev.size === holds.length) {
        return new Set();
      }
      return new Set(holds.map((h) => h.lead_id));
    });
  };

  const canSubmit = selected.size > 0 && recipient !== null;

  const submit = () => {
    if (!canSubmit || recipient === null) {
      return;
    }
    setError(null);
    assign.mutate(
      {
        lead_ids: [...selected],
        // Nguoi nhan cuoi cung: quan ly truc tiep cua cap duoi (neu chon cap
        // duoi) hoac chinh nhan vien (neu chon nhan vien).
        to_user_id: recipient.userId,
        to_org_node_id: recipient.orgNodeId,
        to_org_path: recipient.orgPath,
      },
      {
        onSuccess: () => {
          setSelected(new Set());
          setRecipient(null);
        },
        onError: (e) => {
          setError(e instanceof Error ? e.message : "Chia dữ liệu không thành công");
        },
      },
    );
  };

  return (
    <div className="flex flex-col gap-4">
      <header>
        <h1 className="text-page-title text-[var(--text-primary)]">
          Hộp thư chờ chia
        </h1>
        <p className="text-body-comfortable mt-1 text-[var(--text-muted)]">
          Data dừng lại ở cấp của bạn vì cấp đó không bật tự động chia. Chọn
          data và giao cho cấp dưới hoặc nhân viên.
        </p>
      </header>

      {/* Bang chon data trong hop thu */}
      <section aria-labelledby="hop-thu-danh-sach">
        <Card>
          <CardHeader
            title="Data đang chờ chia"
            description={
              holdsQuery.data !== undefined
                ? `${holdsQuery.data.total} data trong hộp thư của bạn`
                : "Danh sách data chờ chia tay"
            }
            action={
              <Button
                variant="ghost"
                size="sm"
                onClick={toggleAll}
                disabled={holds.length === 0}
              >
                {selected.size === holds.length && holds.length > 0
                  ? "Bỏ chọn tất cả"
                  : "Chọn tất cả"}
              </Button>
            }
          />

          <div className="mt-4">
            {holdsQuery.isPending ? (
              <SkeletonTable rows={5} columns={5} />
            ) : holdsQuery.isError ? (
              <EmptyState
                title="Không đọc được hộp thư"
                description="Chưa đọc được danh sách data chờ chia. Thử tải lại trang hoặc liên hệ quản trị hệ thống."
                icon={<Icon name="alert-circle" size={20} />}
              />
            ) : holds.length === 0 ? (
              <EmptyState
                title="Hộp thư đang trống"
                description="Hiện không có data nào chờ bạn chia tay. Data mới sẽ xuất hiện ở đây khi cấp của bạn không bật tự động chia."
                icon={<Icon name="inbox" size={20} />}
              />
            ) : (
              <Inset>
                <table className="w-full border-collapse text-left">
                  <thead>
                    <tr className="border-b border-[var(--border-subtle)]">
                      <th scope="col" className="w-10 px-3 py-2.5">
                        <input
                          type="checkbox"
                          aria-label="Chọn tất cả data"
                          checked={holds.length > 0 && selected.size === holds.length}
                          onChange={toggleAll}
                          className="size-4 accent-[var(--accent)]"
                        />
                      </th>
                      <th
                        scope="col"
                        className="px-3 py-2.5 text-body-compact font-medium text-[var(--text-muted)]"
                      >
                        Data
                      </th>
                      <th
                        scope="col"
                        className="px-3 py-2.5 text-body-compact font-medium text-[var(--text-muted)]"
                      >
                        Nguồn
                      </th>
                      <th
                        scope="col"
                        className="px-3 py-2.5 text-body-compact font-medium text-[var(--text-muted)]"
                      >
                        Trạng thái
                      </th>
                      <th
                        scope="col"
                        className="px-3 py-2.5 text-body-compact font-medium text-[var(--text-muted)]"
                      >
                        Vào hộp thư
                      </th>
                    </tr>
                  </thead>
                  <tbody>
                    {holds.map((hold) => (
                      <tr
                        key={hold.lead_id}
                        className="border-b border-[var(--border-subtle)] last:border-0"
                      >
                        <td className="px-3 py-2.5">
                          <input
                            type="checkbox"
                            aria-label={`Chọn data ${hold.alias_name || hold.lead_id}`}
                            checked={selected.has(hold.lead_id)}
                            onChange={() => toggle(hold.lead_id)}
                            className="size-4 accent-[var(--accent)]"
                          />
                        </td>
                        <td className="px-3 py-2.5">
                          <span className="text-body-comfortable text-[var(--text-primary)]">
                            {hold.alias_name || hold.lead_id}
                          </span>
                          {hold.phone_masked !== "" ? (
                            <span className="numeric ml-2 text-body-compact text-[var(--text-muted)]">
                              {hold.phone_masked}
                            </span>
                          ) : null}
                        </td>
                        <td className="px-3 py-2.5 text-body-comfortable text-[var(--text-secondary)]">
                          {hold.source_code}
                        </td>
                        <td className="px-3 py-2.5">
                          <Badge tone="warning" compact>
                            {HOLD_STATUS_LABEL[hold.status] ?? hold.status}
                          </Badge>
                        </td>
                        <td className="numeric px-3 py-2.5 text-body-compact text-[var(--text-muted)]">
                          {new Date(hold.created_at).toLocaleString("vi-VN")}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </Inset>
            )}
          </div>
        </Card>
      </section>

      {/* Chon nguoi nhan */}
      <section aria-labelledby="hop-thu-chia">
        <Card>
          <CardHeader
            title="Giao cho"
            description="Chọn cấp dưới (data sẽ tiếp tục đi theo chính sách của cấp đó) hoặc giao thẳng cho một nhân viên."
          />

          <div className="mt-4 flex flex-col gap-3">
            <div
              role="tablist"
              aria-label="Kiểu người nhận"
              className="inline-flex w-fit gap-1 rounded-[var(--radius-control)] bg-[var(--bg-subtle)] p-1"
            >
              <Button
                role="tab"
                aria-selected={filter === "cap-duoi"}
                variant={filter === "cap-duoi" ? "primary" : "ghost"}
                size="sm"
                onClick={() => {
                  setFilter("cap-duoi");
                  setRecipient(null);
                }}
              >
                Cấp dưới
              </Button>
              <Button
                role="tab"
                aria-selected={filter === "nhan-vien"}
                variant={filter === "nhan-vien" ? "primary" : "ghost"}
                size="sm"
                onClick={() => {
                  setFilter("nhan-vien");
                  setRecipient(null);
                }}
              >
                Nhân viên
              </Button>
            </div>

            {nodesQuery.isPending || usersQuery.isPending ? (
              <SkeletonRegion label="Đang tải danh sách người nhận">
                <div className="flex flex-col gap-2">
                  {Array.from({ length: 4 }, (_, i) => (
                    <div
                      key={i}
                      className="skeleton-line block h-9 w-full rounded-[var(--radius-control)]"
                    />
                  ))}
                </div>
              </SkeletonRegion>
            ) : mucChon.length === 0 ? (
              <EmptyState
                title="Không có người nhận"
                description="Chưa có cấp dưới hay nhân viên nào trong phạm vi của bạn để giao data."
                icon={<Icon name="users" size={20} />}
              />
            ) : (
              <Inset className="max-h-72 overflow-y-auto">
                <ul className="divide-y divide-[var(--border-subtle)]">
                  {mucChon.map((muc) => {
                    const isActive =
                      recipient !== null &&
                      recipient.orgPath === muc.orgPath &&
                      recipient.userId === muc.userId;
                    return (
                      <li key={`${muc.userId}-${muc.orgPath}`}>
                        <button
                          type="button"
                          onClick={() => setRecipient(muc)}
                          aria-pressed={isActive}
                          className={[
                            "flex w-full items-center justify-between gap-3 px-3 py-2.5 text-left",
                            "transition-colors duration-[var(--duration-fast)] hover:bg-[var(--bg-hover)]",
                            isActive ? "bg-[var(--accent-soft)]" : "",
                          ].join(" ")}
                        >
                          <span className="min-w-0">
                            <span className="block truncate text-body-comfortable text-[var(--text-primary)]">
                              {muc.ten}
                            </span>
                            <span className="block truncate text-body-compact text-[var(--text-muted)]">
                              {muc.orgPath}
                            </span>
                          </span>
                          <span className="flex shrink-0 items-center gap-2">
                            <span className="text-body-compact text-[var(--text-muted)]">
                              {muc.moTa}
                            </span>
                            {isActive ? (
                              <Icon name="check" size={16} className="text-[var(--accent-text)]" />
                            ) : null}
                          </span>
                        </button>
                      </li>
                    );
                  })}
                </ul>
              </Inset>
            )}

            {error !== null ? (
              <p
                role="alert"
                className="text-body-compact text-[var(--danger)]"
              >
                {error}
              </p>
            ) : null}

            <div className="flex flex-wrap items-center justify-between gap-3 border-t border-[var(--border-subtle)] pt-3">
              <p className="text-body-compact text-[var(--text-muted)]">
                {selected.size === 0
                  ? "Chưa chọn data nào."
                  : `Đã chọn ${selected.size} data.`}
                {recipient !== null
                  ? ` Sẽ giao cho ${recipient.ten}.`
                  : " Chưa chọn người nhận."}
              </p>
              <Button
                variant="primary"
                onClick={submit}
                disabled={!canSubmit}
                loading={assign.isPending}
                iconLeft={<Icon name="send" size={16} />}
              >
                Gửi data
              </Button>
            </div>
          </div>
        </Card>
      </section>
    </div>
  );
}
