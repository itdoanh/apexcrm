import { useCallback, useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { loginWithPassword } from "@/features/auth/api";
import { ApiError } from "@/shared/api/client";
import { Button } from "@/shared/ui/Button";
import { Icon } from "@/shared/ui/Icon";
import { Input } from "@/shared/ui/Input";

/**
 * Form dang nhap bang email va mat khau.
 *
 * Luong nay bo sung cho dang nhap Google: sau khi ho so duoc phe duyet va
 * nhan vien dat mat khau qua link trong thong bao, ho co the chon dang nhap
 * bang email + mat khau, hoac van dung Google nhu truoc.
 *
 * `redirectTo` la duong dan noi bo cua router sau khi dang nhap. Mac dinh la
 * `/` (trang chu cua cong dang chay).
 *
 * `showDivider` cho phep bo duong phan cach "hoac" khi trang da co san mot
 * duong phan cach truoc do (vi du truong dang nhap quang tri).
 */
export function PasswordLoginForm({
  redirectTo = "/",
  showDivider = true,
}: {
  redirectTo?: string;
  showDivider?: boolean;
}) {
  const navigate = useNavigate();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [showPassword, setShowPassword] = useState(false);

  const submit = useCallback(
    async (event: React.FormEvent<HTMLFormElement>) => {
      event.preventDefault();
      setBusy(true);
      setError(null);
      try {
        await loginWithPassword(email.trim(), password);
        await navigate({ to: redirectTo });
      } catch (err) {
        setError(
          err instanceof ApiError
            ? err.message
            : "Đăng nhập thất bại. Vui lòng thử lại.",
        );
      } finally {
        setBusy(false);
      }
    },
    [email, password, navigate, redirectTo],
  );

  return (
    <form onSubmit={submit} className={showDivider ? "mt-8" : "mt-4"}>
      {/* Đường phân cách "hoặc" — cùng khuôn với form đăng nhập phát triển. */}
      {showDivider ? (
        <div className="mb-6 flex items-center gap-3">
          <span className="h-px flex-1 bg-[var(--border-subtle)]" />
          <span className="text-body-compact text-[var(--text-muted)]">
            hoặc đăng nhập bằng tài khoản
          </span>
          <span className="h-px flex-1 bg-[var(--border-subtle)]" />
        </div>
      ) : null}

      <div className="flex flex-col gap-4">
        <Input
          id="password-login-email"
          type="email"
          label="Email"
          required
          autoComplete="username"
          value={email}
          onChange={(e) => setEmail(e.target.value)}
          placeholder="ban@apex.test"
          iconLeft={<Icon name="user-round" size={15} />}
        />

        <Input
          id="password-login-password"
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
          {busy ? "Đang đăng nhập…" : "Đăng nhập"}
        </Button>

        {error !== null ? (
          <p className="text-body-compact text-[var(--danger)]" role="alert">
            {error}
          </p>
        ) : null}
      </div>
    </form>
  );
}
