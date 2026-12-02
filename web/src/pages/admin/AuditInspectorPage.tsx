import { useMemo, useState } from "react";
import { useAuditLogs, type AuditEntry, type AuditFilter } from "@/entities/audit/api";
import { Icon } from "@/shared/ui/Icon";
import { Badge } from "@/shared/ui/Badge";
import { Button } from "@/shared/ui/Button";
import { Card } from "@/shared/ui/Card";
import { EmptyState, NoResultsState } from "@/shared/ui/EmptyState";
import { Input } from "@/shared/ui/Input";
import { Sheet } from "@/shared/ui/Sheet";
import { SkeletonRegion, SkeletonTable } from "@/shared/ui/Skeleton";

/**
 * Trinh kham pha Nhat ky Audit (docs/07 §7.7 muc 2).
 *
 * Tim nhanh: khoang thoi gian, tai khoan, Ma NV, cay, hanh dong, ID ban ghi, IP.
 * Bo loc nhanh "Canh bao Bao mat" (403 / 429 / risk_flag > 0).
 * Bam 1 dong -> Drawer so sanh JSON truoc/sau.
 *
 * Du lieu doc tu ClickHouse qua Lead service (`GET /api/v1/audit-logs`).
 *
 * Khung thiet ke UI/UX Phan 4: bo loc nang cao o bang, Drawer chi tiet la
 * Bottom Sheet tren Mobile va panel 30% tren Desktop.
 */
export function AuditInspectorPage() {
  const [draft, setDraft] = useState<AuditFilter>({});
  const [filter, setFilter] = useState<AuditFilter>({});
  const [selected, setSelected] = useState<AuditEntry | null>(null);

  const query = useAuditLogs({ limit: 200, ...filter });
  const items = query.data?.items ?? [];

  function update<K extends keyof AuditFilter>(key: K, value: AuditFilter[K]) {
    setDraft((prev) => ({ ...prev, [key]: value }));
  }

  function apply() {
    setFilter(draft);
  }

  function reset() {
    setDraft({});
    setFilter({});
  }

  /** Chip bo loc dang ap dung — xoa nhanh tung dieu kien. */
  const activeChips = useMemo(() => {
    const chips: { key: string; label: string; clear: () => void }[] = [];
    if (draft.from !== undefined) {
      chips.push({
        key: "from",
        label: `Từ ${draft.from}`,
        clear: () => setDraft((p) => ({ ...p, from: undefined })),
      });
    }
    if (draft.to !== undefined) {
      chips.push({
        key: "to",
        label: `Đến ${draft.to}`,
        clear: () => setDraft((p) => ({ ...p, to: undefined })),
      });
    }
    for (const key of [
      "actor_email",
      "employee_code",
      "action",
      "resource_id",
      "ip_address",
    ] as const) {
      const value = draft[key];
      if (value !== undefined && value !== "") {
        chips.push({
          key,
          label: `${LABELS[key]}: ${value}`,
          clear: () => setDraft((p) => ({ ...p, [key]: undefined })),
        });
      }
    }
    if (draft.only_security === true) {
      chips.push({
        key: "only_security",
        label: "Cảnh báo bảo mật",
        clear: () => setDraft((p) => ({ ...p, only_security: undefined })),
      });
    }
    return chips;
  }, [draft]);

  return (
    <div className="flex flex-col gap-4">
      <header>
        <h1 className="text-page-title text-[var(--text-primary)]">
          Trình khám phá Nhật ký kiểm toán
        </h1>
        <p className="text-body-comfortable mt-1 text-[var(--text-muted)]">
          <span className="numeric">{query.data?.total ?? 0}</span> dòng khớp bộ
          lọc. Nguồn: ClickHouse.
        </p>
      </header>

      {/* Bộ lọc nhanh */}
      <Card>
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
          <Input
            label="Từ"
            type="datetime-local"
            size="sm"
            value={draft.from ?? ""}
            onChange={(e) => update("from", e.target.value || undefined)}
          />
          <Input
            label="Đến"
            type="datetime-local"
            size="sm"
            value={draft.to ?? ""}
            onChange={(e) => update("to", e.target.value || undefined)}
          />
          <Input
            label="Tài khoản (email)"
            type="text"
            size="sm"
            value={draft.actor_email ?? ""}
            onChange={(e) => update("actor_email", e.target.value || undefined)}
          />
          <Input
            label="Mã NV"
            type="text"
            size="sm"
            value={draft.employee_code ?? ""}
            onChange={(e) => update("employee_code", e.target.value || undefined)}
            className="numeric"
          />
          <Input
            label="Hành động"
            type="text"
            size="sm"
            value={draft.action ?? ""}
            onChange={(e) => update("action", e.target.value || undefined)}
          />
          <Input
            label="ID bản ghi"
            type="text"
            size="sm"
            value={draft.resource_id ?? ""}
            onChange={(e) => update("resource_id", e.target.value || undefined)}
            className="numeric"
          />
          <Input
            label="Địa chỉ IP"
            type="text"
            size="sm"
            value={draft.ip_address ?? ""}
            onChange={(e) => update("ip_address", e.target.value || undefined)}
            className="numeric"
          />

          {/* Bộ lọc nhanh "Cảnh báo bảo mật". */}
          <label className="flex cursor-pointer items-center gap-2.5 self-end pb-2">
            <input
              type="checkbox"
              checked={draft.only_security ?? false}
              onChange={(e) =>
                update("only_security", e.target.checked || undefined)
              }
              className="size-4 accent-[var(--accent)]"
            />
            <span className="text-body-compact text-[var(--text-secondary)]">
              Cảnh báo bảo mật (403/429)
            </span>
          </label>
        </div>

        <div className="mt-4 flex flex-wrap items-center gap-2 border-t border-[var(--border-subtle)] pt-4">
          <Button size="sm" variant="ghost" onClick={reset}>
            Xoá lọc
          </Button>
          <Button size="sm" variant="primary" onClick={apply}>
            Áp dụng
          </Button>

          {/* Chip bộ lọc đang áp dụng. */}
          {activeChips.map((chip) => (
            <button
              key={chip.key}
              type="button"
              onClick={chip.clear}
              className="inline-flex h-7 items-center gap-1 rounded-[var(--radius-pill)] border border-[var(--border-subtle)] bg-[var(--bg-subtle)] px-2.5 text-body-compact text-[var(--text-secondary)] transition-colors hover:text-[var(--text-primary)]"
            >
              {chip.label}
              <Icon name="x" size={11} />
            </button>
          ))}
        </div>
      </Card>

      <div className="flex min-h-0 flex-col gap-4 lg:flex-row">
        <Card padding="none" className="min-w-0 flex-1 overflow-hidden">
          {query.isPending ? (
            <SkeletonRegion label="Đang tra cứu nhật ký">
              <SkeletonTable rows={12} columns={6} />
            </SkeletonRegion>
          ) : query.isError ? (
            <EmptyState
              title="Không tra cứu được nhật ký"
              description={`Bạn có thể chưa có quyền audit.inspect, hoặc dịch vụ kiểm toán đang không sẵn sàng.`}
              icon={<Icon name="lock" size={22} />}
              actionLabel="Thử lại"
              onAction={() => void query.refetch()}
            />
          ) : items.length === 0 ? (
            activeChips.length > 0 ? (
              <NoResultsState
                query="bộ lọc đang áp dụng"
                onClearFilters={reset}
              />
            ) : (
              <EmptyState
                title="Không có dòng nhật ký nào"
                description="Nhật ký kiểm toán sẽ xuất hiện ở đây khi có hoạt động trên hệ thống."
                icon={<Icon name="file-text" size={22} />}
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
                      Thời điểm
                    </th>
                    <th
                      scope="col"
                      className="text-table-head px-3 py-2 text-[var(--text-muted)]"
                    >
                      Tài khoản
                    </th>
                    <th
                      scope="col"
                      className="text-table-head px-3 py-2 text-[var(--text-muted)]"
                    >
                      Hành động
                    </th>
                    <th
                      scope="col"
                      className="text-table-head px-3 py-2 text-[var(--text-muted)]"
                    >
                      Tài nguyên
                    </th>
                    <th
                      scope="col"
                      className="text-table-head px-3 py-2 text-[var(--text-muted)]"
                    >
                      HTTP
                    </th>
                    <th
                      scope="col"
                      className="text-table-head px-3 py-2 text-[var(--text-muted)]"
                    >
                      IP
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {items.map((entry) => (
                    <tr
                      key={entry.event_id}
                      onClick={() => setSelected(entry)}
                      tabIndex={0}
                      onKeyDown={(e) => {
                        if (e.key === "Enter") {
                          e.preventDefault();
                          setSelected(entry);
                        }
                      }}
                      className="cursor-pointer border-b border-[var(--border-subtle)] transition-colors hover:bg-[var(--bg-hover)]"
                    >
                      <td className="numeric px-3 py-2 text-body-compact text-[var(--text-secondary)]">
                        {formatTimestamp(entry.occurred_at)}
                      </td>
                      <td className="px-3 py-2 text-body-compact text-[var(--text-primary)]">
                        {entry.actor_email || entry.actor_type}
                      </td>
                      <td className="px-3 py-2 text-body-compact text-[var(--text-secondary)]">
                        {entry.action}
                      </td>
                      <td className="numeric px-3 py-2 text-body-compact text-[var(--text-muted)]">
                        {entry.resource_type}
                        {entry.resource_id ? ` / ${entry.resource_id}` : ""}
                      </td>
                      <td className="px-3 py-2">
                        <Badge
                          tone={entry.http_status >= 400 ? "danger" : "neutral"}
                          compact
                        >
                          <span className="numeric">
                            {entry.http_method} {entry.http_status}
                          </span>
                        </Badge>
                      </td>
                      <td className="numeric px-3 py-2 text-body-compact text-[var(--text-muted)]">
                        {entry.ip_address}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </Card>

        {/* Panel chi tiet — 30% tren Desktop, Bottom Sheet tren Mobile. */}
        {selected !== null ? (
          <div className="w-full shrink-0 lg:w-[30%] lg:min-w-[24rem] lg:max-w-[30rem]">
            <div className="lg:sticky lg:top-[calc(var(--topbar-height)+1.5rem)]">
              <AuditDetail entry={selected} onClose={() => setSelected(null)} />
            </div>
          </div>
        ) : null}
      </div>
    </div>
  );
}

/** Nhan cua cac truong loc. */
const LABELS: Record<string, string> = {
  actor_email: "Tài khoản",
  employee_code: "Mã NV",
  action: "Hành động",
  resource_id: "ID bản ghi",
  ip_address: "IP",
};

/**
 * Panel so sanh JSON truoc/sau (docs/07 §7.7 muc 2).
 *
 * Hai cot: "Truoc khi thay doi" (do) va "Sau khi thay doi" (xanh/cyan).
 */
function AuditDetail({
  entry,
  onClose,
}: {
  entry: AuditEntry;
  onClose: () => void;
}) {
  const before = useMemo(() => prettyJson(entry.before_json), [entry.before_json]);
  const after = useMemo(() => prettyJson(entry.after_json), [entry.after_json]);

  return (
    <>
      {/* Mobile: Bottom Sheet. */}
      <div className="lg:hidden">
        <Sheet
          open
          onClose={onClose}
          title={entry.action}
          description={entry.event_id}
          width={560}
        >
          <AuditDetailBody before={before} after={after} entry={entry} />
        </Sheet>
      </div>

      {/* Desktop: panel 30% ghim co dinh. */}
      <Card className="hidden lg:block">
        <div className="flex items-start justify-between gap-3">
          <div className="min-w-0">
            <h2 className="text-section truncate text-[var(--text-primary)]">
              {entry.action}
            </h2>
            <p className="numeric text-body-compact mt-0.5 text-[var(--text-muted)]">
              {entry.event_id}
            </p>
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label="Đóng"
            className="shrink-0 rounded-[var(--radius-control)] p-1.5 text-[var(--text-muted)] transition-colors hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
          >
            <Icon name="x" size={15} />
          </button>
        </div>

        <AuditDetailBody before={before} after={after} entry={entry} />
      </Card>
    </>
  );
}

/** Noi dung chi tiet — dung chung cho Sheet va panel Desktop. */
function AuditDetailBody({
  entry,
  before,
  after,
}: {
  entry: AuditEntry;
  before: string;
  after: string;
}) {
  return (
    <>
      <dl className="mt-4 flex flex-col gap-2 text-body-compact">
        {[
          {
            term: "Thời điểm",
            value: formatTimestamp(entry.occurred_at),
            mono: true,
          },
          {
            term: "Tài khoản",
            value: `${entry.actor_email || entry.actor_type} · ${entry.actor_org_path}`,
            mono: false,
          },
          {
            term: "Yêu cầu",
            value: `${entry.http_method} ${entry.http_path} → ${entry.http_status}`,
            mono: true,
          },
          { term: "Độ trễ", value: `${entry.latency_ms} ms`, mono: true },
          { term: "Cờ rủi ro", value: String(entry.risk_flag), mono: true },
        ].map((row) => (
          <div
            key={row.term}
            className="flex justify-between gap-3 border-b border-[var(--border-subtle)] pb-1.5"
          >
            <dt className="shrink-0 text-[var(--text-muted)]">{row.term}</dt>
            <dd
              className={
                row.mono
                  ? "numeric min-w-0 truncate text-right text-[var(--text-primary)]"
                  : "min-w-0 truncate text-right text-[var(--text-primary)]"
              }
            >
              {row.value}
            </dd>
          </div>
        ))}
      </dl>

      {entry.changed_fields.length > 0 ? (
        <div className="mt-3">
          <p className="text-body-compact text-[var(--text-muted)]">
            Trường đổi:
          </p>
          <div className="mt-1.5 flex flex-wrap gap-1.5">
            {entry.changed_fields.map((field) => (
              <Badge key={field} tone="info" compact>
                <span className="numeric">{field}</span>
              </Badge>
            ))}
          </div>
        </div>
      ) : null}

      {/* So sanh JSON truoc/sau — 2 cot. */}
      <div className="mt-5 grid grid-cols-1 gap-3 sm:grid-cols-2">
        <div>
          <h3 className="text-table-head mb-1.5 tracking-wide uppercase text-[var(--danger)]">
            Trước khi thay đổi
          </h3>
          <pre className="numeric scrollbar-slim max-h-72 overflow-auto rounded-[var(--radius-control)] border border-[var(--border-subtle)] bg-[var(--bg-inset)] p-2.5 text-body-compact text-[var(--text-secondary)]">
            {before}
          </pre>
        </div>
        <div>
          <h3 className="text-table-head mb-1.5 tracking-wide uppercase text-[var(--diff-added)]">
            Sau khi thay đổi
          </h3>
          <pre className="numeric scrollbar-slim max-h-72 overflow-auto rounded-[var(--radius-control)] border border-[var(--diff-added)] bg-[var(--bg-inset)] p-2.5 text-body-compact text-[var(--text-primary)]">
            {after}
          </pre>
        </div>
      </div>
    </>
  );
}

/** Dinh dang JSON de doc. JSON hong hop le thi hien nguyen ban. */
function prettyJson(raw: string): string {
  if (raw === "" || raw === "{}") {
    return "—";
  }
  try {
    return JSON.stringify(JSON.parse(raw), null, 2);
  } catch {
    return raw;
  }
}

/** Dinh dang moc thoi gian tu ISO sang gio dia phuong. */
function formatTimestamp(iso: string): string {
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) {
    return iso;
  }
  return date.toLocaleString("vi-VN", { dateStyle: "short", timeStyle: "medium" });
}
