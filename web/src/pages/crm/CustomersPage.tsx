import { useMemo, useState } from "react";
import { useCustomers, formatVND } from "@/entities/customer/api";
import { Icon } from "@/shared/ui/Icon";
import { Badge } from "@/shared/ui/Badge";
import { Card } from "@/shared/ui/Card";
import { EmptyState, NoResultsState } from "@/shared/ui/EmptyState";
import { Input } from "@/shared/ui/Input";
import { SkeletonRegion, SkeletonTable } from "@/shared/ui/Skeleton";

/**
 * Man hinh Danh sach Khach hang (docs/07 §7.4).
 *
 * Khach hang la lead da chuyen doi thanh khach hang (`yeucau.md` §3.4.D).
 * Backend chi tra SĐT da che trong danh sach — SĐT tho chi mo khi nguoi goi
 * la chu khach hang. Frontend khong tu loc va khong khoi tao du lieu gia.
 *
 * Khung thiet ke UI/UX Phan 4 "TRANG 3": thanh cong cu (tim kiem tuc thoi) +
 * the du lieu + trang thai rong co hanh dong.
 */

/** So gioi han hien thi thi. */
const PAGE_SIZE = 50;

export function CustomersPage() {
  const [search, setSearch] = useState("");
  const customersQuery = useCustomers(PAGE_SIZE);

  const customers = useMemo(() => customersQuery.data ?? [], [customersQuery.data]);

  const visible = useMemo(() => {
    const needle = search.trim().toLowerCase();
    if (needle === "") {
      return customers;
    }
    return customers.filter((c) =>
      `${c.full_name} ${c.customer_code} ${c.phone_masked}`
        .toLowerCase()
        .includes(needle),
    );
  }, [customers, search]);

  const clearSearch = (): void => {
    setSearch("");
  };

  return (
    <div className="flex min-h-0 flex-col gap-4">
      <header>
        <h1 className="text-page-title text-[var(--text-primary)]">Khách hàng</h1>
        <p className="text-body-comfortable mt-1 text-[var(--text-muted)]">
          Lead đã chuyển đổi trong phạm vi quyền của bạn. SĐT trong danh sách
          đã che.
        </p>
      </header>

      {/* Thanh công cụ */}
      <div className="flex flex-wrap items-center gap-3">
        <div className="min-w-[14rem] flex-1">
          <Input
            type="search"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            placeholder="Tìm tên, mã khách hoặc SĐT…"
            aria-label="Tìm khách hàng"
            iconLeft={<Icon name="search" size={15} />}
          />
        </div>
        <span className="text-body-compact text-[var(--text-muted)]">
          <span className="numeric text-[var(--text-secondary)]">
            {visible.length}
          </span>{" "}
          khách hàng
        </span>
      </div>

      <Card padding="none" className="min-w-0 flex-1 overflow-hidden">
        {customersQuery.isPending ? (
          <SkeletonRegion label="Đang tải danh sách khách hàng">
            <SkeletonTable rows={10} columns={7} />
          </SkeletonRegion>
        ) : customersQuery.isError ? (
          <EmptyState
            title="Không tải được danh sách khách hàng"
            description="Vui lòng kiểm tra kết nối hoặc thử tải lại trang."
            icon={<Icon name="alert-circle" size={22} />}
            actionLabel="Thử lại"
            onAction={() => void customersQuery.refetch()}
          />
        ) : visible.length === 0 ? (
          search.trim() !== "" ? (
            <NoResultsState query={search} onClearFilters={clearSearch} />
          ) : (
            <EmptyState
              title="Chưa có khách hàng"
              description="Khách hàng xuất hiện sau khi lead được ghi nhận giao dịch thành công."
              icon={<Icon name="user-round" size={22} />}
            />
          )
        ) : (
          <div className="scrollbar-slim overflow-auto">
            <table className="w-full border-collapse text-left">
              <thead className="bg-subtle sticky top-0 z-10">
                <tr className="border-b border-[var(--border-subtle)]">
                  <th
                    scope="col"
                    className="text-table-head px-3 py-2 text-[var(--text-muted)]"
                  >
                    Mã KH
                  </th>
                  <th
                    scope="col"
                    className="text-table-head px-3 py-2 text-[var(--text-muted)]"
                  >
                    Họ tên
                  </th>
                  <th
                    scope="col"
                    className="text-table-head px-3 py-2 text-[var(--text-muted)]"
                  >
                    SĐT
                  </th>
                  <th
                    scope="col"
                    className="text-table-head px-3 py-2 text-right text-[var(--text-muted)]"
                  >
                    Doanh thu khóa học
                  </th>
                  <th
                    scope="col"
                    className="text-table-head px-3 py-2 text-right text-[var(--text-muted)]"
                  >
                    Biên lãi
                  </th>
                  <th
                    scope="col"
                    className="text-table-head px-3 py-2 text-right text-[var(--text-muted)]"
                  >
                    Số lot
                  </th>
                  <th
                    scope="col"
                    className="text-table-head px-3 py-2 text-[var(--text-muted)]"
                  >
                    Hạng
                  </th>
                </tr>
              </thead>
              <tbody>
                {visible.map((c) => (
                  <tr
                    key={c.id}
                    className="border-b border-[var(--border-subtle)] transition-colors hover:bg-[var(--bg-hover)]"
                  >
                    <td className="numeric px-3 py-2 text-body-compact text-[var(--text-secondary)]">
                      {c.customer_code}
                    </td>
                    <td className="px-3 py-2 text-body-comfortable text-[var(--text-primary)]">
                      {c.full_name}
                    </td>
                    <td className="numeric px-3 py-2 text-body-compact text-[var(--text-secondary)]">
                      {c.phone_masked}
                    </td>
                    <td className="numeric px-3 py-2 text-right text-body-compact text-[var(--text-primary)]">
                      {formatVND(c.total_course_revenue)}
                    </td>
                    <td className="numeric px-3 py-2 text-right text-body-compact text-[var(--text-primary)]">
                      {formatVND(c.total_margin_deposited)}
                    </td>
                    <td className="numeric px-3 py-2 text-right text-body-compact text-[var(--text-muted)]">
                      {c.total_lots_traded}
                    </td>
                    <td className="px-3 py-2">
                      {c.customer_tier !== null && c.customer_tier !== undefined ? (
                        <Badge tone="accent" compact>
                          {c.customer_tier}
                        </Badge>
                      ) : (
                        <span className="text-body-compact text-[var(--text-disabled)]">
                          —
                        </span>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Card>
    </div>
  );
}
