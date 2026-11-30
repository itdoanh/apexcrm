import type { ManifestUser } from "@/entities/manifest/types";
import { logout } from "@/features/auth/api";

/**
 * Thanh tren cung (docs/07 §3.1).
 *
 * Chua so lieu cho nhanh (Ctrl+K), nut chuong thong bao, khe Chat duoc giu
 * cho Giai doan 3, nut doi theme va avatar.
 */
export function Topbar({
  user,
  showChatSlot,
}: {
  user: ManifestUser;
  showChatSlot: boolean;
}) {
  return (
    <header className="border-hairline bg-surface sticky top-0 z-10 flex h-14 items-center gap-4 border-b px-4">
      <div className="text-muted text-body-comfortable truncate">
        {user.org_path}
      </div>

      <div className="ml-auto flex items-center gap-2">
        <button
          type="button"
          className="border-hairline text-body-comfortable rounded-md border px-3 py-1.5"
        >
          Tìm nhanh
          <kbd className="text-muted ml-2 text-xs">Ctrl+K</kbd>
        </button>

        <button
          type="button"
          aria-label="Thông báo"
          className="border-hairline rounded-md border px-3 py-1.5"
        >
          Chuông
        </button>

        {showChatSlot ? (
          <button
            type="button"
            aria-label="Nhắn tin nội bộ"
            className="border-hairline rounded-md border px-3 py-1.5"
          >
            Chat
          </button>
        ) : null}

        <div className="text-body-comfortable flex items-center gap-2">
          <span className="font-medium">{user.full_name}</span>
          <span className="numeric text-muted">{user.employee_code}</span>
        </div>

        <button
          type="button"
          onClick={logout}
          className="border-hairline text-body-comfortable rounded-md border px-3 py-1.5"
        >
          Đăng xuất
        </button>
      </div>
    </header>
  );
}
