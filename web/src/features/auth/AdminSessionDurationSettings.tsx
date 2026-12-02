import { useCallback, useEffect, useState } from "react";
import {
  adminSaveSessionSettings,
  adminSessionSettings,
} from "@/features/auth/admin-api";
import { Icon } from "@/shared/ui/Icon";

/**
 * Form cấu hình thời gian lưu trữ đăng nhập — bản cho System Admin.
 *
 * Yêu cầu người dùng: "sửa ở admin có phần cài cho tất cả các tài khoản
 * nhân viên (bao gồm giám đốc và ở phần riêng là admin) lưu trạng thái đăng
 * nhập trong bao nhiêu ngày (Tối đa 360 ngày)".
 *
 * System Admin là nơi duy nhất được đổi HAI hạn cùng lúc:
 *   - Hạn của tài khoản nhân sự (bao gồm giám đốc, CEO).
 *   - Hạn của tài khoản quản trị hệ thống.
 *
 * Khác với bản nghiệp vụ, form này gọi route `/api/v1/admin/session-settings`
 * bằng token quản trị (`yeucau.md` §2.1 — token quản trị không được gọi
 * route nghiệp vụ).
 *
 * Giá trị áp dụng cho các phiên được cấp MỚI. Phiên đang chạy giữ hạn cũ
 * cho tới khi hết hạn — cơ chế thu hồi phiên là `token_version`.
 */
export function AdminSessionDurationSettings() {
  const [staffDays, setStaffDays] = useState<number | null>(null);
  const [adminDays, setAdminDays] = useState<number | null>(null);
  const [min, setMin] = useState(1);
  const [max, setMax] = useState(360);
  const [dangTai, setDangTai] = useState(true);
  const [dangLuu, setDangLuu] = useState(false);
  const [thongBao, setThongBao] = useState<string | null>(null);
  const [loi, setLoi] = useState<string | null>(null);

  useEffect(() => {
    let hieuLuc = true;
    void adminSessionSettings()
      .then((data) => {
        if (!hieuLuc) {
          return;
        }
        setStaffDays(data.staff_session_days);
        setAdminDays(data.admin_session_days);
        setMin(data.min_session_days);
        setMax(data.max_session_days);
        setDangTai(false);
      })
      .catch(() => {
        if (!hieuLuc) {
          return;
        }
        setDangTai(false);
        setLoi("Không tải được cấu hình thời gian lưu trữ đăng nhập.");
      });
    return () => {
      hieuLuc = false;
    };
  }, []);

  const nhan = useCallback(async (): Promise<void> => {
    if (staffDays === null || adminDays === null) {
      return;
    }
    if (
      staffDays < min ||
      staffDays > max ||
      adminDays < min ||
      adminDays > max
    ) {
      setLoi(`Hạn đăng nhập phải từ ${min} đến ${max} ngày.`);
      setThongBao(null);
      return;
    }
    setLoi(null);
    setThongBao(null);
    setDangLuu(true);
    try {
      await adminSaveSessionSettings({
        staff_session_days: staffDays,
        admin_session_days: adminDays,
      });
      setThongBao(
        "Đã lưu cấu hình. Phiên đăng nhập mới sẽ dùng hạn này; phiên đang mở giữ nguyên hạn cũ cho tới khi hết hạn.",
      );
    } catch (err) {
      setLoi(err instanceof Error ? err.message : "Lưu cấu hình thất bại.");
    } finally {
      setDangLuu(false);
    }
  }, [adminDays, max, min, staffDays]);

  return (
    <section className="mt-4 rounded-[var(--radius-card)] border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-5">
      <div className="mb-4 flex items-start gap-2.5">
        <span
          aria-hidden="true"
          className="flex size-8 shrink-0 items-center justify-center rounded-[var(--radius-control)] bg-[var(--accent-soft)] text-[var(--accent-text)]"
        >
          <Icon name="clock" size={16} />
        </span>
        <div>
          <h2 className="text-section text-[var(--text-primary)]">
            Thời gian lưu trữ đăng nhập
          </h2>
          <p className="text-caption mt-0.5 text-[var(--text-muted)]">
            Số ngày phiên đăng nhập được giữ sau khi đăng nhập. Tối đa {max}{" "}
            ngày.
          </p>
        </div>
      </div>

      <div className="flex flex-col gap-4">
        <label className="block">
          <span className="text-caption text-[var(--text-muted)]">
            Tài khoản nhân sự (bao gồm giám đốc)
          </span>
          <input
            type="number"
            min={min}
            max={max}
            step={1}
            value={staffDays ?? min}
            disabled={dangTai}
            onChange={(e) => setStaffDays(Number(e.target.value))}
            className="mt-1 h-[var(--button-height-md)] w-full rounded-[var(--radius-control)] border border-[var(--border-subtle)] bg-[var(--bg-canvas)] px-3 text-body-comfortable text-[var(--text-primary)] outline-none focus:border-[var(--accent)] disabled:opacity-60"
          />
          <span className="text-caption mt-1 block text-[var(--text-muted)]">
            Từ {min} đến {max} ngày. Áp dụng cho mọi tài khoản trong cây tổ
            chức.
          </span>
        </label>

        <label className="block">
          <span className="text-caption text-[var(--text-muted)]">
            Tài khoản quản trị hệ thống
          </span>
          <input
            type="number"
            min={min}
            max={max}
            step={1}
            value={adminDays ?? min}
            disabled={dangTai}
            onChange={(e) => setAdminDays(Number(e.target.value))}
            className="mt-1 h-[var(--button-height-md)] w-full rounded-[var(--radius-control)] border border-[var(--border-subtle)] bg-[var(--bg-canvas)] px-3 text-body-comfortable text-[var(--text-primary)] outline-none focus:border-[var(--accent)] disabled:opacity-60"
          />
          <span className="text-caption mt-1 block text-[var(--text-muted)]">
            Từ {min} đến {max} ngày. Nhóm tài khoản riêng, nằm ngoài cây tổ
            chức.
          </span>
        </label>

        <button
          type="button"
          disabled={dangLuu || dangTai}
          onClick={() => void nhan()}
          className="inline-flex h-[var(--button-height-md)] w-full items-center justify-center gap-2 rounded-[var(--radius-control)] bg-[var(--accent)] px-4 text-body-comfortable font-medium text-[var(--accent-contrast)] transition-colors hover:bg-[var(--accent-hover)] disabled:opacity-60"
        >
          <Icon name="check" size={15} />
          {dangLuu ? "Đang lưu…" : "Lưu cấu hình"}
        </button>

        {thongBao !== null ? (
          <p className="text-caption text-[var(--success)]" role="status">
            {thongBao}
          </p>
        ) : null}
        {loi !== null ? (
          <p className="text-caption text-[var(--danger)]" role="alert">
            {loi}
          </p>
        ) : null}
      </div>
    </section>
  );
}
