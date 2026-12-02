/**
 * Trang Quản lý Tài khoản của cổng System Admin.
 *
 * Khác cổng Business ở một điểm: cổng Admin có thêm phần cấu hình thời gian
 * lưu trữ đăng nhập cho toàn cây tổ chức.
 *
 * Lý do tách riêng: phần cấu hình này ghi vào cấu hình dùng chung cho toàn hệ
 * thống, nên cấp quản lý ở cổng Business không được tự hạn phiên của người
 * kiểm soát hệ thống (`yeucau.md` §2.1 tách cổng).
 */
import { AccountManagementPage } from "@/pages/admin/AccountManagementPage";

export function AdminAccountManagementPage() {
  return <AccountManagementPage showSessionSettings />;
}
