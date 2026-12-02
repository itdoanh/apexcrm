import { useCallback, useEffect, useState } from "react";
import {
  adminCreateAdmin,
  adminListAdmins,
  adminSetAdminActive,
  type SystemAdmin,
} from "@/features/auth/admin-api";
import { Badge } from "@/shared/ui/Badge";
import { Button } from "@/shared/ui/Button";
import { EmptyState } from "@/shared/ui/EmptyState";
import { Icon } from "@/shared/ui/Icon";
import { Input } from "@/shared/ui/Input";
import { SkeletonRegion } from "@/shared/ui/Skeleton";

/**
 * Bảng quản lý tài khoản System Admin.
 *
 * `yeucau.md` §2.1: System Admin nằm hoàn toàn ngoài cây tổ chức kinh doanh —
 * không có `tree_id`, không có mã nhân viên, không ôm dữ liệu khách hàng, không
 * nhận hoa hồng giao dịch. Vì vậy bảng này tách riêng hẳn với danh sách nhân
 * sự của Tổng Giám Đốc (màn hình `/admin/users`).
 *
 * Mọi tài khoản quản trị bắt buộc bật 2FA: lần đăng nhập đầu tiên sẽ sinh bí
 * mật TOTP và trả về một lần để người dùng quét mã QR.
 */
export function SystemAdminAccountsPanel() {
  const [admins, setAdmins] = useState<SystemAdmin[] | null>(null);
  const [loi, setLoi] = useState<string | null>(null);
  const [thongBao, setThongBao] = useState<string | null>(null);
  const [dangTai, setDangTai] = useState(true);
  const [adminDangXuLy, setAdminDangXuLy] = useState<string | null>(null);

  const napDanhSach = useCallback(async (): Promise<void> => {
    setDangTai(true);
    try {
      const list = await adminListAdmins();
      setAdmins(list);
      setLoi(null);
    } catch (err) {
      setLoi(
        err instanceof Error
          ? err.message
          : "Không tải được danh sách tài khoản quản trị.",
      );
      setAdmins([]);
    } finally {
      setDangTai(false);
    }
  }, []);

  useEffect(() => {
    void napDanhSach();
  }, [napDanhSach]);

  const doiTrangThai = useCallback(
    async (admin: SystemAdmin): Promise<void> => {
      setAdminDangXuLy(admin.id);
      try {
        await adminSetAdminActive(admin.id, !admin.is_active);
        await napDanhSach();
        setThongBao(
          admin.is_active
            ? `Đã khóa tài khoản ${admin.email}. Mọi phiên đang mở đã bị thu hồi.`
            : `Đã mở lại tài khoản ${admin.email}.`,
        );
        setLoi(null);
      } catch (err) {
        setLoi(
          err instanceof Error
            ? err.message
            : "Cập nhật trạng thái tài khoản thất bại.",
        );
      } finally {
        setAdminDangXuLy(null);
      }
    },
    [napDanhSach],
  );

  if (dangTai && admins === null) {
    return (
      <SkeletonRegion label="Đang tải danh sách tài khoản quản trị">
        <div className="flex flex-col gap-3">
          <span className="skeleton-line block h-6 w-56" />
          <span className="skeleton block h-32 w-full" />
        </div>
      </SkeletonRegion>
    );
  }

  return (
    <div className="flex flex-col gap-5">
      <CreateAdminForm
        onCreated={async (email) => {
          await napDanhSach();
          setLoi(null);
          setThongBao(
            `Đã tạo tài khoản quản trị ${email}. Lần đăng nhập đầu tiên sẽ yêu cầu quét mã QR để bật 2FA.`,
          );
        }}
      />

      {loi !== null ? (
        <p role="alert" className="text-body-compact text-[var(--danger)]">
          {loi}
        </p>
      ) : null}
      {thongBao !== null ? (
        <p role="status" className="text-body-compact text-[var(--success)]">
          {thongBao}
        </p>
      ) : null}

      {admins !== null && admins.length === 0 ? (
        <EmptyState
          title="Chưa có tài khoản quản trị nào"
          description="Tạo tài khoản quản trị ở biểu mẫu phía trên. Tài khoản quản trị nằm ngoài cây tổ chức kinh doanh và bắt buộc dùng xác thực hai yếu tố."
          icon={<Icon name="shield-check" size={22} />}
        />
      ) : null}

      {admins !== null && admins.length > 0 ? (
        <ul className="flex flex-col gap-3">
          {admins.map((admin) => (
            <li
              key={admin.id}
              className="rounded-[var(--radius-card)] border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-4"
            >
              <div className="flex flex-wrap items-start justify-between gap-3">
                <div className="min-w-0">
                  <div className="flex flex-wrap items-center gap-2">
                    <h3 className="text-body-comfortable font-medium text-[var(--text-primary)]">
                      {admin.full_name}
                    </h3>
                    <Badge
                      tone={admin.is_active ? "success" : "danger"}
                      compact
                    >
                      {admin.is_active ? "Đang hoạt động" : "Đã khóa"}
                    </Badge>
                    {!admin.totp_confirmed ? (
                      <Badge tone="warning" compact>
                        Chưa xác nhận 2FA
                      </Badge>
                    ) : null}
                  </div>
                  <p className="text-caption mt-1 text-[var(--text-muted)]">
                    {admin.email}
                  </p>
                </div>

                <Button
                  variant={admin.is_active ? "outline" : "secondary"}
                  size="sm"
                  loading={adminDangXuLy === admin.id}
                  onClick={() => void doiTrangThai(admin)}
                  iconLeft={
                    <Icon
                      name={admin.is_active ? "lock" : "rotate-ccw"}
                      size={14}
                    />
                  }
                >
                  {admin.is_active ? "Khóa" : "Mở lại"}
                </Button>
              </div>

              <p className="text-caption mt-3 border-t border-[var(--border-subtle)] pt-3 text-[var(--text-muted)]">
                Đăng nhập gần nhất: {admin.last_login_at ?? "Chưa có"}
              </p>
            </li>
          ))}
        </ul>
      ) : null}
    </div>
  );
}

/**
 * Biểu mẫu tạo tài khoản System Admin mới.
 */
function CreateAdminForm({
  onCreated,
}: {
  onCreated: (email: string) => void | Promise<void>;
}) {
  const [email, setEmail] = useState("");
  const [fullName, setFullName] = useState("");
  const [matKhau, setMatKhau] = useState("");
  const [dangTao, setDangTao] = useState(false);
  const [loi, setLoi] = useState<string | null>(null);

  const tao = useCallback(
    async (event: React.FormEvent<HTMLFormElement>): Promise<void> => {
      event.preventDefault();
      setDangTao(true);
      setLoi(null);
      try {
        await adminCreateAdmin({
          email: email.trim(),
          full_name: fullName.trim(),
          password: matKhau,
        });
        setEmail("");
        setFullName("");
        setMatKhau("");
        await onCreated(email.trim());
      } catch (err) {
        setLoi(
          err instanceof Error ? err.message : "Tạo tài khoản quản trị thất bại.",
        );
      } finally {
        setDangTao(false);
      }
    },
    [email, fullName, matKhau, onCreated],
  );

  return (
    <form
      onSubmit={tao}
      className="rounded-[var(--radius-card)] border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-5"
    >
      <div className="mb-4 flex items-center gap-2.5">
        <span
          aria-hidden="true"
          className="flex size-8 shrink-0 items-center justify-center rounded-[var(--radius-control)] bg-[var(--accent-soft)] text-[var(--accent-text)]"
        >
          <Icon name="user-plus" size={16} />
        </span>
        <div>
          <h2 className="text-section text-[var(--text-primary)]">
            Tạo tài khoản System Admin
          </h2>
          <p className="text-caption mt-0.5 text-[var(--text-muted)]">
            Tài khoản nằm ngoài cây tổ chức kinh doanh, bắt buộc dùng 2FA.
          </p>
        </div>
      </div>

      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
        <Input
          id="admin-moi-ho-ten"
          label="Họ và tên"
          required
          value={fullName}
          onChange={(e) => setFullName(e.target.value)}
        />
        <Input
          id="admin-moi-email"
          label="Email"
          type="email"
          required
          autoComplete="off"
          value={email}
          onChange={(e) => setEmail(e.target.value)}
        />
        <Input
          id="admin-moi-mat-khau"
          label="Mật khẩu khởi tạo"
          type="password"
          required
          autoComplete="new-password"
          value={matKhau}
          onChange={(e) => setMatKhau(e.target.value)}
          hint="Tối thiểu 12 ký tự. Người dùng nên đổi sau lần đăng nhập đầu tiên."
        />
      </div>

      {loi !== null ? (
        <p role="alert" className="text-body-compact mt-3 text-[var(--danger)]">
          {loi}
        </p>
      ) : null}

      <div className="mt-4 flex justify-end">
        <Button
          type="submit"
          variant="primary"
          loading={dangTao}
          disabled={
            email.trim() === "" || fullName.trim() === "" || matKhau.length < 12
          }
          iconLeft={<Icon name="user-plus" size={15} />}
        >
          Tạo tài khoản
        </Button>
      </div>
    </form>
  );
}
