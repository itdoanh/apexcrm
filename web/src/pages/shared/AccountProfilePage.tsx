import { useQuery } from "@tanstack/react-query";
import { useManifest } from "@/entities/manifest/api";
import { fetchMe } from "@/features/auth/api";
import { Card, CardHeader, Inset } from "@/shared/ui/Card";
import { Icon } from "@/shared/ui/Icon";
import { SkeletonRegion } from "@/shared/ui/Skeleton";

/**
 * Trang Tai khoan ca nhan (Hồ sơ của tôi).
 *
 * Dùng chung cho cả hai cổng CRM và Admin (`yeucau.md` §2.1 chỉ yêu cầu
 * tách *dữ liệu*, *cổng đăng nhập*, *JWT issuer* và *giao diện* của System
 * Admin với Business User — còn tài khoản nghiệp vụ vẫn có một trang hồ sơ
 * riêng).
 *
 * Trang này trả lời bốn câu hỏi của người dùng:
 *
 *   1. Tôi là ai — họ tên, email, mã nhân viên, trạng thái.
 *   2. Tôi ở đâu trong cây tổ chức — đường dẫn nút, cấp bậc, khối.
 *   3. Tôi được quyền gì — danh sách quyền hiệu lực, lấy từ manifest
 *      (nguồn sự thật của backend), không hard-code theo cấp bậc.
 *   4. Tôi đang ở cổng nào và phiên đăng nhập ra sao.
 *
 * Nguồn dữ liệu:
 *   - `GET /api/v1/me` — hồ sơ đầy đủ (email, trạng thái, cây, nút tổ chức).
 *   - `GET /api/v1/session/manifest` — quyền hiệu lực và cổng đang hoạt động.
 *
 * Dữ liệu SĐT không hiển thị ở đây: `yeucau.md` §5 quy định API kho số
 * tuyệt đối không trả SĐT thô; hồ sơ nhân sự chỉ có thông tin công việc.
 */

/** Nhãn tiếng Việt cho mã quyền kỹ thuật. */
const PERMISSION_LABELS: Record<string, string> = {
  "lead.read.own": "Xem lead của mình",
  "lead.read.branch": "Xem lead trong nhánh",
  "lead.read.all": "Xem toàn bộ lead",
  "lead.create": "Tạo lead",
  "lead.assign": "Giao lead",
  "pool.claim": "Nhận data từ kho số",
  "pool.return": "Trả data về kho số",
  "pool.scope.configure": "Cấu hình phạm vi kho số",
  "distribution.configure": "Cấu hình phân bổ data",
  "sla.rule.configure": "Cấu hình luật SLA",
  "hr.manage": "Quản lý nhân sự",
  "notification.policy.configure": "Cấu hình chính sách thông báo",
  "notification.policy.manage_subordinates": "Quản lý thông báo cấp dưới",
  "notification.broadcast": "Phát thông báo toàn hệ thống",
  "audit.inspect": "Xem nhật ký kiểm toán",
  "org.tree.manage": "Quản lý cây tổ chức",
  "marketing.manage": "Quản lý marketing & hoa hồng",
};

/** Nhãn tiếng Việt cho cổng. */
const PORTAL_LABELS: Record<string, string> = {
  crm: "Cổng nghiệp vụ (CRM)",
  admin: "Cổng quản trị (Admin)",
};

/** Nhãn tiếng Việt cho trạng thái tài khoản. */
const STATUS_LABELS: Record<string, string> = {
  ACTIVE: "Đang hoạt động",
  INACTIVE: "Đã nghỉ việc",
  PENDING_APPROVAL: "Chờ duyệt",
  INVITED: "Đã mời, chưa kích hoạt",
  SUSPENDED: "Tạm khóa",
};

export function AccountProfilePage() {
  const manifestQuery = useManifest();
  const meQuery = useQuery({
    queryKey: ["auth", "me"],
    queryFn: fetchMe,
    staleTime: 60_000,
  });

  const manifest = manifestQuery.data ?? null;
  const me = meQuery.data ?? null;

  if (manifestQuery.isPending) {
    return (
      <div className="flex flex-col gap-4">
        <SkeletonRegion label="Đang tải hồ sơ tài khoản">
          <span className="skeleton block h-8 w-56" />
          <span className="skeleton mt-3 block h-4 w-80" />
        </SkeletonRegion>
        <div className="grid grid-cols-1 gap-4 lg:grid-cols-3">
          {Array.from({ length: 4 }, (_, i) => (
            <span key={i} className="skeleton block h-44 rounded-[var(--radius-card)]" />
          ))}
        </div>
      </div>
    );
  }

  const permissions = Object.entries(manifest?.permissions ?? {})
    .filter(([, granted]) => granted)
    .sort(([a], [b]) => a.localeCompare(b));

  const user: ManifestUserLike = {
    id: me?.id ?? manifest?.user.id ?? "",
    full_name: me?.full_name ?? manifest?.user.full_name ?? "",
    email: me?.email ?? "",
    employee_code: me?.employee_code ?? manifest?.user.employee_code ?? "",
    org_path: me?.org_path ?? manifest?.user.org_path ?? "",
    level: me?.level ?? manifest?.user.level ?? 0,
    level_code: me?.level_code ?? manifest?.user.level_code ?? "",
    department_function:
      me?.department_function ?? manifest?.user.department_function ?? "",
    status: me?.status ?? "ACTIVE",
  };

  return (
    <div className="flex flex-col gap-5">
      {/* ---- PAGE HEADER ---- */}
      <header>
        <h1 className="text-page-title text-[var(--text-primary)]">
          Tài khoản của tôi
        </h1>
        <p className="text-body-comfortable mt-1 text-[var(--text-muted)]">
          Hồ sơ nhân sự, vị trí trong cây tổ chức và quyền hiệu lực của bạn.
        </p>
      </header>

      {/* ---- LƯỚI BENTO ---- */}
      <div className="grid grid-cols-1 gap-4 lg:grid-cols-3">
        {/* Ô 1: Danh tính — chiếm 2 cột. */}
        <Card className="lg:col-span-2" padding="lg">
          <div className="flex flex-col gap-5 sm:flex-row sm:items-start">
            <span
              aria-hidden="true"
              className="flex size-16 shrink-0 items-center justify-center rounded-full bg-[var(--accent-soft)] text-xl font-semibold text-[var(--accent-text)]"
            >
              {initials(user.full_name)}
            </span>

            <div className="min-w-0 flex-1">
              <h2 className="text-section text-[var(--text-primary)]">
                {user.full_name}
              </h2>
              <p className="text-body-comfortable mt-0.5 text-[var(--text-muted)]">
                {user.email}
              </p>

              <div className="mt-3 flex flex-wrap items-center gap-2">
                <span className="numeric inline-flex h-6 items-center rounded-full bg-[var(--bg-hover)] px-2.5 text-caption text-[var(--text-secondary)]">
                  {user.employee_code || "Chưa có mã"}
                </span>
                <span className="numeric inline-flex h-6 items-center rounded-full bg-[var(--bg-hover)] px-2.5 text-caption text-[var(--text-secondary)]">
                  {user.level_code || `L${user.level}`}
                </span>
                <span className="inline-flex h-6 items-center rounded-full bg-[var(--bg-hover)] px-2.5 text-caption text-[var(--text-secondary)]">
                  {user.department_function || "—"}
                </span>
                <span
                  className={[
                    "inline-flex h-6 items-center rounded-full px-2.5 text-caption",
                    user.status === "ACTIVE"
                      ? "bg-[var(--success-soft)] text-[var(--success)]"
                      : "bg-[var(--warning-soft)] text-[var(--warning)]",
                  ].join(" ")}
                >
                  {STATUS_LABELS[user.status] ?? user.status}
                </span>
              </div>
            </div>
          </div>

          <Inset className="mt-5">
            <dl className="divide-y divide-[var(--border-subtle)]">
              <DetailRow label="Mã định danh" value={user.id} mono />
              <DetailRow label="Email" value={user.email} />
              <DetailRow label="Mã nhân viên" value={user.employee_code} mono />
              <DetailRow
                label="Cấp bậc"
                value={`${user.level_code || `L${user.level}`} (cấp ${user.level})`}
              />
              <DetailRow
                label="Khối chức năng"
                value={user.department_function}
              />
              <DetailRow
                label="Đường dẫn tổ chức"
                value={user.org_path}
                mono
              />
            </dl>
          </Inset>
        </Card>

        {/* Ô 2: Cổng đang hoạt động + phiên. */}
        <Card padding="lg">
          <CardHeader
            title="Phiên đăng nhập"
            description="Cổng và quyền của phiên hiện tại."
          />

          <dl className="mt-4 space-y-3">
            <div>
              <dt className="text-caption text-[var(--text-muted)]">
                Cổng đang hoạt động
              </dt>
              <dd className="text-body-comfortable text-[var(--text-primary)]">
                {PORTAL_LABELS[manifest?.portal ?? "crm"] ??
                  manifest?.portal ??
                  "—"}
              </dd>
            </div>
            <div>
              <dt className="text-caption text-[var(--text-muted)]">
                Mật độ hiển thị
              </dt>
              <dd className="text-body-comfortable text-[var(--text-primary)]">
                {manifest?.density === "compact" ? "Gọn" : "Thoáng"}
              </dd>
            </div>
            <div>
              <dt className="text-caption text-[var(--text-muted)]">
                Số quyền được cấp
              </dt>
              <dd className="numeric text-body-comfortable text-[var(--text-primary)]">
                {permissions.length} / {Object.keys(manifest?.permissions ?? {}).length}
              </dd>
            </div>
          </dl>

          <p className="text-caption mt-4 border-t border-[var(--border-subtle)] pt-3 text-[var(--text-muted)]">
            Quyền được backend tính sẵn theo cây tổ chức và chính sách ghi đè
            của cấp trên. Trang này chỉ hiển thị, không tự quyết quyền.
          </p>
        </Card>

        {/* Ô 3: Danh sách quyền — chiếm 3 cột. */}
        <Card className="lg:col-span-3" padding="lg">
          <CardHeader
            title="Quyền hiệu lực"
            description="Những chức năng bạn được cấp trong phiên này."
          />

          {permissions.length === 0 ? (
            <p className="text-body-comfortable mt-4 text-[var(--text-muted)]">
              Bạn chưa được cấp quyền chức năng nào.
            </p>
          ) : (
            <ul className="mt-4 grid grid-cols-1 gap-2 sm:grid-cols-2 lg:grid-cols-3">
              {permissions.map(([code]) => (
                <li
                  key={code}
                  className="flex items-start gap-2.5 rounded-[var(--radius-control)] border border-[var(--border-subtle)] px-3 py-2.5"
                >
                  <span
                    aria-hidden="true"
                    className="mt-0.5 flex size-4 shrink-0 items-center justify-center rounded-full bg-[var(--success-soft)] text-[var(--success)]"
                  >
                    <Icon name="check" size={11} />
                  </span>
                  <span className="min-w-0">
                    <span className="text-body-compact block text-[var(--text-primary)]">
                      {PERMISSION_LABELS[code] ?? code}
                    </span>
                    <span className="text-caption numeric block text-[var(--text-muted)]">
                      {code}
                    </span>
                  </span>
                </li>
              ))}
            </ul>
          )}
        </Card>

        {/* Ô 4: Cờ tính năng. */}
        <Card className="lg:col-span-3" padding="lg">
          <CardHeader
            title="Cờ tính năng"
            description="Các tính năng đang được bật cho phiên của bạn."
          />

          <ul className="mt-4 flex flex-wrap gap-2">
            {Object.entries(manifest?.feature_flags ?? {}).map(([flag, on]) => (
              <li
                key={flag}
                className={[
                  "numeric inline-flex h-7 items-center gap-1.5 rounded-full px-3 text-caption",
                  on
                    ? "bg-[var(--success-soft)] text-[var(--success)]"
                    : "bg-[var(--bg-hover)] text-[var(--text-muted)]",
                ].join(" ")}
              >
                <Icon name={on ? "check" : "minus"} size={11} />
                {flag}
              </li>
            ))}
          </ul>
        </Card>
      </div>
    </div>
  );
}

/** Hinh dang ngan gon cua thong tin nguoi dung trong trang ho so. */
interface ManifestUserLike {
  id: string;
  full_name: string;
  email: string;
  employee_code: string;
  org_path: string;
  level: number;
  level_code: string;
  department_function: string;
  status: string;
}

/** Mot dong trong bang chi tiet. */
function DetailRow({
  label,
  value,
  mono = false,
}: {
  label: string;
  value: string;
  mono?: boolean;
}) {
  return (
    <div className="flex items-start gap-4 px-4 py-3">
      <dt className="w-44 shrink-0 text-caption text-[var(--text-muted)]">
        {label}
      </dt>
      <dd
        className={[
          "min-w-0 flex-1 break-words text-body-comfortable text-[var(--text-primary)]",
          mono ? "numeric font-mono" : "",
        ].join(" ")}
      >
        {value || "—"}
      </dd>
    </div>
  );
}

/** Chữ cái đầu của tên, tối đa 2 ký tự. */
function initials(fullName: string): string {
  const parts = fullName.trim().split(/\s+/).filter(Boolean);
  const first = parts[0]?.charAt(0) ?? "";
  const last = parts.length > 1 ? (parts[parts.length - 1]?.charAt(0) ?? "") : "";
  return (first + last).toUpperCase() || "?";
}
