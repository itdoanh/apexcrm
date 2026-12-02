import { useCallback, useMemo, useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { setupPassword } from "@/features/auth/api";
import { ApiError } from "@/shared/api/client";
import { AuthLayout } from "@/features/auth/AuthLayout";
import { Button } from "@/shared/ui/Button";
import { Icon } from "@/shared/ui/Icon";
import { Input } from "@/shared/ui/Input";

/**
 * Trang dat mat khau.
 *
 * Yeu cau nguoi dung: "sau khi dang ky duoc phe duyet thanh cong thi tu dong
 * co thong bao dat mat khau moi bam vao ra trang dat mat khau de lan sau co
 * the lua chon dang nhap bang google hoac tai khoan".
 *
 * Luong:
 *   1. Nhan vien bam nut trong thong bao "dat mat khau". Link mang token.
 *   2. Trang nay doc token tu query string, nhan mat khau moi va xac nhan.
 *   3. Backend kiem tra token, bam mat khau bang argon2id, danh dau token da
 *      dung. Tu gio nhan vien dang nhap duoc bang email + mat khau hoac bang
 *      Google.
 *
 * Token dung mot lan. Neu nguoi dung tai lai trang, backend tra loi "link da
 * het hieu luc".
 */

/**
 * Cong dang chay cua trang nay.
 *
 * Bundle CRM phuc vu duoi `/crm/`, bundle Admin duoi `/admin/`. Trang dat
 * mat khau duoc mo cho ca hai cong nen phai tu do theo duong dan hien tai de
 * dung mau chu de accent (Cobalt cho CRM, Violet cho Admin).
 */
function currentPortal(): "crm" | "admin" {
  return window.location.pathname.startsWith("/admin") ? "admin" : "crm";
}

export function SetupPasswordPage() {
  const navigate = useNavigate();
  const portal = currentPortal();
  // Token lay tu query string. Link dang ky cua he thong luon kem token o
  // `?token=`.
  const token = useMemo(
    () => new URLSearchParams(window.location.search).get("token") ?? "",
    [],
  );
  const [password, setPassword] = useState("");
  const [confirm, setConfirm] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [done, setDone] = useState(false);
  const [showPassword, setShowPassword] = useState(false);

  const submit = useCallback(
    async (event: React.FormEvent<HTMLFormElement>) => {
      event.preventDefault();
      if (password !== confirm) {
        setError("Hai mật khẩu không khớp.");
        return;
      }
      setBusy(true);
      setError(null);
      try {
        await setupPassword(token, password);
        setDone(true);
      } catch (err) {
        setError(
          err instanceof ApiError
            ? err.message
            : "Không đặt được mật khẩu. Vui lòng thử lại.",
        );
      } finally {
        setBusy(false);
      }
    },
    [confirm, password, token],
  );

  // Khong co token: link bi sai hoac nguoi dung vao thang trang nay.
  if (token === "") {
    return (
      <AuthLayout
        portal={portal}
        showcaseTitle="Đặt mật khẩu"
        showcaseDescription="Hồ sơ của bạn đã được phê duyệt."
        highlights={[]}
      >
        <div
          role="alert"
          className="flex items-start gap-2.5 rounded-[var(--radius-card)] border border-[var(--danger-border)] bg-[var(--danger-soft)] p-4"
        >
          <Icon
            name="alert-circle"
            size={18}
            className="mt-0.5 shrink-0 text-[var(--danger)]"
          />
          <div>
            <p className="text-body-comfortable font-medium text-[var(--danger)]">
              Link đặt mật khẩu không hợp lệ
            </p>
            <p className="text-body-compact mt-1 text-[var(--danger)]">
              Link phải có mã token. Hãy mở lại thông báo "Hồ sơ của bạn đã
              được phê duyệt" và bấm nút đặt mật khẩu trong đó.
            </p>
          </div>
        </div>
      </AuthLayout>
    );
  }

  if (done) {
    return (
      <AuthLayout
        portal={portal}
        showcaseTitle="Đặt mật khẩu thành công"
        showcaseDescription="Tài khoản của bạn đã sẵn sàng."
        highlights={[]}
      >
        <div className="flex flex-col gap-4">
          <div className="flex items-start gap-2.5 rounded-[var(--radius-card)] border border-[var(--success-border)] bg-[var(--success-soft)] p-4">
            <Icon
              name="shield-check"
              size={18}
              className="mt-0.5 shrink-0 text-[var(--success)]"
            />
            <p className="text-body-comfortable text-[var(--text-primary)]">
              Bạn đã đặt mật khẩu thành công. Từ giờ có thể đăng nhập bằng
              email và mật khẩu, hoặc tiếp tục dùng Google.
            </p>
          </div>
          <Button
            variant="primary"
            size="lg"
            block
            onClick={() => void navigate({ to: "/login" })}
          >
            Đi tới đăng nhập
          </Button>
        </div>
      </AuthLayout>
    );
  }

  return (
    <AuthLayout
      portal={portal}
      showcaseTitle="Đặt mật khẩu"
      showcaseDescription="Hồ sơ của bạn đã được phê duyệt và cấp mã nhân viên."
      highlights={[
        "Đăng nhập bằng email và mật khẩu",
        "Hoặc tiếp tục đăng nhập bằng Google như trước",
        "Mật khẩu được băm bằng argon2id, không lưu dạng rõ",
      ]}
    >
      <form onSubmit={submit} className="flex flex-col gap-4">
        <Input
          id="setup-password-new"
          type={showPassword ? "text" : "password"}
          label="Mật khẩu mới"
          required
          autoComplete="new-password"
          minLength={12}
          value={password}
          onChange={(e) => setPassword(e.target.value)}
          hint="Tối thiểu 12 ký tự."
          iconLeft={<Icon name="lock" size={15} />}
          iconRight={
            <button
              type="button"
              onClick={() => setShowPassword((v) => !v)}
              aria-label={showPassword ? "Ẩn mật khẩu" : "Hiện mật khẩu"}
              className="rounded-[var(--radius-control)] p-1.5 transition-colors hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
            >
              <Icon name={showPassword ? "eye-off" : "eye"} size={15} />
            </button>
          }
        />

        <Input
          id="setup-password-confirm"
          type={showPassword ? "text" : "password"}
          label="Nhập lại mật khẩu"
          required
          autoComplete="new-password"
          minLength={12}
          value={confirm}
          onChange={(e) => setConfirm(e.target.value)}
          iconLeft={<Icon name="lock" size={15} />}
        />

        <Button
          type="submit"
          variant="primary"
          size="lg"
          block
          loading={busy}
          disabled={password.length < 12 || confirm.length < 12}
        >
          {busy ? "Đang đặt mật khẩu…" : "Đặt mật khẩu"}
        </Button>

        {error !== null ? (
          <p className="text-body-compact text-[var(--danger)]" role="alert">
            {error}
          </p>
        ) : null}
      </form>
    </AuthLayout>
  );
}
