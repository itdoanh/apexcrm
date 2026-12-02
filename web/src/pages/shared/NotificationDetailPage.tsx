import { useEffect } from "react";
import { useNavigate, useParams } from "@tanstack/react-router";
import {
  useNotification,
  useMarkNotificationRead,
  usePinNotification,
  useDeleteNotification,
  categoryLabel,
  priorityColor,
  notificationActionUrl,
  notificationActionLabel,
} from "@/entities/notification/api";
import { formatDateTime } from "@/entities/lead/api";
import { Icon } from "@/shared/ui/Icon";
import { Badge } from "@/shared/ui/Badge";
import { Button } from "@/shared/ui/Button";
import { Card } from "@/shared/ui/Card";
import { EmptyState } from "@/shared/ui/EmptyState";
import { SkeletonRegion, SkeletonLine } from "@/shared/ui/Skeleton";

/**
 * Trang doc thong bao (rieng biet).
 *
 * Yeu cau nguoi dung: "Phan thong bao phai lam 1 trang rieng de doc thong bao
 * do". Trang danh sach `/notifications` chi con vai tro quan ly va loc; noi
 * dung day du duoc doc o day.
 *
 * Bo cuc theo khung thiet ke UI/UX Phan 4 "TRANG 4" (trang chi tiet):
 *   - Cot chinh (70%): noi dung thong bao, du lieu kem theo, hanh dong.
 *   - Cot phu (30%): sticky inspector — danh muc, muc do uu tien, va khu vuc
 *     "Su kien sap toi" (cho san cho su kien trong tuong lai theo yeu cau nguoi
 *     dung).
 *
 * Mobile: hanh dong chinh nam trong thanh hanh dong co dinh o day (vung xanh
 * cua nguoi cam — khung thiet ke UI/UX §2.2).
 */

/** Do uu tien hien thi. */
function priorityTone(
  priority: string,
): "danger" | "warning" | "info" | "neutral" {
  switch (priority) {
    case "CRITICAL":
    case "URGENT":
      return "danger";
    case "HIGH":
      return "warning";
    case "LOW":
      return "neutral";
    default:
      return "info";
  }
}

export function NotificationDetailPage() {
  const { notificationId } = useParams({ strict: false }) as {
    notificationId?: string;
  };
  const navigate = useNavigate();

  const query = useNotification(notificationId);
  const markRead = useMarkNotificationRead();
  const pin = usePinNotification();
  const remove = useDeleteNotification();

  const notification = query.data;

  // Mo trang thi "chua doc" thi danh dau da doc ngay. Day la thoi quen
  // chuan cua hop thu: mo thong bao la da doc.
  useEffect(() => {
    if (notification === undefined || notification.is_read) {
      return;
    }
    markRead.mutate({ id: notification.id, isRead: true });
    // Chi chay khi thong bao doi, khong phai khi mutation doi trang thai.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [notification?.id, notification?.is_read]);

  if (query.isPending) {
    return (
      <SkeletonRegion label="Đang tải thông báo">
        <div className="flex flex-col gap-4">
          <div className="skeleton-line block h-8 w-72" />
          <Card>
            <SkeletonLine width="40%" height="0.8125rem" />
            <SkeletonLine width="90%" height="1rem" className="mt-3" />
            <SkeletonLine width="70%" height="0.8125rem" className="mt-2" />
          </Card>
        </div>
      </SkeletonRegion>
    );
  }

  if (query.isError || notification === undefined) {
    return (
      <Card>
        <EmptyState
          title="Không tải được thông báo"
          description="Thông báo này có thể đã bị xoá, hoặc bạn không có quyền đọc."
          icon={<Icon name="alert-circle" size={22} />}
          actionLabel="Quay lại danh sách"
          onAction={() => void navigate({ to: "/notifications" })}
        />
      </Card>
    );
  }

  const entries = Object.entries(notification.payload);

  // Đường dẫn hành động do backend đặt trong payload. Thông báo "đặt mật
  // khẩu" trỏ tới trang đặt mật khẩu kèm token — bấm vào là mở được.
  const actionUrl = notificationActionUrl(notification.payload);
  const actionLabel = notificationActionLabel(notification.event_code);

  return (
    <div className="flex flex-col gap-4 pb-16 lg:pb-0">
      {/* Nut quay lai — nam tren cung, nhung la nut phu khong phai hanh dong chinh. */}
      <button
        type="button"
        onClick={() => void navigate({ to: "/notifications" })}
        className="flex w-fit items-center gap-1.5 text-body-comfortable text-[var(--text-muted)] transition-colors hover:text-[var(--text-primary)]"
      >
        <Icon name="arrow-left" size={16} />
        Danh sách thông báo
      </button>

      <div className="grid min-h-0 grid-cols-1 gap-4 lg:grid-cols-[minmax(0,1fr)_22rem]">
        {/* NOI DUNG CHINH */}
        <div className="flex min-w-0 flex-col gap-4">
          <Card>
            <div className="flex flex-wrap items-start justify-between gap-3">
              <div className="min-w-0 flex-1">
                <div className="flex flex-wrap items-center gap-2">
                  <Badge tone={priorityTone(notification.priority)} dot compact>
                    {notification.priority}
                  </Badge>
                  <Badge tone="neutral" compact>
                    {categoryLabel(notification.category)}
                  </Badge>
                  {notification.is_pinned ? (
                    <Badge tone="accent" compact>
                      Đã ghim
                    </Badge>
                  ) : null}
                </div>
                <h1 className="text-page-title mt-3 text-[var(--text-primary)]">
                  {notification.title}
                </h1>
                <p className="text-body-compact mt-1.5 text-[var(--text-muted)]">
                  {formatDateTime(notification.created_at)}
                  {notification.read_at !== undefined
                    ? ` · Đã đọc lúc ${formatDateTime(notification.read_at)}`
                    : null}
                </p>
              </div>
            </div>

            <p className="text-body-comfortable mt-4 text-[var(--text-primary)]">
              {notification.summary}
            </p>

            {/* HANH DONG CHINH — theo duong dan backend chi dinh trong payload. */}
            {actionUrl !== null ? (
              <div className="mt-5 border-t border-[var(--border-subtle)] pt-5">
                <a
                  href={actionUrl}
                  className="inline-flex h-[var(--button-height-lg)] items-center gap-2 rounded-[var(--radius-control)] bg-[var(--accent)] px-5 text-body-comfortable font-medium text-[var(--accent-contrast)] transition-colors hover:bg-[var(--accent-hover)]"
                >
                  <Icon name="arrow-right" size={16} />
                  {actionLabel}
                </a>
              </div>
            ) : null}
          </Card>

          {/* DU LIEU KEM THEO */}
          {entries.length > 0 ? (
            <Card>
              <h2 className="text-section mb-3 text-[var(--text-primary)]">
                Chi tiết
              </h2>
              <dl className="flex flex-col">
                {entries.map(([key, value]) => (
                  <div
                    key={key}
                    className="flex flex-col gap-1 border-b border-[var(--border-subtle)] py-2.5 last:border-0 sm:flex-row sm:justify-between sm:gap-4"
                  >
                    <dt className="text-body-comfortable break-words text-[var(--text-muted)]">
                      {key}
                    </dt>
                    <dd className="numeric text-body-comfortable break-words text-[var(--text-primary)] sm:text-right">
                      {typeof value === "object"
                        ? JSON.stringify(value)
                        : String(value)}
                    </dd>
                  </div>
                ))}
              </dl>
            </Card>
          ) : null}

          {/* HANH DONG — tren Mobile nam trong thanh co dinh duoi day. */}
          <div className="hidden gap-2 lg:flex">
            <Button
              variant="outline"
              iconLeft={
                <Icon
                  name={notification.is_read ? "mail-open" : "mail"}
                  size={16}
                />
              }
              onClick={() =>
                markRead.mutate({
                  id: notification.id,
                  isRead: !notification.is_read,
                })
              }
              loading={markRead.isPending}
            >
              {notification.is_read ? "Đánh dấu chưa đọc" : "Đánh dấu đã đọc"}
            </Button>
            <Button
              variant="outline"
              iconLeft={<Icon name="sparkles" size={16} />}
              onClick={() =>
                pin.mutate({
                  id: notification.id,
                  isPinned: !notification.is_pinned,
                })
              }
              loading={pin.isPending}
            >
              {notification.is_pinned ? "Bỏ ghim" : "Ghim"}
            </Button>
            <Button
              variant="danger"
              iconLeft={<Icon name="trash-2" size={16} />}
              onClick={() => {
                remove.mutate(
                  { id: notification.id },
                  {
                    onSuccess: () => void navigate({ to: "/notifications" }),
                  },
                );
              }}
              loading={remove.isPending}
            >
              Xoá
            </Button>
          </div>
        </div>

        {/* INSPECTOR PHU (sticky) */}
        <aside
          aria-label="Thông tin thông báo"
          className="lg:sticky lg:top-[calc(var(--topbar-height)+1.5rem)] lg:self-start"
        >
          <Card>
            <h2 className="text-section mb-3 text-[var(--text-primary)]">
              Thông tin
            </h2>
            <dl className="flex flex-col text-body-comfortable">
              <InfoRow label="Danh mục">
                {categoryLabel(notification.category)}
              </InfoRow>
              <InfoRow label="Mã sự kiện">
                <span className="numeric break-all">{notification.event_code}</span>
              </InfoRow>
              <InfoRow label="Mức ưu tiên">
                <span
                  className="inline-flex items-center gap-2"
                  style={{ color: priorityColor(notification.priority) }}
                >
                  <span
                    aria-hidden="true"
                    className="inline-block size-2 shrink-0 rounded-full"
                    style={{
                      backgroundColor: priorityColor(notification.priority),
                    }}
                  />
                  {notification.priority}
                </span>
              </InfoRow>
              <InfoRow label="Trạng thái">
                {notification.is_read ? "Đã đọc" : "Chưa đọc"}
              </InfoRow>
            </dl>
          </Card>

          {/*
            SU KIEN SAP TOI — cho san cho tinh nang su kien.
            Yeu cau nguoi dung: "Dự phòng sau này có sự kiện thì sự kiện
            trực tiếp, hoặc giới thiệu sự kiện trên trang thông báo đó luôn".
            Hien chua co API su kien nen hien thi trang thai rong co dinh huong,
            khong dien du lieu gia.
          */}
          <Card className="mt-4">
            <h2 className="text-section mb-1 text-[var(--text-primary)]">
              Sự kiện sắp tới
            </h2>
            <p className="text-body-compact mb-3 text-[var(--text-muted)]">
              Lịch sự kiện và các buổi họp sẽ hiển thị tại đây.
            </p>
            <EmptyState
              title="Chưa có sự kiện nào"
              description="Khi có sự kiện trong hệ thống, chúng sẽ xuất hiện trong danh sách này."
              icon={<Icon name="calendar" size={20} />}
            />
          </Card>
        </aside>
      </div>

      {/* THANH HANH DONG CO DINH — Mobile (vung xanh cua nguoi cam). */}
      <div className="fixed inset-x-0 bottom-0 z-30 border-t border-[var(--border-subtle)] bg-[var(--bg-surface)]/95 px-4 py-3 backdrop-blur lg:hidden">
        <div className="flex gap-2">
          <Button
            variant="primary"
            block
            iconLeft={
              <Icon
                name={notification.is_read ? "mail-open" : "mail"}
                size={16}
              />
            }
            onClick={() =>
              markRead.mutate({
                id: notification.id,
                isRead: !notification.is_read,
              })
            }
            loading={markRead.isPending}
          >
            {notification.is_read ? "Đánh dấu chưa đọc" : "Đánh dấu đã đọc"}
          </Button>
          <Button
            variant="outline"
            iconLeft={<Icon name="sparkles" size={16} />}
            onClick={() =>
              pin.mutate({
                id: notification.id,
                isPinned: !notification.is_pinned,
              })
            }
            loading={pin.isPending}
            aria-label={notification.is_pinned ? "Bỏ ghim" : "Ghim"}
          />
        </div>
      </div>
    </div>
  );
}

/** Mot dong thong tin trong inspector. */
function InfoRow({
  label,
  children,
}: {
  label: string;
  children: React.ReactNode;
}) {
  return (
    <div className="flex items-baseline justify-between gap-3 border-b border-[var(--border-subtle)] py-2.5 last:border-0">
      <dt className="shrink-0 text-[var(--text-muted)]">{label}</dt>
      <dd className="min-w-0 text-right text-[var(--text-primary)]">
        {children}
      </dd>
    </div>
  );
}
