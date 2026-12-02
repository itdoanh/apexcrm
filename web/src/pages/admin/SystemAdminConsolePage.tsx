import { useCallback, useEffect, useState } from "react";
import {
  adminChangePassword,
  adminLogout,
  adminOverview,
  adminResetTOTP,
  fetchAdminMe,
  type SystemOverview,
  type SystemAdmin,
} from "@/features/auth/admin-api";
import { Icon } from "@/shared/ui/Icon";
import { Tabs } from "@/shared/ui/Tabs";
import { AdminSessionDurationSettings } from "@/features/auth/AdminSessionDurationSettings";
import { SystemAdminCompaniesPanel } from "@/pages/admin/system/SystemAdminCompaniesPanel";
import { SystemAdminAccountsPanel } from "@/pages/admin/system/SystemAdminAccountsPanel";

/**
 * BẢNG ĐIỀU KHIỂN QUẢN TRỊ HỆ THỐNG (System Admin).
 *
 * TÁCH BIỆT HOÀN TOÀN với cổng quản trị nghiệp vụ (`/admin/*`).
 *
 * `yeucau.md` §2.1 (Strict Identity Separation) yêu cầu:
 *
 *   - Tài khoản System Admin nằm ngoài cây tổ chức kinh doanh, truy cập
 *     qua cổng riêng, dùng JWT issuer riêng (`apex-admin-system`).
 *   - Token System Admin KHÔNG được gọi route nghiệp vụ, và token nghiệp vụ
 *     KHÔNG được gọi route `/api/v1/admin/*`.
 *
 * Vì vậy trang này:
 *   - Dùng token riêng (`apex.admin.access_token`), lưu trong
 *     `sessionStorage` bằng khoá khác khoá token nghiệp vụ.
 *   - Chỉ gọi endpoint `/api/v1/admin/*`.
 *   - KHÔNG tải manifest nghiệp vụ, KHÔNG mở WebSocket thông báo nghiệp vụ.
 *
 * PHÂN TÁCH VỚI TỔNG GIÁM ĐỐC:
 *
 *   - System Admin (trang này): quản lý TOÀN HỆ THỐNG — danh sách công ty,
 *     tạo công ty mới kèm Tổng Giám Đốc, quản lý tài khoản quản trị, cấu
 *     hình tham số toàn hệ thống.
 *   - Tổng Giám Đốc (cổng `/admin/*`): quản lý DUY NHẤT công ty của mình —
 *     nhân sự, cây tổ chức, phân bổ data, SLA của công ty đó.
 *
 * Trước đây trang này chỉ hiện hồ sơ tài khoản và cấu hình phiên, nên người
 * dùng tưởng chỉ ra "trang cấu hình" chứ không ra "trang quản trị". Nay trang
 * này là bảng điều khiển quản trị thật sự với các tab: Tổng quan, Công ty,
 * Tài khoản quản trị, Bảo mật & Cấu hình.
 */
type TabKey = "overview" | "companies" | "accounts" | "security";

export function SystemAdminConsolePage() {
  const [admin, setAdmin] = useState<SystemAdmin | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [thongBao, setThongBao] = useState<string | null>(null);
  const [tab, setTab] = useState<TabKey>("overview");

  const [matKhauHienTai, setMatKhauHienTai] = useState("");
  const [matKhauMoi, setMatKhauMoi] = useState("");
  const [matKhauXacNhan, setMatKhauXacNhan] = useState("");
  const [doiMatKhau, setDoiMatKhau] = useState(false);

  const [resetTOTP, setResetTOTP] = useState(false);
  const [secretTOTP, setSecretTOTP] = useState<string | null>(null);
  const [uriTOTP, setUriTOTP] = useState<string | null>(null);

  const napHoiSo = useCallback(async () => {
    setLoading(true);
    try {
      const me = await fetchAdminMe();
      if (me === null) {
        setError("Phiên quản trị không còn hiệu lực.");
        setAdmin(null);
      } else {
        setAdmin(me);
        setError(null);
      }
    } catch {
      setError("Không tải được hồ sơ tài khoản quản trị.");
      setAdmin(null);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void napHoiSo();
  }, [napHoiSo]);

  const nghienDoiMatKhau = useCallback(async () => {
    if (matKhauMoi !== matKhauXacNhan) {
      setThongBao("Mật khẩu mới và xác nhận không khớp.");
      return;
    }
    if (matKhauMoi.length < 12) {
      setThongBao("Mật khẩu mới phải có ít nhất 12 ký tự.");
      return;
    }
    setDoiMatKhau(true);
    try {
      await adminChangePassword(matKhauHienTai, matKhauMoi);
      setThongBao(
        "Đổi mật khẩu thành công. Mọi phiên đang mở đã bị thu hồi — vui lòng đăng nhập lại.",
      );
      setMatKhauHienTai("");
      setMatKhauMoi("");
      setMatKhauXacNhan("");
    } catch (err) {
      setThongBao(
        err instanceof Error ? err.message : "Đổi mật khẩu thất bại.",
      );
    } finally {
      setDoiMatKhau(false);
    }
  }, [matKhauHienTai, matKhauMoi, matKhauXacNhan]);

  const sinhLaiTOTP = useCallback(async () => {
    setResetTOTP(true);
    try {
      const result = await adminResetTOTP();
      setSecretTOTP(result.totp_secret);
      setUriTOTP(result.totp_provisioning_uri);
      setThongBao(
        "Đã sinh lại bí mật TOTP. Mọi phiên đang mở đã bị thu hồi — quét mã QR mới rồi đăng nhập lại.",
      );
    } catch (err) {
      setThongBao(
        err instanceof Error ? err.message : "Sinh lại TOTP thất bại.",
      );
    } finally {
      setResetTOTP(false);
    }
  }, []);

  const dangXuat = useCallback(() => {
    void adminLogout().then(() => {
      window.location.replace("/admin/login");
    });
  }, []);

  if (loading) {
    return (
      <div className="bg-canvas flex min-h-screen items-center justify-center p-6">
        <p className="text-body-comfortable text-[var(--text-muted)]">
          Đang tải bảng điều khiển quản trị…
        </p>
      </div>
    );
  }

  if (admin === null) {
    return (
      <div className="bg-canvas flex min-h-screen items-center justify-center p-6">
        <div className="max-w-md text-center">
          <div className="mx-auto mb-5 flex size-14 items-center justify-center rounded-full bg-[var(--danger-soft)] text-[var(--danger)]">
            <Icon name="alert-circle" size={26} />
          </div>
          <h1 className="text-page-title text-[var(--text-primary)]">
            {error ?? "Không tải được hồ sơ quản trị"}
          </h1>
          <a
            href="/admin/login"
            className="mt-6 inline-flex h-[var(--button-height-lg)] items-center gap-2 rounded-[var(--radius-control)] bg-[var(--accent)] px-5 text-body-comfortable font-medium text-[var(--accent-contrast)] transition-colors hover:bg-[var(--accent-hover)]"
          >
            <Icon name="arrow-left" size={15} />
            Về trang đăng nhập quản trị
          </a>
        </div>
      </div>
    );
  }

  return (
    <div className="bg-canvas text-[var(--text-primary)] min-h-screen">
      <header className="border-b border-[var(--border-subtle)] bg-[var(--bg-surface)]">
        <div className="mx-auto flex h-[var(--topbar-height)] w-full max-w-[var(--content-max-width)] items-center gap-3 px-4 sm:px-6 lg:px-8">
          <span
            aria-hidden="true"
            className="flex size-8 items-center justify-center rounded-[var(--radius-control)] bg-[var(--accent-soft)] text-[var(--accent-text)]"
          >
            <Icon name="shield-check" size={17} />
          </span>
          <div className="min-w-0">
            <h1 className="text-section truncate text-[var(--text-primary)]">
              Bảng điều khiển Quản trị Hệ thống
            </h1>
            <p className="text-caption truncate text-[var(--text-muted)]">
              {admin.email}
            </p>
          </div>
          <button
            type="button"
            onClick={dangXuat}
            className="ml-auto inline-flex h-[var(--button-height-md)] items-center gap-2 rounded-[var(--radius-control)] border border-[var(--border-subtle)] px-3 text-body-compact text-[var(--text-secondary)] transition-colors hover:bg-[var(--danger-soft)] hover:text-[var(--danger)]"
          >
            <Icon name="log-out" size={15} />
            Đăng xuất
          </button>
        </div>
      </header>

      <main className="mx-auto w-full max-w-[var(--content-max-width)] px-4 py-6 sm:px-6 lg:px-8">
        {thongBao !== null ? (
          <div
            role="status"
            className="mb-5 flex items-start gap-2.5 rounded-[var(--radius-card)] border border-[var(--info-border)] bg-[var(--info-soft)] p-3"
          >
            <Icon
              name="info"
              size={16}
              className="mt-0.5 shrink-0 text-[var(--info)]"
            />
            <p className="text-body-compact text-[var(--info)]">{thongBao}</p>
          </div>
        ) : null}

        <div className="mb-6">
          <Tabs
            items={[
              { key: "overview", label: "Tổng quan" },
              { key: "companies", label: "Công ty & Tổng Giám Đốc" },
              { key: "accounts", label: "Tài khoản quản trị" },
              { key: "security", label: "Bảo mật & Cấu hình" },
            ]}
            active={tab}
            onChange={(key) => setTab(key as TabKey)}
          />
        </div>

        {tab === "overview" ? <SystemAdminOverviewPanel admin={admin} /> : null}
        {tab === "companies" ? <SystemAdminCompaniesPanel /> : null}
        {tab === "accounts" ? <SystemAdminAccountsPanel /> : null}
        {tab === "security" ? (
          <div className="flex flex-col gap-4">
            <SystemAdminSecurityPanel
              matKhauHienTai={matKhauHienTai}
              setMatKhauHienTai={setMatKhauHienTai}
              matKhauMoi={matKhauMoi}
              setMatKhauMoi={setMatKhauMoi}
              matKhauXacNhan={matKhauXacNhan}
              setMatKhauXacNhan={setMatKhauXacNhan}
              doiMatKhau={doiMatKhau}
              nghienDoiMatKhau={nghienDoiMatKhau}
              resetTOTP={resetTOTP}
              sinhLaiTOTP={sinhLaiTOTP}
              secretTOTP={secretTOTP}
              uriTOTP={uriTOTP}
            />
            <AdminSessionDurationSettings />
          </div>
        ) : null}
      </main>
    </div>
  );
}

/**
 * Tab Tổng quan: số đo toàn hệ thống và hồ sơ tài khoản quản trị.
 */
function SystemAdminOverviewPanel({ admin }: { admin: SystemAdmin }) {
  const [overview, setOverview] = useState<SystemOverview | null>(null);
  const [loi, setLoi] = useState<string | null>(null);

  useEffect(() => {
    let hieuLuc = true;
    void adminOverview()
      .then((data) => {
        if (hieuLuc) {
          setOverview(data);
          setLoi(null);
        }
      })
      .catch((err: unknown) => {
        if (hieuLuc) {
          setLoi(
            err instanceof Error
              ? err.message
              : "Không tải được số đo toàn hệ thống.",
          );
        }
      });
    return () => {
      hieuLuc = false;
    };
  }, []);

  const chiSo = [
    {
      nhan: "Công ty đang vận hành",
      giaTri: overview === null ? "—" : String(overview.tree_count),
      icon: "building-2" as const,
      tone: "bg-[var(--accent-soft)] text-[var(--accent-text)]",
    },
    {
      nhan: "Tổng Giám Đốc",
      giaTri: overview === null ? "—" : String(overview.ceo_active_count),
      icon: "user-round" as const,
      tone: "bg-[var(--info-soft)] text-[var(--info)]",
    },
    {
      nhan: "Nhân sự đang hoạt động",
      giaTri: overview === null ? "—" : String(overview.personnel_count),
      icon: "users" as const,
      tone: "bg-[var(--success-soft)] text-[var(--success)]",
    },
    {
      nhan: "Tài khoản quản trị",
      giaTri: overview === null ? "—" : String(overview.admin_count),
      icon: "shield-check" as const,
      tone: "bg-[var(--warning-soft)] text-[var(--warning)]",
    },
  ];

  return (
    <div className="flex flex-col gap-5">
      {loi !== null ? (
        <p role="alert" className="text-body-compact text-[var(--danger)]">
          {loi}
        </p>
      ) : null}

      <section aria-label="Chỉ số toàn hệ thống">
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
          {chiSo.map((chi) => (
            <article
              key={chi.nhan}
              className="flex flex-col gap-3 rounded-[var(--radius-card)] border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-4"
            >
              <div className="flex items-start justify-between gap-2">
                <p className="text-body-compact text-[var(--text-muted)]">
                  {chi.nhan}
                </p>
                <span
                  aria-hidden="true"
                  className={`flex size-7 shrink-0 items-center justify-center rounded-[var(--radius-control)] ${chi.tone}`}
                >
                  <Icon name={chi.icon} size={15} />
                </span>
              </div>
              <p className="numeric text-[1.75rem] leading-none font-semibold tracking-tight text-[var(--text-primary)]">
                {chi.giaTri}
              </p>
            </article>
          ))}
        </div>
      </section>

      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        {/* Hồ sơ tài khoản quản trị. */}
        <section className="rounded-[var(--radius-card)] border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-5">
          <div className="mb-4 flex items-center gap-2.5">
            <span
              aria-hidden="true"
              className="flex size-8 items-center justify-center rounded-[var(--radius-control)] bg-[var(--accent-soft)] text-[var(--accent-text)]"
            >
              <Icon name="user-round" size={16} />
            </span>
            <h2 className="text-section text-[var(--text-primary)]">
              Hồ sơ tài khoản quản trị
            </h2>
          </div>

          <dl className="grid grid-cols-1 gap-x-6 gap-y-3 sm:grid-cols-2">
            <div>
              <dt className="text-caption text-[var(--text-muted)]">Họ và tên</dt>
              <dd className="text-body-comfortable text-[var(--text-primary)]">
                {admin.full_name}
              </dd>
            </div>
            <div>
              <dt className="text-caption text-[var(--text-muted)]">Email</dt>
              <dd className="text-body-comfortable text-[var(--text-primary)]">
                {admin.email}
              </dd>
            </div>
            <div>
              <dt className="text-caption text-[var(--text-muted)]">
                Mã định danh
              </dt>
              <dd className="text-body-comfortable font-mono text-[var(--text-primary)]">
                {admin.id}
              </dd>
            </div>
            <div>
              <dt className="text-caption text-[var(--text-muted)]">
                Trạng thái tài khoản
              </dt>
              <dd className="text-body-comfortable">
                <span
                  className={
                    admin.is_active
                      ? "text-[var(--success)]"
                      : "text-[var(--danger)]"
                  }
                >
                  {admin.is_active ? "Đang hoạt động" : "Đã khóa"}
                </span>
              </dd>
            </div>
            <div>
              <dt className="text-caption text-[var(--text-muted)]">
                Xác thực hai yếu tố
              </dt>
              <dd className="text-body-comfortable text-[var(--text-primary)]">
                {admin.totp_enabled
                  ? admin.totp_confirmed
                    ? "Đã bật và đã xác nhận (TOTP)"
                    : "Đã bật, chờ xác nhận (TOTP)"
                  : "Chưa bật"}
              </dd>
            </div>
            <div>
              <dt className="text-caption text-[var(--text-muted)]">
                Đăng nhập gần nhất
              </dt>
              <dd className="text-body-comfortable text-[var(--text-primary)]">
                {admin.last_login_at ?? "Chưa có"}
              </dd>
            </div>
          </dl>

          <p className="text-caption mt-5 border-t border-[var(--border-subtle)] pt-4 text-[var(--text-muted)]">
            Tài khoản quản trị hệ thống nằm ngoài cây tổ chức kinh doanh: không
            gán data khách hàng, không nhận hoa hồng giao dịch
            (`yeucau.md` §2.1). Tổng Giám Đốc là tài khoản khác, nằm trong cây
            và chỉ quản lý công ty của mình.
          </p>
        </section>

        {/* Giới hạn trách nhiệm: phân tách System Admin và Tổng Giám Đốc. */}
        <section className="rounded-[var(--radius-card)] border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-5">
          <div className="mb-4 flex items-center gap-2.5">
            <span
              aria-hidden="true"
              className="flex size-8 items-center justify-center rounded-[var(--radius-control)] bg-[var(--info-soft)] text-[var(--info)]"
            >
              <Icon name="info" size={16} />
            </span>
            <h2 className="text-section text-[var(--text-primary)]">
              Phạm vi trách nhiệm
            </h2>
          </div>

          <div className="flex flex-col gap-4">
            <div className="rounded-[var(--radius-control)] border border-[var(--border-subtle)] p-3.5">
              <p className="text-body-comfortable font-medium text-[var(--text-primary)]">
                System Admin (bạn)
              </p>
              <p className="text-body-compact mt-1 text-[var(--text-muted)]">
                Quản lý toàn hệ thống: danh sách công ty, tạo công ty mới kèm
                Tổng Giám Đốc, quản lý tài khoản quản trị, cấu hình tham số
                toàn hệ thống.
              </p>
            </div>
            <div className="rounded-[var(--radius-control)] border border-[var(--border-subtle)] p-3.5">
              <p className="text-body-comfortable font-medium text-[var(--text-primary)]">
                Tổng Giám Đốc (Level 1)
              </p>
              <p className="text-body-compact mt-1 text-[var(--text-muted)]">
                Quản lý duy nhất công ty của mình: nhân sự, cây tổ chức, phân bổ
                data, luật SLA và báo cáo tổng hợp của công ty đó. Không quản
                lý công ty khác.
              </p>
            </div>
          </div>

          {overview !== null ? (
            <p className="text-caption mt-4 border-t border-[var(--border-subtle)] pt-4 text-[var(--text-muted)]">
              {overview.personnel_inactive_count} nhân sự đã nghỉ việc ·{" "}
              {overview.admin_pending_totp} tài khoản quản trị chưa xác nhận 2FA
            </p>
          ) : null}
        </section>
      </div>
    </div>
  );
}

/**
 * Tab Bảo mật: đổi mật khẩu và sinh lại mã TOTP.
 */
function SystemAdminSecurityPanel({
  matKhauHienTai,
  setMatKhauHienTai,
  matKhauMoi,
  setMatKhauMoi,
  matKhauXacNhan,
  setMatKhauXacNhan,
  doiMatKhau,
  nghienDoiMatKhau,
  resetTOTP,
  sinhLaiTOTP,
  secretTOTP,
  uriTOTP,
}: {
  matKhauHienTai: string;
  setMatKhauHienTai: (v: string) => void;
  matKhauMoi: string;
  setMatKhauMoi: (v: string) => void;
  matKhauXacNhan: string;
  setMatKhauXacNhan: (v: string) => void;
  doiMatKhau: boolean;
  nghienDoiMatKhau: () => void | Promise<void>;
  resetTOTP: boolean;
  sinhLaiTOTP: () => void | Promise<void>;
  secretTOTP: string | null;
  uriTOTP: string | null;
}) {
  return (
    <section className="rounded-[var(--radius-card)] border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-5">
      <div className="mb-4 flex items-center gap-2.5">
        <span
          aria-hidden="true"
          className="flex size-8 shrink-0 items-center justify-center rounded-[var(--radius-control)] bg-[var(--warning-soft)] text-[var(--warning)]"
        >
          <Icon name="lock" size={16} />
        </span>
        <div>
          <h2 className="text-section text-[var(--text-primary)]">Bảo mật</h2>
          <p className="text-caption mt-0.5 text-[var(--text-muted)]">
            Mật khẩu dùng argon2id; xác thực hai yếu tố dùng TOTP.
          </p>
        </div>
      </div>

      <div className="grid grid-cols-1 gap-6 lg:grid-cols-2">
        <div className="space-y-3">
          <label className="block">
            <span className="text-caption text-[var(--text-muted)]">
              Mật khẩu hiện tại
            </span>
            <input
              type="password"
              autoComplete="current-password"
              value={matKhauHienTai}
              onChange={(e) => setMatKhauHienTai(e.target.value)}
              className="mt-1 h-[var(--button-height-md)] w-full rounded-[var(--radius-control)] border border-[var(--border-subtle)] bg-[var(--bg-canvas)] px-3 text-body-comfortable text-[var(--text-primary)] outline-none focus:border-[var(--accent)]"
            />
          </label>
          <label className="block">
            <span className="text-caption text-[var(--text-muted)]">
              Mật khẩu mới (tối thiểu 12 ký tự)
            </span>
            <input
              type="password"
              autoComplete="new-password"
              value={matKhauMoi}
              onChange={(e) => setMatKhauMoi(e.target.value)}
              className="mt-1 h-[var(--button-height-md)] w-full rounded-[var(--radius-control)] border border-[var(--border-subtle)] bg-[var(--bg-canvas)] px-3 text-body-comfortable text-[var(--text-primary)] outline-none focus:border-[var(--accent)]"
            />
          </label>
          <label className="block">
            <span className="text-caption text-[var(--text-muted)]">
              Xác nhận mật khẩu mới
            </span>
            <input
              type="password"
              autoComplete="new-password"
              value={matKhauXacNhan}
              onChange={(e) => setMatKhauXacNhan(e.target.value)}
              className="mt-1 h-[var(--button-height-md)] w-full rounded-[var(--radius-control)] border border-[var(--border-subtle)] bg-[var(--bg-canvas)] px-3 text-body-comfortable text-[var(--text-primary)] outline-none focus:border-[var(--accent)]"
            />
          </label>
          <button
            type="button"
            disabled={doiMatKhau}
            onClick={() => void nghienDoiMatKhau()}
            className="inline-flex h-[var(--button-height-md)] w-full items-center justify-center gap-2 rounded-[var(--radius-control)] bg-[var(--accent)] px-4 text-body-comfortable font-medium text-[var(--accent-contrast)] transition-colors hover:bg-[var(--accent-hover)] disabled:opacity-60"
          >
            <Icon name="key" size={15} />
            {doiMatKhau ? "Đang đổi…" : "Đổi mật khẩu"}
          </button>
        </div>

        <div>
          <button
            type="button"
            disabled={resetTOTP}
            onClick={() => void sinhLaiTOTP()}
            className="inline-flex h-[var(--button-height-md)] w-full items-center justify-center gap-2 rounded-[var(--radius-control)] border border-[var(--warning-border)] bg-[var(--warning-soft)] px-4 text-body-comfortable font-medium text-[var(--warning)] transition-colors disabled:opacity-60"
          >
            <Icon name="refresh-cw" size={15} />
            {resetTOTP ? "Đang sinh lại…" : "Sinh lại mã TOTP"}
          </button>

          {secretTOTP !== null ? (
            <div className="mt-3 rounded-[var(--radius-control)] border border-[var(--warning-border)] bg-[var(--warning-soft)] p-3">
              <p className="text-caption text-[var(--warning)]">
                Bí mật TOTP mới (chỉ hiện một lần):
              </p>
              <p className="mt-1 font-mono text-body-comfortable break-all text-[var(--text-primary)]">
                {secretTOTP}
              </p>
              {uriTOTP !== null ? (
                <p className="mt-2 font-mono text-caption break-all text-[var(--text-muted)]">
                  {uriTOTP}
                </p>
              ) : null}
            </div>
          ) : null}

          <p className="text-caption mt-3 text-[var(--text-muted)]">
            Dùng khi người dùng đổi điện thoại và mất ứng dụng Authenticator.
            Mọi phiên đang mở của tài khoản bị thu hồi ngay.
          </p>
        </div>
      </div>
    </section>
  );
}
