import { useCallback, useEffect, useState } from "react";
import {
  usePersonnelDetail,
  useResetPersonnelPassword,
  useUpdatePersonnelProfile,
} from "@/entities/personnel/api";
import { functionLabel } from "@/entities/org/api";
import { Button } from "@/shared/ui/Button";
import { Icon } from "@/shared/ui/Icon";
import { Input } from "@/shared/ui/Input";
import { Sheet } from "@/shared/ui/Sheet";

/**
 * Cấp bậc trong hệ thống (1..6).
 *
 * Danh sách này khớp với `LEVELS` trong trang Quản lý Tài khoản: cùng một
 * nguồn quy ước về cấp bậc để không hai màn hình hiển thị khác nhau.
 */
const LEVELS = [
  { value: 1, label: "L1 — Tổng Giám đốc" },
  { value: 2, label: "L2 — Giám đốc" },
  { value: 3, label: "L3 — Quản lý Ban" },
  { value: 4, label: "L4 — Trưởng phòng" },
  { value: 5, label: "L5 — Chuyên viên" },
  { value: 6, label: "L6 — Nhân viên" },
];

/** Nút định dạng mã cấp bậc, ví dụ `L3`. */
function levelCode(level: number): string {
  return `L${level}`;
}

/**
 * Hộp thoại sửa thông tin hồ sơ nhân sự.
 *
 * Yêu cầu người dùng: "Admin có thể ... đổi thông tin ... của mọi tài khoản
 * nhân sự".
 *
 * Quy tắc đã ép ở tầng service (backend là nơi quyết định quyền):
 *   - Cấp bậc mới phải THẤP HƠN cấp của người quản lý.
 *   - Không thể đổi nút tổ chức sang nút ở cây khác.
 *   - Không thể đổi cấp bậc của chính mình.
 *
 * Vì vậy giao diện hiển thị lỗi của backend nguyên văn, không tự chặn.
 */
export function PersonnelProfileSheet({
  open,
  userId,
  nodes,
  onClose,
}: {
  open: boolean;
  userId: string | null;
  nodes: {
    id: number;
    node_name: string;
    org_path: string;
    department_function: string;
  }[];
  onClose: () => void;
}) {
  const detail = usePersonnelDetail(open ? userId : null);
  const update = useUpdatePersonnelProfile();

  const [fullName, setFullName] = useState("");
  const [level, setLevel] = useState(0);
  const [department, setDepartment] = useState("");
  const [nodeId, setNodeId] = useState(0);

  // Nạp dữ liệu hiện tại vào form khi hồ sơ tải xong.
  useEffect(() => {
    if (detail.data === undefined) {
      return;
    }
    setFullName(detail.data.full_name);
    setLevel(detail.data.level);
    setDepartment(detail.data.department_function);
    setNodeId(detail.data.org_node_id);
  }, [detail.data]);

  const submit = useCallback(() => {
    if (userId === null) {
      return;
    }
    update.mutate(
      {
        id: userId,
        full_name: fullName.trim(),
        level,
        level_code: level > 0 ? levelCode(level) : "",
        department_function: department,
        org_node_id: nodeId,
      },
      { onSuccess: () => onClose() },
    );
  }, [department, fullName, level, nodeId, onClose, update, userId]);

  return (
    <Sheet
      open={open}
      onClose={onClose}
      title="Sửa thông tin hồ sơ"
      description="Các trường bỏ trống sẽ được giữ nguyên."
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            Huỷ
          </Button>
          <Button
            variant="primary"
            loading={update.isPending}
            disabled={detail.data === undefined}
            onClick={submit}
          >
            Lưu thay đổi
          </Button>
        </>
      }
    >
      {detail.isPending ? (
        <p className="text-body-comfortable py-4 text-[var(--text-muted)]">
          Đang tải hồ sơ…
        </p>
      ) : detail.data === undefined ? (
        <p className="text-body-comfortable py-4 text-[var(--danger)]">
          Không tải được hồ sơ của tài khoản này.
        </p>
      ) : (
        <div className="flex flex-col gap-4 py-2">
          <Input
            id="personnel-full-name"
            type="text"
            label="Họ và tên"
            value={fullName}
            onChange={(e) => setFullName(e.target.value)}
            iconLeft={<Icon name="user-round" size={15} />}
          />

          <label className="flex flex-col gap-1.5">
            <span className="text-body-compact font-medium text-[var(--text-secondary)]">
              Cấp bậc
            </span>
            <select
              value={level === 0 ? "" : String(level)}
              onChange={(e) => setLevel(Number(e.target.value))}
              className="h-[var(--input-height-md)] rounded-[var(--radius-control)] border border-[var(--border-strong)] bg-[var(--bg-surface)] px-3 text-body-comfortable text-[var(--text-primary)]"
            >
              <option value="">Giữ nguyên</option>
              {LEVELS.map((l) => (
                <option key={l.value} value={l.value}>
                  {l.label}
                </option>
              ))}
            </select>
            <span className="text-body-compact text-[var(--text-muted)]">
              Cấp bậc mới phải thấp hơn cấp của bạn. Không thể đổi cấp bậc của
              chính bạn.
            </span>
          </label>

          <label className="flex flex-col gap-1.5">
            <span className="text-body-compact font-medium text-[var(--text-secondary)]">
              Khối chức năng
            </span>
            <input
              type="text"
              value={department}
              onChange={(e) => setDepartment(e.target.value)}
              placeholder="Ví dụ: SALES, HR, OPERATIONS"
              className="h-[var(--input-height-md)] rounded-[var(--radius-control)] border border-[var(--border-strong)] bg-[var(--bg-surface)] px-3 text-body-comfortable text-[var(--text-primary)]"
            />
            <span className="text-body-compact text-[var(--text-muted)]">
              Hiện tại: {functionLabel(detail.data.department_function)}
            </span>
          </label>

          <label className="flex flex-col gap-1.5">
            <span className="text-body-compact font-medium text-[var(--text-secondary)]">
              Đơn vị tổ chức
            </span>
            <select
              value={nodeId === 0 ? "" : String(nodeId)}
              onChange={(e) => setNodeId(Number(e.target.value))}
              className="h-[var(--input-height-md)] rounded-[var(--radius-control)] border border-[var(--border-strong)] bg-[var(--bg-surface)] px-3 text-body-comfortable text-[var(--text-primary)]"
            >
              <option value="">Giữ nguyên</option>
              {nodes.map((n) => (
                <option key={n.id} value={n.id}>
                  {n.node_name} ({n.org_path})
                </option>
              ))}
            </select>
          </label>

          {update.isError ? (
            <p className="text-body-compact text-[var(--danger)]" role="alert">
              {update.error.message}
            </p>
          ) : null}
        </div>
      )}
    </Sheet>
  );
}

/**
 * Hộp thoại đặt lại mật khẩu cho tài khoản nhân sự.
 *
 * Yêu cầu người dùng: "Admin có thể ... đổi thông tin, mật khẩu của mọi tài
 * khoản nhân sự".
 *
 * Hệ quả: mọi phiên đang mở của tài khoản đó bị thu hồi ngay lập tức (backend
 * tăng số thứ tự phiên), kể cả phiên đăng nhập bằng Google.
 */
export function PersonnelPasswordSheet({
  open,
  userId,
  fullName,
  hasPassword,
  onClose,
}: {
  open: boolean;
  userId: string | null;
  fullName: string;
  hasPassword: boolean;
  onClose: () => void;
}) {
  const reset = useResetPersonnelPassword();
  const [password, setPassword] = useState("");
  const [confirm, setConfirm] = useState("");
  const [loi, setLoi] = useState<string | null>(null);

  // Reset form mỗi lần mở hộp thoại.
  useEffect(() => {
    if (open) {
      setPassword("");
      setConfirm("");
      setLoi(null);
    }
  }, [open]);

  const submit = useCallback(() => {
    if (userId === null) {
      return;
    }
    if (password.length < 12) {
      setLoi("Mật khẩu phải có ít nhất 12 ký tự.");
      return;
    }
    if (password !== confirm) {
      setLoi("Hai mật khẩu không khớp.");
      return;
    }
    setLoi(null);
    reset.mutate(
      { id: userId, new_password: password },
      { onSuccess: () => onClose() },
    );
  }, [confirm, onClose, password, reset, userId]);

  return (
    <Sheet
      open={open}
      onClose={onClose}
      title={hasPassword ? "Đặt lại mật khẩu" : "Đặt mật khẩu"}
      description={`Đặt mật khẩu cho tài khoản ${fullName}. Mọi phiên đang mở của tài khoản này sẽ bị thu hồi ngay lập tức.`}
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            Huỷ
          </Button>
          <Button
            variant="primary"
            loading={reset.isPending}
            disabled={password.length < 12 || confirm.length < 12}
            onClick={submit}
          >
            {reset.isPending ? "Đang đặt…" : "Xác nhận"}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-4 py-2">
        <Input
          id="personnel-new-password"
          type="password"
          label="Mật khẩu mới"
          required
          autoComplete="new-password"
          value={password}
          onChange={(e) => setPassword(e.target.value)}
          hint="Tối thiểu 12 ký tự. Mật khẩu được băm bằng argon2id."
          iconLeft={<Icon name="lock" size={15} />}
        />

        <Input
          id="personnel-confirm-password"
          type="password"
          label="Nhập lại mật khẩu"
          required
          autoComplete="new-password"
          value={confirm}
          onChange={(e) => setConfirm(e.target.value)}
          iconLeft={<Icon name="lock" size={15} />}
        />

        <p className="text-body-compact text-[var(--text-muted)]">
          Nhân viên sẽ không còn dùng được phiên đang mở và phải đăng nhập lại
          bằng mật khẩu mới (hoặc bằng Google nếu họ đã liên kết Google).
        </p>

        {loi !== null ? (
          <p className="text-body-compact text-[var(--danger)]" role="alert">
            {loi}
          </p>
        ) : null}
        {reset.isError ? (
          <p className="text-body-compact text-[var(--danger)]" role="alert">
            {reset.error.message}
          </p>
        ) : null}
      </div>
    </Sheet>
  );
}
