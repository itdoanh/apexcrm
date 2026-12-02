import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { apiFetch } from "@/shared/api/client";
import { useOrgNodes, functionLabel } from "@/entities/org/api";
import { Icon } from "@/shared/ui/Icon";
import { Button } from "@/shared/ui/Button";
import { Card, CardHeader } from "@/shared/ui/Card";
import { EmptyState } from "@/shared/ui/EmptyState";
import { SkeletonRegion } from "@/shared/ui/Skeleton";
import { toast } from "@/shared/ui/toast-store";

/**
 * Trinh quan ly Co tinh nang (docs/07 §7.7).
 *
 * Hai cap:
 *  - Co toan he thong: bat/tat cho toan bo he thong.
 *  - Co theo nhanh: bat/tat cho mot nut to chuc.
 *
 * Backend: `PUT /api/v1/feature-flags/system/{key}` va
 * `PUT /api/v1/org-nodes/{id}/feature-flags/{key}`.
 *
 * Khung thiet ke UI/UX Phan 4 "TRANG 5: Trang Cai dat": cong tac bo tat
 * tu dong luu, khong can bam nut "Luu".
 */

/** Co tinh nang da san cho Giai doan 3 (yeucau.md §9.2). */
const SYSTEM_FLAGS = [
  { key: "INTERNAL_MESSAGING", label: "Nhan tin noi bo" },
  { key: "OCR_BIEND_LAI", label: "OCR bien lai" },
  { key: "WEBGPU_CHARTS", label: "Bieu do WebGPU" },
];

export function FeatureFlagsPage() {
  const nodesQuery = useOrgNodes();
  const queryClient = useQueryClient();

  const [nodeId, setNodeId] = useState<number | null>(null);

  const setSystemFlag = useMutation({
    mutationFn: ({ key, enabled }: { key: string; enabled: boolean }) =>
      apiFetch(`/feature-flags/system/${key}`, {
        method: "PUT",
        body: JSON.stringify({ enabled }),
      }),
    onSuccess: () => {
      toast.success("Đã cập nhật cờ toàn hệ thống");
      void queryClient.invalidateQueries({ queryKey: ["manifest"] });
    },
    onError: (err) =>
      toast.danger(
        "Không lưu được cờ",
        err instanceof Error ? err.message : "Vui lòng thử lại.",
      ),
  });

  const setNodeFlag = useMutation({
    mutationFn: ({
      id,
      key,
      enabled,
    }: {
      id: number;
      key: string;
      enabled: boolean;
    }) =>
      apiFetch(`/org-nodes/${id}/feature-flags/${key}`, {
        method: "PUT",
        body: JSON.stringify({ enabled }),
      }),
    onSuccess: () => {
      toast.success("Đã cập nhật cờ theo nhánh");
    },
    onError: (err) =>
      toast.danger(
        "Không lưu được cờ",
        err instanceof Error ? err.message : "Vui lòng thử lại.",
      ),
  });

  const nodes = nodesQuery.data ?? [];

  return (
    <div className="flex flex-col gap-4">
      <header>
        <h1 className="text-page-title text-[var(--text-primary)]">
          Quản lý Cờ tính năng
        </h1>
        <p className="text-body-comfortable mt-1 text-[var(--text-muted)]">
          Cờ toàn hệ thống áp dụng cho mọi người dùng. Cờ theo nhánh chỉ áp
          dụng trong cây tổ chức đã chọn.
        </p>
      </header>

      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        {/* Cờ toàn hệ thống */}
        <section aria-labelledby="co-toan-he-thong">
          <Card>
            <CardHeader
              title="Cờ toàn hệ thống"
              description="Áp dụng cho mọi người dùng trên hệ thống"
            />
            <ul className="mt-4 flex flex-col gap-3">
              {SYSTEM_FLAGS.map((flag) => (
                <li
                  key={flag.key}
                  className="flex items-center justify-between gap-3 border-b border-[var(--border-subtle)] pb-3 last:border-0 last:pb-0"
                >
                  <span className="min-w-0">
                    <span className="block text-body-comfortable text-[var(--text-primary)]">
                      {flag.label}
                    </span>
                    <span className="numeric block text-body-compact text-[var(--text-muted)]">
                      {flag.key}
                    </span>
                  </span>
                  <div className="flex shrink-0 gap-1.5">
                    <Button
                      size="sm"
                      variant="outline"
                      onClick={() =>
                        setSystemFlag.mutate({ key: flag.key, enabled: true })
                      }
                    >
                      Bật
                    </Button>
                    <Button
                      size="sm"
                      variant="outline"
                      onClick={() =>
                        setSystemFlag.mutate({ key: flag.key, enabled: false })
                      }
                    >
                      Tắt
                    </Button>
                  </div>
                </li>
              ))}
            </ul>
          </Card>
        </section>

        {/* Cờ theo nhánh */}
        <section aria-labelledby="co-theo-nhanh">
          <Card>
            <CardHeader
              title="Cờ theo nhánh"
              description="Chỉ áp dụng trong cây tổ chức đã chọn"
            />

            <label className="mt-4 flex flex-col gap-1.5">
              <span className="text-body-compact font-medium text-[var(--text-secondary)]">
                Nút tổ chức
              </span>
              <select
                value={nodeId ?? ""}
                onChange={(e) => setNodeId(Number(e.target.value) || null)}
                className="h-[var(--input-height-md)] rounded-[var(--radius-control)] border border-[var(--border-strong)] bg-[var(--bg-surface)] px-3 text-body-comfortable text-[var(--text-primary)]"
              >
                <option value="">— Chọn nút —</option>
                {nodes.map((node) => (
                  <option key={node.id} value={node.id}>
                    {node.node_name} ({functionLabel(node.department_function)}) ·{" "}
                    {node.org_path}
                  </option>
                ))}
              </select>
            </label>

            {nodeId !== null ? (
              <ul className="mt-4 flex flex-col gap-3">
                {SYSTEM_FLAGS.map((flag) => (
                  <li
                    key={flag.key}
                    className="flex items-center justify-between gap-3 border-b border-[var(--border-subtle)] pb-3 last:border-0 last:pb-0"
                  >
                    <span className="min-w-0">
                      <span className="block text-body-comfortable text-[var(--text-primary)]">
                        {flag.label}
                      </span>
                      <span className="numeric block text-body-compact text-[var(--text-muted)]">
                        {flag.key}
                      </span>
                    </span>
                    <div className="flex shrink-0 gap-1.5">
                      <Button
                        size="sm"
                        variant="outline"
                        onClick={() =>
                          setNodeFlag.mutate({
                            id: nodeId,
                            key: flag.key,
                            enabled: true,
                          })
                        }
                      >
                        Bật
                      </Button>
                      <Button
                        size="sm"
                        variant="outline"
                        onClick={() =>
                          setNodeFlag.mutate({
                            id: nodeId,
                            key: flag.key,
                            enabled: false,
                          })
                        }
                      >
                        Tắt
                      </Button>
                    </div>
                  </li>
                ))}
              </ul>
            ) : (
              <SkeletonRegion label="Chọn nút tổ chức">
                <EmptyState
                  title="Chọn một nút tổ chức"
                  description="Đặt cờ theo nhánh chỉ áp dụng trong phạm vi nút đã chọn."
                  icon={<Icon name="building-2" size={20} />}
                />
              </SkeletonRegion>
            )}
          </Card>
        </section>
      </div>
    </div>
  );
}
