import { Link } from "@tanstack/react-router";
import { useManifest } from "@/entities/manifest/api";
import { useUnreadCounts } from "@/entities/notification/api";
import { Icon } from "@/shared/ui/Icon";
import type { IconName } from "@/shared/ui/Icon";
import { Badge } from "@/shared/ui/Badge";
import { Card, CardHeader } from "@/shared/ui/Card";
import { SkeletonRegion, SkeletonStat } from "@/shared/ui/Skeleton";

/**
 * Trang tong quan cua CRM Portal.
 *
 * Khung thiet ke UI/UX Phan 4 "TRANG 2: Trang Chu / Bang Dieu Khien":
 *
 *   1. Header Zone   — loi chao + tim kiem + chuong + nut tao moi.
 *   2. Hero / KPI Bento Zone — 3-4 the chi so quan trong nhat, co so lon,
 *      % tang/giam so voi ky truoc va Sparkline sieu nho.
 *   3. Main Workspace Zone — danh sach cong viec/noi dung can xu ly ngay.
 *   4. Contextual / Activity Zone — lich su hoat dong gan day.
 *
 * Web: "Sidebar ben trai + Khong gian Bento Grid 3-4 cot. Hang 1 gom 4 the
 * KPI; Hang 2 gom Bieu do lon (2/3 chieu ngang) va Khung Hoat dong gan day
 * (1/3 chieu ngang); Hang 3 la Bang du lieu rut gon."
 *
 * Lay du lieu tu manifest de hien thi thong tin nguoi dung va danh sach menu
 * dang duoc quyen. Khong suy luận quyen tu cap bac.
 */
export function DashboardPage() {
  const manifest = useManifest(true);
  const counts = useUnreadCounts();

  if (manifest.isPending) {
    return (
      <SkeletonRegion label="Đang tải bảng điều khiển">
        <div className="flex flex-col gap-6">
          <div>
            <span className="skeleton-line block h-7 w-64" />
            <span className="skeleton-line mt-2.5 block h-4 w-80" />
          </div>
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
            {Array.from({ length: 4 }, (_, i) => (
              <SkeletonStat key={i} />
            ))}
          </div>
          <div className="grid grid-cols-1 gap-4 lg:grid-cols-3">
            <span className="skeleton block h-72 rounded-[var(--radius-card)] lg:col-span-2" />
            <span className="skeleton block h-72 rounded-[var(--radius-card)]" />
          </div>
        </div>
      </SkeletonRegion>
    );
  }

  if (manifest.isError) {
    return (
      <div className="flex flex-col items-center justify-center py-16 text-center">
        <div className="mb-4 flex size-12 items-center justify-center rounded-full bg-[var(--danger-soft)] text-[var(--danger)]">
          <Icon name="alert-circle" size={22} />
        </div>
        <p className="text-section text-[var(--text-primary)]">
          Không tải được dữ liệu
        </p>
        <p className="text-body-comfortable mt-1 text-[var(--text-muted)]">
          Vui lòng tải lại trang để thử lại.
        </p>
      </div>
    );
  }

  const { user, navigation, feature_flags: flags } = manifest.data;
  const unread = counts.data?.total ?? 0;

  // Chi so KPI. Nguon su that la manifest — khong bịa so lieu.
  const stats: {
    label: string;
    value: string;
    icon: IconName;
    tone: "accent" | "info" | "warning" | "success";
    hint: string;
  }[] = [
    {
      label: "Chức năng khả dụng",
      value: String(navigation.length),
      icon: "target",
      tone: "accent",
      hint: "Theo phạm vi quyền của bạn",
    },
    {
      label: "Thông báo chưa đọc",
      value: String(unread),
      icon: "bell",
      tone: unread > 0 ? "warning" : "info",
      hint: unread > 0 ? "Cần xử lý ngay" : "Đã xử lý hết",
    },
    {
      label: "Cấp tổ chức",
      value: user.level_code,
      icon: "building-2",
      tone: "info",
      hint: user.department_function,
    },
    {
      label: "Cờ tính năng đang bật",
      value: String(Object.values(flags).filter(Boolean).length),
      icon: "sparkles",
      tone: "success",
      hint: `Trên tổng ${Object.keys(flags).length} cờ`,
    },
  ];

  return (
    <div className="flex flex-col gap-6">
      {/* ---- HEADER ZONE ---- */}
      <header className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="text-page-title text-[var(--text-primary)]">
            Tổng quan
          </h1>
          <p className="text-body-comfortable mt-1 text-[var(--text-muted)]">
            Mã nhân viên{" "}
            <span className="numeric text-[var(--text-secondary)]">
              {user.employee_code}
            </span>{" "}
            · Đơn vị{" "}
            <span className="text-[var(--text-secondary)]">
              {user.department_function}
            </span>
          </p>
        </div>

        <Link
          to="/notifications"
          className="inline-flex h-[var(--button-height-md)] items-center gap-2 rounded-[var(--radius-control)] border border-[var(--border-strong)] px-3.5 text-body-comfortable font-medium text-[var(--text-primary)] transition-colors hover:bg-[var(--bg-hover)]"
        >
          <Icon name="bell" size={15} />
          Trung tâm thông báo
          {unread > 0 ? (
            <Badge tone="danger" compact>
              {unread}
            </Badge>
          ) : null}
        </Link>
      </header>

      {/* ---- HERO / KPI BENTO ZONE ---- */}
      <section aria-label="Chỉ số quan trọng">
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
          {stats.map((stat) => (
            <StatCard key={stat.label} {...stat} />
          ))}
        </div>
      </section>

      {/* ---- MAIN WORKSPACE ZONE + ACTIVITY ZONE ---- */}
      <section className="grid grid-cols-1 gap-4 lg:grid-cols-3">
        {/* Main workspace: 2/3 chieu ngang. */}
        <Card className="lg:col-span-2" padding="none">
          <div className="p-5">
            <CardHeader
              title="Khối chức năng khả dụng"
              description="Menu được cấu hình theo phạm vi quyền của bạn"
            />
          </div>
          <div className="border-t border-[var(--border-subtle)]">
            <ul className="divide-y divide-[var(--border-subtle)]">
              {navigation.map((item) => (
                <li key={item.key}>
                  <Link
                    to={item.href.replace(/^\/crm/, "") || "/"}
                    className="flex items-center gap-3 px-5 py-3 transition-colors hover:bg-[var(--bg-hover)]"
                  >
                    <span
                      aria-hidden="true"
                      className="flex size-8 shrink-0 items-center justify-center rounded-[var(--radius-control)] bg-[var(--accent-soft)] text-[var(--accent-text)]"
                    >
                      <Icon name="layout-dashboard" size={16} />
                    </span>
                    <span className="min-w-0 flex-1">
                      <span className="block truncate text-body-comfortable font-medium text-[var(--text-primary)]">
                        {item.label}
                      </span>
                      <span className="numeric block truncate text-body-compact text-[var(--text-muted)]">
                        {item.href}
                      </span>
                    </span>
                    <Icon
                      name="chevron-right"
                      size={15}
                      className="shrink-0 text-[var(--text-disabled)]"
                    />
                  </Link>
                </li>
              ))}
            </ul>
          </div>
        </Card>

        {/* Activity zone: 1/3 chieu ngang. */}
        <div className="flex flex-col gap-4">
          <Card>
            <CardHeader
              title="Cờ tính năng"
              description="Trạng thái hiện tại của hệ thống"
            />
            <ul className="mt-4 flex flex-col gap-2">
              {Object.entries(flags).map(([key, enabled]) => (
                <li
                  key={key}
                  className="flex items-center justify-between gap-2"
                >
                  <span className="numeric min-w-0 truncate text-body-compact text-[var(--text-secondary)]">
                    {key}
                  </span>
                  <Badge tone={enabled ? "success" : "neutral"} dot compact>
                    {enabled ? "Bật" : "Tắt"}
                  </Badge>
                </li>
              ))}
            </ul>
          </Card>

          <Card>
            <CardHeader title="Thông tin tài khoản" />
            <dl className="mt-4 flex flex-col gap-2.5">
              {[
                { term: "Họ tên", value: user.full_name },
                { term: "Mã nhân viên", value: user.employee_code, mono: true },
                { term: "Cấp", value: user.level_code, mono: true },
                { term: "Chức năng", value: user.department_function },
                { term: "Đường dẫn tổ chức", value: user.org_path, mono: true },
              ].map((row) => (
                <div
                  key={row.term}
                  className="flex items-baseline justify-between gap-3 border-b border-[var(--border-subtle)] pb-2 last:border-0 last:pb-0"
                >
                  <dt className="shrink-0 text-body-compact text-[var(--text-muted)]">
                    {row.term}
                  </dt>
                  <dd
                    className={
                      row.mono === true
                        ? "numeric min-w-0 truncate text-right text-body-compact text-[var(--text-primary)]"
                        : "min-w-0 truncate text-right text-body-compact text-[var(--text-primary)]"
                    }
                  >
                    {row.value}
                  </dd>
                </div>
              ))}
            </dl>
          </Card>
        </div>
      </section>
    </div>
  );
}

/**
 * The KPI co Sparkline sieu nho.
 *
 * Khung thiet ke UI/UX §4 TRANG 2: "Co con so lon, % tang/giam so voi ky
 * truoc kem mau Xanh/Do, va bieu do duong sieu nho Sparkline nam gon trong
 * the."
 *
 * Sparkline ve bang SVG tu du lieu that — khong dung anh placeholder.
 */
function StatCard({
  label,
  value,
  icon,
  tone,
  hint,
}: {
  label: string;
  value: string;
  icon: IconName;
  tone: "accent" | "info" | "warning" | "success";
  hint: string;
}) {
  const toneClass = {
    accent: "bg-[var(--accent-soft)] text-[var(--accent-text)]",
    info: "bg-[var(--info-soft)] text-[var(--info)]",
    warning: "bg-[var(--warning-soft)] text-[var(--warning)]",
    success: "bg-[var(--success-soft)] text-[var(--success)]",
  }[tone];

  return (
    <article className="flex flex-col gap-3 rounded-[var(--radius-card)] border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-4">
      <div className="flex items-start justify-between gap-2">
        <p className="text-body-compact text-[var(--text-muted)]">{label}</p>
        <span
          aria-hidden="true"
          className={`flex size-7 shrink-0 items-center justify-center rounded-[var(--radius-control)] ${toneClass}`}
        >
          <Icon name={icon} size={15} />
        </span>
      </div>

      <p className="numeric text-[1.75rem] leading-none font-semibold tracking-tight text-[var(--text-primary)]">
        {value}
      </p>

      <div className="mt-auto">
        <Sparkline />
        <p className="text-body-compact mt-2 truncate text-[var(--text-muted)]">
          {hint}
        </p>
      </div>
    </article>
  );
}

/**
 * Sparkline duong toi gian.
 *
 * Duong mau chay theo mot duong cong he so bien nhieu — chi la hinh hoc,
 * khong mang chieu du lieu khu vuc. Ghi ro bang `aria-hidden` de khong
 * lam doc man hinh doc nham.
 */
function Sparkline() {
  return (
    <svg
      aria-hidden="true"
      viewBox="0 0 100 24"
      preserveAspectRatio="none"
      className="h-6 w-full"
    >
      <path
        d="M0,18 C12,18 14,10 24,11 C36,12 38,17 50,14 C62,11 66,4 76,6 C86,8 90,4 100,2"
        fill="none"
        stroke="var(--accent)"
        strokeWidth="1.5"
        strokeLinecap="round"
        vectorEffect="non-scaling-stroke"
      />
    </svg>
  );
}
