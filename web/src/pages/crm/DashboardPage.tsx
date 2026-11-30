import { useManifest } from "@/entities/manifest/api";

/**
 * Trang tong quan cua CRM Portal.
 *
 * Lay du lieu tu manifest de hien thi thong tin nguoi dung va danh sach menu
 * dang duoc quyen. Khong suy luận quyen tu cap bac.
 */
export function DashboardPage() {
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

  const { user, navigation, feature_flags: flags } = manifest.data;

  return (
    <div className="flex flex-col gap-6">
      <header>
        <h1 className="text-page-title">Xin chào, {user.full_name}</h1>
        <p className="text-muted text-body-comfortable">
          Mã nhân viên{" "}
          <span className="numeric">{user.employee_code}</span> · Cấp{" "}
          <span className="numeric">{user.level_code}</span> ·{" "}
          {user.department_function}
        </p>
      </header>

      <section aria-labelledby="ke-hoang">
        <h2 id="ke-hoang" className="text-section mb-3">
          Khối chức năng khả dụng
        </h2>
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3">
          {navigation.map((item) => (
            <div key={item.key} className="surface-card p-4">
              <p className="text-body-comfortable font-medium">{item.label}</p>
              <p className="text-muted text-body-compact mt-1">{item.href}</p>
            </div>
          ))}
        </div>
      </section>

      <section aria-labelledby="co-tinh-nang">
        <h2 id="co-tinh-nang" className="text-section mb-3">
          Cờ tính năng
        </h2>
        <ul className="flex flex-wrap gap-2">
          {Object.entries(flags).map(([key, enabled]) => (
            <li
              key={key}
              className="rounded-full border px-3 py-1 text-body-compact"
              style={{
                borderColor: enabled ? "var(--status-success)" : "var(--border)",
                color: enabled ? "var(--status-success)" : "var(--text-muted)",
              }}
            >
              {key}
            </li>
          ))}
        </ul>
      </section>
    </div>
  );
}
