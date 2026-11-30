/**
 * Trang bao khong du quyen.
 *
 * Dung khi nguoi dung thuoc cong khac duoc chuyen sang (System Admin khong
 * vao duoc Business Portal va nguoc lai).
 */
export function UnauthorizedPage() {
  return (
    <div className="bg-surface text-primary flex min-h-screen items-center justify-center">
      <div className="surface-card w-full max-w-md p-8 text-center">
        <h1 className="text-page-title mb-2">Không có quyền truy cập</h1>
        <p className="text-muted text-body-comfortable">
          Tài khoản của bạn không thuộc cổng đang truy cập. Liên hệ quản trị
          viên hệ thống nếu cần thay đổi phân quyền.
        </p>
      </div>
    </div>
  );
}
