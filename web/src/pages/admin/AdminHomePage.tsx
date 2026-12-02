import { Link } from "@tanstack/react-router";
import { useManifest } from "@/entities/manifest/api";
import { can } from "@/entities/manifest/types";
import { Icon } from "@/shared/ui/Icon";
import type { IconName } from "@/shared/ui/Icon";
import { Card, CardHeader } from "@/shared/ui/Card";
import { SkeletonRegion, SkeletonStat } from "@/shared/ui/Skeleton";

/**
 * Trang chu cua cong quan tri NGHIEP VU (Tong Giam Doc / bo phan Nhan su).
 *
 * Cac khoi chuc nang chi hien thi khi manifest cho phep. Backend la nguon
 * su that cho quyen, frontend khon tu quyet dinh.
 *
 * PHAN TACH VOI SYSTEM ADMIN (`yeucau.md` §2.1):
 *
 *   - Trang nay la noi TONG GIAM DOC quan ly DUY NHAT cong ty cua minh.
 *   - System Admin quan ly TOAN HE THONG o cong rieng (`/admin/system-admin`).
 *
 * Bo cuc Bento giong CRM Portal nhung accent Violet (docs/07 §2.1).
 */
export function AdminHomePage() {
  const manifest = useManifest(true);

  if (manifest.isPending) {
    return (
      <SkeletonRegion label="Đang tải bảng điều khiển quản trị">
        <div className="flex flex-col gap-6">
          <span className="skeleton-line block h-7 w-56" />
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
            {Array.from({ length: 4 }, (_, i) => (
              <SkeletonStat key={i} />
            ))}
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
          Vui lòng tải lại trang.
        </p>
      </div>
    );
  }

  const { user, navigation } = manifest.data;

  const khoiChucNang: {
    key: string;
    ten: string;
    moTa: string;
    icon: IconName;
  }[] = [
    {
      key: "hr.manage",
      ten: "Duyệt & quản lý nhân sự",
      moTa: "Duyệt hồ sơ, kích hoạt, chuyển nhánh, nghỉ việc.",
      icon: "users",
    },
    {
      key: "org.tree.manage",
      ten: "Cây tổ chức",
      moTa: "Dựng 6 cấp tổ chức, quản lý cờ tính năng theo nhánh.",
      icon: "building-2",
    },
    {
      key: "sla.rule.configure",
      ten: "Trạng thái động & luật SLA",
      moTa: "Thiết lập đếm không nghe máy và hẹn giờ thu hồi.",
      icon: "activity",
    },
    {
      key: "audit.inspect",
      ten: "Nhật ký kiểm toán",
      moTa: "Tra cứu log hệ thống và so sánh JSON trước/sau.",
      icon: "file-text",
    },
    {
      key: "notification.broadcast",
      ten: "Thông báo hàng loạt",
      moTa: "Phát thông báo tới nhóm người dùng.",
      icon: "megaphone",
    },
  ];

  const khoiDuocPhep = khoiChucNang.filter((khoi) =>
    can(manifest.data, khoi.key as never),
  );

  return (
    <div className="flex flex-col gap-6">
      <header>
        <h1 className="text-page-title text-[var(--text-primary)]">
          Quản lý doanh nghiệp
        </h1>
        <p className="text-body-comfortable mt-1 text-[var(--text-muted)]">
          {user.full_name} ·{" "}
          <span className="numeric text-[var(--text-secondary)]">
            {user.employee_code}
          </span>{" "}
          ·{" "}
          <span className="numeric text-[var(--text-secondary)]">
            {user.level_code}
          </span>
        </p>
        {/*
          Phân tách vai trò: đây là cổng quản trị NGHIỆP VỤ của Tổng Giám Đốc
          và bộ phận Nhân sự, quản lý DUY NHẤT công ty của mình. Tài khoản
          System Admin (quản lý toàn hệ thống) dùng cổng riêng tại
          `/admin/system-admin` — `yeucau.md` §2.1.
        */}
        <p className="text-caption mt-1 text-[var(--text-muted)]">
          Phạm vi: công ty của bạn. Quản lý toàn hệ thống (tạo công ty, quản lý
          tài khoản quản trị) thuộc về System Admin tại cổng quản trị hệ
          thống.
        </p>
      </header>

      {/* KPI Bento zone */}
      <section aria-label="Chỉ số quản trị">
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
          {[
            {
              label: "Khu vực được cấp quyền",
              value: String(khoiDuocPhep.length),
              icon: "shield-check" as IconName,
              tone: "bg-[var(--accent-soft)] text-[var(--accent-text)]",
            },
            {
              label: "Menu được cấp",
              value: String(navigation.length),
              icon: "layout-dashboard" as IconName,
              tone: "bg-[var(--info-soft)] text-[var(--info)]",
            },
            {
              label: "Cấp quản trị",
              value: user.level_code,
              icon: "building-2" as IconName,
              tone: "bg-[var(--warning-soft)] text-[var(--warning)]",
            },
            {
              label: "Chức năng",
              value: user.department_function,
              icon: "user-round" as IconName,
              tone: "bg-[var(--success-soft)] text-[var(--success)]",
            },
          ].map((stat) => (
            <article
              key={stat.label}
              className="flex flex-col gap-3 rounded-[var(--radius-card)] border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-4"
            >
              <div className="flex items-start justify-between gap-2">
                <p className="text-body-compact text-[var(--text-muted)]">
                  {stat.label}
                </p>
                <span
                  aria-hidden="true"
                  className={`flex size-7 shrink-0 items-center justify-center rounded-[var(--radius-control)] ${stat.tone}`}
                >
                  <Icon name={stat.icon} size={15} />
                </span>
              </div>
              <p className="numeric text-[1.75rem] leading-none font-semibold tracking-tight text-[var(--text-primary)]">
                {stat.value}
              </p>
            </article>
          ))}
        </div>
      </section>

      {/* Khu vực hành động */}
      <section aria-labelledby="khoi-hanh-dong">
        <h2 id="khoi-hanh-dong" className="text-section mb-3 text-[var(--text-primary)]">
          Khối hành động
        </h2>
        {khoiDuocPhep.length === 0 ? (
          <Card>
            <p className="text-body-comfortable text-[var(--text-muted)]">
              Tài khoản này chưa được cấp khu vực quản trị nào.
            </p>
          </Card>
        ) : (
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3">
            {khoiDuocPhep.map((khoi) => (
              <article
                key={khoi.key}
                className="flex flex-col gap-3 rounded-[var(--radius-card)] border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-4"
              >
                <span
                  aria-hidden="true"
                  className="flex size-9 items-center justify-center rounded-[var(--radius-control)] bg-[var(--accent-soft)] text-[var(--accent-text)]"
                >
                  <Icon name={khoi.icon} size={18} />
                </span>
                <div>
                  <h3 className="text-body-comfortable font-medium text-[var(--text-primary)]">
                    {khoi.ten}
                  </h3>
                  <p className="text-body-compact mt-1 text-[var(--text-muted)]">
                    {khoi.moTa}
                  </p>
                </div>
              </article>
            ))}
          </div>
        )}
      </section>

      {/* Menu được cấp quyền */}
      <section aria-labelledby="menu-duoc-phep">
        <Card padding="none">
          <div className="p-5">
            <CardHeader
              title="Menu được cấp quyền"
              description="Danh sách trình đơn được backend cấp theo vai trò"
            />
          </div>
          <ul className="divide-y divide-[var(--border-subtle)] border-t border-[var(--border-subtle)]">
            {navigation.map((item) => (
              <li key={item.key}>
                <Link
                  to={item.href.replace(/^\/admin/, "") || "/"}
                  className="flex items-center gap-3 px-5 py-3 transition-colors hover:bg-[var(--bg-hover)]"
                >
                  <Icon
                    name="chevron-right"
                    size={14}
                    className="shrink-0 text-[var(--text-disabled)]"
                  />
                  <span className="min-w-0 flex-1 truncate text-body-comfortable text-[var(--text-primary)]">
                    {item.label}
                  </span>
                  <span className="numeric shrink-0 truncate text-body-compact text-[var(--text-muted)]">
                    {item.href}
                  </span>
                </Link>
              </li>
            ))}
          </ul>
        </Card>
      </section>
    </div>
  );
}
