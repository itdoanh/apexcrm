import type { ReactNode } from "react";
import { Icon } from "@/shared/ui/Icon";

/**
 * AuthLayout — khung dung chung cho ca 2 trang dang nhap.
 *
 * Khung thiet ke UI/UX Phan 4 "TRANG 1: Trang Dang nhap / Dang ky":
 *
 *   - Mobile: "1 man hinh duy nhat khong cuon. Nua tren (35%): Logo chuyen
 *     dong nhe & Tieu de chao mung ngan gon. Nua duoi (65%): Khung nhap lieu
 *     gan lien voi ban phim ao."
 *   - Web: "Bo cuc Split-Screen (Chia doi lech 45/55): Ben trai (45%) la khu
 *     vuc Form dang nhap toi gian tren nen sach, goc tren co nut quay ve
 *     trang chu, goc duoi co dieu khoan. Ben phai (55%) la khu vuc Showcase."
 *
 * `portal` quyet dinh mau chu de accent: `crm` dung Cobalt, `admin` dung
 * Violet (docs/07 §2.1 — hai portal khong dung chung mot bien `primary`).
 */
export interface AuthLayoutProps {
  portal: "crm" | "admin";
  /** Noi dung khu vuc form (45% / 65%). */
  children: ReactNode;
  /** Tieu de tren khu vuc showcase. */
  showcaseTitle: string;
  /** Mo ta tren khu vuc showcase. */
  showcaseDescription: string;
  /** Danh sach diem nhan cua san pham. */
  highlights?: string[];
}

export function AuthLayout({
  portal,
  children,
  showcaseTitle,
  showcaseDescription,
  highlights = [],
}: AuthLayoutProps) {
  const isAdmin = portal === "admin";

  return (
    <div className="bg-canvas flex min-h-screen flex-col lg:flex-row">
      {/* ---- KHU VUC FORM (45% tren Web, 65% tren Mobile) ---- */}
      <div className="flex flex-col px-6 py-8 sm:px-10 lg:w-[45%] lg:px-14 lg:py-12 xl:px-20">
        {/* Logo + quay ve trang chu */}
        <header className="mb-8 flex items-center justify-between lg:mb-12">
          <a
            href={isAdmin ? "/admin/login" : "/crm/login"}
            className="flex items-center gap-2.5"
            aria-label="Apex Fintech"
          >
            <span
              aria-hidden="true"
              className="flex size-8 items-center justify-center rounded-[var(--radius-control)] bg-[var(--accent)] text-sm font-bold text-[var(--accent-contrast)]"
            >
              A
            </span>
            <span className="text-sm font-semibold tracking-tight text-[var(--text-primary)]">
              APEX
            </span>
          </a>

          <a
            href="/"
            className="inline-flex items-center gap-1.5 text-body-compact text-[var(--text-muted)] transition-colors hover:text-[var(--text-primary)]"
          >
            <Icon name="arrow-left" size={14} />
            Về trang chủ
          </a>
        </header>

        {/* Loi chao — thuoc 35% tren Mobile theo khung thiet ke. */}
        <div className="mb-6 lg:mb-8">
          <h1 className="text-page-title text-[var(--text-primary)]">
            {showcaseTitle}
          </h1>
          <p className="text-body-comfortable mt-1.5 text-[var(--text-muted)]">
            {showcaseDescription}
          </p>
        </div>

        {/* Khung nhap lieu — gan lien voi ban phim ao tren Mobile. */}
        <div className="flex-1 lg:flex-none">{children}</div>

        {/* Dieu khoan — goc duoi ben trai. */}
        <footer className="mt-10 border-t border-[var(--border-subtle)] pt-5">
          <p className="text-body-compact text-[var(--text-muted)]">
            {isAdmin ? (
              <>
                Cổng quản trị hệ thống dành cho quản trị viên cấp cao. Mọi
                thao tác đều được ghi nhật ký kiểm toán.
              </>
            ) : (
              <>
                Bằng đăng nhập, bạn đồng ý với{" "}
                <a
                  href="/terms"
                  className="text-[var(--text-link)] underline underline-offset-2"
                >
                  Điều khoản sử dụng
                </a>{" "}
                và{" "}
                <a
                  href="/privacy"
                  className="text-[var(--text-link)] underline underline-offset-2"
                >
                  Chính sách bảo mật
                </a>
                .
              </>
            )}
          </p>
        </footer>
      </div>

      {/* ---- KHU VUC SHOWCASE (55% tren Web) ---- */}
      <div
        className={[
          "relative hidden overflow-hidden lg:flex lg:w-[55%] lg:flex-col lg:justify-center lg:px-16 lg:py-12 xl:px-24",
          // Admin dung nen toi luon; CRM theo theme.
          isAdmin
            ? "bg-[var(--bg-surface)]"
            : "bg-[var(--accent-soft)]",
        ].join(" ")}
      >
        {/* Hinh hoa trang tri — gradient du, khong dung anh nang. */}
        <div
          aria-hidden="true"
          className="pointer-events-none absolute inset-0 opacity-[0.07]"
          style={{
            backgroundImage:
              "radial-gradient(circle at 1px 1px, var(--accent) 1px, transparent 0)",
            backgroundSize: "28px 28px",
          }}
        />
        <div
          aria-hidden="true"
          className="pointer-events-none absolute -top-24 -right-24 size-96 rounded-full opacity-40 blur-3xl"
          style={{ backgroundColor: "var(--accent)" }}
        />

        <div className="relative max-w-lg">
          <p className="text-body-compact mb-4 inline-flex items-center gap-2 rounded-[var(--radius-pill)] border border-[var(--accent-soft-border)] bg-[var(--bg-surface)] px-3 py-1 font-medium text-[var(--accent-text)]">
            <Icon name="sparkles" size={13} />
            {isAdmin ? "System Admin Portal" : "Business Portal"}
          </p>

          <h2 className="text-[1.75rem] leading-tight font-semibold tracking-tight text-[var(--text-primary)]">
            Quản lý toàn bộ vòng đời khách hàng trong một nơi.
          </h2>

          <p className="text-body-comfortable mt-3 text-[var(--text-secondary)]">
            Từ kho số, phân bổ dữ liệu, đến hồ sơ nhân sự và sổ cái hoa
            hồng — mọi quy trình đều chạy trên nền tảng thống nhất.
          </p>

          {highlights.length > 0 ? (
            <ul className="mt-8 flex flex-col gap-3.5">
              {highlights.map((item) => (
                <li key={item} className="flex items-start gap-3">
                  <span
                    aria-hidden="true"
                    className="mt-0.5 flex size-5 shrink-0 items-center justify-center rounded-full bg-[var(--accent)] text-[var(--accent-contrast)]"
                  >
                    <Icon name="check" size={12} />
                  </span>
                  <span className="text-body-comfortable text-[var(--text-secondary)]">
                    {item}
                  </span>
                </li>
              ))}
            </ul>
          ) : null}

          {/* So lieu uoc luong — khoi cam hung tin dung. */}
          <dl className="mt-12 grid grid-cols-3 gap-6 border-t border-[var(--accent-soft-border)] pt-8">
            {[
              { value: "4", label: "Cổng dịch vụ" },
              { value: "146", label: "Bài kiểm thử" },
              { value: "24/7", label: "Giám sát hệ thống" },
            ].map((stat) => (
              <div key={stat.label}>
                <dt className="text-body-compact text-[var(--text-muted)]">
                  {stat.label}
                </dt>
                <dd className="numeric mt-0.5 text-xl font-semibold text-[var(--text-primary)]">
                  {stat.value}
                </dd>
              </div>
            ))}
          </dl>
        </div>
      </div>
    </div>
  );
}
