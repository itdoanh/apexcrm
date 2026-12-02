import { useCallback, useEffect, useState } from "react";
import {
  adminCreateTree,
  adminListTrees,
  type TreeOverview,
} from "@/features/auth/admin-api";
import { Badge } from "@/shared/ui/Badge";
import { Button } from "@/shared/ui/Button";
import { EmptyState } from "@/shared/ui/EmptyState";
import { Icon } from "@/shared/ui/Icon";
import { Input } from "@/shared/ui/Input";
import { SkeletonRegion } from "@/shared/ui/Skeleton";
import { SystemAdminTreePanel } from "@/pages/admin/system/SystemAdminTreePanel";

/**
 * Bảng quản lý công ty của System Admin.
 *
 * Mỗi công ty là một cây tổ chức do một Tổng Giám Đốc làm nút gốc. Đây là
 * màn hình "quản lý mọi thứ" của System Admin (`yeucau.md` §2.1: "Tạo nhiều
 * tài khoản Tổng Giám đốc (CEO) tương ứng với các chi nhánh độc lập, khối
 * kinh doanh tự chủ hoặc công ty thành viên").
 *
 * Phân tách với Tổng Giám Đốc:
 *
 *   - Tổng Giám Đốc quản lý DUY NHẤT công ty của mình, trong cổng quản trị
 *     nghiệp vụ (`/admin/*`).
 *   - System Admin quản lý DANH SÁCH công ty, tạo công ty mới và gán tài
 *     khoản Tổng Giám Đốc, trong cổng này.
 */
export function SystemAdminCompaniesPanel() {
  const [trees, setTrees] = useState<TreeOverview[] | null>(null);
  const [loi, setLoi] = useState<string | null>(null);
  const [thongBao, setThongBao] = useState<string | null>(null);
  const [dangTai, setDangTai] = useState(true);
  // Cây đang được mở bảng quản trị chi tiết.
  const [treeIdMo, setTreeIdMo] = useState<number | null>(null);

  const napDanhSach = useCallback(async (): Promise<void> => {
    setDangTai(true);
    try {
      const list = await adminListTrees();
      setTrees(list);
      setLoi(null);
    } catch (err) {
      setLoi(
        err instanceof Error
          ? err.message
          : "Không tải được danh sách công ty.",
      );
      setTrees([]);
    } finally {
      setDangTai(false);
    }
  }, []);

  useEffect(() => {
    void napDanhSach();
  }, [napDanhSach]);

  if (dangTai && trees === null) {
    return (
      <SkeletonRegion label="Đang tải danh sách công ty">
        <div className="flex flex-col gap-3">
          <span className="skeleton-line block h-6 w-56" />
          <span className="skeleton block h-32 w-full" />
        </div>
      </SkeletonRegion>
    );
  }

  return (
    <div className="flex flex-col gap-5">
      <CreateTreeForm
        onCreated={async (tenCongTy) => {
          await napDanhSach();
          setLoi(null);
          setThongBao(`Đã tạo công ty "${tenCongTy}" kèm tài khoản Tổng Giám Đốc.`);
        }}
      />

      {loi !== null ? (
        <p role="alert" className="text-body-compact text-[var(--danger)]">
          {loi}
        </p>
      ) : null}
      {thongBao !== null ? (
        <p role="status" className="text-body-compact text-[var(--success)]">
          {thongBao}
        </p>
      ) : null}

      {trees !== null && trees.length === 0 ? (
        <EmptyState
          title="Chưa có công ty nào"
          description="Tạo công ty đầu tiên ở biểu mẫu phía trên. Hệ thống sẽ tạo cây tổ chức, nút gốc và tài khoản Tổng Giám Đốc tương ứng."
          icon={<Icon name="building-2" size={22} />}
        />
      ) : null}

      {trees !== null && trees.length > 0 ? (
        <ul className="flex flex-col gap-3">
          {trees.map((tree) => (
            <li
              key={tree.id}
              className="rounded-[var(--radius-card)] border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-4"
            >
              <div className="flex flex-wrap items-start justify-between gap-3">
                <div className="min-w-0">
                  <div className="flex flex-wrap items-center gap-2">
                    <h3 className="text-body-comfortable font-medium text-[var(--text-primary)]">
                      {tree.name}
                    </h3>
                    <span className="numeric text-caption text-[var(--text-muted)]">
                      {tree.code}
                    </span>
                    {tree.is_bootstrap_mode ? (
                      <Badge tone="warning" compact>
                        Chế độ khởi tạo
                      </Badge>
                    ) : null}
                  </div>
                  <p className="text-caption mt-1 text-[var(--text-muted)]">
                    {tree.headcount} nhân sự đang hoạt động · {tree.node_count} nút
                    tổ chức
                  </p>
                </div>
                <Badge
                  tone={tree.root_user.status === "ACTIVE" ? "success" : "warning"}
                  compact
                >
                  {tree.root_user.status === "ACTIVE"
                    ? "Đang vận hành"
                    : "Chưa kích hoạt"}
                </Badge>
              </div>

              <div className="mt-3 flex flex-wrap items-center justify-between gap-3 border-t border-[var(--border-subtle)] pt-3">
                <div className="min-w-0">
                  <p className="text-caption text-[var(--text-muted)]">
                    Tổng Giám Đốc
                  </p>
                  {tree.root_user.id === "" ? (
                    <p className="text-body-compact mt-1 text-[var(--danger)]">
                      Công ty chưa có tài khoản Tổng Giám Đốc.
                    </p>
                  ) : (
                    <div className="mt-1 flex flex-wrap items-center gap-x-3 gap-y-1">
                      <span className="text-body-compact text-[var(--text-primary)]">
                        {tree.root_user.full_name}
                      </span>
                      <span className="text-caption text-[var(--text-muted)]">
                        {tree.root_user.email}
                      </span>
                      {tree.root_user.employee_code !== "" ? (
                        <span className="numeric text-caption text-[var(--text-muted)]">
                          {tree.root_user.employee_code}
                        </span>
                      ) : null}
                      <span className="numeric text-caption text-[var(--text-muted)]">
                        {tree.root_user.level_code}
                      </span>
                    </div>
                  )}
                </div>

                <Button
                  size="sm"
                  variant={treeIdMo === tree.id ? "secondary" : "outline"}
                  iconLeft={
                    <Icon
                      name={treeIdMo === tree.id ? "chevron-down" : "settings"}
                      size={14}
                    />
                  }
                  onClick={() =>
                    setTreeIdMo(treeIdMo === tree.id ? null : tree.id)
                  }
                >
                  {treeIdMo === tree.id ? "Đóng bảng quản trị" : "Quản trị cây"}
                </Button>
              </div>

              {treeIdMo === tree.id ? (
                <div className="mt-4 border-t border-[var(--border-subtle)] pt-4">
                  <SystemAdminTreePanel treeId={tree.id} treeName={tree.name} />
                </div>
              ) : null}
            </li>
          ))}
        </ul>
      ) : null}
    </div>
  );
}

/**
 * Biểu mẫu tạo công ty mới kèm tài khoản Tổng Giám Đốc.
 */
function CreateTreeForm({
  onCreated,
}: {
  onCreated: (tenCongTy: string) => void | Promise<void>;
}) {
  const [code, setCode] = useState("");
  const [name, setName] = useState("");
  const [ceoName, setCeoName] = useState("");
  const [ceoEmail, setCeoEmail] = useState("");
  const [matKhau, setMatKhau] = useState("");
  const [dangTao, setDangTao] = useState(false);
  const [loi, setLoi] = useState<string | null>(null);

  const tao = useCallback(
    async (event: React.FormEvent<HTMLFormElement>): Promise<void> => {
      event.preventDefault();
      setDangTao(true);
      setLoi(null);
      try {
        await adminCreateTree({
          code: code.trim(),
          name: name.trim(),
          ceo: {
            email: ceoEmail.trim(),
            full_name: ceoName.trim(),
            ...(matKhau === "" ? {} : { password: matKhau }),
          },
        });
        setCode("");
        setName("");
        setCeoName("");
        setCeoEmail("");
        setMatKhau("");
        await onCreated(name.trim());
      } catch (err) {
        setLoi(
          err instanceof Error ? err.message : "Tạo công ty thất bại.",
        );
      } finally {
        setDangTao(false);
      }
    },
    [code, name, ceoName, ceoEmail, matKhau, onCreated],
  );

  return (
    <form
      onSubmit={tao}
      className="rounded-[var(--radius-card)] border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-5"
    >
      <div className="mb-4 flex items-center gap-2.5">
        <span
          aria-hidden="true"
          className="flex size-8 shrink-0 items-center justify-center rounded-[var(--radius-control)] bg-[var(--accent-soft)] text-[var(--accent-text)]"
        >
          <Icon name="building-2" size={16} />
        </span>
        <div>
          <h2 className="text-section text-[var(--text-primary)]">
            Tạo công ty mới
          </h2>
          <p className="text-caption mt-0.5 text-[var(--text-muted)]">
            Mỗi công ty là một cây tổ chức độc lập, do một Tổng Giám Đốc làm
            nút gốc.
          </p>
        </div>
      </div>

      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
        <Input
          id="cong-ty-ten"
          label="Tên công ty / khối kinh doanh"
          required
          value={name}
          onChange={(e) => setName(e.target.value)}
          placeholder="Công ty thành viên A"
        />
        <Input
          id="cong-ty-ma"
          label="Mã công ty"
          required
          value={code}
          onChange={(e) => setCode(e.target.value.toUpperCase())}
          placeholder="CONGTY-A"
          hint="Mã duy nhất trong toàn hệ thống."
        />
        <Input
          id="ceo-ho-ten"
          label="Họ tên Tổng Giám Đốc"
          required
          value={ceoName}
          onChange={(e) => setCeoName(e.target.value)}
        />
        <Input
          id="cong-ty-email"
          label="Email Tổng Giám Đốc"
          type="email"
          required
          value={ceoEmail}
          onChange={(e) => setCeoEmail(e.target.value)}
        />
        <Input
          id="cong-ty-mat-khau"
          label="Mật khẩu khởi tạo (tùy chọn)"
          type="password"
          autoComplete="new-password"
          value={matKhau}
          onChange={(e) => setMatKhau(e.target.value)}
          hint="Tối thiểu 12 ký tự. Bỏ trống nếu Tổng Giám Đốc sẽ đặt mật khẩu qua link trong thông báo."
        />
      </div>

      {loi !== null ? (
        <p role="alert" className="text-body-compact mt-3 text-[var(--danger)]">
          {loi}
        </p>
      ) : null}

      <div className="mt-4 flex justify-end">
        <Button
          type="submit"
          variant="primary"
          loading={dangTao}
          disabled={name.trim() === "" || code.trim() === "" ||
            ceoName.trim() === "" || ceoEmail.trim() === ""}
          iconLeft={<Icon name="plus" size={15} />}
        >
          Tạo công ty
        </Button>
      </div>
    </form>
  );
}
