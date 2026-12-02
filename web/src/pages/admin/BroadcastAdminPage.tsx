import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { apiFetch } from "@/shared/api/client";
import {
  useBroadcasts,
  categoryLabel,
  type Broadcast,
} from "@/entities/notification/api";
import { Icon } from "@/shared/ui/Icon";
import { Badge } from "@/shared/ui/Badge";
import { Button } from "@/shared/ui/Button";
import { Card, CardHeader } from "@/shared/ui/Card";
import { EmptyState } from "@/shared/ui/EmptyState";
import { Input } from "@/shared/ui/Input";
import { SkeletonRegion, SkeletonLine } from "@/shared/ui/Skeleton";
import { toast } from "@/shared/ui/toast-store";

/**
 * Trung tam Phat Thong bao & Bao tri (docs/07 §7.7 muc 3).
 *
 * Soan thong bao toan he thong (Markdown), chon pham vi nhan, hen lich bao tri
 * qua `expires_at`, va xem danh sach thong bao da phat.
 *
 * Khung thiet ke UI/UX Phan 4 "TRANG 6: Quy trinh nhieu buoc" — form 2 cot,
 * cot phai la khung tom tat.
 */

/** Pham vi nhan dung. */
const TARGET_SCOPES = [
  { value: "ALL", label: "Toan cong ty" },
  { value: "ORG_PATH", label: "Mot nhanh to chuc" },
  { value: "DEPARTMENT", label: "Mot khoi chuc nang" },
] as const;

/** Muc do uu tien. */
const PRIORITIES = [
  { value: "normal", label: "Binh thuong" },
  { value: "high", label: "Quan trong" },
  { value: "urgent", label: "Khan cap" },
] as const;

/** Cac nhom thong bao dung duoc. */
const CATEGORIES = ["SYSTEM", "COMPANY", "SECURITY", "SLA", "DATA"] as const;

export function BroadcastAdminPage() {
  const broadcastsQuery = useBroadcasts();
  const queryClient = useQueryClient();

  const [title, setTitle] = useState("");
  const [body, setBody] = useState("");
  const [category, setCategory] = useState<string>("SYSTEM");
  const [scope, setScope] = useState<string>("ALL");
  const [targetPath, setTargetPath] = useState("");
  const [targetDept, setTargetDept] = useState("");
  const [priority, setPriority] = useState<string>("normal");
  const [expiresAt, setExpiresAt] = useState("");

  const create = useMutation({
    mutationFn: () =>
      apiFetch<Broadcast>("/notifications/broadcasts", {
        method: "POST",
        body: JSON.stringify({
          category,
          target_scope: scope,
          target_org_path: scope === "ORG_PATH" ? targetPath : "",
          target_department_function: scope === "DEPARTMENT" ? targetDept : "",
          title: title.trim(),
          body_markdown: body,
          priority,
          expires_at: expiresAt === "" ? "" : new Date(expiresAt).toISOString(),
        }),
      }),
    onSuccess: () => {
      toast.success(
        "Đã phát thông báo",
        "Thông báo đã được gửi tới phạm vi nhận đã chọn.",
      );
      setTitle("");
      setBody("");
      void queryClient.invalidateQueries({ queryKey: ["notify", "broadcasts"] });
    },
    onError: (err) =>
      toast.danger(
        "Không phát được thông báo",
        err instanceof Error ? err.message : "Vui lòng thử lại.",
      ),
  });

  const remove = useMutation({
    mutationFn: (id: string) =>
      apiFetch(`/notifications/broadcasts/${id}`, { method: "DELETE" }),
    onSuccess: () => {
      toast.success("Đã thu hồi thông báo");
      void queryClient.invalidateQueries({ queryKey: ["notify", "broadcasts"] });
    },
    onError: (err) =>
      toast.danger(
        "Không thu hồi được thông báo",
        err instanceof Error ? err.message : "Vui lòng thử lại.",
      ),
  });

  const broadcasts = broadcastsQuery.data ?? [];

  return (
    <div className="flex flex-col gap-4">
      <header>
        <h1 className="text-page-title text-[var(--text-primary)]">
          Trung tâm Phát Thông báo &amp; Bảo trì
        </h1>
        <p className="text-body-comfortable mt-1 text-[var(--text-muted)]">
          Soạn thông báo toàn hệ thống, chọn phạm vi nhận và hẹn thời điểm hết
          hạn.
        </p>
      </header>

      {/* Bo cuc 2 cot: 60% form, 40% tom tat */}
      <div className="flex min-h-0 flex-col gap-4 lg:flex-row">
        {/* Soan thong bao */}
        <Card className="min-w-0 flex-1">
          <CardHeader
            title="Soạn thông báo"
            description="Nội dung hỗ trợ định dạng Markdown"
          />

          <div className="mt-5 flex flex-col gap-4">
            <Input
              label="Tiêu đề"
              type="text"
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              placeholder="Ví dụ: Bảo trì hệ thống lúc 23:00 hôm nay"
            />

            <label className="flex flex-col gap-1.5">
              <span className="text-body-compact font-medium text-[var(--text-secondary)]">
                Nội dung (Markdown)
              </span>
              <textarea
                value={body}
                onChange={(e) => setBody(e.target.value)}
                rows={6}
                placeholder="Mô tả chi tiết, thời gian ảnh hưởng và cách xử lý…"
                className="scrollbar-slim w-full rounded-[var(--radius-control)] border border-[var(--border-strong)] bg-[var(--bg-surface)] px-3 py-2.5 text-body-comfortable text-[var(--text-primary)] transition-[border-color] duration-[var(--duration-fast)] placeholder:text-[var(--text-disabled)] focus:border-[var(--accent)]"
              />
            </label>

            <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
              <label className="flex flex-col gap-1.5">
                <span className="text-body-compact font-medium text-[var(--text-secondary)]">
                  Nhóm
                </span>
                <select
                  value={category}
                  onChange={(e) => setCategory(e.target.value)}
                  className="h-[var(--input-height-md)] rounded-[var(--radius-control)] border border-[var(--border-strong)] bg-[var(--bg-surface)] px-3 text-body-comfortable text-[var(--text-primary)]"
                >
                  {CATEGORIES.map((item) => (
                    <option key={item} value={item}>
                      {categoryLabel(item)}
                    </option>
                  ))}
                </select>
              </label>

              <label className="flex flex-col gap-1.5">
                <span className="text-body-compact font-medium text-[var(--text-secondary)]">
                  Phạm vi
                </span>
                <select
                  value={scope}
                  onChange={(e) => setScope(e.target.value)}
                  className="h-[var(--input-height-md)] rounded-[var(--radius-control)] border border-[var(--border-strong)] bg-[var(--bg-surface)] px-3 text-body-comfortable text-[var(--text-primary)]"
                >
                  {TARGET_SCOPES.map((item) => (
                    <option key={item.value} value={item.value}>
                      {item.label}
                    </option>
                  ))}
                </select>
              </label>

              {scope === "ORG_PATH" ? (
                <Input
                  label="Đường dẫn ltree"
                  type="text"
                  size="sm"
                  value={targetPath}
                  onChange={(e) => setTargetPath(e.target.value)}
                  placeholder="t1.d2.d3"
                  className="numeric"
                />
              ) : null}

              {scope === "DEPARTMENT" ? (
                <Input
                  label="Khối chức năng"
                  type="text"
                  size="sm"
                  value={targetDept}
                  onChange={(e) => setTargetDept(e.target.value)}
                  placeholder="SALES"
                />
              ) : null}

              <label className="flex flex-col gap-1.5">
                <span className="text-body-compact font-medium text-[var(--text-secondary)]">
                  Mức độ
                </span>
                <select
                  value={priority}
                  onChange={(e) => setPriority(e.target.value)}
                  className="h-[var(--input-height-md)] rounded-[var(--radius-control)] border border-[var(--border-strong)] bg-[var(--bg-surface)] px-3 text-body-comfortable text-[var(--text-primary)]"
                >
                  {PRIORITIES.map((item) => (
                    <option key={item.value} value={item.value}>
                      {item.label}
                    </option>
                  ))}
                </select>
              </label>

              <Input
                label="Hết hạn"
                type="datetime-local"
                size="sm"
                value={expiresAt}
                onChange={(e) => setExpiresAt(e.target.value)}
              />
            </div>

            <Button
              variant="primary"
              size="lg"
              disabled={create.isPending || title.trim() === ""}
              loading={create.isPending}
              onClick={() => create.mutate()}
              iconLeft={<Icon name="megaphone" size={15} />}
              className="self-start"
            >
              Phát thông báo
            </Button>
          </div>
        </Card>

        {/* Khung tom tat: danh sach da phat */}
        <section aria-labelledby="da-phat" className="w-full shrink-0 lg:w-[38%]">
          <Card className="lg:sticky lg:top-[calc(var(--topbar-height)+1.5rem)]">
            <CardHeader
              title={`Đã phát (${broadcasts.length})`}
              description="Thông báo đang hiệu lực trên hệ thống"
            />

            <div className="mt-4">
              {broadcastsQuery.isPending ? (
                <SkeletonRegion label="Đang tải danh sách thông báo">
                  <div className="flex flex-col gap-3">
                    {Array.from({ length: 4 }, (_, i) => (
                      <div key={i}>
                        <SkeletonLine width="70%" height="0.8125rem" />
                        <SkeletonLine width="45%" height="0.6875rem" className="mt-2" />
                      </div>
                    ))}
                  </div>
                </SkeletonRegion>
              ) : broadcasts.length === 0 ? (
                <EmptyState
                  title="Chưa có thông báo hàng loạt"
                  description="Soạn và phát thông báo đầu tiên ở cột bên trái."
                  icon={<Icon name="megaphone" size={20} />}
                />
              ) : (
                <ul className="flex flex-col gap-3">
                  {broadcasts.map((b) => (
                    <li
                      key={b.id}
                      className="rounded-[var(--radius-card)] border border-[var(--border-subtle)] p-3"
                    >
                      <p className="text-body-comfortable font-medium text-[var(--text-primary)]">
                        {b.title}
                      </p>
                      <div className="mt-1.5 flex flex-wrap items-center gap-1.5">
                        <Badge tone="info" compact>
                          {categoryLabel(b.category)}
                        </Badge>
                        <Badge
                          tone={
                            b.priority === "urgent"
                              ? "danger"
                              : b.priority === "high"
                                ? "warning"
                                : "neutral"
                          }
                          compact
                        >
                          {b.priority}
                        </Badge>
                        <span className="numeric text-body-compact text-[var(--text-muted)]">
                          {b.target_scope}
                        </span>
                      </div>
                      {b.expires_at !== undefined ? (
                        <p className="numeric text-body-compact mt-1.5 text-[var(--text-muted)]">
                          Hết hạn: {new Date(b.expires_at).toLocaleString("vi-VN")}
                        </p>
                      ) : null}
                      <Button
                        variant="ghost"
                        size="sm"
                        onClick={() => remove.mutate(b.id)}
                        className="mt-2 -ml-2.5"
                      >
                        Thu hồi
                      </Button>
                    </li>
                  ))}
                </ul>
              )}
            </div>
          </Card>
        </section>
      </div>
    </div>
  );
}
