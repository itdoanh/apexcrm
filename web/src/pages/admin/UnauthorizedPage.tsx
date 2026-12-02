import { Icon } from "@/shared/ui/Icon";

/**
 * Trang bao khong du quyen cua System Admin Portal.
 *
 * Nen toi Obsidian, accent Violet (docs/07 §2.1).
 */
export function UnauthorizedPage() {
  return (
    <div className="bg-canvas flex min-h-screen items-center justify-center p-6">
      <div className="max-w-md text-center">
        <div className="mx-auto mb-5 flex size-14 items-center justify-center rounded-full bg-[var(--warning-soft)] text-[var(--warning)]">
          <Icon name="lock" size={26} />
        </div>

        <h1 className="text-page-title text-[var(--text-primary)]">
          Không có quyền truy cập
        </h1>
        <p className="text-body-comfortable mt-2 text-[var(--text-muted)]">
          Tài khoản của bạn không thuộc cổng quản trị hệ thống.
        </p>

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
