import { useCallback, useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { loginWithDev } from "@/features/auth/api";
import { ApiError } from "@/shared/api/client";
import { Button } from "@/shared/ui/Button";
import { Icon } from "@/shared/ui/Icon";
import { Input } from "@/shared/ui/Input";

/**
 * Form dang nhup phat trien bang email.
 *
 * Chi dung o moi truong phat trien. Backend mo endpoint `POST /auth/dev` khi
 * `IAM_DEV_LOGIN_ENABLED=true`; neu tat, backend tra 404 va form hien thong
 * bao tuong ung.
 *
 * Form nay khong thay the duong dang nhup Google. Khi co Google client id
 * that, nguoi dung van phai dang nhup bang Google.
 */
export function DevLoginForm({
  redirectTo = "/",
  showDivider = true,
}: {
  redirectTo?: string;
  showDivider?: boolean;
}) {
  const navigate = useNavigate();
  const [email, setEmail] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const submit = useCallback(
    async (event: React.FormEvent<HTMLFormElement>) => {
      event.preventDefault();
      setBusy(true);
      setError(null);
      try {
        await loginWithDev(email.trim());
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
    [email, navigate, redirectTo],
  );

  return (
    <form onSubmit={submit} className={showDivider ? "mt-8" : "mt-4"}>
      {/* Đường phân cách "hoặc". */}
      {showDivider ? (
        <div className="mb-6 flex items-center gap-3">
          <span className="h-px flex-1 bg-[var(--border-subtle)]" />
          <span className="text-body-compact text-[var(--text-muted)]">
            hoặc dùng tài khoản nội bộ
          </span>
          <span className="h-px flex-1 bg-[var(--border-subtle)]" />
        </div>
      ) : null}

      <Input
        id="dev-login-email"
        type="email"
        label="Email nội bộ"
        required
        autoComplete="username"
        value={email}
        onChange={(e) => setEmail(e.target.value)}
        placeholder="ceo@apex.test"
        hint="Chỉ dùng ở môi trường phát triển."
        iconLeft={<Icon name="user-round" size={15} />}
      />

      <Button
        type="submit"
        variant="primary"
        size="lg"
        block
        loading={busy}
        disabled={email.trim() === ""}
        className="mt-4"
      >
        {busy ? "Đang xác thực…" : "Đăng nhập"}
      </Button>

      {error !== null ? (
        <p
          className="text-body-compact text-[var(--danger)] mt-3"
          role="alert"
        >
          {error}
        </p>
      ) : null}
    </form>
  );
}
