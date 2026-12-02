import { Link, useRouter } from "@tanstack/react-router";
import type { NavigationItem } from "@/entities/manifest/types";
import { Icon } from "@/shared/ui/Icon";
import type { IconName } from "@/shared/ui/Icon";

/**
 * Thanh ben dieu huong (docs/07 §3.1, khung thiet ke UI/UX §3.2.3).
 *
 * Ba phan roach:
 *   1. Dau  — Logo & chuyen doi khong gian lam viec.
 *   2. Giua — Cac muc dieu huong chinh (cuộn được).
 *   3. Cuoi — Thong bao, cai dat nhanh, ho so ca nhan.
 *
 * Rong 240px khi mo rong, thu gon 64px (chi icon) khi can khong gian lam viec
 * rong. Tren Tablet (768-1024) tu thu gon thanh icon-only.
 *
 * Muc hien thi da duoc backend loc theo quyen, nen frontend khong kiem tra
 * lai cap bac. Muc duoc giu nguyen `key` cua manifest de doi chieu khi can.
 *
 * `href` trong manifest la duong dan that tren trinh duyet, co tien to cong
 * (`/crm/...` hoac `/admin/...`). Router cua tung cong lai dat `basepath` la
 * chinh tien do, nen `to` cua `Link` phai la duong dan noi bo — neu dua thang
 * `href` vao, router se ghep basepath mot lan nua va sinh ra `/admin/admin/...`.
 */

/** Do rong cua sidebar theo pham vi kich thuoc man hinh. */
const WIDE = "lg:w-[var(--sidebar-width)]";
const COLLAPSED = "lg:w-[var(--sidebar-width-collapsed)]";

/**
 * Do khop icon voi muc dieu huong.
 *
 * Backend gui `icon` trong manifest. Bieu do duoi day la fallback de muc
 * khong thieu icon khi backend chua gan — nhung muc gan sai van hien dung
 * icon do backend chon.
 */
const ICON_BY_KEY: Record<string, IconName> = {
  "leads.mine": "users",
  "leads.branch": "inbox",
  "pool.leads": "inbox",
  "pool.claim": "target",
  distribution: "shuffle",
  "crm.holds": "inbox",
  customers: "user-round",
  org: "building-2",
  "org.tree": "building-2",
  marketing: "megaphone",
  notifications: "bell",
  statuses: "activity",
  "audit.logs": "file-text",
  "feature.flags": "settings",
  broadcasts: "megaphone",
};

/** Chon icon cho mot muc dieu huong. */
function iconFor(item: NavigationItem): IconName {
  const fromKey = ICON_BY_KEY[item.key];
  if (fromKey !== undefined) {
    return fromKey;
  }
  // Backend co the gui ten icon theo dung bo Icon cua frontend.
  const fromBackend = item.icon as IconName;
  if (fromBackend in ICON_BY_KEY) {
    return fromBackend;
  }
  return "layout-dashboard";
}

export interface SidebarProps {
  items: NavigationItem[];
  /** Sidebar thu gon (chi con icon). */
  collapsed?: boolean;
  onToggleCollapse?: () => void;
  /** Nhanh rong: dung cho co gop tren mobile. */
  onNavigate?: () => void;
}

export function Sidebar({
  items,
  collapsed = false,
  onToggleCollapse,
  onNavigate,
}: SidebarProps) {
  const router = useRouter();

  /** Chuyen duong dan thuc tren trinh duyet thanh duong dan noi bo cua router. */
  const toInternal = (href: string): string => {
    const base = router.basepath.replace(/\/+$/, "");
    if (base === "") {
      return href;
    }
    if (href === base) {
      return "/";
    }
    return href.startsWith(`${base}/`) ? href.slice(base.length) : href;
  };

  return (
    <nav
      aria-label="Điều hướng chính"
      className={[
        "flex h-full shrink-0 flex-col border-r border-[var(--border-subtle)] bg-[var(--bg-surface)]",
        // Mobile: sidebar la drawer overlay, chiem het chieu rong.
        "w-[var(--sidebar-width)]",
        // Tablet va lon: thu gon theo trang thai.
        collapsed ? COLLAPSED : WIDE,
        "transition-[width] duration-[var(--duration-slow)] ease-[var(--ease-spring)]",
      ].join(" ")}
    >
      {/* PHAN 1 — DAU: logo & chuyen doi khong gian lam viec */}
      <div className="flex h-[var(--topbar-height)] shrink-0 items-center gap-2 border-b border-[var(--border-subtle)] px-4">
        <Link
          to="/"
          onClick={onNavigate}
          className="flex min-w-0 items-center gap-2.5"
          aria-label="Apex Fintech — trang chủ"
        >
          <span
            aria-hidden="true"
            className="flex size-7 shrink-0 items-center justify-center rounded-[var(--radius-control)] bg-[var(--accent)] text-[13px] font-bold text-[var(--accent-contrast)]"
          >
            A
          </span>
          {!collapsed ? (
            <span className="min-w-0">
              <span className="block truncate text-[13px] leading-tight font-semibold tracking-tight text-[var(--text-primary)]">
                APEX
              </span>
              <span className="block truncate text-[11px] leading-tight text-[var(--text-muted)]">
                Fintech CRM
              </span>
            </span>
          ) : null}
        </Link>

        {onToggleCollapse !== undefined ? (
          <button
            type="button"
            onClick={onToggleCollapse}
            aria-label={
              collapsed
                ? "Mở rộng thanh điều hướng"
                : "Thu gọn thanh điều hướng"
            }
            className="ml-auto hidden shrink-0 rounded-[var(--radius-control)] p-1.5 text-[var(--text-muted)] transition-colors hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)] lg:block"
          >
            <Icon name={collapsed ? "chevron-right" : "panel-left"} size={16} />
          </button>
        ) : null}
      </div>

      {/* PHAN 2 — GIUA: cac muc dieu huong chinh */}
      <ul className="scrollbar-slim flex flex-1 flex-col gap-0.5 overflow-y-auto p-2">
        {items.map((item) => {
          const iconName = iconFor(item);
          return (
            <li key={item.key}>
              <Link
                to={toInternal(item.href)}
                onClick={onNavigate}
                title={collapsed ? item.label : undefined}
                className={[
                  "flex items-center gap-2.5 rounded-[var(--radius-control)] px-2.5 py-2",
                  "text-body-comfortable text-[var(--text-secondary)]",
                  "transition-colors duration-[var(--duration-fast)]",
                  "hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]",
                  // Khi thu gon: canh giua icon.
                  collapsed ? "lg:justify-center" : "",
                ].join(" ")}
                activeProps={{
                  className:
                    "bg-[var(--accent-soft)] font-medium text-[var(--accent-text)] hover:bg-[var(--accent-soft)] hover:text-[var(--accent-text)]",
                }}
              >
                <Icon name={iconName} size={17} className="shrink-0" />
                {!collapsed ? <span className="truncate">{item.label}</span> : null}
              </Link>
            </li>
          );
        })}
      </ul>

      {/* PHAN 3 — CUOI: ho so ca nhan + huong dan phim tat nhanh */}
      <div className="shrink-0 border-t border-[var(--border-subtle)] p-2">
        {/* Ho so ca nhan (khung thiet ke UI/UX §3.2.3: phan cuoi sidebar). */}
        <Link
          to="/account"
          onClick={onNavigate}
          title={collapsed ? "Tài khoản của tôi" : undefined}
          className={[
            "flex items-center gap-2.5 rounded-[var(--radius-control)] px-2.5 py-2",
            "text-body-comfortable text-[var(--text-secondary)]",
            "transition-colors duration-[var(--duration-fast)]",
            "hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]",
            collapsed ? "lg:justify-center" : "",
          ].join(" ")}
          activeProps={{
            className:
              "bg-[var(--accent-soft)] font-medium text-[var(--accent-text)] hover:bg-[var(--accent-soft)] hover:text-[var(--accent-text)]",
          }}
        >
          <Icon name="user-round" size={17} className="shrink-0" />
          {!collapsed ? <span className="truncate">Tài khoản của tôi</span> : null}
        </Link>

        {!collapsed ? (
          <p className="text-body-compact px-2.5 py-1.5 text-[var(--text-muted)]">
            Nhấn{" "}
            <kbd className="numeric rounded border border-[var(--border-strong)] px-1 py-0.5 text-[11px]">
              Ctrl
            </kbd>{" "}
            +{" "}
            <kbd className="numeric rounded border border-[var(--border-strong)] px-1 py-0.5 text-[11px]">
              K
            </kbd>{" "}
            để tìm nhanh
          </p>
        ) : null}
      </div>
    </nav>
  );
}
