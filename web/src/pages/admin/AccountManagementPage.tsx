/**
 * Trang Quan ly Tai khoan — danh sach nhan su chi tiet + chia se link dang ky.
 *
 * Yeu cau nguoi dung: "Thieu trang quan ly tai khoan (phai lam chi tiet),
 * (Phai co phan chia se link dang ky cua tai khoan do)".
 *
 * Bo cuc theo khung thiet ke UI/UX:
 *   - §3.3 (Danh sach): thanh cong cu loc + the loc, bang du lieu co cot.
 *   - §4 (Chi tiet): bo cuc 70/30 — bang danh sach ben trai, panel ho so
 *     ben phai co the ghim.
 *   - §2.3 (Mobile): hop thoai truot tu duoi len (Sheet), khong dung popup
 *     giua man hinh.
 *
 * Backend da lo pham vi theo quyen (`GET /api/v1/users`), nen frontend khong
 * tu loc theo cap bac.
 */
import { useMemo, useState } from "react";
import {
  useAccounts,
  useActivateAccount,
  useApproveStep1,
  useCreateInvite,
  useDeactivateAccount,
  useReactivateAccount,
  useTransferAccount,
  accountStatusLabel,
  accountStatusTone,
  registrationPath,
  type AccountUser,
  type InviteLink,
} from "@/entities/account/api";
import { useOrgNodes, functionLabel } from "@/entities/org/api";
import {
  usePersonnelDetail,
} from "@/entities/personnel/api";
import {
  PersonnelPasswordSheet,
  PersonnelProfileSheet,
} from "@/features/auth/PersonnelSheets";
import { SessionDurationSettings } from "@/features/auth/SessionDurationSettings";
import { Badge } from "@/shared/ui/Badge";
import { Button } from "@/shared/ui/Button";
import { Card } from "@/shared/ui/Card";
import { EmptyState } from "@/shared/ui/EmptyState";
import { Icon } from "@/shared/ui/Icon";
import { Input } from "@/shared/ui/Input";
import { Sheet } from "@/shared/ui/Sheet";
import { SkeletonRegion, SkeletonTable } from "@/shared/ui/Skeleton";

/** Cac trang thai loc san co. */
const STATUS_FILTERS: { key: string; label: string }[] = [
  { key: "", label: "Tất cả" },
  { key: "NEW", label: "Mới" },
  { key: "PENDING_DEPT_APPROVAL", label: "Chờ duyệt 1" },
  { key: "PENDING_HR_APPROVAL", label: "Chờ duyệt 2" },
  { key: "ACTIVE", label: "Đang hoạt động" },
  { key: "INACTIVE", label: "Đã vô hiệu hóa" },
];

/** Cap bac, dung de chon khi duyet ho so. */
const LEVELS = [
  { value: 2, label: "L2 — Giám đốc" },
  { value: 3, label: "L3 — Quản lý Ban" },
  { value: 4, label: "L4 — Trưởng phòng" },
  { value: 5, label: "L5 — Chuyên viên" },
  { value: 6, label: "L6 — Nhân viên" },
];

/** So ngay ban ma link moi se hieu luc. */
const INVITE_TTL_DAYS = [
  { value: 1, label: "1 ngày" },
  { value: 7, label: "7 ngày" },
  { value: 30, label: "30 ngày" },
  { value: 90, label: "90 ngày" },
];

export function AccountManagementPage({
  showSessionSettings = false,
}: {
  /**
   * Bật ô cấu hình thời gian lưu trữ đăng nhập.
   *
   * Ô này ghi vào cấu hình dùng chung cho toàn cây tổ chức, nên chỉ cổng
   * Admin mới được bật: cấp quản lý ở cổng CRM không được tự hạn phiên của
   * người kiểm soát hệ thống.
   */
  showSessionSettings?: boolean;
}) {
  const [status, setStatus] = useState("");
  const [needle, setNeedle] = useState("");
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [inviteOpen, setInviteOpen] = useState(false);
  const [inviteResult, setInviteResult] = useState<InviteLink | null>(null);

  const accountsQuery = useAccounts(status === "" ? undefined : status);
  const nodesQuery = useOrgNodes();

  const accounts = useMemo(
    () => accountsQuery.data ?? [],
    [accountsQuery.data],
  );

  /** Loc theo ten, email hoac ma nhan vien. */
  const visible = useMemo(() => {
    const lower = needle.trim().toLowerCase();
    if (lower === "") {
      return accounts;
    }
    return accounts.filter((a) => {
      if (a.full_name.toLowerCase().includes(lower)) return true;
      if (a.email.toLowerCase().includes(lower)) return true;
      if ((a.employee_code ?? "").toLowerCase().includes(lower)) return true;
      return false;
    });
  }, [accounts, needle]);

  const selected = useMemo(
    () => accounts.find((a) => a.id === selectedId) ?? null,
    [accounts, selectedId],
  );

  if (accountsQuery.isPending) {
    return (
      <SkeletonRegion label="Đang tải danh sách tài khoản">
        <div className="flex flex-col gap-4">
          <div className="skeleton-line block h-8 w-64" />
          <SkeletonTable rows={8} columns={5} />
        </div>
      </SkeletonRegion>
    );
  }

  if (accountsQuery.isError) {
    return (
      <Card>
        <EmptyState
          title="Không tải được danh sách tài khoản"
          description="Bạn có thể chưa có quyền xem danh sách nhân sự. Liên hệ quản trị hệ thống nếu cần."
          icon={<Icon name="alert-circle" size={20} />}
        />
      </Card>
    );
  }

  return (
    <div className="flex flex-col gap-4">
      <header className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="text-page-title text-[var(--text-primary)]">
            Quản lý Tài khoản
          </h1>
          <p className="text-body-comfortable mt-1 text-[var(--text-muted)]">
            Vòng đời tài khoản, duyệt hồ sơ và chia sẻ link đăng ký.
          </p>
        </div>
        <Button
          variant="primary"
          iconLeft={<Icon name="link" size={16} />}
          onClick={() => {
            setInviteResult(null);
            setInviteOpen(true);
          }}
        >
          Tạo link đăng ký
        </Button>
      </header>

      {/* THANH CONG CU */}
      <Card padding="sm">
        <div className="flex flex-wrap items-center gap-3">
          <div className="min-w-[16rem] flex-1">
            <label className="sr-only" htmlFor="account-search">
              Tìm tài khoản
            </label>
            <Input
              id="account-search"
              type="search"
              value={needle}
              onChange={(e) => setNeedle(e.target.value)}
              placeholder="Tên, email hoặc mã nhân viên"
              iconLeft={<Icon name="search" size={16} />}
            />
          </div>

          <label className="flex items-center gap-2">
            <span className="text-body-compact text-[var(--text-muted)]">
              Trạng thái
            </span>
            <select
              value={status}
              onChange={(e) => {
                setStatus(e.target.value);
                setSelectedId(null);
              }}
              className="h-[var(--input-height-md)] rounded-[var(--radius-control)] border border-[var(--border-strong)] bg-[var(--bg-surface)] px-3 text-body-comfortable text-[var(--text-primary)]"
            >
              {STATUS_FILTERS.map((f) => (
                <option key={f.key} value={f.key}>
                  {f.label}
                </option>
              ))}
            </select>
          </label>

          <Badge tone="neutral" className="ml-auto">
            {visible.length} / {accounts.length} tài khoản
          </Badge>
        </div>
      </Card>

      <div className="grid min-h-0 grid-cols-1 gap-4 lg:grid-cols-[minmax(0,1fr)_24rem]">
        {/* DANH SACH */}
        <Card padding="none">
          {visible.length === 0 ? (
            <EmptyState
              title="Chưa có tài khoản nào"
              description={
                accounts.length === 0
                  ? "Chưa có nhân sự nào trong phạm vi quyền của bạn. Tạo link đăng ký để mời người mới."
                  : "Không có tài khoản nào khớp bộ lọc. Thử xoá bộ lọc hoặc đổi từ khoá."
              }
              icon={<Icon name="users" size={20} />}
              actionLabel={
                accounts.length === 0 ? "Tạo link đăng ký" : "Xoá bộ lọc"
              }
              onAction={() => {
                if (accounts.length === 0) {
                  setInviteResult(null);
                  setInviteOpen(true);
                  return;
                }
                setStatus("");
                setNeedle("");
              }}
            />
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full border-collapse text-left">
                <thead>
                  <tr className="bg-[var(--bg-inset)]">
                    <th className="text-table-head px-3 py-2 text-[var(--text-muted)]">
                      Họ tên
                    </th>
                    <th className="text-table-head px-3 py-2 text-[var(--text-muted)]">
                      Mã NV
                    </th>
                    <th className="text-table-head px-3 py-2 text-[var(--text-muted)]">
                      Cấp
                    </th>
                    <th className="text-table-head px-3 py-2 text-[var(--text-muted)]">
                      Khối
                    </th>
                    <th className="text-table-head px-3 py-2 text-[var(--text-muted)]">
                      Trạng thái
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {visible.map((account) => (
                    <tr
                      key={account.id}
                      onClick={() => setSelectedId(account.id)}
                      className="cursor-pointer border-t border-[var(--border-subtle)] hover:bg-[var(--bg-inset)]"
                      style={{
                        height: "var(--table-row-height)",
                        backgroundColor:
                          account.id === selectedId
                            ? "var(--bg-inset)"
                            : undefined,
                      }}
                    >
                      <td className="px-3 py-2">
                        <span className="text-body-comfortable text-[var(--text-primary)]">
                          {account.full_name}
                        </span>
                        <span className="block text-body-compact text-[var(--text-muted)]">
                          {account.email}
                        </span>
                      </td>
                      <td className="numeric px-3 py-2 text-body-compact text-[var(--text-secondary)]">
                        {account.employee_code ?? "—"}
                      </td>
                      <td className="numeric px-3 py-2 text-body-compact">
                        {account.level_code}
                      </td>
                      <td className="px-3 py-2 text-body-compact text-[var(--text-secondary)]">
                        {functionLabel(account.department_function)}
                      </td>
                      <td className="px-3 py-2">
                        <Badge tone={accountStatusTone(account.status)} compact>
                          {accountStatusLabel(account.status)}
                        </Badge>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </Card>

        {/* PANEL HO SO */}
        {selected !== null ? (
          <aside aria-label="Hồ sơ tài khoản" className="lg:sticky lg:top-4">
            <AccountInspector
              account={selected}
              nodes={nodesQuery.data ?? []}
              onClose={() => setSelectedId(null)}
              onInvite={() => {
                setInviteResult(null);
                setInviteOpen(true);
              }}
            />
          </aside>
        ) : null}
      </div>

      {/* HOP THOAI TAO / CHIA SE LINK DANG KY */}
      <InviteLinkSheet
        open={inviteOpen}
        nodes={nodesQuery.data ?? []}
        result={inviteResult}
        onResult={setInviteResult}
        onClose={() => setInviteOpen(false)}
      />

      {/*
        CẤU HÌNH THỜI GIAN LƯU TRỮ ĐĂNG NHẬP.

        Yêu cầu người dùng: "sửa ở admin có phần cài cho tất cả các tài khoản
        nhân viên (bao gồm giám đốc...) lưu trạng thái đăng nhập trong bao nhiêu
        ngày (Tối đa 360 ngày)".

        Cấp quản lý trong cây (CEO/HR) chỉ đổi được hạn của tài khoản nhân sự.
        Hạn của tài khoản quản trị hệ thống do System Admin đổi riêng trong
        Bảng điều khiển Quản trị Hệ thống — nếu cấp quản lý tự hạn phiên quản
        trị, họ có thể khoá quyền của người kiểm soát hệ thống.
      */}
      {showSessionSettings ? <SessionDurationSettings /> : null}
    </div>
  );
}

/**
 * Panel ho so cua mot tai khoan: thong tin + hanh dong vong doi.
 *
 * Moi hanh dong deu can xac nhan, nen bo dem xac nhan 2 buoc: bam nut, roi
 * mo hop thoai xac nhan (Khu vuc Nguy Hiem theo §5 cua khung thiet ke).
 */
function AccountInspector({
  account,
  nodes,
  onClose,
  onInvite,
}: {
  account: AccountUser;
  nodes: {
    id: number;
    node_name: string;
    org_path: string;
    department_function: string;
  }[];
  onClose: () => void;
  onInvite: () => void;
}) {
  const approve = useApproveStep1();
  const activate = useActivateAccount();
  const deactivate = useDeactivateAccount();
  const reactivate = useReactivateAccount();
  const transfer = useTransferAccount();

  const [confirm, setConfirm] = useState<null | "deactivate" | "activate">(
    null,
  );
  const [level, setLevel] = useState(account.level);
  const [transferNode, setTransferNode] = useState<number | null>(null);

  // Hồ sơ đầy đủ (cờ "đã đặt mật khẩu", thời điểm kích hoạt) và các hộp
  // thoại sửa thông tin / đặt lại mật khẩu.
  const detail = usePersonnelDetail(account.id);
  const [suaHoSo, setSuaHoSo] = useState(false);
  const [datLaiMatKhau, setDatLaiMatKhau] = useState(false);

  /** Thao tac dang chay — khoa nut trong lúc cho API tra ve. */
  const busy =
    approve.isPending ||
    activate.isPending ||
    deactivate.isPending ||
    reactivate.isPending ||
    transfer.isPending;

  const error = approve.error ?? activate.error ?? deactivate.error ?? reactivate.error ?? transfer.error;

  return (
    <Card>
      <div className="flex items-start justify-between gap-2">
        <div className="min-w-0">
          <h2 className="text-section text-[var(--text-primary)]">
            {account.full_name}
          </h2>
          <p className="text-body-compact text-[var(--text-muted)]">
            {account.email}
          </p>
        </div>
        <Button size="sm" variant="ghost" onClick={onClose} aria-label="Đóng panel">
          <Icon name="x" size={16} />
        </Button>
      </div>

      <div className="mt-3">
        <Badge tone={accountStatusTone(account.status)}>
          {accountStatusLabel(account.status)}
        </Badge>
      </div>

      <dl className="mt-4 flex flex-col text-body-comfortable">
        <Row label="Mã nhân viên">
          <span className="numeric">{account.employee_code ?? "Chưa cấp"}</span>
        </Row>
        <Row label="Cấp bậc">
          <span className="numeric">{account.level_code}</span>
        </Row>
        <Row label="Khối chức năng">
          {functionLabel(account.department_function)}
        </Row>
        <Row label="Vị trí">
          <span className="numeric">{account.org_path}</span>
        </Row>
        {/*
          Cờ "đã đặt mật khẩu" và "đã liên kết Google" cho biết tài khoản
          đăng nhập được bằng những cách nào. Backend là nơi quyết định, nên
          đọc từ hồ sơ chi tiết chứ không suy luận từ trạng thái.
        */}
        <Row label="Đăng nhập bằng mật khẩu">
          {detail.data === undefined ? (
            <span className="text-[var(--text-muted)]">Đang tải…</span>
          ) : detail.data.has_password ? (
            <span className="text-[var(--success)]">Đã đặt mật khẩu</span>
          ) : (
            <span className="text-[var(--warning)]">Chưa đặt mật khẩu</span>
          )}
        </Row>
        <Row label="Liên kết Google">
          {detail.data === undefined ? (
            <span className="text-[var(--text-muted)]">Đang tải…</span>
          ) : detail.data.google_bound ? (
            <span className="text-[var(--success)]">Đã liên kết</span>
          ) : (
            <span className="text-[var(--text-muted)]">Chưa liên kết</span>
          )}
        </Row>
        {detail.data?.activated_at !== undefined ? (
          <Row label="Kích hoạt lúc">
            <span className="numeric">
              {new Date(detail.data.activated_at).toLocaleString("vi-VN")}
            </span>
          </Row>
        ) : null}
      </dl>

      {error !== null && error !== undefined ? (
        <p className="text-body-compact mt-3 text-[var(--status-danger)]">
          {error.message}
        </p>
      ) : null}

      {/*
        QUẢN LÝ HỒ SƠ NHÂN SỰ.

        Yêu cầu người dùng: "Admin có thể xem mọi thông tin về mọi nhân sự và
        có thể đổi thông tin, mật khẩu của mọi tài khoản nhân sự".
      */}
      <div className="mt-4 flex flex-col gap-2">
        <Button
          variant="outline"
          block
          iconLeft={<Icon name="user-round" size={16} />}
          onClick={() => setSuaHoSo(true)}
        >
          Sửa thông tin hồ sơ
        </Button>
        <Button
          variant="outline"
          block
          iconLeft={<Icon name="key" size={16} />}
          onClick={() => setDatLaiMatKhau(true)}
        >
          {detail.data?.has_password === true
            ? "Đặt lại mật khẩu"
            : "Đặt mật khẩu"}
        </Button>
      </div>

      {/* HANH DONG THEO TRANG THAI */}
      <div className="mt-6 flex flex-col gap-2">
        {account.status === "PENDING_DEPT_APPROVAL" ? (
          <>
            <label className="flex flex-col gap-1.5">
              <span className="text-body-compact text-[var(--text-muted)]">
                Cấp bậc gán cho hồ sơ
              </span>
              <select
                value={level}
                onChange={(e) => setLevel(Number(e.target.value))}
                className="h-[var(--input-height-md)] rounded-[var(--radius-control)] border border-[var(--border-strong)] bg-[var(--bg-surface)] px-3 text-body-comfortable text-[var(--text-primary)]"
              >
                {LEVELS.map((l) => (
                  <option key={l.value} value={l.value}>
                    {l.label}
                  </option>
                ))}
              </select>
            </label>
            <Button
              variant="primary"
              block
              loading={approve.isPending}
              onClick={() =>
                approve.mutate({ id: account.id, level, activate_directly: false })
              }
            >
              Duyệt bước 1
            </Button>
          </>
        ) : null}

        {account.status === "PENDING_HR_APPROVAL" ? (
          <Button
            variant="primary"
            block
            loading={activate.isPending}
            onClick={() => setConfirm("activate")}
          >
            Kích hoạt & cấp mã NV
          </Button>
        ) : null}

        {account.status === "ACTIVE" ? (
          <>
            <Button
              variant="outline"
              block
              iconLeft={<Icon name="user-plus" size={16} />}
              onClick={onInvite}
            >
              Chia sẻ link đăng ký
            </Button>
            <Button
              variant="danger"
              block
              loading={deactivate.isPending}
              onClick={() => setConfirm("deactivate")}
            >
              Vô hiệu hóa tài khoản
            </Button>
          </>
        ) : null}

        {account.status === "INACTIVE" ? (
          <>
            <label className="flex flex-col gap-1.5">
              <span className="text-body-compact text-[var(--text-muted)]">
                Cấp bậc khi tái tuyển dụng
              </span>
              <select
                value={level}
                onChange={(e) => setLevel(Number(e.target.value))}
                className="h-[var(--input-height-md)] rounded-[var(--radius-control)] border border-[var(--border-strong)] bg-[var(--bg-surface)] px-3 text-body-comfortable text-[var(--text-primary)]"
              >
                {LEVELS.map((l) => (
                  <option key={l.value} value={l.value}>
                    {l.label}
                  </option>
                ))}
              </select>
            </label>
            <Button
              variant="primary"
              block
              loading={reactivate.isPending}
              onClick={() =>
                reactivate.mutate({
                  id: account.id,
                  level,
                  department_function: account.department_function,
                  node_id: account.org_node_id,
                })
              }
            >
              Tái tuyển dụng
            </Button>
          </>
        ) : null}

        {/* CHUYEN DON VI */}
        <details className="mt-2">
          <summary className="cursor-pointer text-body-compact text-[var(--text-muted)]">
            Chuyển sang đơn vị khác
          </summary>
          <div className="mt-2 flex flex-col gap-2">
            <label className="flex flex-col gap-1.5">
              <span className="text-body-compact text-[var(--text-muted)]">
                Đơn vị nhận
              </span>
              <select
                value={transferNode ?? ""}
                onChange={(e) => setTransferNode(Number(e.target.value))}
                className="h-[var(--input-height-md)] rounded-[var(--radius-control)] border border-[var(--border-strong)] bg-[var(--bg-surface)] px-3 text-body-comfortable text-[var(--text-primary)]"
              >
                <option value="">Chọn đơn vị…</option>
                {nodes.map((n) => (
                  <option key={n.id} value={n.id}>
                    {n.node_name} ({n.org_path})
                  </option>
                ))}
              </select>
            </label>
            <Button
              variant="outline"
              block
              loading={busy}
              disabled={transferNode === null}
              onClick={() => {
                if (transferNode === null) return;
                const target = nodes.find((n) => n.id === transferNode);
                transfer.mutate({
                  id: account.id,
                  node_id: transferNode,
                  department_function:
                    target?.department_function ?? account.department_function,
                  level,
                });
              }}
            >
              Chuyển đơn vị
            </Button>
          </div>
        </details>
      </div>

      {/* XAC NHAN 2 BUOC */}
      <Sheet
        open={confirm !== null}
        onClose={() => setConfirm(null)}
        title={
          confirm === "deactivate" ? "Vô hiệu hóa tài khoản?" : "Kích hoạt tài khoản?"
        }
        description={
          confirm === "deactivate"
            ? "Mọi phiên đang mở của tài khoản này sẽ bị thu hồi ngay lập tức."
            : "Hồ sơ sẽ nhận mã nhân viên và có thể đăng nhập bằng Google."
        }
        footer={
          <>
            <Button variant="ghost" onClick={() => setConfirm(null)}>
              Huỷ
            </Button>
            <Button
              variant={confirm === "deactivate" ? "danger" : "primary"}
              loading={busy}
              onClick={() => {
                if (confirm === "deactivate") {
                  deactivate.mutate({ id: account.id });
                } else {
                  activate.mutate({ id: account.id });
                }
                setConfirm(null);
              }}
            >
              {confirm === "deactivate" ? "Vô hiệu hóa" : "Kích hoạt"}
            </Button>
          </>
        }
      >
        <p className="text-body-comfortable text-[var(--text-secondary)]">
          {confirm === "deactivate"
            ? `Tài khoản ${account.full_name} sẽ chuyển sang trạng thái "Đã vô hiệu hóa". Bạn vẫn có thể tái tuyển dụng sau, giữ nguyên mã nhân viên.`
            : `Tài khoản ${account.full_name} sẽ chuyển sang trạng thái "Đang hoạt động" và được cấp mã nhân viên.`}
        </p>
      </Sheet>

      {/* SỬA HỒ SƠ VÀ ĐẶT LẠI MẬT KHẨU */}
      <PersonnelProfileSheet
        open={suaHoSo}
        userId={account.id}
        nodes={nodes}
        onClose={() => setSuaHoSo(false)}
      />
      <PersonnelPasswordSheet
        open={datLaiMatKhau}
        userId={account.id}
        fullName={account.full_name}
        hasPassword={detail.data?.has_password === true}
        onClose={() => setDatLaiMatKhau(false)}
      />
    </Card>
  );
}

/**
 * Hop thoai tao link dang ky va chia se.
 *
 * Token duoc tra ve MOT LAN, nen phai hien thi ngay cho nguoi quan ly copy
 * va gui cho nguoi duoc moi. Khong luu token vao log hay localStorage.
 */
function InviteLinkSheet({
  open,
  nodes,
  result,
  onResult,
  onClose,
}: {
  open: boolean;
  nodes: {
    id: number;
    node_name: string;
    org_path: string;
    department_function: string;
  }[];
  result: InviteLink | null;
  onResult: (link: InviteLink | null) => void;
  onClose: () => void;
}) {
  const createInvite = useCreateInvite();
  const [nodeId, setNodeId] = useState<number | null>(null);
  const [level, setLevel] = useState(6);
  const [ttlDays, setTtlDays] = useState(30);
  const [copied, setCopied] = useState(false);

  /** Đơn vị nhận mặc định: nút đầu tiên trong danh sách. */
  const target = nodes.find((n) => n.id === nodeId) ?? null;

  const fullUrl = useMemo(() => {
    if (result === null) {
      return "";
    }
    const base = `${window.location.origin}`;
    return `${base}${registrationPath(result.token)}`;
  }, [result]);

  /** Sao chep link dang ky vao clipboard. */
  const copy = async (): Promise<void> => {
    try {
      await navigator.clipboard.writeText(fullUrl);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 2500);
    } catch {
      // Clipboard bi chan: nguoi dung van copy thu cong o o input ben duoi.
      setCopied(false);
    }
  };

  return (
    <Sheet
      open={open}
      onClose={onClose}
      title={result === null ? "Tạo link đăng ký" : "Link đăng ký đã sẵn sàng"}
      description={
        result === null
          ? "Chọn đơn vị nhận và cấp bậc. Người được mời đăng ký sẽ vào hồ sơ chờ duyệt của đơn vị này."
          : "Gửi link này cho người bạn muốn mời. Token chỉ hiện một lần."
      }
      footer={
        result === null ? (
          <>
            <Button variant="ghost" onClick={onClose}>
              Huỷ
            </Button>
            <Button
              variant="primary"
              loading={createInvite.isPending}
              disabled={target === null}
              onClick={() => {
                if (target === null) return;
                createInvite.mutate(
                  {
                    node_id: target.id,
                    department_function: target.department_function,
                    level,
                    ttl_hours: ttlDays * 24,
                  },
                  {
                    onSuccess: (link) => onResult(link),
                  },
                );
              }}
            >
              Tạo link
            </Button>
          </>
        ) : (
          <>
            <Button
              variant="ghost"
              onClick={() => {
                onResult(null);
                setCopied(false);
              }}
            >
              Tạo link khác
            </Button>
            <Button
              variant="primary"
              iconLeft={<Icon name="copy" size={16} />}
              onClick={() => void copy()}
            >
              {copied ? "Đã sao chép" : "Sao chép link"}
            </Button>
          </>
        )
      }
    >
      {result === null ? (
        <div className="flex flex-col gap-4 py-2">
          <label className="flex flex-col gap-1.5">
            <span className="text-body-compact text-[var(--text-muted)]">
              Đơn vị nhận
            </span>
            <select
              value={nodeId ?? ""}
              onChange={(e) => setNodeId(Number(e.target.value))}
              className="h-[var(--input-height-md)] rounded-[var(--radius-control)] border border-[var(--border-strong)] bg-[var(--bg-surface)] px-3 text-body-comfortable text-[var(--text-primary)]"
            >
              <option value="">Chọn đơn vị…</option>
              {nodes.map((n) => (
                <option key={n.id} value={n.id}>
                  {n.node_name} ({n.org_path})
                </option>
              ))}
            </select>
          </label>

          <label className="flex flex-col gap-1.5">
            <span className="text-body-compact text-[var(--text-muted)]">
              Cấp bậc của người được mời
            </span>
            <select
              value={level}
              onChange={(e) => setLevel(Number(e.target.value))}
              className="h-[var(--input-height-md)] rounded-[var(--radius-control)] border border-[var(--border-strong)] bg-[var(--bg-surface)] px-3 text-body-comfortable text-[var(--text-primary)]"
            >
              {LEVELS.map((l) => (
                <option key={l.value} value={l.value}>
                  {l.label}
                </option>
              ))}
            </select>
          </label>

          <label className="flex flex-col gap-1.5">
            <span className="text-body-compact text-[var(--text-muted)]">
              Thời hạn hiệu lực
            </span>
            <select
              value={ttlDays}
              onChange={(e) => setTtlDays(Number(e.target.value))}
              className="h-[var(--input-height-md)] rounded-[var(--radius-control)] border border-[var(--border-strong)] bg-[var(--bg-surface)] px-3 text-body-comfortable text-[var(--text-primary)]"
            >
              {INVITE_TTL_DAYS.map((t) => (
                <option key={t.value} value={t.value}>
                  {t.label}
                </option>
              ))}
            </select>
          </label>

          {createInvite.isError ? (
            <p className="text-body-compact text-[var(--status-danger)]">
              {createInvite.error.message}
            </p>
          ) : null}
        </div>
      ) : (
        <div className="flex flex-col gap-3 py-2">
          <div className="rounded-[var(--radius-control)] border border-[var(--border-subtle)] bg-[var(--bg-inset)] p-3">
            <p className="numeric break-all text-body-compact text-[var(--text-primary)]">
              {fullUrl}
            </p>
          </div>
          <dl className="flex flex-col text-body-comfortable">
            <Row label="Đơn vị nhận">
              {nodes.find((n) => n.id === result.node_id)?.node_name ?? "—"}
            </Row>
            <Row label="Cấp bậc">
              <span className="numeric">L{result.level}</span>
            </Row>
            <Row label="Khối chức năng">
              {functionLabel(result.department_function)}
            </Row>
            <Row label="Hết hạn">
              <span className="numeric">
                {new Date(result.expires_at).toLocaleString("vi-VN")}
              </span>
            </Row>
          </dl>
          <p className="text-body-compact text-[var(--text-muted)]">
            Token chỉ hiển thị một lần. Hãy sao chép ngay trước khi đóng hộp
            thoại này.
          </p>
        </div>
      )}
    </Sheet>
  );
}

/** Mot dong nhan ho dong ban. */
function Row({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="flex items-baseline justify-between gap-3 border-b border-[var(--border-subtle)] py-2.5 last:border-0">
      <dt className="text-[var(--text-muted)]">{label}</dt>
      <dd className="text-right text-[var(--text-primary)]">{children}</dd>
    </div>
  );
}
