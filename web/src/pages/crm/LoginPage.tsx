import { useCallback, useEffect, useRef, useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { loginWithGoogle } from "@/features/auth/api";
import { ApiError } from "@/shared/api/client";

/**
 * Trang dang nhap tach biet (docs/07 §7.1).
 *
 * Backend xac minh Google ID token bang chung chi cach cong khai cua Google.
 * Frontend chi lay ID token va gui len, khong tu kiem tra quyen.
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

  // Callback luu trong ref de ham render nut Google luon goi ham moi nhat,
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
    <div className="bg-surface text-primary flex min-h-screen items-center justify-center">
      <div className="surface-card w-full max-w-sm p-8">
        <h1 className="text-page-title mb-1">Apex Fintech CRM</h1>
        <p className="text-muted text-body-comfortable mb-6">
          Đăng nhập bằng tài khoản Google được cấp.
        </p>

        {GOOGLE_CLIENT_ID === "" ? (
          <p
            className="text-body-compact"
            style={{ color: "var(--accent-danger)" }}
          >
            Chưa cấu hình VITE_GOOGLE_CLIENT_ID. Liên hệ quản trị viên hệ thống.
          </p>
        ) : (
          <div ref={buttonHost} />
        )}

        {busy ? (
          <p className="text-muted text-body-compact mt-4">Đang xác thực…</p>
        ) : null}

        {error !== null ? (
          <p
            className="text-body-compact mt-4"
            style={{ color: "var(--accent-danger)" }}
            role="alert"
          >
            {error}
          </p>
        ) : null}
      </div>
    </div>
  );
}
