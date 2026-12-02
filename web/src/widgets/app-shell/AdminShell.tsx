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
import { Sidebar } from "@/widgets/app-shell/Sidebar";
import { Topbar } from "@/widgets/app-shell/Topbar";

/**
 * Khung ứng dụng của System Admin Portal.
 *
 * Cùng cấu trúc với khung của CRM Portal (`widgets/app-shell/AppShell`) nhưng
 * là component riêng, vì nguyên tắc "Strict Identity Separation"
 * (`yeucau.md` §2.1) yêu cầu hai cổng không dùng chung một bundle.
 *
 * Khung này tải manifest quyền hiển thị, nên chỉ được render ở những trang
 * đã đăng nhập. Trang đăng nhập phải nằm ngoài khung này.
 *
 * Portal Admin dark-first, accent Violet (docs/07 §2.1).
 */
export function AdminShell() {
  const manifest = useManifest(true);
  const [navOpen, setNavOpen] = useState(false);
  const [commandOpen, setCommandOpen] = useState(false);
  const [collapsed, setCollapsed] = useState(false);

  // Người dùng thuộc cổng Business bị đẩy sang bundle CRM.
  usePortalRedirect("admin");

  // Chặn truy cập trực tiếp bằng URL khi quyền đã bị tắt.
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
    return (
      <div className="bg-canvas flex min-h-screen">
        <div className="hidden w-[var(--sidebar-width)] shrink-0 border-r border-[var(--border-subtle)] bg-[var(--bg-surface)] lg:block">
          <SkeletonRegion label="Đang tải khung quản trị">
            <div className="flex h-[var(--topbar-height)] items-center gap-2.5 border-b border-[var(--border-subtle)] px-4">
              <span className="skeleton size-7 rounded-[var(--radius-control)]" />
              <span className="skeleton-line h-3 w-24" />
            </div>
            <div className="flex flex-col gap-1.5 p-2">
              {Array.from({ length: 7 }, (_, i) => (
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
              <span className="skeleton-line block h-6 w-52" />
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
            Không thể xác định chức năng quản trị. Vui lòng tải lại trang.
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
      <div className="hidden lg:block">
        <Sidebar
          items={data.navigation}
          collapsed={collapsed}
          onToggleCollapse={() => setCollapsed((c) => !c)}
        />
      </div>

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
          showChatSlot={isFeatureEnabled(data, FEATURE_FLAG.internalMessaging)}
          onOpenCommand={() => setCommandOpen(true)}
          onOpenNav={() => setNavOpen(true)}
        />
        <main className="min-w-0 flex-1">
          <div className="mx-auto w-full max-w-[var(--content-max-width)] px-4 py-6 sm:px-6 lg:px-8">
            <Outlet />
          </div>
        </main>
      </div>

      <CommandPalette
        open={commandOpen}
        onClose={() => setCommandOpen(false)}
      />
      <ToastViewport />
    </div>
  );
}
