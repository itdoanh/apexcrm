import { Outlet } from "@tanstack/react-router";
import { useManifest } from "@/entities/manifest/api";
import { isFeatureEnabled, FEATURE_FLAG } from "@/entities/manifest/types";
import { Sidebar } from "./Sidebar";
import { Topbar } from "./Topbar";

/**
 * Khung ung dung chung (docs/07 §3.1).
 *
 * Sidebar dung danh sach menu tu `ui_capability_manifest`, khong dung
 * `if/else` theo cap bac. Khi manifest chua tai, hien thi trang choi thay vi
 * doan quyen.
 */
export function AppShell() {
  const manifest = useManifest(true);

  if (manifest.isPending) {
    return (
      <div className="bg-surface text-muted flex min-h-screen items-center justify-center">
        Đang tải quyền hiển thị…
      </div>
    );
  }

  if (manifest.isError) {
    return (
      <div className="bg-surface text-muted flex min-h-screen items-center justify-center">
        Không tải được manifest quyền hiển thị. Vui lòng tải lại trang.
      </div>
    );
  }

  const data = manifest.data;

  return (
    <div className="bg-surface text-primary flex min-h-screen">
      <Sidebar items={data.navigation} />

      <div className="flex min-w-0 flex-1 flex-col">
        <Topbar
          user={data.user}
          // Icon Chat duoc giu cho Giai doan 3 (yeucau.md §9.2). Co tinh nang
          // tat thi an hoan toan, khong de "khoang trong" gay nham loi.
          showChatSlot={isFeatureEnabled(data, FEATURE_FLAG.internalMessaging)}
        />
        <main className="min-w-0 flex-1 p-6">
          <Outlet />
        </main>
      </div>
    </div>
  );
}
