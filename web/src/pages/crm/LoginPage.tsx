import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { loginWithGoogle } from "@/features/auth/api";
import { AuthLayout } from "@/features/auth/AuthLayout";
import { DevLoginForm } from "@/features/auth/DevLoginForm";
import { PasswordLoginForm } from "@/features/auth/PasswordLoginForm";
import { ApiError } from "@/shared/api/client";
import { Icon } from "@/shared/ui/Icon";

/**
 * Trang dang nhap tach biet (docs/07 §7.1, khung thiet ke UI/UX Phan 4).
 *
 * Backend xac minh Google ID token bang chung chi cach cong khai cua Google.
 * Frontend chi lay ID token va gui len, khong tu kiem tra quyen.
 *
 * Uu tien so 1 theo khung thiet ke: "Dang nhap mot cham (Passkeys / Google /
 * Apple SSO) dat o vi tri noi bat nhat". Nut Google la CTA lon nhat.
 */

const GOOGLE_CLIENT_ID = import.meta.env.VITE_GOOGLE_CLIENT_ID ?? "";

/** Ten bien global ma Google Identity Services gan vao `window`. */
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
  // access token tra 401.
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

  // Callback luu trong ref de ham render nut Google luôn goi ham moi nhat,
  // tranh tao lai nut moi moi lan render.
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
      portal="crm"
      showcaseTitle="Đăng nhập vào Apex"
      showcaseDescription="Dùng tài khoản Google được cấp để truy cập hệ thống CRM."
      highlights={[
        "Kho số và phân bổ dữ liệu theo thứ bậc tổ chức",
        "Quy trình duyệt hồ sơ nhân sự theo 3 cấp",
        "Sổ cái hoa hồng 3 nguồn và báo cáo đối soát",
        "Thông báo thời gian thực qua kênh WebSocket",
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
            Phiên đăng nhập đã hết hạn. Vui lòng đăng nhập lại.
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

      {/* Uu tien so 1: dang nhap mot cham bang Google. */}
      {GOOGLE_CLIENT_ID === "" ? (
        <div className="rounded-[var(--radius-card)] border border-[var(--danger-border)] bg-[var(--danger-soft)] p-4">
          <p className="text-body-comfortable font-medium text-[var(--danger)]">
            Chưa cấu hình nhà cung cấp đăng nhập
          </p>
          <p className="text-body-compact mt-1 text-[var(--danger)]">
            Biến môi trường <code className="numeric">VITE_GOOGLE_CLIENT_ID</code>{" "}
            chưa được đặt. Liên hệ quản trị viên hệ thống.
          </p>
        </div>
      ) : (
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
        </div>
      )}

      {/* Phuong an thay the — dang nhap bang mat khau neu duoc cap. */}
      <PasswordLoginForm />

      {/* Phuong an thay the — dang nhap phat trien. */}
      <DevLoginForm showDivider={false} />
    </AuthLayout>
  );
}
