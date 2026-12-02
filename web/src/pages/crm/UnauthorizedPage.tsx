import { Icon } from "@/shared/ui/Icon";

/**
 * Trang bao khong du quyen.
 *
 * Dung khi nguoi dung thuoc cong khac duoc chuyen sang (System Admin khong
 * vao duoc Business Portal va nguoc lai).
 *
 * Trang thai rong co dinh huong (khung thiet ke UI/UX Phan 5.2): hinh minh hoa
 * + giai thich thanhien + nut hanh dong truc tiep.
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
          Tài khoản của bạn không thuộc cổng đang truy cập. Liên hệ quản trị
          viên hệ thống nếu cần thay đổi phân quyền.
        </p>

        <a
          href="/"
          className="mt-6 inline-flex h-[var(--button-height-lg)] items-center gap-2 rounded-[var(--radius-control)] bg-[var(--accent)] px-5 text-body-comfortable font-medium text-[var(--accent-contrast)] transition-colors hover:bg-[var(--accent-hover)]"
        >
          <Icon name="arrow-left" size={15} />
          Về trang đăng nhập
        </a>
      </div>
    </div>
  );
}
