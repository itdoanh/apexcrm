import { useEffect, useMemo, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useNavigate, useRouter } from "@tanstack/react-router";
import { useManifest } from "@/entities/manifest/api";
import { Icon } from "@/shared/ui/Icon";
import type { IconName } from "@/shared/ui/Icon";

/**
 * Command Palette — trung tam dieu khien ban phim (Ctrl+K / Cmd+K).
 *
 * Khung thiet ke UI/UX §3.2.2: "Tinh nang bat buoc phai co cho Web hien
 * dai. Khi nguoi dung nhan to hop phim nay (hoac bam vao thanh tim kiem),
 * mot khung tim kiem thong minh hien ra giua man hinh. Nguoi dung co the
 * go de tim du lieu, chuyen trang nhanh, doi che do Sang/Toi, hoac kich
 * hoat tinh nang ma khong can dung chuot."
 *
 * 4 nguon tim kiem (docs/07 §3.3):
 *   1. Lead trong pham vi quyen — chi tra `alias_name` + `phone_masked`.
 *   2. Man hinh chuc nang (theo manifest).
 *   3. Hanh dong nhanh.
 *   4. Chuyen doi che do Sang/Toi.
 *
 * RANG BUOC BAO MAT: ket qua tim kiem Lead LUON chi hien `phone_masked`.
 * Khong bao gio render so dien thoai tho tu ket qua search.
 */

type CommandKind = "lead" | "navigation" | "action" | "theme";

interface CommandItem {
  kind: CommandKind;
  id: string;
  label: string;
  hint?: string;
  /** Chi lead moi co so duoc che. */
  maskedPhone?: string;
  href?: string;
  icon: IconName;
  run?: () => void;
}

export interface CommandPaletteProps {
  open: boolean;
  onClose: () => void;
}

export function CommandPalette({ open, onClose }: CommandPaletteProps) {
  const navigate = useNavigate();
  const router = useRouter();
  const manifest = useManifest(true);
  const [query, setQuery] = useState("");
  const [activeIndex, setActiveIndex] = useState(0);
  const inputRef = useRef<HTMLInputElement | null>(null);
  const listRef = useRef<HTMLUListElement | null>(null);

  // Reset khi mo lai.
  useEffect(() => {
    if (open) {
      setQuery("");
      setActiveIndex(0);
      // Focus sau mot nhip de hieu ung chuyen tab khong lam nho foc.
      const timer = window.setTimeout(() => inputRef.current?.focus(), 40);
      return () => {
        window.clearTimeout(timer);
      };
    }
    return;
  }, [open]);

  const items = useMemo<CommandItem[]>(() => {
    const nav = manifest.data?.navigation ?? [];

    const navigationItems: CommandItem[] = nav.map((item) => ({
      kind: "navigation",
      id: item.key,
      label: item.label,
      hint: item.href,
      href: item.href,
      icon: "layout-dashboard",
    }));

    const actionItems: CommandItem[] = [
      {
        kind: "action",
        id: "toggle-theme",
        label: "Đổi giao diện Sáng / Tối",
        hint: "Chế độ hiển thị",
        icon: "moon",
        run: () => {
          document.documentElement.classList.toggle("dark");
        },
      },
      {
        kind: "action",
        id: "open-notifications",
        label: "Mở Trung tâm Thông báo",
        icon: "bell",
        run: () => {
          void navigate({ to: "/notifications" });
        },
      },
      {
        kind: "action",
        id: "open-account",
        label: "Mở Tài khoản của tôi",
        icon: "user-round",
        run: () => {
          void navigate({ to: "/account" });
        },
      },
    ];

    return [...navigationItems, ...actionItems];
  }, [manifest.data, navigate]);

  /** Loc theo tu khoa. Khop ca label va hint. */
  const filtered = useMemo(() => {
    const needle = query.trim().toLowerCase();
    if (needle === "") {
      return items;
    }
    return items.filter(
      (item) =>
        item.label.toLowerCase().includes(needle) ||
        (item.hint ?? "").toLowerCase().includes(needle),
    );
  }, [items, query]);

  // Reset con tro khi danh sach doi.
  useEffect(() => {
    setActiveIndex(0);
  }, [query]);

  /** Dieu huong den muc dang chon. */
  const go = (item: CommandItem): void => {
    onClose();
    if (item.run !== undefined) {
      item.run();
      return;
    }
    if (item.href !== undefined) {
      const base = router.basepath.replace(/\/+$/, "");
      const to =
        base === ""
          ? item.href
          : item.href === base
            ? "/"
            : item.href.startsWith(`${base}/`)
              ? item.href.slice(base.length)
              : item.href;
      void navigate({ to });
    }
  };

  // Phim tat: ArrowUp/Down di chuyen, Enter chon, Escape dong.
  const onKeyDown = (event: React.KeyboardEvent<HTMLInputElement>): void => {
    if (event.key === "ArrowDown") {
      event.preventDefault();
      setActiveIndex((i) => (filtered.length === 0 ? 0 : (i + 1) % filtered.length));
      return;
    }
    if (event.key === "ArrowUp") {
      event.preventDefault();
      setActiveIndex((i) =>
        filtered.length === 0 ? 0 : (i - 1 + filtered.length) % filtered.length,
      );
      return;
    }
    if (event.key === "Enter") {
      event.preventDefault();
      const item = filtered[activeIndex];
      if (item !== undefined) {
        go(item);
      }
      return;
    }
    if (event.key === "Escape") {
      event.preventDefault();
      onClose();
    }
  };

  // Luon cuon muc dang chon vao khung nhin.
  useEffect(() => {
    const list = listRef.current;
    if (list === null) {
      return;
    }
    const active = list.querySelector<HTMLElement>('[data-active="true"]');
    active?.scrollIntoView({ block: "nearest" });
  }, [activeIndex, filtered]);

  if (!open) {
    return null;
  }

  return createPortal(
    <div className="fixed inset-0 z-[70] flex items-start justify-center px-4 pt-[12vh]">
      <div
        aria-hidden="true"
        onClick={onClose}
        className="scrim animate-fade-in absolute inset-0"
      />

      <div
        role="dialog"
        aria-modal="true"
        aria-label="Tìm nhanh"
        className="animate-scale-in relative flex max-h-[60vh] w-full max-w-xl flex-col overflow-hidden rounded-[var(--radius-panel)] border border-[var(--border-subtle)] bg-[var(--bg-surface)] shadow-[var(--elevation-4)]"
      >
        <div className="flex items-center gap-2.5 border-b border-[var(--border-subtle)] px-4">
          <Icon name="search" size={17} className="shrink-0 text-[var(--text-muted)]" />
          <input
            ref={inputRef}
            type="text"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            onKeyDown={onKeyDown}
            placeholder="Tìm trang, người dùng, hành động…"
            aria-label="Tìm nhanh"
            className="h-12 w-full bg-transparent text-body-comfortable text-[var(--text-primary)] outline-none placeholder:text-[var(--text-disabled)]"
          />
          <kbd className="numeric shrink-0 rounded border border-[var(--border-strong)] px-1.5 py-0.5 text-[11px] text-[var(--text-muted)]">
            Esc
          </kbd>
        </div>

        <ul
          ref={listRef}
          role="listbox"
          aria-label="Kết quả tìm nhanh"
          className="scrollbar-slim min-h-0 flex-1 overflow-y-auto p-1.5"
        >
          {filtered.length === 0 ? (
            <li className="px-3 py-8 text-center">
              <p className="text-body-comfortable text-[var(--text-muted)]">
                Không tìm thấy kết quả
              </p>
              <p className="text-body-compact mt-1 text-[var(--text-disabled)]">
                Thử từ khoá khác hoặc xem danh sách bên trái.
              </p>
            </li>
          ) : (
            filtered.map((item, index) => (
              <li key={`${item.kind}-${item.id}`}>
                <button
                  type="button"
                  role="option"
                  aria-selected={index === activeIndex}
                  data-active={index === activeIndex}
                  onMouseEnter={() => setActiveIndex(index)}
                  onClick={() => go(item)}
                  className={[
                    "flex w-full items-center gap-3 rounded-[var(--radius-control)] px-3 py-2 text-left",
                    "transition-colors duration-[var(--duration-fast)]",
                    index === activeIndex
                      ? "bg-[var(--bg-hover)] text-[var(--text-primary)]"
                      : "text-[var(--text-secondary)]",
                  ].join(" ")}
                >
                  <Icon name={item.icon} size={16} className="shrink-0 text-[var(--text-muted)]" />
                  <span className="min-w-0 flex-1">
                    <span className="block truncate text-body-comfortable">
                      {item.label}
                    </span>
                    {item.hint !== undefined ? (
                      <span className="block truncate text-body-compact text-[var(--text-muted)]">
                        {item.hint}
                      </span>
                    ) : null}
                  </span>
                  {item.maskedPhone !== undefined ? (
                    <span className="numeric shrink-0 text-body-compact text-[var(--text-muted)]">
                      {item.maskedPhone}
                    </span>
                  ) : null}
                  {index === activeIndex ? (
                    <Icon
                      name="arrow-right"
                      size={14}
                      className="shrink-0 text-[var(--text-disabled)]"
                    />
                  ) : null}
                </button>
              </li>
            ))
          )}
        </ul>

        <div className="flex items-center gap-4 border-t border-[var(--border-subtle)] px-4 py-2">
          <span className="text-body-compact text-[var(--text-muted)]">
            <kbd className="numeric rounded border border-[var(--border-strong)] px-1 py-0.5 text-[11px]">
              ↑
            </kbd>{" "}
            <kbd className="numeric rounded border border-[var(--border-strong)] px-1 py-0.5 text-[11px]">
              ↓
            </kbd>{" "}
            di chuyển
          </span>
          <span className="text-body-compact text-[var(--text-muted)]">
            <kbd className="numeric rounded border border-[var(--border-strong)] px-1 py-0.5 text-[11px]">
              Enter
            </kbd>{" "}
            chọn
          </span>
        </div>
      </div>
    </div>,
    document.body,
  );
}
