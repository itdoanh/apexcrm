import { useCallback, useEffect, useState } from "react";
import { useSessionSettings, useSaveSessionSettings } from "@/entities/session-settings/api";
import { Button } from "@/shared/ui/Button";
import { Card } from "@/shared/ui/Card";
import { Icon } from "@/shared/ui/Icon";
import { Input } from "@/shared/ui/Input";

/**
 * Form cấu hình thời gian lưu trữ đăng nhập.
 *
 * Yêu cầu người dùng: "sửa ở admin có phần cài cho tất cả các tài khoản
 * nhân viên (bao gồm giám đốc và ở phần riêng là admin) lưu trạng thái đăng
 * nhập trong bao nhiêu ngày (Tối đa 360 ngày)".
 *
 * Vì vậy có hai trường:
 *   - Hạn cho tài khoản nhân sự (bao gồm giám đốc, CEO): dùng chung cho mọi
 *     tài khoản trong cây tổ chức.
 *   - Hạn cho tài khoản quản trị hệ thống: nhóm riêng, nằm ngoài cây tổ
 *     chức.
 *
 * Giá trị áp dụng cho các phiên được cấp MỚI. Phiên đang chạy giữ hạn cũ
 * cho tới khi hết hạn — cơ chế thu hồi phiên là `token_version`.
 *
 * `showAdminField` bật ô hạn tài khoản quản trị. Ô này chỉ dành cho System
 * Admin: cấp quản lý trong cây không được tự hạn phiên của người kiểm soát
 * hệ thống.
 */
export function SessionDurationSettings({
  showAdminField = false,
}: {
  showAdminField?: boolean;
}) {
  const settings = useSessionSettings();
  const save = useSaveSessionSettings();

  const [staffDays, setStaffDays] = useState<number | null>(null);
  const [adminDays, setAdminDays] = useState<number | null>(null);
  const [thongBao, setThongBao] = useState<string | null>(null);
  const [loi, setLoi] = useState<string | null>(null);

  // Nạp giá trị hiện tại vào form khi backend trả về.
  useEffect(() => {
    if (settings.data === undefined) {
      return;
    }
    setStaffDays((current) => current ?? settings.data.staff_session_days);
    setAdminDays((current) => current ?? settings.data.admin_session_days);
  }, [settings.data]);

  const min = settings.data?.min_session_days ?? 1;
  const max = settings.data?.max_session_days ?? 360;

  const nhan = useCallback(async (): Promise<void> => {
    if (staffDays === null || adminDays === null) {
      return;
    }
    if (staffDays < min || staffDays > max) {
      setLoi(`Hạn đăng nhập phải từ ${min} đến ${max} ngày.`);
      setThongBao(null);
      return;
    }
    if (adminDays < min || adminDays > max) {
      setLoi(`Hạn đăng nhập phải từ ${min} đến ${max} ngày.`);
      setThongBao(null);
      return;
    }
    setLoi(null);
    setThongBao(null);
    try {
      await save.mutateAsync({
        staff_session_days: staffDays,
        admin_session_days: adminDays,
      });
      setThongBao(
        "Đã lưu cấu hình. Phiên đăng nhập mới sẽ dùng hạn này; phiên đang mở giữ nguyên hạn cũ cho tới khi hết hạn.",
      );
    } catch (err) {
      setLoi(err instanceof Error ? err.message : "Lưu cấu hình thất bại.");
    }
  }, [adminDays, max, min, save, staffDays]);

  return (
    <Card>
      <div className="mb-4 flex items-start gap-2.5">
        <span
          aria-hidden="true"
          className="flex size-8 shrink-0 items-center justify-center rounded-[var(--radius-control)] bg-[var(--accent-soft)] text-[var(--accent-text)]"
        >
          <Icon name="clock" size={16} />
        </span>
        <div>
          <h2 className="text-section text-[var(--text-primary)]">
            Thời gian lưu trữ đăng nhập
          </h2>
          <p className="text-body-compact mt-0.5 text-[var(--text-muted)]">
            Số ngày phiên đăng nhập được giữ sau khi người dùng đăng nhập. Tối
            đa {max} ngày.
          </p>
        </div>
      </div>

      <div className="flex flex-col gap-4">
        <Input
          id="session-staff-days"
          type="number"
          label="Tài khoản nhân sự (bao gồm giám đốc)"
          min={min}
          max={max}
          step={1}
          value={staffDays ?? min}
          disabled={settings.isPending}
          onChange={(e) => setStaffDays(Number(e.target.value))}
          hint={`Từ ${min} đến ${max} ngày. Áp dụng cho mọi tài khoản trong cây tổ chức.`}
          iconLeft={<Icon name="users" size={15} />}
        />

        {showAdminField ? (
          <Input
            id="session-admin-days"
            type="number"
            label="Tài khoản quản trị hệ thống"
            min={min}
            max={max}
            step={1}
            value={adminDays ?? min}
            disabled={settings.isPending}
            onChange={(e) => setAdminDays(Number(e.target.value))}
            hint={`Từ ${min} đến ${max} ngày. Nhóm tài khoản riêng, nằm ngoài cây tổ chức.`}
            iconLeft={<Icon name="shield-check" size={15} />}
          />
        ) : null}

        <Button
          variant="primary"
          loading={save.isPending}
          disabled={staffDays === null || adminDays === null}
          onClick={() => void nhan()}
        >
          {save.isPending ? "Đang lưu…" : "Lưu cấu hình"}
        </Button>

        {thongBao !== null ? (
          <p className="text-body-compact text-[var(--success)]" role="status">
            {thongBao}
          </p>
        ) : null}
        {loi !== null ? (
          <p className="text-body-compact text-[var(--danger)]" role="alert">
            {loi}
          </p>
        ) : null}
      </div>
    </Card>
  );
}
