import { useCallback, useEffect, useRef, useState } from "react";
import { useNavigate, useSearch } from "@tanstack/react-router";
import { signupWithInvite } from "@/features/auth/api";
import { AuthLayout } from "@/features/auth/AuthLayout";
import { ApiError } from "@/shared/api/client";
import { Icon } from "@/shared/ui/Icon";

/**
 * Trang đăng ký nhân sự qua link mời.
 *
 * Yêu cầu người dùng: "Đăng ký vẫn chỉ hiện đăng ký bằng google". Trang này
 * vì vậy **chỉ** có nút Google — không có ô email/mật khẩu.
 *
 * Luồng:
 *
 *   1. Cấp quản lý tạo link mời (`POST /api/v1/invitations`) rồi chia sẻ
 *      link dạng `/signup?invite=<token>`.
 *   2. Nhân sự mở link, bấm "Tiếp tục với Google".
 *   3. Backend kiểm tra link mời, tạo hồ sơ ở trạng thái chờ duyệt bộ phận.
 *   4. Cấp quản lý duyệt 2 bước. Khi kích hoạt, hệ thống tự động gửi thông
 *      báo "đặt mật khẩu" — nhân sự bấm vào, đặt mật khẩu, và từ đó có thể
 *      chọn đăng nhập bằng Google **hoặc** email + mật khẩu.
 *
 * Vì hồ sơ còn chờ duyệt nên trang này **không** đăng nhập được — chỉ hiện
 * thông báo "đã ghi nhận, chờ duyệt".
 */

const GOOGLE_CLIENT_ID = import.meta.env.VITE_GOOGLE_CLIENT_ID ?? "";

/** Tên biến global mà Google Identity Services gán vào `window`. */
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

export function SignupPage() {
  const navigate = useNavigate();
  const search = useSearch({ strict: false }) as { invite?: string };
  const buttonHost = useRef<HTMLDivElement | null>(null);

  const inviteToken = (search.invite ?? "").trim();
  const [error, setError] = useState<string | null>(null);
  const [done, setDone] = useState(false);
  const [busy, setBusy] = useState(false);

  const handleCredential = useCallback(
    async (credential: string) => {
      setBusy(true);
      setError(null);
      try {
        await signupWithInvite(credential, inviteToken);
        setDone(true);
      } catch (err) {
        setError(
          err instanceof ApiError
            ? err.message
            : "Đăng ký không thành công. Vui lòng thử lại.",
        );
      } finally {
        setBusy(false);
      }
    },
    [inviteToken],
  );

  // Callback lưu trong ref để nút Google luôn gọi hàm mới nhất.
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
        text: "signup_with",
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

  // Không có mã link mời thì không thể đăng ký — nói rõ thay vì hiện nút
  // Google chắc chắn thất bại.
  if (inviteToken === "") {
    return (
      <AuthLayout
        portal="crm"
        showcaseTitle="Đăng ký nhân sự"
        showcaseDescription="Dùng tài khoản Google được cấp để gửi hồ sơ đăng ký."
        highlights={[
          "Hồ sơ được duyệt qua 2 cấp: trưởng bộ phận rồi HR",
          "Sau khi duyệt, bạn nhận thông báo đặt mật khẩu",
          "Đăng ký chỉ dùng Google — không cần tạo mật khẩu ngay",
        ]}
      >
        <div className="rounded-[var(--radius-card)] border border-[var(--warning-border)] bg-[var(--warning-soft)] p-4">
          <p className="text-body-comfortable font-medium text-[var(--warning)]">
            Link mời không hợp lệ
          </p>
          <p className="text-body-compact mt-1 text-[var(--warning)]">
            Đường dẫn đăng ký phải kèm mã link mời. Vui lòng mở đúng đường dẫn
            mà quản lý gửi cho bạn, hoặc liên hệ quản lý để tạo link mới.
          </p>
          <a
            href="/crm/login"
            className="text-body-compact mt-3 inline-flex items-center gap-1.5 text-[var(--text-link)] underline underline-offset-2"
          >
            <Icon name="arrow-left" size={14} />
            Về trang đăng nhập
          </a>
        </div>
      </AuthLayout>
    );
  }

  if (done) {
    return (
      <AuthLayout
        portal="crm"
        showcaseTitle="Đã ghi nhận đăng ký"
        showcaseDescription="Hồ sơ của bạn đang chờ cấp quản lý duyệt."
        highlights={[
          "Duyệt bước 1: trưởng bộ phận xác nhận thông tin",
          "Duyệt bước 2: HR kiểm tra và cấp mã nhân viên",
          "Khi được duyệt, bạn nhận thông báo đặt mật khẩu",
        ]}
      >
        <div className="rounded-[var(--radius-card)] border border-[var(--success-border)] bg-[var(--success-soft)] p-5">
          <div className="flex items-start gap-3">
            <span
              aria-hidden="true"
              className="flex size-8 shrink-0 items-center justify-center rounded-full bg-[var(--success)] text-[var(--success-contrast)]"
            >
              <Icon name="check" size={16} />
            </span>
            <div>
              <p className="text-body-comfortable font-medium text-[var(--text-primary)]">
                Đã ghi nhận hồ sơ đăng ký
              </p>
              <p className="text-body-compact mt-1 text-[var(--text-secondary)]">
                Hồ sơ đang chờ duyệt bộ phận. Khi được phê duyệt, bạn sẽ nhận
                được thông báo để đặt mật khẩu và đăng nhập.
              </p>
            </div>
          </div>
        </div>

        <div className="mt-6 flex flex-col gap-3">
          <a
            href="/crm/login"
            className="inline-flex items-center justify-center gap-2 rounded-[var(--radius-control)] border border-[var(--border-default)] px-4 py-2.5 text-body-comfortable font-medium text-[var(--text-primary)] transition-colors hover:bg-[var(--bg-hover)]"
          >
            Về trang đăng nhập
          </a>
          <button
            type="button"
            onClick={() => {
              void navigate({ to: "/crm/login" });
            }}
            className="text-body-compact text-[var(--text-link)] underline underline-offset-2"
          >
            Đăng nhập ngay
          </button>
        </div>
      </AuthLayout>
    );
  }

  return (
    <AuthLayout
      portal="crm"
      showcaseTitle="Đăng ký nhân sự"
      showcaseDescription="Dùng tài khoản Google được cấp để gửi hồ sơ đăng ký."
      highlights={[
        "Hồ sơ được duyệt qua 2 cấp: trưởng bộ phận rồi HR",
        "Sau khi duyệt, bạn nhận thông báo đặt mật khẩu",
        "Đăng ký chỉ dùng Google — không cần tạo mật khẩu ngay",
      ]}
    >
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
              Đang gửi hồ sơ đăng ký…
            </div>
          ) : null}
        </div>
      )}

      <div className="mt-8 flex items-start gap-2.5 rounded-[var(--radius-card)] border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-3">
        <Icon
          name="info"
          size={16}
          className="mt-0.5 shrink-0 text-[var(--text-muted)]"
        />
        <p className="text-body-compact text-[var(--text-muted)]">
          Đăng ký chỉ dùng Google. Sau khi hồ sơ được phê duyệt, bạn sẽ nhận
          thông báo để đặt mật khẩu — từ đó có thể đăng nhập bằng Google hoặc
          bằng email và mật khẩu.
        </p>
      </div>
    </AuthLayout>
  );
}
