import { useEffect, useState } from "react";
import { Outlet } from "@tanstack/react-router";
import { useManifest } from "@/entities/manifest/api";
import { isFeatureEnabled, FEATURE_FLAG } from "@/entities/manifest/types";
import { usePortalRedirect } from "@/shared/hooks/usePortalRedirect";
import { useCapabilityGuard } from "@/shared/hooks/useCapabilityGuard";
import { useNotifySocket } from "@/shared/hooks/useNotifySocket";
import { Icon } from "@/shared/ui/Icon";
import { ToastViewport } from "@/shared/ui/ToastViewport";
import { SkeletonRegion } from "@/shared/ui/Skeleton";
import { CommandPalette } from "@/widgets/command-palette/CommandPalette";
import { Sidebar } from "./Sidebar";
import { Topbar } from "./Topbar";

/**
 * Khung ung dung chung (docs/07 §3.1, khung thiet ke UI/UX §3.2).
 *
 * Bo cuc Web: Sidebar ben trai + khung noi dung ben phai, gioi han toi da
 * 1440px de dong chu khong bao gi lan qua man hinh rong (khung thiet ke §3.1).
 *
 * Tren Mobile (320-440px): Sidebar thanh drawer overlay, them thanh dieu
 * huong duoi day (Bottom Tab Bar) — thuoc "vung xanh" de thao tac bang
 * 1 ngon cai (khung thiet ke §2.2).
 *
 * Tren Foldable (670-840px): Sidebar chuyen thanh Navigation Rail dung chung
 * de dung sang trang gap.
 *
 * Sidebar dung danh sach menu tu `ui_capability_manifest`, khong dung
 * `if/else` theo cap bac. Khi manifest chua tai, hien thi trang choi thay vi
 * doan quyen.
 */
export function AppShell() {
  const manifest = useManifest(true);
  const [navOpen, setNavOpen] = useState(false);
  const [commandOpen, setCommandOpen] = useState(false);
  const [collapsed, setCollapsed] = useState(false);

  // Người dùng thuộc cổng Admin bị đẩy sang bundle Admin.
  usePortalRedirect("crm");

  // Chặn truy cập trực tiếp bằng URL khi quyền đã bị tắt.
  //
  // Menu đã được manifest lọc, nhưng người dùng vẫn có thể gõ tay URL.
  // Guard đưa họ về trang "không có quyền".
  useCapabilityGuard();

  // Kênh thông báo thời gian thực. Chỉ mở sau khi có manifest, tức là
  // sau khi đăng nhập thành công — lúc đó mới có token để mở WebSocket.
  useNotifySocket();

  // Ctrl+K / Cmd+K mo Command Palette.
  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent): void => {
      if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === "k") {
        event.preventDefault();
        setCommandOpen((open) => !open);
      }
    };
    document.addEventListener("keydown", onKeyDown);
    return () => {
      document.removeEventListener("keydown", onKeyDown);
    };
  }, []);

  // Khi co drawer/dialog mo, khoa cuon trang nen.
  useEffect(() => {
    if (!navOpen) {
      return;
    }
    const previous = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    return () => {
      document.body.style.overflow = previous;
    };
  }, [navOpen]);

  if (manifest.isPending) {
    return <ManifestSkeleton />;
  }

  if (manifest.isError) {
    return (
      <div className="bg-canvas flex min-h-screen items-center justify-center p-6">
        <div className="max-w-sm text-center">
          <div className="mx-auto mb-4 flex size-12 items-center justify-center rounded-full bg-[var(--danger-soft)] text-[var(--danger)]">
            <Icon name="alert-circle" size={22} />
          </div>
          <h1 className="text-section text-[var(--text-primary)]">
            Không tải được manifest quyền hiển thị
          </h1>
          <p className="text-body-comfortable mt-1 text-[var(--text-muted)]">
            Không thể xác định chức năng của bạn. Vui lòng tải lại trang.
          </p>
          <button
            type="button"
            onClick={() => window.location.reload()}
            className="mt-4 inline-flex h-[var(--button-height-md)] items-center gap-2 rounded-[var(--radius-control)] bg-[var(--accent)] px-4 text-body-comfortable font-medium text-[var(--accent-contrast)]"
          >
            <Icon name="refresh-cw" size={15} />
            Tải lại
          </button>
        </div>
      </div>
    );
  }

  const data = manifest.data;

  return (
    <div className="bg-canvas text-[var(--text-primary)] flex min-h-screen">
      {/* Sidebar cố định trên Desktop, drawer overlay trên Mobile. */}
      <div className="hidden lg:block">
        <Sidebar
          items={data.navigation}
          collapsed={collapsed}
          onToggleCollapse={() => setCollapsed((c) => !c)}
        />
      </div>

      {/* Drawer dieu huong cho Mobile. */}
      {navOpen ? (
        <div className="fixed inset-0 z-50 flex lg:hidden">
          <div
            aria-hidden="true"
            onClick={() => setNavOpen(false)}
            className="scrim animate-fade-in absolute inset-0"
          />
          <div className="animate-slide-right relative h-full shadow-[var(--elevation-4)]">
            <Sidebar items={data.navigation} onNavigate={() => setNavOpen(false)} />
          </div>
        </div>
      ) : null}

      <div className="flex min-w-0 flex-1 flex-col">
        <Topbar
          user={data.user}
          // Icon Chat duoc giu cho Giai doan 3 (yeucau.md §9.2). Co tinh nang
          // tat thi an hoan toan, khong de "khoang trong" gay nham loi.
          showChatSlot={isFeatureEnabled(data, FEATURE_FLAG.internalMessaging)}
          onOpenCommand={() => setCommandOpen(true)}
          onOpenNav={() => setNavOpen(true)}
        />

        {/* Vung noi dung: gioi han 1440px de dong chu khong lan qua man hinh
            rong (khung thiet ke UI/UX §3.1). */}
        <main className="min-w-0 flex-1">
          <div className="mx-auto w-full max-w-[var(--content-max-width)] px-4 py-6 sm:px-6 lg:px-8">
            <Outlet />
          </div>
        </main>
      </div>

      {/* Thanh dieu huong duoi day — "vung xanh" cho 1 ngon cai (mobile). */}
      <MobileTabBar
        items={data.navigation.slice(0, 4)}
        onMore={() => setNavOpen(true)}
      />

      <CommandPalette
        open={commandOpen}
        onClose={() => setCommandOpen(false)}
      />
      <ToastViewport />
    </div>
  );
}

/**
 * Thanh dieu huong duoi day cho Mobile.
 *
 * Khung thiet ke UI/UX §2.1: "Thanh dieu huong duoi day (Bottom Bar) chua
 * toi da 4-5 muc". Chi hien tren man hinh nho.
 */
function MobileTabBar({
  items,
  onMore,
}: {
  items: { key: string; label: string; href: string }[];
  onMore: () => void;
}) {
  return (
    <nav
      aria-label="Điều hướng nhanh"
      className="fixed inset-x-0 bottom-0 z-30 flex h-16 items-stretch border-t border-[var(--border-subtle)] bg-[var(--bg-surface)]/95 backdrop-blur-md lg:hidden"
    >
      {items.map((item) => (
        <a
          key={item.key}
          href={item.href}
          className="flex flex-1 flex-col items-center justify-center gap-1 text-[11px] text-[var(--text-muted)] transition-colors hover:text-[var(--text-primary)]"
        >
          <Icon name="layout-dashboard" size={18} />
          <span className="max-w-full truncate px-1">{item.label}</span>
        </a>
      ))}
      <button
        type="button"
        onClick={onMore}
        aria-label="Xem thêm mục điều hướng"
        className="flex flex-1 flex-col items-center justify-center gap-1 text-[11px] text-[var(--text-muted)] transition-colors hover:text-[var(--text-primary)]"
      >
        <Icon name="menu" size={18} />
        <span>Thêm</span>
      </button>
    </nav>
  );
}

/** Skeleton khi manifest chua tai — khong dung vong xoay (khung thiet ke §5.1). */
function ManifestSkeleton() {
  return (
    <div className="bg-canvas flex min-h-screen">
      <div className="hidden w-[var(--sidebar-width)] shrink-0 border-r border-[var(--border-subtle)] bg-[var(--bg-surface)] lg:block">
        <SkeletonRegion label="Đang tải khung ứng dụng">
          <div className="flex h-[var(--topbar-height)] items-center gap-2.5 border-b border-[var(--border-subtle)] px-4">
            <span className="skeleton size-7 rounded-[var(--radius-control)]" />
            <span className="skeleton-line h-3 w-20" />
          </div>
          <div className="flex flex-col gap-1.5 p-2">
            {Array.from({ length: 8 }, (_, i) => (
              <span key={i} className="skeleton-line h-7 w-full" />
            ))}
          </div>
        </SkeletonRegion>
      </div>

      <div className="flex min-w-0 flex-1 flex-col">
        <div className="flex h-[var(--topbar-height)] items-center gap-3 border-b border-[var(--border-subtle)] bg-[var(--bg-surface)] px-4">
          <span className="skeleton-line h-4 w-40" />
          <span className="skeleton ml-auto size-8 rounded-full" />
        </div>
        <div className="mx-auto w-full max-w-[var(--content-max-width)] px-4 py-6 sm:px-6 lg:px-8">
          <SkeletonRegion label="Đang tải nội dung">
            <span className="skeleton-line block h-6 w-56" />
            <span className="skeleton-line mt-3 block h-4 w-80" />
            <div className="mt-8 grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
              {Array.from({ length: 4 }, (_, i) => (
                <span key={i} className="skeleton block h-28 rounded-[var(--radius-card)]" />
              ))}
            </div>
          </SkeletonRegion>
        </div>
      </div>
    </div>
  );
}
