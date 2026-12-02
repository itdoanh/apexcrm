import { useMemo, useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import {
  useNotifications,
  useUnreadCounts,
  useBroadcasts,
  categoryLabel,
  priorityColor,
} from "@/entities/notification/api";
import { formatDateTime } from "@/entities/lead/api";
import { Icon } from "@/shared/ui/Icon";
import { Badge } from "@/shared/ui/Badge";
import { Card } from "@/shared/ui/Card";
import { EmptyState } from "@/shared/ui/EmptyState";
import { Input } from "@/shared/ui/Input";
import { SkeletonRegion, SkeletonLine } from "@/shared/ui/Skeleton";

/**
 * Trung tam Thong bao (docs/07 §7.8).
 *
 * Bo cuc: FILTER RAIL (280px) + DANH SACH.
 *
 * Backend da lo pham vi theo nhanh cay, nen frontend khong tu loc theo cap bac.
 *
 * Khung thiet ke UI/UX Phan 4 "TRANG 3": danh sach 2 cot, chip loc, trang
 * thai rong co dinh huong. Moi thong bao dan sang trang doc rieng
 * `/notifications/:id` — yeu cau nguoi dung: "Phan thong bao phai lam 1 trang
 * rieng de doc thong bao do".
 */
export function NotificationCenterPage() {
  const [category, setCategory] = useState<string>("");
  const [unreadOnly, setUnreadOnly] = useState(false);
  const [needle, setNeedle] = useState("");

  const navigate = useNavigate();

  const notificationsQuery = useNotifications({
    limit: 50,
    category: category === "" ? undefined : category,
    unread: unreadOnly,
    search: needle.trim() === "" ? undefined : needle.trim(),
  });
  const countsQuery = useUnreadCounts();
  const broadcastsQuery = useBroadcasts();

  const items = notificationsQuery.data?.items ?? [];
  const counts = countsQuery.data;

  /**
   * Cac nhom danh muc.
   *
   * Backend la nguon su that: `unread-count` tra kem `groups` kem ma danh muc
   * chuan cua tung nhom. Khong hard-code danh sach danh muc o frontend, vi nhom
   * `system` va `hr_sla` moi nhom gop 2 ma danh muc chuan.
   */
  const groups = useMemo(() => counts?.groups ?? [], [counts]);

  return (
    <div className="flex flex-col gap-4">
      <header className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="text-page-title text-[var(--text-primary)]">
            Trung tâm Thông báo
          </h1>
          <p className="text-body-comfortable mt-1 text-[var(--text-muted)]">
            <span className="numeric text-[var(--text-secondary)]">
              {counts?.total ?? 0}
            </span>{" "}
            thông báo chưa đọc.
          </p>
        </div>
        <div className="min-w-[16rem] flex-1 sm:max-w-xs">
          <label className="sr-only" htmlFor="notif-search">
            Tìm thông báo
          </label>
          <Input
            id="notif-search"
            type="search"
            value={needle}
            onChange={(e) => setNeedle(e.target.value)}
            placeholder="Tìm theo tiêu đề hoặc nội dung"
            iconLeft={<Icon name="search" size={16} />}
          />
        </div>
      </header>

      <div className="flex min-h-0 flex-col gap-4 lg:flex-row">
        {/* FILTER RAIL */}
        <aside aria-label="Bộ lọc thông báo" className="w-full shrink-0 lg:w-72">
          <Card className="lg:sticky lg:top-[calc(var(--topbar-height)+1.5rem)]">
            <ul className="flex flex-col gap-0.5">
              <li>
                <FilterButton
                  label="Tất cả"
                  count={items.length}
                  active={category === "" && !unreadOnly}
                  onClick={() => {
                    setCategory("");
                    setUnreadOnly(false);
                  }}
                />
              </li>
              <li>
                <FilterButton
                  label="Chưa đọc"
                  count={counts?.total ?? 0}
                  active={unreadOnly}
                  onClick={() => {
                    setCategory("");
                    setUnreadOnly(true);
                  }}
                />
              </li>
            </ul>

            {groups.length > 0 ? (
              <>
                <h2 className="text-table-head mt-5 mb-1.5 tracking-wide uppercase text-[var(--text-muted)]">
                  Theo nhóm
                </h2>
                <ul className="flex flex-col gap-0.5">
                  {groups.map((group) => (
                    <li key={group.key}>
                      <FilterButton
                        label={group.label}
                        count={group.count}
                        active={category === group.key}
                        onClick={() => setCategory(group.key)}
                      />
                    </li>
                  ))}
                </ul>
              </>
            ) : null}

            {(broadcastsQuery.data ?? []).length > 0 ? (
              <>
                <h2 className="text-table-head mt-5 mb-1.5 tracking-wide uppercase text-[var(--text-muted)]">
                  Thông báo hàng loạt
                </h2>
                <ul className="flex flex-col gap-2">
                  {(broadcastsQuery.data ?? []).map((b) => (
                    <li
                      key={b.id}
                      className="rounded-[var(--radius-control)] border border-[var(--border-subtle)] p-2.5"
                    >
                      <p className="text-body-compact font-medium text-[var(--text-primary)]">
                        {b.title}
                      </p>
                      <p className="text-body-compact mt-0.5 text-[var(--text-muted)]">
                        {b.target_scope} · {formatDateTime(b.starts_at)}
                      </p>
                    </li>
                  ))}
                </ul>
              </>
            ) : null}
          </Card>
        </aside>

        {/* DANH SACH */}
        <Card padding="none" className="min-w-0 flex-1 overflow-hidden">
          {notificationsQuery.isPending ? (
            <SkeletonRegion label="Đang tải thông báo">
              <ul className="divide-y divide-[var(--border-subtle)]">
                {Array.from({ length: 8 }, (_, i) => (
                  <li key={i} className="px-4 py-3">
                    <SkeletonLine width="55%" height="0.8125rem" />
                    <SkeletonLine width="85%" height="0.6875rem" className="mt-2" />
                    <SkeletonLine width="35%" height="0.625rem" className="mt-2" />
                  </li>
                ))}
              </ul>
            </SkeletonRegion>
          ) : notificationsQuery.isError ? (
            <EmptyState
              title="Không tải được thông báo"
              description="Vui lòng kiểm tra kết nối hoặc thử tải lại trang."
              icon={<Icon name="alert-circle" size={22} />}
              actionLabel="Thử lại"
              onAction={() => void notificationsQuery.refetch()}
            />
          ) : items.length === 0 ? (
            <EmptyState
              title={
                unreadOnly
                  ? "Không có thông báo chưa đọc"
                  : needle.trim() !== ""
                    ? "Không tìm thấy thông báo nào"
                    : "Chưa có thông báo nào"
              }
              description={
                unreadOnly
                  ? "Bạn đã đọc hết mọi thông báo. Tuyệt vời."
                  : needle.trim() !== ""
                    ? `Không có thông báo nào khớp với "${needle.trim()}".`
                    : "Thông báo mới sẽ xuất hiện tại đây theo thời gian thực."
              }
              icon={<Icon name="bell" size={22} />}
              actionLabel={
                unreadOnly
                  ? "Xem tất cả thông báo"
                  : needle.trim() !== ""
                    ? "Xoá tìm kiếm"
                    : undefined
              }
              onAction={
                unreadOnly
                  ? () => {
                      setUnreadOnly(false);
                      setCategory("");
                    }
                  : needle.trim() !== ""
                    ? () => setNeedle("")
                    : undefined
              }
            />
          ) : (
            <ul className="divide-y divide-[var(--border-subtle)]">
              {items.map((n) => (
                <li key={n.id}>
                  <button
                    type="button"
                    onClick={() =>
                      void navigate({
                        to: "/notifications/$notificationId",
                        params: { notificationId: n.id },
                      })
                    }
                    className="w-full px-4 py-3 text-left transition-colors hover:bg-[var(--bg-hover)]"
                  >
                    <div className="flex items-center gap-2">
                      <span
                        aria-hidden="true"
                        className="inline-block size-2 shrink-0 rounded-full"
                        style={{ backgroundColor: priorityColor(n.priority) }}
                      />
                      <span
                        className={[
                          "text-body-comfortable truncate",
                          n.is_read
                            ? "text-[var(--text-secondary)]"
                            : "font-medium text-[var(--text-primary)]",
                        ].join(" ")}
                      >
                        {n.title}
                      </span>
                      {n.is_pinned ? (
                        <Icon
                          name="sparkles"
                          size={13}
                          className="shrink-0 text-[var(--accent-text)]"
                        />
                      ) : null}
                      {!n.is_read ? (
                        <span className="ml-auto shrink-0">
                          <Badge tone="accent" compact>
                            Mới
                          </Badge>
                        </span>
                      ) : null}
                    </div>
                    <p className="text-body-compact mt-1 truncate text-[var(--text-muted)]">
                      {n.summary}
                    </p>
                    <p className="text-body-compact mt-1 text-[var(--text-disabled)]">
                      {categoryLabel(n.category)} · {formatDateTime(n.created_at)}
                    </p>
                  </button>
                </li>
              ))}
            </ul>
          )}
        </Card>
      </div>
    </div>
  );
}

/** Nut loc trong rail. */
function FilterButton({
  label,
  count,
  active,
  onClick,
}: {
  label: string;
  count: number;
  active: boolean;
  onClick: () => void;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      aria-pressed={active}
      className={[
        "flex w-full items-center justify-between gap-2 rounded-[var(--radius-control)] px-3 py-2 text-left",
        "text-body-comfortable transition-colors duration-[var(--duration-fast)]",
        active
          ? "bg-[var(--accent-soft)] font-medium text-[var(--accent-text)]"
          : "text-[var(--text-secondary)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]",
      ].join(" ")}
    >
      <span className="truncate">{label}</span>
      <span className="numeric shrink-0 opacity-70">{count}</span>
    </button>
  );
}
