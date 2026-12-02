import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { loginWithGoogle } from "@/features/auth/api";
import { AuthLayout } from "@/features/auth/AuthLayout";
import { AdminLoginForm } from "@/features/auth/AdminLoginForm";
import { DevLoginForm } from "@/features/auth/DevLoginForm";
import { PasswordLoginForm } from "@/features/auth/PasswordLoginForm";
import { ApiError } from "@/shared/api/client";
import { Icon } from "@/shared/ui/Icon";

/**
 * Trang dang nhap cua System Admin Portal.
 *
 * Cung dung giao dien dang nhup tach biet, dung accent Violet (docs/07 §2.1).
 * Nen toi Obsidian, bien bao mau tim.
 *
 * 2FA bat buoc: khong co duong dan dang ky tu do — chi Admin cap cao tao
 * (docs/07 §7.1).
 */
const GOOGLE_CLIENT_ID = import.meta.env.VITE_GOOGLE_CLIENT_ID ?? "";

interface GoogleIdentity {
  accounts: {
    id: {
      initialize: (config: {
        client_id: string;
        callback: (response: { credential: string }) => void;
        auto_select: boolean;
      }) => void;
      renderButton: (parent: HTMLElement, options: unknown) => void;
    };
  };
}

declare global {
  interface Window {
    google?: GoogleIdentity;
  }
}

export function LoginPage() {
  const navigate = useNavigate();
  const buttonHost = useRef<HTMLDivElement | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  // Thong bao phi het han: client chuyen huong ve day kem `?expired=1` khi
  // access token tra 401. Nguoi dung can biet vi sao phai dang nhup lai.
  const sessionExpired = useMemo(
    () => new URLSearchParams(window.location.search).get("expired") === "1",
    [],
  );

  const handleCredential = useCallback(
    async (credential: string) => {
      setBusy(true);
      setError(null);
      try {
        await loginWithGoogle(credential);
        await navigate({ to: "/" });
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
    [navigate],
  );

  const credentialHandler = useRef(handleCredential);
  credentialHandler.current = handleCredential;

  useEffect(() => {
    const host = buttonHost.current;
    if (host === null || GOOGLE_CLIENT_ID === "") {
      return;
    }

    const drawButton = (): void => {
      const google = window.google;
      if (google === undefined) {
        return;
      }
      host.innerHTML = "";
      google.accounts.id.initialize({
        client_id: GOOGLE_CLIENT_ID,
        callback: (response) => {
          void credentialHandler.current(response.credential);
        },
        auto_select: false,
      });
      google.accounts.id.renderButton(host, {
        type: "standard",
        theme: "outline",
        size: "large",
        text: "signin_with",
        locale: "vi",
      });
    };

    const existing = document.getElementById("google-identity-script");
    if (existing !== null) {
      drawButton();
      return;
    }

    const script = document.createElement("script");
    script.id = "google-identity-script";
    script.src = "https://accounts.google.com/gsi/client";
    script.async = true;
    script.defer = true;
    script.addEventListener("load", drawButton);
    document.head.appendChild(script);
  }, []);

  return (
    <AuthLayout
      portal="admin"
      showcaseTitle="Cổng quản trị hệ thống"
      showcaseDescription="Truy cập bị ghi lại vào nhật ký kiểm toán."
      highlights={[
        "Trình xây dựng trạng thái và luật SLA kéo-thả",
        "Giám sát nhật ký kiểm toán với so sánh JSON trực quan",
        "Phát thông báo toàn hệ thống và hẹn giờ bảo trì",
        "Cấu hình cờ tính năng theo tổ chức",
      ]}
    >
      {sessionExpired ? (
        <div
          role="alert"
          className="mb-5 flex items-start gap-2.5 rounded-[var(--radius-card)] border border-[var(--warning-border)] bg-[var(--warning-soft)] p-3"
        >
          <Icon
            name="alert-triangle"
            size={16}
            className="mt-0.5 shrink-0 text-[var(--warning)]"
          />
          <p className="text-body-compact text-[var(--warning)]">
            Phiên quản trị đã hết hạn. Vui lòng đăng nhập lại.
          </p>
        </div>
      ) : null}

      {error !== null ? (
        <div
          role="alert"
          className="mb-5 flex items-start gap-2.5 rounded-[var(--radius-card)] border border-[var(--danger-border)] bg-[var(--danger-soft)] p-3"
        >
          <Icon
            name="alert-circle"
            size={16}
            className="mt-0.5 shrink-0 text-[var(--danger)]"
          />
          <p className="text-body-compact text-[var(--danger)]">{error}</p>
        </div>
      ) : null}

      {/* Da co duong dang nhup Google. */}
      {GOOGLE_CLIENT_ID !== "" ? (
        <div className="flex flex-col gap-4">
          <div
            ref={buttonHost}
            className="flex min-h-[44px] items-center [&>div]:w-full"
          />
          {busy ? (
            <div className="flex items-center gap-2 text-body-compact text-[var(--text-muted)]">
              <span
                aria-hidden="true"
                className="size-3.5 animate-spin rounded-full border-2 border-current border-t-transparent"
              />
              Đang xác thực…
            </div>
          ) : null}

          <div className="my-6 flex items-center gap-3">
            <span className="h-px flex-1 bg-[var(--border-subtle)]" />
            <span className="text-body-compact text-[var(--text-muted)]">
              hoặc đăng nhập bằng mật khẩu quản trị
            </span>
            <span className="h-px flex-1 bg-[var(--border-subtle)]" />
          </div>
        </div>
      ) : null}

      {/* Luong chinh cua System Admin: mat khau + 2FA. */}
      <div className="rounded-[var(--radius-card)] border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-5">
        <div className="mb-4 flex items-center gap-2.5">
          <span
            aria-hidden="true"
            className="flex size-8 items-center justify-center rounded-[var(--radius-control)] bg-[var(--accent-soft)] text-[var(--accent-text)]"
          >
            <Icon name="shield-check" size={17} />
          </span>
          <div>
            <h2 className="text-section text-[var(--text-primary)]">
              Đăng nhập quản trị
            </h2>
            <p className="text-body-compact text-[var(--text-muted)]">
              Mật khẩu và mã xác thực hai yếu tố (2FA) là bắt buộc.
            </p>
          </div>
        </div>

        <AdminLoginForm />
      </div>

      {/*
        Đăng nhập bằng tài khoản nghiệp vụ (CEO/HR) — cùng cơ chế email +
        mật khẩu như cổng CRM. Cần thiết vì tài khoản nghiệp vụ đã đăng nhập
        được bằng Google cũng đăng nhập được bằng mật khẩu sau khi đặt mật
        khẩu.
      */}
      <PasswordLoginForm />

      <DevLoginForm showDivider={false} />
    </AuthLayout>
  );
}
