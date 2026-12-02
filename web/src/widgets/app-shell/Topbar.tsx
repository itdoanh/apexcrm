import { Link } from "@tanstack/react-router";
import type { ManifestUser } from "@/entities/manifest/types";
import { useUnreadCounts } from "@/entities/notification/api";
import { logout } from "@/features/auth/api";
import { adminLogout } from "@/features/auth/admin-api";
import { getToken } from "@/shared/api/client";
import { useTheme } from "@/app/providers/ThemeProvider";
import { Icon } from "@/shared/ui/Icon";

/**
 * Thanh tren cung (docs/07 §3.1, khung thiet ke UI/UX Phan 4 "Header Zone").
 *
 * Header Zone theo khung thiet ke gom: loi chao ca nhan hoa theo thoi gian
 * thuc + thanh tim kiem toan cuc (Ctrl+K) + chuong thong bao + nut hanh dong
 * nhanh + theme + avatar.
 *
 * So thong bao chua doc lay tu `useUnreadCounts`. Hook nay duoc lam moi tu
 * dong khi kenh WebSocket day su kien `notif:unread_count`, nen chuong
 * cap nhat ngay khi co thong bao moi.
 */
export function Topbar({
  user,
  showChatSlot,
  onOpenCommand,
  onOpenNav,
}: {
  user: ManifestUser;
  showChatSlot: boolean;
  onOpenCommand: () => void;
  onOpenNav: () => void;
}) {
  const counts = useUnreadCounts();
  const unread = counts.data?.total ?? 0;
  const { resolved, toggle } = useTheme();

  return (
    <header className="sticky top-0 z-20 flex h-[var(--topbar-height)] shrink-0 items-center gap-3 border-b border-[var(--border-subtle)] bg-[var(--bg-surface)] px-4">
      {/* Nut mo dieu huong — chi hien tren Mobile. */}
      <button
        type="button"
        onClick={onOpenNav}
        aria-label="Mở menu điều hướng"
        className="-ml-1 shrink-0 rounded-[var(--radius-control)] p-2 text-[var(--text-secondary)] transition-colors hover:bg-[var(--bg-hover)] lg:hidden"
      >
        <Icon name="menu" size={18} />
      </button>

      {/* Loi chao ca nhan hoa theo thoi gian thuc. */}
      <div className="min-w-0">
        <p className="truncate text-body-comfortable font-medium text-[var(--text-primary)]">
          {greeting()}, {user.full_name}
        </p>
        <p className="text-body-compact truncate text-[var(--text-muted)]">
          <span className="numeric">{user.employee_code}</span>
          <span aria-hidden="true"> · </span>
          <span className="numeric">{user.level_code}</span>
          <span aria-hidden="true"> · </span>
          {user.department_function}
        </p>
      </div>

      <div className="ml-auto flex items-center gap-1.5">
        {/* Thanh tim kiem toan cuc — mo Command Palette. */}
        <button
          type="button"
          onClick={onOpenCommand}
          className="hidden h-[var(--button-height-md)] w-56 items-center gap-2 rounded-[var(--radius-control)] border border-[var(--border-strong)] bg-[var(--bg-canvas)] px-3 text-body-comfortable text-[var(--text-muted)] transition-colors hover:border-[var(--border-subtle)] hover:text-[var(--text-secondary)] md:flex"
        >
          <Icon name="search" size={15} />
          <span className="flex-1 text-left">Tìm nhanh…</span>
          <kbd className="numeric rounded border border-[var(--border-strong)] px-1 py-0.5 text-[11px]">
            Ctrl K
          </kbd>
        </button>

        {/* Nut tim kiem icon — tren Mobile. */}
        <button
          type="button"
          onClick={onOpenCommand}
          aria-label="Tìm nhanh"
          className="flex size-[var(--button-height-md)] items-center justify-center rounded-[var(--radius-control)] text-[var(--text-secondary)] transition-colors hover:bg-[var(--bg-hover)] md:hidden"
        >
          <Icon name="search" size={17} />
        </button>

        <Link
          to="/notifications"
          aria-label={
            unread > 0 ? `Thông báo, ${unread} chưa đọc` : "Thông báo"
          }
          className="relative flex size-[var(--button-height-md)] items-center justify-center rounded-[var(--radius-control)] text-[var(--text-secondary)] transition-colors hover:bg-[var(--bg-hover)]"
        >
          <Icon name="bell" size={17} />
          {unread > 0 ? (
            <span className="numeric absolute -top-0.5 -right-0.5 inline-flex min-w-4 items-center justify-center rounded-full bg-[var(--danger)] px-1 text-[10px] font-medium text-white">
              {unread > 99 ? "99+" : unread}
            </span>
          ) : null}
        </Link>

        {showChatSlot ? (
          <button
            type="button"
            aria-label="Nhắn tin nội bộ"
            className="flex size-[var(--button-height-md)] items-center justify-center rounded-[var(--radius-control)] text-[var(--text-secondary)] transition-colors hover:bg-[var(--bg-hover)]"
          >
            <Icon name="megaphone" size={17} />
          </button>
        ) : null}

        {/* Nut doi theme. */}
        <button
          type="button"
          onClick={toggle}
          aria-label={
            resolved === "dark" ? "Chuyển sang chế độ sáng" : "Chuyển sang chế độ tối"
          }
          className="flex size-[var(--button-height-md)] items-center justify-center rounded-[var(--radius-control)] text-[var(--text-secondary)] transition-colors hover:bg-[var(--bg-hover)]"
        >
          <Icon name={resolved === "dark" ? "sun" : "moon"} size={17} />
        </button>

        {/* Ho so ca nhan + dang xuat. */}
        <div className="ml-1 flex items-center gap-2 border-l border-[var(--border-subtle)] pl-3">
          {/* Link toi trang Tai khoan ca nhan. */}
          <Link
            to="/account"
            aria-label="Tài khoản của tôi"
            title="Tài khoản của tôi"
            className="flex size-[var(--button-height-md)] items-center justify-center rounded-[var(--radius-control)] text-[var(--text-secondary)] transition-colors hover:bg-[var(--bg-hover)]"
          >
            <Icon name="user-round" size={17} />
          </Link>

          <span
            aria-hidden="true"
            className="flex size-7 shrink-0 items-center justify-center rounded-full bg-[var(--accent-soft)] text-[11px] font-semibold text-[var(--accent-text)]"
          >
            {initials(user.full_name)}
          </span>
          <button
            type="button"
            onClick={() => {
              // Hai loai token tach biet (`yeucau.md` §2.1), nen dang xuat
              // phai goi dung endpoint.
              //
              // `Topbar` chi render trong khung nghiep vu (`AppShell` va
              // `AdminShell`), va ca hai khung deu dung TOKEN NGHIEP VU — ke ca
              // khi CEO/HR dung cong Admin (`/admin/...`). Bang dieu khien
              // System Admin (`/admin/system-admin`) co header rieng, khong
              // dung `Topbar` nay.
              //
              // Vì vậy quyết dinh dua tren token dang co, khong dua tren
              // duong dan: `/session/logout` thu hoi phien nghiep vu,
              // `/admin/auth/logout` thu hoi phien quan tri.
              const coTokenNghiepVu = getToken() !== null;
              const dangXuat = coTokenNghiepVu ? logout() : adminLogout();
              const veTrangDangNhap = coTokenNghiepVu ? "/crm/login" : "/admin/login";
              void dangXuat.then(() => {
                window.location.replace(veTrangDangNhap);
              });
            }}
            aria-label="Đăng xuất"
            className="flex size-[var(--button-height-md)] items-center justify-center rounded-[var(--radius-control)] text-[var(--text-secondary)] transition-colors hover:bg-[var(--danger-soft)] hover:text-[var(--danger)]"
          >
            <Icon name="log-out" size={17} />
          </button>
        </div>
      </div>
    </header>
  );
}

/** Loi chao theo gio trong ngay. */
function greeting(): string {
  const hour = new Date().getHours();
  if (hour < 5) {
    return "Chúc ngủ ngon";
  }
  if (hour < 12) {
    return "Chào buổi sáng";
  }
  if (hour < 18) {
    return "Chào buổi chiều";
  }
  return "Chào buổi tối";
}

/** Chữ cái đầu của tên, toi da 2. */
function initials(fullName: string): string {
  const parts = fullName.trim().split(/\s+/).filter(Boolean);
  const first = parts[0]?.charAt(0) ?? "";
  const last = parts.length > 1 ? (parts[parts.length - 1]?.charAt(0) ?? "") : "";
  return (first + last).toUpperCase();
}
