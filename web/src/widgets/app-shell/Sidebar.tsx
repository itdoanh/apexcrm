import { Link } from "@tanstack/react-router";
import type { NavigationItem } from "@/entities/manifest/types";

/**
 * Thanh benh dieu huong (docs/07 §3.1).
 *
 * Muc hien thi da duoc backend loc theo quyen, nen frontend khong kiem tra
 * lai cap bac. Muc duoc giu nguyen `key` cua manifest de doi chieu khi can.
 */
export function Sidebar({ items }: { items: NavigationItem[] }) {
  return (
    <nav
      aria-label="Điều hướng chính"
      className="border-hairline bg-surface flex w-60 shrink-0 flex-col border-r"
    >
      <div className="border-hairline flex h-14 items-center border-b px-4">
        <span className="text-page-title font-semibold tracking-tight">APEX</span>
      </div>

      <ul className="flex flex-1 flex-col gap-0.5 overflow-y-auto p-2">
        {items.map((item) => (
          <li key={item.key}>
            <Link
              to={item.href}
              className="text-body-comfortable hover:bg-surface block rounded-md px-3 py-2 transition-colors"
              activeProps={{ className: "font-medium" }}
            >
              {item.label}
            </Link>
          </li>
        ))}
      </ul>
    </nav>
  );
}
