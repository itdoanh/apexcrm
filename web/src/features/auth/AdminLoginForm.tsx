import { useCallback, useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { adminLoginPassword, adminLoginTOTP, type AdminLoginResponse } from "@/features/auth/admin-api";
import { AdminApiError } from "@/shared/api/admin-client";
import { Button } from "@/shared/ui/Button";
import { Icon } from "@/shared/ui/Icon";
import { Input } from "@/shared/ui/Input";

/**
 * Form dang nhap System Admin theo luong 2 buoc.
 *
 * Buoc 1: email + mat khau (bam bang argon2id o backend).
 *   Server tra `stage = PASSWORD_OK`. Neu tai khoan CHUA thiet lap 2FA, server
 *   tra them `totp_secret` va `totp_provisioning_uri` de nguoi dung quet ma QR.
 *
 * Buoc 2: ma TOTP (6 chu so, RFC 6238).
 *   Server tra `stage = COMPLETE` kem access token.
 *
 * Mat khau duoc gui lai o buoc 2. Dieu nay co chu dich: hai buoc chua duoc cap
 * token gi, nen khong co gi de giu an toan giua hai request, va cach nay bao dam
 * buoc 2 khong the bi bo qua bang cach gia lap request.
 *
 * Khung thiet ke UI/UX Phan 4 "TRANG 1": o nhap OTP phai tu dong nhay sang
 * o tiep theo khi go — o duy nhat duoc rut gon theo so 6 chu so.
 */
export function AdminLoginForm() {
  const navigate = useNavigate();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [totpCode, setTotpCode] = useState("");
  const [stage, setStage] = useState<"PASSWORD" | "TOTP">("PASSWORD");
  // Secret TOTP tra ve o buoc 1, chi ton tai khi tai khoan chua thiet lap 2FA.
  const [totpSecret, setTotpSecret] = useState<string | null>(null);
  const [provisioningURI, setProvisioningURI] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [showPassword, setShowPassword] = useState(false);

  /**
   * Chuyển lỗi từ API thành thông báo cho người dùng.
   *
   * Luồng đăng nhập quản trị gọi `adminFetch`, hàm đó ném lỗi `AdminApiError`
   * — KHÁNG phải `ApiError` của client nghiệp vụ. Kiểm tra nhầm `ApiError` khiến
   * mọi lỗi 403 rơi vào nhánh dự phòng và người dùng chỉ thấy câu chung chung
   * "Đăng nhập thất bại", mất thông báo thật của server (ví dụ "mã xác thực
   * hai yếu tố không đúng" hay "thông tin đăng nhập không đúng").
   */
  const thongBaoLoi = (err: unknown): string => {
    if (err instanceof AdminApiError) {
      return err.message;
    }
    return "Đăng nhập thất bại. Vui lòng thử lại.";
  };

  const submitPassword = useCallback(
    async (event: React.FormEvent<HTMLFormElement>) => {
      event.preventDefault();
      setBusy(true);
      setError(null);
      try {
        const response: AdminLoginResponse = await adminLoginPassword(
          email.trim(),
          password,
        );
        if (response.stage !== "PASSWORD_OK") {
          setError("Máy chủ không yêu cầu mã xác thực hai yếu tố. Vui lòng thử lại.");
          return;
        }
        // Tai khoan chua bao gio xac nhan 2FA: server tra secret de quet QR.
        if (response.totp_secret !== undefined) {
          setTotpSecret(response.totp_secret);
          setProvisioningURI(response.totp_provisioning_uri ?? null);
        }
        setStage("TOTP");
      } catch (err) {
        setError(thongBaoLoi(err));
      } finally {
        setBusy(false);
      }
    },
    [email, password],
  );

  const submitTOTP = useCallback(
    async (event: React.FormEvent<HTMLFormElement>) => {
      event.preventDefault();
      setBusy(true);
      setError(null);
      try {
        const response = await adminLoginTOTP(email.trim(), password, totpCode.trim());
        if (response.stage !== "COMPLETE") {
          setError("Mã xác thực hai yếu tố không đúng. Vui lòng thử lại.");
          return;
        }
        // Token quan tri he thong chi goi duoc route `/api/v1/admin/*`
        // (`yeucau.md` §2.1). Chuyen toi bang dieu khien System Admin, KHONG
        // chuyen toi cung quan tri nghiep vu (`/admin/`) — cung do yeu cau
        // manifest nghiep vu ma token quan tri khong duoc goi (403).
        void navigate({ to: "/system-admin" });
      } catch (err) {
        setError(thongBaoLoi(err));
      } finally {
        setBusy(false);
      }
    },
    [email, password, totpCode, navigate],
  );

  if (stage === "PASSWORD") {
    return (
      <form onSubmit={submitPassword} className="flex flex-col gap-4">
        <Input
          id="admin-login-email"
          type="email"
          label="Email quản trị"
          required
          autoComplete="username"
          value={email}
          onChange={(e) => setEmail(e.target.value)}
          placeholder="admin@apex.test"
          iconLeft={<Icon name="user-round" size={15} />}
        />

        <Input
          id="admin-login-password"
          type={showPassword ? "text" : "password"}
          label="Mật khẩu"
          required
          autoComplete="current-password"
          value={password}
          onChange={(e) => setPassword(e.target.value)}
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

        <Button
          type="submit"
          variant="primary"
          size="lg"
          block
          loading={busy}
          disabled={email.trim() === "" || password === ""}
        >
          {busy ? "Đang xác thực…" : "Tiếp tục"}
        </Button>

        {error !== null ? (
          <p className="text-body-compact text-[var(--danger)]" role="alert">
            {error}
          </p>
        ) : null}
      </form>
    );
  }

  return (
    <form onSubmit={submitTOTP} className="flex flex-col gap-4">
      {/* Thanh tien trinh buoc — luon cho biet dang o buoc may. */}
      <ol className="mb-2 flex items-center gap-2" aria-label="Tiến trình đăng nhập">
        <li className="flex items-center gap-2">
          <span className="flex size-5 items-center justify-center rounded-full bg-[var(--accent)] text-[11px] font-semibold text-[var(--accent-contrast)]">
            1
          </span>
          <span className="text-body-compact text-[var(--text-muted)]">
            Mật khẩu
          </span>
        </li>
        <span aria-hidden="true" className="h-px flex-1 bg-[var(--border-strong)]" />
        <li className="flex items-center gap-2">
          <span className="flex size-5 items-center justify-center rounded-full bg-[var(--accent)] text-[11px] font-semibold text-[var(--accent-contrast)]">
            2
          </span>
          <span className="text-body-compact font-medium text-[var(--text-primary)]">
            Mã 2FA
          </span>
        </li>
      </ol>

      {totpSecret !== null ? (
        <div className="rounded-[var(--radius-card)] border border-[var(--warning-border)] bg-[var(--warning-soft)] p-3.5">
          <p className="text-body-compact flex items-start gap-2 text-[var(--warning)]">
            <Icon name="alert-triangle" size={15} className="mt-0.5 shrink-0" />
            <span>
              Tài khoản này chưa thiết lập xác thực hai yếu tố. Quét mã QR bằng
              ứng dụng Authenticator, rồi nhập mã 6 chữ số hiện ra.
            </span>
          </p>
          {provisioningURI !== null ? (
            <p className="numeric text-body-compact mt-2 break-all text-[var(--text-muted)]">
              {provisioningURI}
            </p>
          ) : null}
        </div>
      ) : null}

      <Input
        id="admin-login-totp"
        type="text"
        label="Mã xác thực hai yếu tố"
        required
        inputMode="numeric"
        autoComplete="one-time-code"
        pattern="[0-9]{6}"
        maxLength={6}
        value={totpCode}
        onChange={(e) => setTotpCode(e.target.value.replace(/\D/g, ""))}
        placeholder="000000"
        iconLeft={<Icon name="shield-check" size={15} />}
        className="numeric text-center text-lg tracking-[0.5em]"
      />

      <Button
        type="submit"
        variant="primary"
        size="lg"
        block
        loading={busy}
        disabled={totpCode.trim().length !== 6}
      >
        {busy ? "Đang xác thực…" : "Đăng nhập"}
      </Button>

      <button
        type="button"
        onClick={() => {
          setStage("PASSWORD");
          setTotpCode("");
          setError(null);
        }}
        className="text-body-compact inline-flex items-center justify-center gap-1.5 text-[var(--text-muted)] transition-colors hover:text-[var(--text-primary)]"
      >
        <Icon name="arrow-left" size={13} />
        Quay lại bước nhập mật khẩu
      </button>

      {error !== null ? (
        <p className="text-body-compact text-[var(--danger)]" role="alert">
          {error}
        </p>
      ) : null}
    </form>
  );
}
