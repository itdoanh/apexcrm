import { useEffect, useMemo, useState } from "react";
import {
  useLeads,
  useLead,
  useLeadActivities,
  useStatuses,
  useChangeLeadStatus,
  useUpdateLead,
  useAddNote,
  relativeTime,
  formatDateTime,
  statusColor,
  type LeadListItem,
  type LeadDetail,
  type Status,
} from "@/entities/lead/api";
import { Icon } from "@/shared/ui/Icon";
import { Card } from "@/shared/ui/Card";
import { EmptyState, NoResultsState } from "@/shared/ui/EmptyState";
import { Input } from "@/shared/ui/Input";
import { SkeletonRegion, SkeletonTable } from "@/shared/ui/Skeleton";
import { Tabs } from "@/shared/ui/Tabs";
import { Button } from "@/shared/ui/Button";

/**
 * Khong gian lam viec Sales (docs/07 §7.4, khung thiet ke UI/UX Phan 4).
 *
 * Bo cuc Web cua khung thiet ke: "Boc cuc 2 cot bat doi xung (70% / 30%): Cot
 * chinh ben trai (70%) chua toan bo noi dung sau... Cot phu ben phai (30%)
 * duoc ghim co dinh khi cuon (Sticky Right Panel) chua the tom tat trang thai,
 * thong tin nguoi phu trach va cac nut hanh dong chinh (CTA)."
 *
 * Bang data toc do cao + slide-over chi tiet ben phai.
 *
 * Backend lo pham vi (BOLA guard) va chi tra SĐT da che trong danh sach, nen
 * frontend khong tu loc va khong co khoi tao du lieu gia.
 */

/** Cac chip loc nhanh (docs/07 §7.4). */
type FilterKey = "all" | "new" | "sla" | "counter" | "mine";

const FILTERS: { key: FilterKey; label: string }[] = [
  { key: "all", label: "Tất cả" },
  { key: "new", label: "Mới tiếp nhận" },
  { key: "sla", label: "Sắp quá hạn SLA" },
  { key: "counter", label: "Không nghe máy" },
  { key: "mine", label: "Đang chăm sóc" },
];

/** So gioi han hien thi thi, dung de phan trang client-side trong mot trang. */
const PAGE_SIZE = 50;

export function LeadsWorkspacePage() {
  const [filter, setFilter] = useState<FilterKey>("all");
  const [search, setSearch] = useState("");
  const [selectedId, setSelectedId] = useState<string | null>(null);

  const leadsQuery = useLeads(PAGE_SIZE);
  const statusesQuery = useStatuses();

  const leads = useMemo(() => leadsQuery.data ?? [], [leadsQuery.data]);

  /** Mau hien thi theo trang thai, lay tu backend. */
  const statusColors = useMemo(() => {
    const map = new Map<string, string>();
    for (const status of statusesQuery.data ?? []) {
      map.set(status.code, statusColor(status.display_color));
    }
    return map;
  }, [statusesQuery.data]);

  /** Ten hien thi theo trang thai. */
  const statusName = useMemo(() => {
    const map = new Map<string, string>();
    for (const status of statusesQuery.data ?? []) {
      map.set(status.code, status.name);
    }
    return map;
  }, [statusesQuery.data]);

  const visible = useMemo(() => {
    const needle = search.trim().toLowerCase();
    return leads.filter((lead) => {
      if (needle !== "") {
        const haystack = `${lead.alias_name} ${lead.source_code} ${lead.phone_masked}`.toLowerCase();
        if (!haystack.includes(needle)) {
          return false;
        }
      }
      switch (filter) {
        case "new":
          return lead.status === "MOI_TIEP_NHAN";
        case "sla":
          return lead.status === "KHONG_NGHE_MAY";
        case "counter":
          return lead.status === "KHONG_NGHE_MAY";
        case "mine":
          return lead.owner_user_id !== "";
        default:
          return true;
      }
    });
  }, [leads, filter, search]);

  const counts = useMemo(() => {
    return {
      all: leads.length,
      new: leads.filter((l) => l.status === "MOI_TIEP_NHAN").length,
      sla: leads.filter((l) => l.status === "KHONG_NGHE_MAY").length,
      counter: leads.filter((l) => l.status === "KHONG_NGHE_MAY").length,
      mine: leads.filter((l) => l.owner_user_id !== "").length,
    };
  }, [leads]);

  // Khi dang co bo loc con hieu luc, hien "Xoa bo loc" de thoat nhanh.
  const hasActiveFilter = filter !== "all" || search.trim() !== "";

  const clearFilters = (): void => {
    setFilter("all");
    setSearch("");
  };

  return (
    <div className="flex min-h-0 flex-col gap-5">
      {/* ---- PAGE HEADER ---- */}
      <header>
        <h1 className="text-page-title text-[var(--text-primary)]">
          Không gian làm việc Sales
        </h1>
        <p className="text-body-comfortable mt-1 text-[var(--text-muted)]">
          Lead trong phạm vi quyền của bạn. SĐT trong danh sách đã che.
        </p>
      </header>

      {/* ---- THANH CONG CU: TIM KIEM + LOC + SAP XEP ---- */}
      <div className="flex flex-col gap-3">
        <div className="flex flex-wrap items-center gap-2">
          {/* O tim kiem tuc thoi (Instant Search). */}
          <div className="min-w-[14rem] flex-1">
            <Input
              type="search"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder="Tìm tên gọi nhớ, nguồn hoặc SĐT…"
              aria-label="Tìm lead"
              iconLeft={<Icon name="search" size={15} />}
              size="md"
            />
          </div>

          {/* Nut bo loc nang cao. */}
          <button
            type="button"
            className="inline-flex h-[var(--button-height-md)] items-center gap-2 rounded-[var(--radius-control)] border border-[var(--border-strong)] px-3 text-body-comfortable text-[var(--text-secondary)] transition-colors hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
          >
            <Icon name="filter" size={15} />
            Bộ lọc
          </button>
        </div>

        {/* Chip loc nhanh — "1 cham + so luong". */}
        <div className="flex flex-wrap items-center gap-1.5">
          {FILTERS.map((item) => {
            const active = filter === item.key;
            return (
              <button
                key={item.key}
                type="button"
                onClick={() => setFilter(item.key)}
                aria-pressed={active}
                className={[
                  "inline-flex h-7 items-center gap-1.5 rounded-[var(--radius-pill)] border px-2.5",
                  "text-body-compact transition-colors duration-[var(--duration-fast)]",
                  active
                    ? "border-[var(--accent)] bg-[var(--accent)] font-medium text-[var(--accent-contrast)]"
                    : "border-[var(--border-subtle)] bg-[var(--bg-surface)] text-[var(--text-secondary)] hover:border-[var(--border-strong)] hover:text-[var(--text-primary)]",
                ].join(" ")}
              >
                {item.label}
                <span className="numeric opacity-70">
                  {counts[item.key as keyof typeof counts]}
                </span>
              </button>
            );
          })}

          {/* Chip loc dang ap dung — xoa nhanh bang 1 cham. */}
          {hasActiveFilter ? (
            <button
              type="button"
              onClick={clearFilters}
              className="inline-flex h-7 items-center gap-1 rounded-[var(--radius-pill)] border border-[var(--border-subtle)] bg-[var(--bg-subtle)] px-2.5 text-body-compact text-[var(--text-muted)] transition-colors hover:text-[var(--text-primary)]"
            >
              <Icon name="x" size={12} />
              Xóa bộ lọc
            </button>
          ) : null}
        </div>
      </div>

      {/* ---- BO CUC 2 COT: 70% NOI DUNG / 30% INSPECTOR ---- */}
      <div className="flex min-h-0 flex-col gap-4 lg:flex-row">
        {/* Cot chinh — bang du lieu. */}
        <Card padding="none" className="min-w-0 flex-1 overflow-hidden">
          {leadsQuery.isPending ? (
            <SkeletonRegion label="Đang tải danh sách lead">
              <SkeletonTable rows={10} columns={5} />
            </SkeletonRegion>
          ) : leadsQuery.isError ? (
            <EmptyState
              title="Không tải được danh sách lead"
              description="Có thể kết nối mạng bị gián đoạn hoặc phiên đăng nhập đã hết hạn."
              icon={<Icon name="alert-circle" size={22} />}
              actionLabel="Thử lại"
              onAction={() => void leadsQuery.refetch()}
            />
          ) : visible.length === 0 ? (
            hasActiveFilter ? (
              <NoResultsState query={search} onClearFilters={clearFilters} />
            ) : (
              <EmptyState
                title="Chưa có lead nào"
                description="Khi khách hàng mới được gán, lead sẽ xuất hiện tại đây."
                icon={<Icon name="inbox" size={22} />}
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
                      Tên gọi nhớ
                    </th>
                    <th
                      scope="col"
                      className="text-table-head px-3 py-2 text-[var(--text-muted)]"
                    >
                      SĐT
                    </th>
                    <th
                      scope="col"
                      className="text-table-head px-3 py-2 text-[var(--text-muted)]"
                    >
                      Nguồn
                    </th>
                    <th
                      scope="col"
                      className="text-table-head px-3 py-2 text-[var(--text-muted)]"
                    >
                      Trạng thái
                    </th>
                    <th
                      scope="col"
                      className="text-table-head px-3 py-2 text-[var(--text-muted)]"
                    >
                      Cập nhật
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {visible.map((lead) => (
                    <LeadRow
                      key={lead.id}
                      lead={lead}
                      color={statusColors.get(lead.status) ?? "var(--neutral)"}
                      name={statusName.get(lead.status) ?? lead.status}
                      selected={lead.id === selectedId}
                      onSelect={() => setSelectedId(lead.id)}
                    />
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </Card>

        {/* Cot phu — inspector chi tiet, ghim co dinh khi cuon. */}
        {selectedId !== null ? (
          <div className="w-full shrink-0 lg:w-[30%] lg:min-w-[22rem] lg:max-w-[26rem]">
            <div className="lg:sticky lg:top-[calc(var(--topbar-height)+1.5rem)]">
              <LeadInspector leadId={selectedId} onClose={() => setSelectedId(null)} />
            </div>
          </div>
        ) : null}
      </div>
    </div>
  );
}

/** Mot dong lead trong bang. */
function LeadRow({
  lead,
  color,
  name,
  selected,
  onSelect,
}: {
  lead: LeadListItem;
  color: string;
  name: string;
  selected: boolean;
  onSelect: () => void;
}) {
  return (
    <tr
      onClick={onSelect}
      tabIndex={0}
      onKeyDown={(e) => {
        if (e.key === "Enter" || e.key === " ") {
          e.preventDefault();
          onSelect();
        }
      }}
      className={[
        "cursor-pointer border-b border-[var(--border-subtle)] transition-colors",
        selected
          ? "bg-[var(--accent-soft)]"
          : "hover:bg-[var(--bg-hover)]",
      ].join(" ")}
    >
      <td className="px-3 py-2">
        <span className="text-body-comfortable text-[var(--text-primary)]">
          {lead.alias_name}
        </span>
      </td>
      <td className="numeric px-3 py-2 text-[var(--text-secondary)]">
        {lead.phone_masked}
      </td>
      <td className="px-3 py-2">
        <span className="text-body-compact text-[var(--text-secondary)]">
          {lead.source_code}
        </span>
      </td>
      <td className="px-3 py-2">
        <span
          className="inline-flex items-center gap-1.5 text-body-compact"
          style={{ color }}
        >
          <span
            aria-hidden="true"
            className="inline-block size-1.5 shrink-0 rounded-full"
            style={{ backgroundColor: color }}
          />
          {name}
        </span>
      </td>
      <td className="px-3 py-2 text-body-compact text-[var(--text-muted)]">
        {relativeTime(lead.updated_at)}
      </td>
    </tr>
  );
}

/**
 * Inspector chi tiet lead (docs/07 §7.4).
 *
 * Ba tab: ghi chu & nhat ky cham soc, thong tin mo rong, thong tin giao dich.
 *
 * Day la noi nhan vien cap 6 lam viec voi data cua minh: xem so dien thoai tho,
 * doi trang thai, sua ten goi nho va ghi chu cham soc — tat ca deu nam o day.
 */
function LeadInspector({
  leadId,
  onClose,
}: {
  leadId: string;
  onClose: () => void;
}) {
  const [tab, setTab] = useState<"timeline" | "info" | "deal">("timeline");
  const leadQuery = useLead(leadId);
  const activitiesQuery = useLeadActivities(leadId);
  const statusesQuery = useStatuses();

  const lead = leadQuery.data;

  return (
    <Card padding="none" className="overflow-hidden">
      <div className="p-5">
        <div className="flex items-start justify-between gap-3">
          <div className="min-w-0">
            <h2 className="text-section truncate text-[var(--text-primary)]">
              {lead?.alias_name ?? "Đang tải…"}
            </h2>
            <p className="numeric mt-0.5 text-body-comfortable text-[var(--text-secondary)]">
              {lead?.phone ?? lead?.phone_masked ?? "—"}
            </p>
            {lead?.source_code !== undefined ? (
              <p className="mt-1 text-body-compact text-[var(--text-muted)]">
                Nguồn: {lead.source_code}
              </p>
            ) : null}
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label="Đóng chi tiết"
            className="shrink-0 rounded-[var(--radius-control)] p-1.5 text-[var(--text-muted)] transition-colors hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
          >
            <Icon name="x" size={15} />
          </button>
        </div>

        {lead !== undefined ? (
          <LeadActions
            lead={lead}
            statuses={statusesQuery.data ?? []}
            onChanged={() => {
              void leadQuery.refetch();
            }}
          />
        ) : null}
      </div>

      <Tabs
        items={[
          { key: "timeline", label: "Nhật ký" },
          { key: "info", label: "Thông tin mở rộng" },
          { key: "deal", label: "Giao dịch" },
        ]}
        active={tab}
        onChange={(key) => setTab(key as typeof tab)}
        className="px-3"
      />

      <div className="scrollbar-slim max-h-[60vh] overflow-auto p-5">
        {tab === "timeline" ? (
          <Timeline leadId={leadId} items={activitiesQuery.data ?? []} />
        ) : tab === "info" ? (
          <InfoPanel info={lead?.info ?? {}} />
        ) : (
          <EmptyState
            title="Chưa có giao dịch"
            description="Lead chưa phát sinh cọc/mua nạp hoặc mở tài khoản nào."
            icon={<Icon name="file-text" size={20} />}
          />
        )}
      </div>
    </Card>
  );
}

/**
 * Thanh thao tac cua nhan vien tren lead dang mo.
 *
 * Gom ba thao tac ma nhan vien can moi ngay: doi trang thai, sua ten goi nho va
 * ghi chu cham soc. Mot trong ba thao tac doi trang thai co the tra ve loi
 * "bam qua som" khi la trang thai dem — thong bao do day la thong bao loi cua
 * backend, khong phai loi cua he thong.
 */
function LeadActions({
  lead,
  statuses,
  onChanged,
}: {
  lead: LeadDetail;
  statuses: Status[];
  onChanged: () => void;
}) {
  const changeStatus = useChangeLeadStatus();
  const updateLead = useUpdateLead();
  const addNote = useAddNote();

  const [alias, setAlias] = useState(lead.alias_name);
  const [note, setNote] = useState("");

  // Lead doi thi khoi tao lai o du lieu moi (alias moi nua).
  useEffect(() => {
    setAlias(lead.alias_name);
  }, [lead.id, lead.alias_name]);

  const [error, setError] = useState<string | null>(null);
  const [ok, setOk] = useState<string | null>(null);

  const activeStatuses = statuses.filter((s) => s.is_active);

  const baoLoi = (err: unknown): void => {
    setOk(null);
    setError(err instanceof Error ? err.message : "Thao tác thất bại");
  };

  const doiTrangThai = async (code: string): Promise<void> => {
    setError(null);
    setOk(null);
    try {
      const res = await changeStatus.mutateAsync({ leadId: lead.id, statusCode: code });
      setOk(res.counter_label !== "" ? res.counter_label : res.status_name);
      onChanged();
    } catch (err) {
      baoLoi(err);
    }
  };

  const luuAlias = async (): Promise<void> => {
    setError(null);
    setOk(null);
    if (alias === lead.alias_name) {
      return;
    }
    try {
      await updateLead.mutateAsync({
        leadId: lead.id,
        version: lead.version,
        alias_name: alias,
      });
      setOk("Đã lưu tên gợi nhớ");
      onChanged();
    } catch (err) {
      baoLoi(err);
    }
  };

  const guiChu = async (): Promise<void> => {
    setError(null);
    setOk(null);
    const noiDung = note.trim();
    if (noiDung === "") {
      return;
    }
    try {
      await addNote.mutateAsync({ leadId: lead.id, note: noiDung });
      setNote("");
      setOk("Đã ghi chú");
    } catch (err) {
      baoLoi(err);
    }
  };

  return (
    <div className="mt-4 flex flex-col gap-4 border-t border-[var(--border-subtle)] pt-4">
      {/* ---- DOI TRANG THAI ---- */}
      <section className="flex flex-col gap-2">
        <label
          htmlFor={`status-${lead.id}`}
          className="text-body-compact font-medium text-[var(--text-secondary)]"
        >
          Đổi trạng thái
        </label>
        <select
          id={`status-${lead.id}`}
          value={lead.status}
          disabled={changeStatus.isPending}
          onChange={(e) => {
            void doiTrangThai(e.target.value);
          }}
          className="h-[var(--button-height-md)] rounded-[var(--radius-control)] border border-[var(--border-subtle)] bg-[var(--bg-subtle)] px-2.5 text-body-comfortable text-[var(--text-primary)] disabled:opacity-50"
        >
          {activeStatuses.map((s) => (
            <option key={s.code} value={s.code}>
              {s.name}
            </option>
          ))}
        </select>
      </section>

      {/* ---- TEN GOI NHO ---- */}
      <section className="flex flex-col gap-2">
        <label
          htmlFor={`alias-${lead.id}`}
          className="text-body-compact font-medium text-[var(--text-secondary)]"
        >
          Tên gợi nhớ
        </label>
        <div className="flex gap-2">
          <Input
            id={`alias-${lead.id}`}
            value={alias}
            onChange={(e) => {
              setAlias(e.target.value);
            }}
            placeholder="Nhập tên gợi nhớ"
          />
          <Button
            size="md"
            variant="secondary"
            loading={updateLead.isPending}
            onClick={() => {
              void luuAlias();
            }}
          >
            Lưu
          </Button>
        </div>
      </section>

      {/* ---- GHI CHU CHAM SOC ---- */}
      <section className="flex flex-col gap-2">
        <label
          htmlFor={`note-${lead.id}`}
          className="text-body-compact font-medium text-[var(--text-secondary)]"
        >
          Ghi chú chăm sóc
        </label>
        <textarea
          id={`note-${lead.id}`}
          value={note}
          rows={3}
          onChange={(e) => {
            setNote(e.target.value);
          }}
          onKeyDown={(e) => {
            // Ctrl+Enter la thao tac luu nhanh, theo khung thiet ke §7.4.
            if (e.ctrlKey && e.key === "Enter") {
              e.preventDefault();
              void guiChu();
            }
          }}
          placeholder="Ghi lại kết quả gọi, nội dung trao đổi…"
          className="rounded-[var(--radius-control)] border border-[var(--border-subtle)] bg-[var(--bg-subtle)] p-2.5 text-body-comfortable text-[var(--text-primary)] placeholder:text-[var(--text-muted)]"
        />
        <Button
          size="md"
          variant="primary"
          loading={addNote.isPending}
          onClick={() => {
            void guiChu();
          }}
        >
          Ghi chú
        </Button>
      </section>

      {error !== null ? (
        <p className="text-body-compact text-[var(--danger)]" role="alert">
          {error}
        </p>
      ) : null}
      {ok !== null ? (
        <p className="text-body-compact text-[var(--status-success)]" role="status">
          {ok}
        </p>
      ) : null}
    </div>
  );
}

/**
 * Dong thoi gian cham soc, moc theo `lead_activities`.
 *
 * Ghi chu cua nhan vien nam o dau danh sach, phan con lai la dong thoi gian
 * bat bien. Noi dung ghi chu hien trong `detail.note`.
 */
function Timeline({
  leadId,
  items,
}: {
  leadId: string;
  items: {
    action: string;
    actor_user_id: string;
    detail: Record<string, unknown>;
    created_at: string;
  }[];
}) {
  const addNote = useAddNote();
  const [note, setNote] = useState("");
  const [error, setError] = useState<string | null>(null);

  const guiChu = async (): Promise<void> => {
    setError(null);
    const noiDung = note.trim();
    if (noiDung === "") {
      return;
    }
    try {
      await addNote.mutateAsync({ leadId, note: noiDung });
      setNote("");
    } catch (err) {
      setError(err instanceof Error ? err.message : "Ghi chú thất bại");
    }
  };

  return (
    <div className="flex flex-col gap-4">
      {/* ---- O NHAP GHI CHU ---- */}
      <div className="flex flex-col gap-2">
        <textarea
          value={note}
          rows={2}
          onChange={(e) => {
            setNote(e.target.value);
          }}
          onKeyDown={(e) => {
            // Ctrl+Enter la thao tac luu nhanh.
            if (e.ctrlKey && e.key === "Enter") {
              e.preventDefault();
              void guiChu();
            }
          }}
          placeholder="Ghi chú chăm sóc (Ctrl+Enter để lưu)"
          className="rounded-[var(--radius-control)] border border-[var(--border-subtle)] bg-[var(--bg-subtle)] p-2.5 text-body-comfortable text-[var(--text-primary)] placeholder:text-[var(--text-muted)]"
        />
        <Button
          size="sm"
          variant="primary"
          loading={addNote.isPending}
          onClick={() => {
            void guiChu();
          }}
        >
          Ghi chú
        </Button>
        {error !== null ? (
          <p className="text-body-compact text-[var(--danger)]" role="alert">
            {error}
          </p>
        ) : null}
      </div>

      {items.length === 0 ? (
        <EmptyState
          title="Chưa có hoạt động"
          description="Mọi thay đổi trạng thái và ghi chú chăm sóc sẽ xuất hiện tại đây."
          icon={<Icon name="activity" size={20} />}
        />
      ) : (
        <ol className="flex flex-col border-l border-[var(--border-subtle)] pl-5">
          {items.map((item, index) => (
            <li key={`${item.created_at}-${index}`} className="relative pb-5 last:pb-0">
              <span
                aria-hidden="true"
                className="absolute -left-[25px] top-1.5 inline-block size-2 rounded-full bg-[var(--accent)]"
              />
              <p className="text-body-comfortable font-medium text-[var(--text-primary)]">
                {item.action}
              </p>
              <p className="text-body-compact mt-0.5 text-[var(--text-muted)]">
                {item.actor_user_id === "" ? "Hệ thống" : item.actor_user_id} ·{" "}
                {formatDateTime(item.created_at)}
              </p>
              {/* Noi dung ghi chu tach rieng, de doc doc lap voi cac truong ky thuat. */}
              {typeof item.detail.note === "string" && item.detail.note !== "" ? (
                <p className="mt-1.5 rounded-[var(--radius-control)] bg-[var(--bg-subtle)] p-2.5 text-body-comfortable text-[var(--text-secondary)]">
                  {item.detail.note}
                </p>
              ) : null}
              {Object.keys(item.detail)
                .filter((key) => key !== "note")
                .length > 0 ? (
                <ul className="mt-1.5 flex flex-col gap-0.5">
                  {Object.entries(item.detail)
                    .filter(([key]) => key !== "note")
                    .map(([key, value]) => (
                      <li
                        key={key}
                        className="text-body-compact text-[var(--text-secondary)]"
                      >
                        <span className="text-[var(--text-muted)]">{key}: </span>
                        <span className="numeric">
                          {typeof value === "object"
                            ? JSON.stringify(value)
                            : String(value)}
                        </span>
                      </li>
                    ))}
                </ul>
              ) : null}
            </li>
          ))}
        </ol>
      )}
    </div>
  );
}

/** Bang kho - gia tri cho thong tin mo rong. */
function InfoPanel({ info }: { info: Record<string, unknown> }) {
  const entries = Object.entries(info);
  if (entries.length === 0) {
    return (
      <EmptyState
        title="Không có thông tin mở rộng"
        description="Lead này chưa có thuộc tính bổ sung nào được ghi nhận."
        icon={<Icon name="info" size={20} />}
      />
    );
  }
  return (
    <dl className="flex flex-col gap-2">
      {entries.map(([key, value]) => (
        <div
          key={key}
          className="flex justify-between gap-3 border-b border-[var(--border-subtle)] pb-2"
        >
          <dt className="text-body-comfortable text-[var(--text-muted)]">{key}</dt>
          <dd className="numeric text-body-comfortable text-right text-[var(--text-primary)]">
            {typeof value === "object" ? JSON.stringify(value) : String(value)}
          </dd>
        </div>
      ))}
    </dl>
  );
}
