# 07. FRONTEND, DESIGN SYSTEM & UI BLUEPRINT

**Pham vi:** Giai doan 1 (Web App) - buoc chi tiet hoa Part 10 cua yêu cầu nghiệp vụ
**Doi tuong:** Frontend Lead, UI Engineer, Product Designer, QA UI

---

## 1. KIEN TRUC FRONTEND WEB

### 1.1. Cong nghe chon dung

| Hang muc | Cong nghe | Ly do |
|---|---|---|
| Core | React 19 + TypeScript 5.x + Vite | Build nhanh, type safety |
| Cau truc | Feature-Sliced Design (FSD) | `app/ pages/ widgets/ features/ entities/ shared/` |
| Entry points | 2 bundle rieng: `admin` + `crm` | Strict Identity Separation (Pillar 1) |
| Routing | TanStack Router (file-based) | Type-safe routes, code splitting |
| Server state | TanStack Query v5 | Cache + invalidate theo WS event |
| Tables | TanStack Table v8 + TanStack Virtual | 10k+ dong, 60fps |
| UI kit | Tailwind CSS v4 + shadcn/ui (Radix) | Design Tokens tuy chinh, a11y |
| Tree/Diagram | React Flow (`@xyflow/react`) | Org Tree + Distribution Studio |
| Charts | Apache ECharts | Funnel, ROI, Ad Spend |
| Form | React Hook Form + Zod | Validate tien, dung chuan |
| Realtime | Native WebSocket + Zustand | Auto-reconnect, namespace multiplexing |
| i18n | react-i18next (vi-VN / en-US) | Text tieng Viet co dau |
| Test | Vitest + React Testing Library + Playwright | Unit + E2E |
| PWA | vite-plugin-pwa | Offline shell + notification badge |

### 1.2. Cau truc thu muc FSD

```text
src/
├── app/                     # Bootstrap, providers, router, global styles
│   ├── providers/           # Query, WS, Theme, Auth, Toast
│   └── styles/              # Tailwind entry + design tokens
├── pages/                   # Route-level screens (thin, chi compose widgets)
│   ├── crm/                 # Business Portal pages
│   └── admin/               # System Admin Portal pages
├── widgets/                 # Composite UI blocks
│   ├── app-shell/           # Sidebar + Topbar + Drawer host
│   ├── data-table/          # TanStack Table wrapper + virtual scroll
│   ├── org-tree-canvas/     # React Flow org tree
│   ├── distribution-studio/ # 3-column policy editor + simulator
│   ├── lead-drawer/         # Slide-over chi tiet Lead
│   ├── pool-arena/          # Bang kho so + quota banner
│   └── notification-center/# Inbox 2 cot
├── features/                # Self-contained business actions
│   ├── auth/  invite/  leads/  pool-claim/  distribution/
│   ├── notification/  audit-inspector/  ocr-capture/
├── entities/                # Domain models + API hooks + types
│   ├── user/  org-tree/  lead/  pool/  policy/  notification/
└── shared/                  # ui/ lib/ api/ config/ hooks/ assets/
```

**Quy tac:** `shared` KHONG import tu `entities`/`features`. `features` KHONG import tu `widgets`.
Chi `app` duoc import `pages` + `widgets`.

### 1.3. TanStack Router: route tree theo capability

```ts
// pages/crm/routeTree.gen.ts (sinh tu file-based routing)
export const Route = createRootRoute({
  beforeLoad: async ({ context }) => {
    // 1. Chua dang nhap -> redirect login
    if (!context.auth) throw redirect({ to: '/login' });
    // 2. Token het han -> refresh, fail -> logout
    if (context.auth.isExpired) await context.auth.refresh();
    // 3. Portal sai -> 403 (System Admin khong vao duoc CRM Portal)
    if (context.auth.portal !== 'crm') throw redirect({ to: '/unauthorized' });
  },
});
```

Route tree chi khai bao route **tinh**; route **dong** (vi du `/crm/distribution`) duoc sinh dong tu
`ui_capability_manifest` (xem muc 4) - khong hard-code `if (level === 1)` trong component.

---

## 2. DESIGN SYSTEM - DESIGN TOKENS

### 2.1. Bang mau sac (Light / Dark / Admin Dark-first)

| Token group | CRM Portal (Light) | CRM Portal (Dark) | Admin Portal (Dark-first) | Dung de |
|---|---|---|---|---|
| `surface-bg` | `#F8FAFC` | `#0B1120` | `#090D16` | Nen man hinh |
| `surface-card` | `#FFFFFF` | `#111827` | `#111625` | The card |
| `primary` | `#1E40AF` | `#3B82F6` | `#7C3AED` | CTA, menu dang chon |
| `primary-hover` | `#1E3A8A` | `#2563EB` | `#8B5CF6` | Hover |
| `accent-gold` | `#D97706` | `#F59E0B` | `#F59E0B` | Doanh thu MXV, VIP, hoa hong |
| `accent-danger` | `#DC2626` | `#EF4444` | `#DC2626` | Security Crimson (Admin), canh bao |
| `border` | `#E2E8F0` | `#1F2937` | `#1E2436` | Hairline 1px |
| `text-primary` | `#0F172A` | `#F1F5F9` | `#E2E8F0` | Chu chinh |
| `text-muted` | `#64748B` | `#94A3B8` | `#94A3B8` | Chu phu |
| `status-success` | `#10B981` | `#10B981` | `#10B981` | Active / Nap tien |
| `status-warning` | `#F59E0B` | `#F59E0B` | `#F59E0B` | Cho duyet / SLA sap qua han |
| `status-danger` | `#EF4444` | `#EF4444` | `#EF4444` | Qua han / Nghi viec / Khoa |
| `status-info` | `#0EA5E9` | `#0EA5E9` | `#0EA5E9` | Dang cham soc / Dang lien he |
| `status-neutral` | `#64748B` | `#64748B` | `#64748B` | Kho so (masked) |
| `diff-added` | - | - | `#06B6D4` | JSON Diff (Admin) |

**Quy tac phan biet moi truong:** 2 portal dung 2 accent identity khac nhau (Cobalt vs Violet).
Khong bao gio cho phep dung chung 1 `primary` token giua 2 bundle.

### 2.2. Typography

| Token | Font | Size / Weight | Dung de |
|---|---|---|---|
| `font-sans` | Inter (fallback Plus Jakarta Sans) | - | UI, tieng Viet |
| `font-mono` | JetBrains Mono | - | So lieu tai chinh |
| `text-page-title` | sans | 20px / 600 | Tieu de trang |
| `text-section` | sans | 15px / 600 | Tieu de section |
| `text-table-head` | sans | 11px / 600 / UPPERCASE / tracking 0.05em | Header bang |
| `text-body-compact` | sans | 13px | Che do Compact (Sales) |
| `text-body-comfortable` | sans | 14px | Che do Comfortable (Quan ly) |
| `text-numeric` | mono + `tabular-nums` | 13px | SĐT, Mã NV, tiền, lot, SLA countdown |

**Bat buoc `font-variant-numeric: tabular-nums` cho:** so dien thoai, ma nhan vien, ma tai khoan
MXV/CQG, so tien coc/mua khoa hoc/ky quy, so lot, dong ho dem nguoc SLA, cooldown kho so.

```css
/* tailwind v4 - @theme */
@theme {
  --font-sans: "Inter", "Plus Jakarta Sans", system-ui, sans-serif;
  --font-mono: "JetBrains Mono", ui-monospace, monospace;
  --text-body-compact: 0.8125rem;   /* 13px */
  --text-body-comfortable: 0.875rem; /* 14px */
}
@utility numeric {
  font-family: var(--font-mono);
  font-variant-numeric: tabular-nums;
  letter-spacing: -0.01em;
}
```

### 2.3. Spacing, Radius, Elevation

- Base unit: `4px` -> `8 / 12 / 16 / 20 / 24 / 32`
- Radius: Card `10px` (`rounded-xl`), Button/Input `6px` (`rounded-md`), Badge `9999px` (`rounded-full`)
- Elevation: KHONG dung shadow nang. Layer 1 = border 1px. Layer 2 (Drawer/Modal) = shadow `0 8px 24px rgba(0,0,0,0.12)`.
  Bang mat do cao dung hairline, khong drop shadow.

### 2.4. Density Switcher

| Mode | Chieu cao dong bang | Padding | Font | Luu trong |
|---|---|---|---|---|
| `compact` | 36px | 8px 12px | 13px | `localStorage` + `user.preferences` |
| `comfortable` | 46px | 12px 16px | 14px | `localStorage` + `user.preferences` |

```ts
// shared/config/density.ts
export const DENSITY_ROW_HEIGHT = { compact: 36, comfortable: 46 } as const;
export const DENSITY_FONT_SIZE  = { compact: 13, comfortable: 14 } as const;
```

### 2.5. Token phai sinh tu Backend (Design Token Sync)

`statuses.display_color` va `statuses.sort_order` la **duy nhat** nguon su that cho mau sac trang thai.
Frontend KHONG hard-code mapping ten trang thai -> mau. Backend tra `status_color` hex kem DTO.

---

## 3. GLOBAL APPLICATION SHELL

### 3.1. Bo cuc tong the

```text
+----------------------------------------------------------------------+
| [CONDITIONAL BANNER] Bao tri luc 23:00 hom nay (Con 04:12:30) [Chi tiet]|
+------------+---------------------------------------------------------+
| APEX       | TOP HEADER BAR (56px - Sticky)                         |
| [CRM/ADMIN]| [hamburger] CEO Mien Bac > Khoi KD 1 > Phong KD 2      |
|            |      [ Tim nhanh SĐT / Ma NV / Lenh (Ctrl+K) ]        |
|            |   [Kho: 7/10] [bell 12] [chat*] [theme] [avatar]    |
|            +---------------------------------------------------------+
| LEFT       | MAIN WORKSPACE CANVAS                                  |
| SIDEBAR    | +---------------------------------------------------+ |
| 240px /   | | PAGE HEADER + ACTION TOOLBAR                       | |
| 64px      | +--------------------------+------------------------+ |
|            | | PRIMARY CONTENT AREA    | SLIDE-OVER DRAWER     | |
| - Tong quan| | (virtualized table /    | (480-600px)           | |
| [KINH DOANH]|  React Flow canvas /     | - Doi trang thai 1 cham| |
| - Data cua toi| KPI grid)               | - Modal nhap tien      | |
| - Kho so  | |                          | - Timeline lich su     | |
| - Khach hang MXV|                       | - Ghi chu tung Sale    | |
| - Phan bo *| +--------------------------+------------------------+ |
| [TO CHUC & MKT]                                                 |
| - Cay to chuc / Duyet nhan su / Marketing & HH                  |
| [HE THONG]  - Thong bao (12) / Nhat ky (Ops) / Cai dat          |
+------------+-----------------------------------------------------+
* Menu "Phan bo Data" tu dong AN HOAN TOAN neu cap tren khoa.
```

### 3.2. Quy tac an/hien menu (Capability-Driven Navigation)

Sidebar **khong** dung `if/else` theo level. Backend tra `ui_capability_manifest` (muc 4).

| Khoi chuc nang | Menu duoc thay |
|---|---|
| Sales (L6) | Tong quan ca nhan, Data cua toi, Kho so, Khach hang cua toi, Hoa hong ca nhan, Thong bao |
| Marketing | Tong quan MKT, Quan ly Nguon & Webhook, Import Data, Chien dich & Chi phi Ad Spend, Phieu chuyen doi, So cai Hoa hong 3 Nguon, Thong bao |
| HR | Cay to chuc, Hang doi Duyet Nhan su (Buoc 2), Ho so & Vong doi nhan su, Bang luong & Tong hop hoa hong, Thong bao. **KHONG** co Data/Kho so/Khach hang |
| Ops | Giam sat Nhat ky (Audit log nhanh CEO), Hang doi Tranh chap & Ngoai le, Kiem soat Chat luong (QA), Quan ly Dong bang nhan data, Thong bao |
| Hanh chinh | Danh ba nhan su co ban, Quan ly Tai san (SIM/Thiet bi/Cho ngoi), Danh sach Thu hoi tai san, Thong bao |

**Rule:** Menu cha duoc render khi `manifest.can(PERMISSION)` true **VA** khong bi khoa boi policy
(`POLICY_LOCKED_BY_ANCESTOR` -> an hoan toan, khong chi readonly).

### 3.3. Command Palette (Ctrl+K / Cmd+K)

Global, mo tu bat ky man hinh. 4 nguon tim kiem:

1. Lead trong pham vi quyen (`GET /api/v1/search/leads?q=`) - chi tra `alias_name` + `phone_masked`
2. Ma nhan vien (`GET /api/v1/directory/lookup?employee_code=`)
3. Man hinh chuc nang (theo manifest)
4. Hanh dong nhanh: "Them data moi", "Mo Kho so", "Tao link moi", "Xuat bao cao"

```ts
// features/command-palette/model.ts
export type CommandItem =
  | { kind: 'lead'; id: string; label: string; hint: string; maskedPhone: string }
  | { kind: 'employee'; id: string; label: string; hint: string }
  | { kind: 'navigation'; id: string; label: string; href: string }
  | { kind: 'action'; id: string; label: string; run: () => void };
```

**Rang buoc bao mat:** Ket qua tim kiem Lead **luon** chi hien `phone_masked`. Khong bao gio render
so dien thoai tho tu ket qua search, ke ca khi user la cap quan ly.

---

## 4. UI CAPABILITY MANIFEST (Backend-driven)

### 4.1. Schema

```json
{
  "portal": "crm",
  "user": {
    "id": "uuid",
    "level": 5,
    "level_code": "L5",
    "department_function": "SALES",
    "org_path": "t1.d2.b3.p4.g5",
    "employee_code": "APX-000182"
  },
  "navigation": [
    { "key": "leads.mine",   "label": "Data cua toi",  "href": "/crm/leads",     "icon": "users" },
    { "key": "pool.leads",   "label": "Kho so",        "href": "/crm/pool",      "icon": "inbox" },
    { "key": "distribution", "label": "Phan bo Data",  "href": "/crm/distribution", "icon": "shuffle" },
    { "key": "lead.detail",  "label": "Chi tiet Lead", "href": "/crm/leads/:id", "icon": "file" }
  ],
  "permissions": {
    "lead.read.own": true,
    "lead.read.branch": true,
    "pool.claim": true,
    "distribution.configure": false,
    "sla.rule.configure": false
  },
  "locked_sources": [
    { "source_id": 12, "source_name": "Facebook BMDTHH", "reason": "POLICY_LOCKED_BY_ANCESTOR" }
  ],
  "feature_flags": {
    "INTERNAL_MESSAGING": false,
    "OCR_BIEND_LAI": true,
    "WEBGPU_CHARTS": true
  },
  "density": "compact",
  "pool_quota": { "used": 7, "limit": 10, "cooldown_until": null }
}
```

### 4.2. Contract API

| Endpoint | Method | Muc dich | Cache |
|---|---|---|---|
| `/api/v1/session/manifest` | GET | Tra manifest day du (nav + permissions + flags + quota) | TanStack Query, stale 60s |
| `/api/v1/session/refresh` | POST | Refresh manifest khi policy doi (co the gap 30s) | `queryClient.invalidateQueries(['manifest'])` |

**Cache busting khi policy doi:** Backend phat WS event `crm.policy.updated` -> frontend invalidate manifest.
Neu WS disconnected, polling fallback moi 60s.

### 4.3. Feature Flags

- Nguon su that: `system_feature_flags` (global) + `org_node_feature_flags` (theo nhanh).
- Frontend chi doc, KHONG bao gio ghi.
- Flag `INTERNAL_MESSAGING` = false trong Phase 1 -> an Icon Slot tren Topbar (van giu cho Phase 3).

---

## 5. REALTIME CLIENT (WebSocket multiplexing)

### 5.1. Protocol

Mot ket noi duy nhat moi tab, nhieu `namespace`:

```json
{
  "namespace": "pool",
  "type": "lead.claimed",
  "payload": { "pool_item_id": "uuid", "claimed_by": "uuid" }
}
```

| Namespace | Event | Payload | Tac dong UI |
|---|---|---|---|
| `pool` | `lead.claimed` | `{pool_item_id, claimed_by}` | Xoa dong kho so ngay (Live Eviction) |
| `pool` | `pool.quota.updated` | `{used, limit, cooldown_until}` | Update progress bar + dong nut Nhan so |
| `notify` | `notification.created` | `{id, category, title, priority}` | Badge chuong + toast |
| `notify` | `notification.digest` | `{id, summary, count}` | Toast tong hop (300 lead -> 1 thong bao) |
| `notify` | `notification.read_count` | `{by_category}` | Update badge theo danh muc |
| `auth` | `session.revoked` | `{reason}` | Dang xuat ngay (HR chuyen INACTIVE) |
| `auth` | `approval.status_changed` | `{user_id, status}` | Stepper ho so -> Dashboard (khong can F5) |
| `policy` | `crm.policy.updated` | `{scope_org_path}` | Invalidate manifest + reload policy |
| `chat` | (reserved) | - | Phase 3 |

**WebTransport** (HTTP/3) la mac dinh; **WebSocket** la fallback tu dong.
Khong mo them socket thu 2 cho tung feature.

### 5.2. Auto-reconnect (Zustand)

```ts
// shared/api/ws-client.ts
const MAX_BACKOFF_MS = 30_000;

export function useRealtime() {
  const setStatus = useRealtimeStore((s) => s.setStatus);

  useEffect(() => {
    let ws: WebSocket | null = null;
    let attempt = 0;
    let closed = false;

    const connect = () => {
      if (closed) return;
      ws = new WebSocket(wsUrl());
      ws.onopen = () => { attempt = 0; setStatus('connected'); };
      ws.onclose = () => {
        setStatus('reconnecting');
        // Exponential backoff + jitter
        const delay = Math.min(1000 * 2 ** attempt, MAX_BACKOFF_MS) + Math.random() * 250;
        attempt += 1;
        setTimeout(connect, delay);
      };
      ws.onmessage = (e) => dispatchToNamespace(JSON.parse(e.data));
    };

    connect();
    return () => { closed = true; ws?.close(); };
  }, []);
}
```

**Reconnect = bat buoc re-sync:** Sau khi reconnect, client **phai** goi lai
`GET /api/v1/session/manifest` + `GET /api/v1/pool/leads?cursor=` de bu kien mat
(cac event trong thoi gian offline). Khong co co che nay thi UI se lech trang thai.

### 5.3. TanStack Query integration

```ts
// features/pool/model.ts
export function usePoolLeads(cursor?: string) {
  return useQuery({
    queryKey: ['pool', 'leads', cursor],
    queryFn: () => api.get('/pool/leads', { params: { cursor } }),
    staleTime: 15_000,
    placeholderData: keepPreviousData,
  });
}

// features/pool/model.ts - realtime -> invalidate
useRealtimeEvent('pool', 'lead.claimed', ({ pool_item_id }) => {
  queryClient.setQueryData(['pool', 'leads'], (old) => removeItem(old, pool_item_id));
});
```

---

## 6. HIGH-VELOCITY TABLES

### 6.1. Wrapper chuan

```tsx
// widgets/data-table/DataTable.tsx
interface DataTableProps<T> {
  data: T[];
  columns: ColumnDef<T>[];
  rowHeight: 36 | 46;          // tu Density Switcher
  onRowClick?: (row: T) => void;
  isLoading?: boolean;
  emptyState?: ReactNode;
  stickyHeader?: boolean;
}

export function DataTable<T>({ data, columns, rowHeight, ... }: DataTableProps<T>) {
  const table = useReactTable({ data, columns, getCoreRowModel: getCoreRowModel() });
  const rows = table.getRowModel().rows;

  return (
    <div className="overflow-auto" style={{ maxHeight: 'calc(100vh - 220px)' }}>
      <table className="w-full border-separate border-spacing-0">
        <thead className={stickyHeader ? 'sticky top-0 z-10' : ''}>
          {table.getHeaderGroups().map((hg) => (
            <tr key={hg.id}>
              {hg.headers.map((h) => (
                <th key={h.id} className="h-9 border-b border-border bg-card
                    text-table-head text-left px-3 text-muted-foreground">
                  {flexRender(h.column.columnDef.header, h.getContext())}
                </th>
              ))}
            </tr>
          ))}
        </thead>
        <tbody>
          {rows.map((row) => (
            <tr key={row.id}
                style={{ height: rowHeight }}
                onClick={() => onRowClick?.(row.original)}
                className="cursor-pointer border-b border-border/60 hover:bg-muted/50">
              {row.getVisibleCells().map((cell) => (
                <td key={cell.id} className="px-3 align-middle">
                  {flexRender(cell.column.columnDef.cell, cell.getContext())}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
```

### 6.2. Virtual scroll (TanStack Virtual)

```tsx
const rowVirtualizer = useVirtualizer({
  count: rows.length,
  getScrollElement: () => scrollRef.current,
  estimateSize: () => rowHeight,     // 36 | 46
  overscan: 12,
});
```

**Van de:** Virtual scroll + `<table>` khong khop nhau. Dung 2 phuong an:
- **(A) Phong an chuan:** `<div>` grid thay the `<table>` (moi row la 1 `div` grid), dung khi can virtualization that su.
- **(B) Phong an nhe:** Render theo **chunk** (`useInfiniteQuery` + `useVirtualizer` theo page) - moi chunk 200 dong,
  chi render chunk dang xem + 1 chunk ke tiep. Payload nho hon, don gian hon, dung cho 100k dong.

**Khuyen nghi Phase 1: phuong an B** (chunk + virtualize trong chunk), vi du lieu 100k dong
va API co keyset pagination san.

### 6.3. Ban co dinh (Sticky) & Cot ghim

| Bang | Cot ghim | Ghi chu |
|---|---|---|
| Data cua toi | Cot 1 (Ten goi nho) | `position: sticky; left: 0` |
| Kho so | Cot 1 (SDT masked) | Khong bao gio scroll nganh |
| Audit Log | Cot 1 (Thoi gian) | Click mo Drawer JSON Diff |
| Phan bo (Holding Queue) | Cot 1 (Ten) | |

### 6.4. Keyboard navigation

| Phim | Hanh dong |
|---|---|
| `Ctrl+K` | Command Palette |
| `j` / `k` | Xuong / len 1 dong (focus bang con tro) |
| `x` | Chon/deselect dong |
| `Enter` | Mo Slide-over chi tiet |
| `Ctrl+Enter` | Luu ghi chu (trong Drawer) |
| `Esc` | Dong Drawer / Modal |
| `?` | Mo phim tat nhanh |

---

## 7. SCREEN BLUEPRINT (8 man hinh trong yeu)

### 7.1. Man hinh 1 - Cong Dang nhap phan tach (Dual Auth Entry)

**Business Portal (`crm.apexfintech.vn`)**

- Minimal, sang trong, **1 nut duy nhat**: `[G] Dang nhap / Dang ky bang Google`.
- Truyen `?invite=<token>`:
  - Render the xac nhan **truoc** khi bam Google:
    *"Ban dang dang ky gia nhap: **Phong Kinh doanh 02 - Khoi KD Mien Bac** (Nguoi moi: Nguyen Van A - Truong phong)"*.
  - Validate token truoc (GET `/api/v1/invites/{token}/preview`) - het han / het luot -> bao loi ngay.
- Sau dang nhap lan dau, tai khoan dang cho duyet (`PENDING_DEPT_APPROVAL` / `PENDING_HR_APPROVAL` / `PENDING_ADMIN`):
  - Man hinh **Stepper 3 buoc** cho biet ho so dung o ai duyet.
  - Tu chuyen sang Dashboard khi duyet xong qua WS `auth.approval.status_changed` (khong can F5).

**System Admin Portal (`admin-crm.apexfintech.vn`)**

- Nen toi Obsidian, bien bao mau tim `Admin Violet`.
- Buoc 2: **2FA bat buoc** (TOTP / Passkey / WebAuthn).
- Khong co duong dan dang ky tu do - chi Admin cap cao tao.

```tsx
// features/auth/pages/LoginPage.tsx (Business)
export function LoginPage() {
  const { inviteToken } = useSearchParams();
  const { data: preview, isError } = useInvitePreview(inviteToken);

  return (
    <AuthLayout portal="crm">
      {preview && (
        <InviteConfirmCard
          orgNodeName={preview.org_node_name}
          inviterName={preview.inviter_name}
          expiresAt={preview.expires_at}
        />
      )}
      <GoogleOAuthButton
        // Token 1 lan dung -> server tra issue ticket -> bind google_sub
        inviteToken={inviteToken}
        disabled={!!inviteToken && isError}
      />
    </AuthLayout>
  );
}
```

### 7.2. Man hinh 2 - Studio Cay To chuc 6 cap (Org Tree Canvas)

**Bo cuc 3 phan:**

1. **Thanh cong cu** (56px, sticky): Tim theo Ma NV/Ten, Loc theo Khoi chuc nang, Chuyen doi *Cay* / *Bang phan cap*, Zoom.
2. **Canvas vo han** (giua): React Flow. Node = 1 the, canh = quan he. WebGPU khi > 500 node.
3. **Panel cau hinh nhanh** (phai, 400px, slide): Mo khi chon 1 node.

**The Org Node Card:**

```tsx
<OrgNodeCard
  node={node}
  accent={FUNCTION_COLOR[node.department_function]}  // Sales xanh, Marketing tim,
                                                     // HR xanh ngoc, Ops cam, Hanh chinh xam
  badge={<LevelBadge level={node.level} />}           // L1 CEO -> L5 Nhom
  manager={{ avatar: node.manager.avatar_url, name: node.manager.full_name, code: node.manager.employee_code }}
  headcount={node.active_headcount}
  isBootstrap={node.tree_bootstrap_mode}
/>
```

**Quick actions trong panel phai (theo `manifest.permissions`):**

| Action | Dieu kien |
|---|---|
| `+ Tao Link moi cho nhanh nay` | `level <= 4` (L1-L4) |
| `Cau hinh Pham vi Kho so` | `distribution.configure` hoac `pool.scope.configure` |
| `Cau hinh Bat/Tat Thong bao & co Chat (Phase 3)` | `notification.policy.configure` |
| `Dieu chuyen / Thang giam cap / Ban giao data` | `hr.manage` |

**Bang phan cap (alternative view):** TanStack Table phan cap, expand/collapse, cot `Action` = cac quick action.

### 7.3. Man hinh 3 - Studio Phan bo Data & Khoa Xuyen tang

```text
+--------------------+----------------------------------------------+------------------+
| COL 1 (280px)     | COL 2 - Cau hinh quy tac                   | COL 3 - Mo phong|
| Nguon Data        |                                              | (Rust WASM)      |
|                    | [Chia deu (Round-Robin)]                    |                  |
| - Facebook BMDTHH | [Ty le vong lap (Weighted SWRR)]             | Nhap: "10 data  |
|   [KHOA]          | [Chia thu cong]                             | tiep theo"       |
| - Zalo OA         | [Xuyen tang toi cap dich (Passthrough)]    |                  |
| - Google Forms    |                                              | Ket qua:         |
| - Nguon cua toi   | +-- Target level: [L5 - Truong nhom v]       | 1 -> Ban Mi Bac  |
|                    | +-- Cac cap trung gian bi KHOA (L2,L3,L4) | 2 -> Ban Mi Bac  |
| [+ Tao nguon]     | +-- Cho phep cap dich tu chia tu dong: [x]  | 3 -> Phong KD 1  |
|                    |                                              | ...              |
|                    | Bang nhanh con:                             |                  |
|                    | | Nhanh | Trong so | [pause] |             |                  |
|                    | | Ban MB | 1 | ... |                      |                  |
+--------------------+----------------------------------------------+------------------+
```

**Khi bat Xuyen tang:** he thong tu dong to sang cac cap trung gian, them trang thai
`Bị khoa & An quyen phan bo` (badge xam + icon khoa), hien 1 cong tac *"Cho phep cap dich
tu bat chia tu dong cho nhanh vien hay ep chia thu cong"*.

**Mo phong SWRR (Rust WASM):**

```ts
// features/distribution/simulator/model.ts
import init, { simulate_distribution } from '@apex/core-wasm';

export async function simulateSWRR(
  targets: { node_id: string; weight: number }[],
  count: number,
) {
  await init();                       // khoi tao 1 lan, cache module
  // Rust nhận weight theo node_id (KHONG theo index) - khop server
  return simulate_distribution(JSON.stringify(targets), count);
}
```

**Quan trong:** Thuật toan SWRR phai co **cung 1 source of truth** voi server (`apex-domain-rs`).
WASM chi la ban bien dich cua cung crate -> khong bao gio viet lai thuat toan o JS.

### 7.4. Man hinh 4 - Workspace Sales (My Leads) & Slide-over chi tiet

**Thanh loc (chip 1 cham + so luong):**

```
[Tat ca 128] [Moi tiep nhan 12] [Sap qua han SLA 3] [Khong nghe mayy 7]
[Dang cham soc 21] [Da hoc BMDTHH 9]
                                  [+ Them data ca nhan] [Import Excel / Sheets] [Quan ly Webhook]
```

**Bang data toc do cao** (TanStack Table + Virtual):

| Cot | Noi dung | Ghi chu |
|---|---|---|
| Ten goi nho & Nguon | `alias_name` + chip nguon | Cot ghim trai |
| SDT | `numeric` + nut copy 1 cham | Copy ra clipboard, KHONG hien trong UI tooltip |
| Trang thai | Badge + mau tu `status_color` | Backend tra mau |
| Dem nguoc SLA | `Còn 42p` (cam) / `Còn 2 ngày` (xanh) | monospace tabular |
| Ghi chu gan nhat | text truncate 1 dong | |
| Cap nhat luc | relative time | |

**Slide-over Drawer (560px, ben phai):**

- **Header co dinh:** ten goi nho (edit inline), SDT co lon `numeric`, nguon, nut `[Tra ve Kho so]`.
- **Quick Status Grid:**
  - Bam `Khong nghe mayy` -> nhan tu dong nhay `Khong nghe mayy - Lan 1` -> `Lan 2` -> `Lan 3`.
  - Neu bam qua nhanh (< `min_interval_minutes`), nut hien **tooltip dem nguoc** den het thoi gian cho phep.
  - Bam trang thai chuyen doi khach hang -> mo **Modal Ghi nhan Giao dich**:
    - Vung **keo-tha anh bien lai** -> WebGPU OCR (`onnxruntime-web`) tu doc va dien san So tien (co tick xac nhan).
    - Form: So tien (`numeric`, `NUMERIC(18,2)`), Ma TK MXV/CQG, Ghi chu.
    - Luu -> toast *"Da chuyen khach hang sang Danh sach Khach hang Giao dich!"*.
- **3 Tab duoi:**
  1. **Ghi chu & Nhat ky Cham soc (Timeline)** - o nhap ghi chu o tren (`Ctrl+Enter` de luu), ben duoi la dong thoi gian bat bien.
  2. **Thong tin Mo rong (`info` JSONB)** - render thanh cap `Nhan - Gia tri`, KHONG dump JSON thu.
  3. **Thong tin Giao dich** - chi hien khi da phat sinh coc/mua nap.

**Timeline render tu `lead_activities` (append-only):**

```tsx
type TimelineItem = {
  activity_type: 'NOTE' | 'STATUS_CHANGE' | 'ASSIGN' | 'CLAIM_POOL' | 'RETURN_POOL'
                  | 'SLA_RECLAIM' | 'REIMPORT' | 'TRANSFER';
  actor_user_id: string | null;   // null = SYSTEM
  counter_step: number | null;
  note_content: string | null;
  created_at: string;
};
```

### 7.5. Man hinh 5 - Kho so Zero-Leakage (Data Pool Arena)

**Banner han muc (sticky top):**

```tsx
<PoolQuotaBanner
  used={quota.used}
  limit={quota.limit}
  cooldownUntil={quota.cooldown_until}
  onExpire={() => queryClient.invalidateQueries(['pool', 'quota'])}
/>
```

- `< limit`: thanh tien do `7 / 10 data`, nut `[Nhan so ngay]` active.
- `= limit`: thanh chuyen mau ho phach, dong ho dem nguoc **server** `Da cham han muc - Mo khoa nhan so sau: 54:18`,
  tat ca nut `[Nhan so]` khoa tam thoi.
- **Backend van chan 429** neu co nguoi goi API truc tiep - UI khoa chi la lop phong thu thu 2.

**Bang kho so:**

- Cot SDT **luon** la `phone_masked` tu backend (`098****412` hoac `**********`).
- Nut `[Nhan so ngay]`: bam thanh cong -> dong chuyen mau xanh trong `0.5s`, toast
  *"Da nhan so `0987 654 412` - Mo ngay de goi!"` + nut mo Slide-over.
- **Tranh chap 1 mili-giayy:** nhan WS `pool.lead.claimed` -> dong do mo ngay + truot khoi bang
  + nhan nho *"Vua co nguoi nhan"*.
- Loc: pham vi kho (Kho Nhom toi / Kho Phong / Kho Ban / Kho Khoi / Toan cong ty) - chi nhung muc
  ma `pool_access_scopes` cho phep.

### 7.6. Man hinh 6 - Marketing Growth & So cai Hoa hong 3 Nguon

**Tab 1 - Nguon, chien dich & Ad Spend:**
- Tao nguon -> sinh `Webhook URL` + `Secret Key` + nut `Test Webhook`.
- Dong bo Google Sheets tu dong.
- Nhap `ad_spend` theo ngay -> he thong tu tinh `CPL`, `Chi phi/Khach hoc BMDTHH`, `CAC Chuyen sau`, `ROI`.

**Tab 2 - Phieu chuyen doi (ECharts):**
`Tong Lead -> Nghe mayy -> Hoc BMDTHH -> Coc/Mua Chuyen sau -> Mo TK MXV -> Nap tien & Giao dich Lot`.

**Tab 3 - So cai Hoa hong 3 Nguon:** 3 the tong hop lon tren cung:

1. **Tuyen dung noi bo** - danh sach nhan su dang ky qua link tuyen dung cua MKT do + tien do KPI.
2. **Khach dat chuan (CPA)** - dem tu dong khach tu nguon MKT dat dieu kien hoc/coc/mo TK/nap tien.
3. **Doanh so (Revenue Share / Rebate)** - % phi / so lot cua tep khach gan ma nguon MKT.

Bang sao ke chi tiet tung but toan ben duoi: ma tham chieu, cong thuc ap dung, trang thai
`Tam tinh / Da duyet / Da chi tra`; loc theo thang; xuat doi soat (CSV).

### 7.7. Man hinh 7 - Cong Quan tri He thong (Admin Portal)

1. **Trinh Xay dung Trang thai & Luat SLA:**
   - Keo-tha sap xep thu tu trang thai, chon mau, bat co `Tu dong tang bac (Lan 1,2,3)` + `Thoi gian toi thieu chong spam`.
   - **Luật tu dong theo thoi gian (Visual Rule Cards):**
     - `NEU` trang thai `Khong nghe mayy (Lan 1)` `VA` khong cap nhat qua `1 Gio` -> `THUC HIEN: [Gui thong bao nhac Sales]`
     - `NEU` trang thai `Khong nghe mayy (Lan 1)` `VA` khong cap nhat qua `24 Gio` -> `THUC HIEN: [Tu dong day ve Kho Nhom] + [Tru 50 diem an]`
   - Luu -> `status_sla_rules.actions` (JSONB) + `status_sla_rules.duration_seconds`.
2. **Trinh kham pha Nhat ky Audit (ClickHouse):**
   - Tim nhanh: khoang thoi gian, tai khoan, Ma NV, cay CEO, hanh dong, ID ban ghi, IP.
   - Bo loc nhanh **"Canh bao Bao mat (403 / BOLA / 429)"**.
   - Bam 1 dong -> Drawer **Visual JSON Diff** 2 cot: *Truoc khi thay doi* (do) vs *Sau khi thay doi* (xanh/cyan).
3. **Trung tam Phat Thong bao & Bao tri:**
   - Soan thong bao toan he thong (Markdown), hen lich bao tri -> banner dem nguoc tren moi man hinh.
   - Cau hinh ma tran bat/tat thong bao mac dinh toan cuc.

### 7.8. Man hinh 8 - Trung tam Thong bao (`/notifications`)

```text
+---------------------------+--------------------------------------+
| FILTER RAIL (280px)       | DETAIL PANEL                         |
| [Tat ca (12)]             | [Tieu de thong bao]                   |
| [Chua doc (5)]            | [Noi dung / summary]                 |
| - Data (3)                |                                      |
| - Luong (1)               | [Nut hanh dong: Mo danh sach]        |
| - Cong ty (0)             |                                      |
| - SLA (1)                 |                                      |
|                           |                                      |
| [Danh dau da doc tab nay] |                                      |
| [Doc tat ca]              |                                      |
|                           |                                      |
| [Tab cau hinh thong bao]  |                                      |
+---------------------------+--------------------------------------+
```

- Thong bao bao tri / bat buoc: vien mau cam/do o mep trai.
- Tab con **Cau hinh Thong bao** chia 2 khu vuc:
  - (a) *Cai dat ca nhan cua toi* (Tat thoi / Am thanh / Chuong / Web push).
  - (b) *Chinh sach thong bao cho tuyen duoi* (chi Admin & cap quan ly): bat/tat
    *"Co data moi cho chia thu cong"* va     *"Da tu dong chia data"* cho cap duoi.

---

## 8. ACCESSIBILITY & PERFORMANCE

### 8.1. Accessibility (WCAG 2.1 AA)

| Yeu cau | Cach thuc hien |
|---|---|
| Focus visible | `:focus-visible` ring 2px `primary`, khong bao gio `outline: none` khong thay the |
| Keyboard navigation | Tat ca Drawer/Modal trap focus (Radix Dialog); Escape dong |
| Mau khong phai tin hieu duy nhat | Moi trang thai co **text + mau + icon** (VD badge SLA: mau + text "Qua han") |
| Do phan gia | Toan bo text >= 4.5:1, text lon >= 3:1 |
| Screen reader | Bang co `scope="col"`, icon-only button co `aria-label`, live region cho toast |
| Reduced motion | `@media (prefers-reduced-motion: reduce)` -> tat animation |
| Zoom | Layout khong vo khi zoom 200% (dung rem cho kich thuoc) |

### 8.2. Performance Budget (Web)

| Chi so | Muc tieu | Cach do |
|---|---|---|
| LCP | < 2.0s | Lighthouse, mang 4G nhanh |
| INP | < 200ms | Lighthouse / CrUX |
| CLS | < 0.1 | Lighthouse |
| Bundle JS (initial route) | < 250KB gzip | `vite-bundle-visualizer` trong CI |
| Route chunk | < 120KB gzip | TanStack Router auto code-split |
| Ban 10k dong | 60fps scroll | TanStack Virtual + chunk |
| Drawer mo | < 100ms | Prefetch data khi hover dong |

**Quy tac:** Khong dung thu vien nang > 50KB gzip neu khong can. Chart (ECharts) va React Flow
duoc `lazy()` + `Suspense`, chi load khi mo man hinh tuong ung.

---

## 9. PHASE 3 READINESS (Messaging - Hooks da san)

Theo yêu cầu nghiệp vụ §9.2, Frontend Phase 1 **phai** chu bi san:

| Hook | Vi tri | Trang thai Phase 1 |
|---|---|---|
| `FEATURE_FLAGS.INTERNAL_MESSAGING` | Manifest | `false` |
| Icon Slot chat tren Topbar | `app-shell/topbar` | Render `<ChatSlot />` rong, an khi flag off |
| Right Collapsible Drawer | `app-shell/drawer-host` | Reserve 1 slot, dung chung Drawer host |
| WS namespace `chat` | `shared/api/ws-client` | Da khai bao trong protocol, chua handler |
| `GET /api/v1/directory/lookup?employee_code=` | `entities/user` | Endpoint ton tai (chi tra user_id, employee_code, full_name, avatar, title, org_node_name) |

**Khong mo them socket thu 2** khi bat Chat - dung chung 1 ket noi, tach namespace.

---

## 10. CHECKLIST FRONTEND

- [ ] Vite + React 19 + TS strict, 2 entry points (`admin`, `crm`)
- [ ] FSD folder structure + ESLint boundary rule (shared khong import features)
- [ ] TanStack Router + Query v5 + Zustand
- [ ] Tailwind v4 + shadcn/ui + design tokens (Light/Dark/Admin)
- [ ] `font-variant-numeric: tabular-nums` cho toan bo so lieu tai chinh
- [ ] Density Switcher (compact 36px / comfortable 46px) luu server + localStorage
- [ ] `ui_capability_manifest` + route dong theo capability (khong hard-code level)
- [ ] Command Palette `Ctrl+K` (Lead masked, Ma NV, man hinh, hanh dong)
- [ ] WebSocket namespace multiplexing + auto-reconnect + **re-sync** sau reconnect
- [ ] TanStack Table + Virtual, cot ghim, chunk pagination (keyset cursor)
- [ ] Slide-over Lead Drawer 560px + Quick Status Grid + counter "Khong nghe mayy 1/2/3" + spam cooldown
- [ ] Modal Ghi nhan Giao dich + WebGPU OCR bien lai (fallback nhap tay)
- [ ] Timeline bat bien tu `lead_activities`
- [ ] Pool Arena: quota banner dong ho dem nguoc server + Live Eviction + masked SDT
- [ ] Org Tree Canvas (React Flow) + quick action panel
- [ ] Distribution Studio 3 cot + **WASM SWRR simulator** (cung source of truth voi server)
- [ ] Notification Center 2 cot + tab cau hinh 3 tang
- [ ] Admin Portal: Status & SLA Rule Builder, Audit Inspector + JSON Diff, Broadcast & Maintenance
- [ ] Command Palette / shortcuts / a11y WCAG AA / performance budget
- [ ] E2E Playwright: luong dang ky -> duyet -> active; claim kho so; passthrough

---

**Version:** v1.0
**Last Updated:** 28 Nov 2026
**Status:** Bo sung cho yêu cầu nghiệp vụ Phan 10




