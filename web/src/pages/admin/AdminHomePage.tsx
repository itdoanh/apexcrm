import { useManifest } from "@/entities/manifest/api";
import { can } from "@/entities/manifest/types";

/**
 * Trang chu cua System Admin Portal.
 *
 * Cac khoi chuc nang chi hien thi khi manifest cho phep. Backend la nguon
 * su that cho quyen, frontend khon tu quyet dinh.
 */
export function AdminHomePage() {
  const manifest = useManifest(true);

  if (manifest.isPending) {
    return <p className="text-muted text-body-comfortable">Đang tải dữ liệu…</p>;
  }

  if (manifest.isError) {
    return (
      <p className="text-body-comfortable" style={{ color: "var(--accent-danger)" }}>
        Không tải được dữ liệu. Vui lòng tải lại trang.
      </p>
    );
  }

  const { user, navigation } = manifest.data;

  const khoiChucNang = [
    {
      key: "hr.manage",
      ten: "Duyệt & quản lý nhân sự",
      moTa: "Duyệt hồ sơ, kích hoạt, chuyển nhánh, nghỉ việc.",
    },
    {
      key: "org.tree.manage",
      ten: "Cây tổ chức",
      moTa: "Dựng 6 cấp tổ chức, quản lý cờ tính năng theo nhánh.",
    },
    {
      key: "sla.rule.configure",
      ten: "Trạng thái động & luật SLA",
      moTa: "Thiết lập đếm không nghe máy và hẹn giờ thu hồi.",
    },
    {
      key: "audit.inspect",
      ten: "Nhật ký kiểm toán",
      moTa: "Tra cứu log hệ thống và so sánh JSON trước/sau.",
    },
    {
      key: "notification.broadcast",
      ten: "Thông báo hàng loạt",
      moTa: "Phát thông báo tới nhóm người dùng.",
    },
  ];

  return (
    <div className="flex flex-col gap-6">
      <header>
        <h1 className="text-page-title">Cổng quản trị hệ thống</h1>
        <p className="text-muted text-body-comfortable">
          {user.full_name} ·{" "}
          <span className="numeric">{user.employee_code}</span> ·{" "}
          <span className="numeric">{user.level_code}</span>
        </p>
      </header>

      <section aria-labelledby="khoi-hanh-dong">
        <h2 id="khoi-hanh-dong" className="text-section mb-3">
          Khối hành động
        </h2>
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3">
          {khoiChucNang
            .filter((khoi) => can(manifest.data, khoi.key as never))
            .map((khoi) => (
              <div key={khoi.key} className="surface-card p-4">
                <p className="text-body-comfortable font-medium">{khoi.ten}</p>
                <p className="text-muted text-body-compact mt-1">{khoi.moTa}</p>
              </div>
            ))}
        </div>
      </section>

      <section aria-labelledby="menu-duoc-phep">
        <h2 id="menu-duoc-phep" className="text-section mb-3">
          Menu được cấp quyền
        </h2>
        <ul className="flex flex-col gap-1">
          {navigation.map((item) => (
            <li key={item.key} className="text-body-comfortable">
              {item.label} <span className="text-muted">({item.href})</span>
            </li>
          ))}
        </ul>
      </section>
    </div>
  );
}
