# NHAT KY PHIEN 20: HOAN THIEN HE THONG VA CHAY THU

- Ngay: 2026-12-01
- Trang thai: Hoan tat
- Pham vi: Hoan tat API Giai doan 1 (IAM, Leads, Gateway BFF, Notify), sua loi ky thuat, chay toan he thong bang tien trinh native, nap du lieu demo, kiem chung end-to-end.

## 1. Yeu cau cua nguoi dung

### Luot 1

`build bi treo rat lau, hay cai thien lai bang phuong phap khac nhu k dung dcoker dung cach khac thay the,... Hoan thien toan bo he thong ban dau va tao cac tai khoan admin sau do khoi chay toan he thong de toi test`

**Y nghia da hieu:**
1. Docker build bi treo tren may dev. Can phuong phap chay khac: chi dung Docker cho ha tang du lieu, ung dung chay truc tiep.
2. Hoan tat toan bo API con thieu cua Giai doan 1 o 4 service Go.
3. Tao tai khoan admin + du lieu demo.
4. Khoi chay toan he thong de nguoi dung test.

**Viec phat sinh:** phai viet them script chay native, script nap du lieu qua API that, script kiem chung E2E.

### Luot 2 - 6

`tiep` (nhieu lan)

**Y nghia da hieu:** tiep tuc cac buoc con lai cua luot 1 theo thu tu uu tien.

## 2. Cach hieu va quyet dinh

### 2.1 Cach chay thay the Docker build

**Quyet dinh:** tach ha tang du lieu (PostgreSQL, Valkey, Kafka, ClickHouse) van chay trong Compose; 4 service Go, 4 crate Rust va Vite dev server chay truc tiep tren host.

**Ly do:** `docker build` cho app Go/Rust tren may dev treo. Build Go native la giay, Rust da co san binary, Vite dev server khong can build bundle. Ha tang du lieu thi Docker chay on dinh nen giu nguyen.

**Phuong an bi loai:** sua Docker daemon — khong kiem soat duoc nguyen nhan treo, va khong cho biet bao gio het.

### 2.2 Vì sao phai dung API that de nap du lieu demo

**Quyet dinh:** `scripts/seed-demo.ps1` goi HTTP API that cua Leads/IAM, khong ghi truc tiep vao PostgreSQL.

**Ly do:** quy tac du an cam "du lieu hard-code cho qua test". Ghi qua API dam bao du lieu di qua het đuong dan xac thuc, BOLA guard, quy tac nghiep vu (vd chuyen doi lead thanh khach hang). Du lieu sinh ra gan voi trang thai that cua he thong.

**Vai du ghi sai va cach sua:** co so du lieu bi FK chan, phai xoa theo thu tu dung va bo vo vong `leads.customer_id` <-> `customers.origin_lead_id` bang `UPDATE ... SET NULL` truoc khi xoa.

## 3. Ke hoach

| Buoc | Noi dung | Trang thai |
|---|---|---|
| 1 | Sua loi filter ngay `any` vs `*time.Time` | Hoan tat |
| 2 | Viet lai query phieu chuyen doi theo buoc cao nhat tung dat | Hoan tat |
| 3 | Sua `seed-demo.ps1` (field `status_code`, dung token dung chu lead) | Hoan tat |
| 4 | Nap lai du lieu demo, kiem chung so lieu phieu | Hoan tat |
| 5 | Them claim `email` vao token IAM de nhat ky kiem toan doc duoc | Hoan tat |
| 6 | Frontend: dropdown nguon data thay vi nhap tay | Hoan tat |
| 7 | Kiem chung UI thuc te tren trinh duyet | Hoan tat |
| 8 | Cap nhat skill 12, viet nhat ky phien | Hoan tat |
| 9 | Tach cong Gateway theo HTTP method | Hoan tat |
| 10 | Sua 3 loi frontend (basepath, sai cong, dang xuat) | Hoan tat |
| 11 | Dung chung 3 man hinh giua hai cong | Hoan tat |
| 12 | Seed `pool_access_scopes` + `pool_rate_limit_policies` | Hoan tat |
| 13 | Chan token phien lam viec khoi git | Hoan tat |
| 14 | Kiem chung lai toan bo he thong | Hoan tat |

## 4. Nhat ky thuc hien

### Buoc 1 - Sua loi filter ngay trong `Funnel` va `ListAdSpend`

**Suy nghi ky thuat:** phieu chuyen doi tra `total_leads = 0` trong khi database co 17 lead. Truy van SQL co dieu kien `AND l.created_at >= $2` — neu dieu kien duoc gan boi NULL thi so sanh NULL sinh NULL, dong khong match. Nghi do con tro nil duoc dong goi vao interface `any`, tao ra interface khac nil nen `q.From != nil` luon true.

**Kiem chung:** `FunnelQuery.From` va `To` khai bao kieu `any`; `ListAdSpend(..., from, to any)` cung vay. Service truyen `fromDate`/`toDate` kieu `*time.Time` — khi nil, interface van khac nil.

**Sua:** doi `any` -> `*time.Time` o `services/leads/internal/service/ports.go` (ca `FunnelQuery` va `ListAdSpend`), `services/leads/internal/repository/marketing.go`. Khi append vao `args` phai giai ma `*q.From` de truyen gia tri `time.Time` chu khong phai con tro.

**Lenh:** `cd services/leads && go build ./...` -> thanh cong.

### Buoc 2 - Viet lai query phieu chuyen doi

**Suy nghi ky thuat:** phieu van tra `reached_out = 16, learned = 7, deposited = 7` nhung `converted = 7` — cac buoc "hoc" va "coc" bang 0 truoc do. Ly do: lead da chuyen doi khach hang mang ma trang thai `DA_CHUYEN_DOI_KHACH_HANG`, khong thuoc nhom trang thai nao, nen bien mat khoi phieu.

**Phuong an:**
1. *Dem theo trang thai hien tai + ngoai le cho lead da chuyen doi* — nhan bi, khong phan bi duoc lead da hoc xong voi lead chi lien he.
2. *Dem theo lich su thao tac* (`lead_activities`, append-only, ghi `detail->>'to_status'` cho moi lan doi trang thai) — lay buoc cao nhat tung dat, phieu la dang luu tien nen moi buoc dem cac buoc thap hon.

**Chon phuong an 2.** Ly do: phieu chuyen doi la so luong "da di qua buoc", khong phai "dang o buoc". Lich su la nguon dung, khong bi bang thay doi trang thai hien tai lam mat dau vet.

**SQL:** CTE `lead_stage` lay `GREATEST` cua 3 nguon — max nhom trong `lead_activities` (action `DOI_TRANG_THAI`), nhom cua trang thai hien tai, va 3 neu `is_converted_customer`. Roi dem `stage >= 1 / >= 2 / >= 3`.

**Kiem chung truc tiep tren PostgreSQL:** ket qua `17 | 16 | 7 | 7 | 7` — dung voi du lieu mau (16 lead da lien he, 7 da hoc, 7 da coc, 7 da chuyen khach).

### Buoc 3 - Sua `scripts/seed-demo.ps1`

**Loi 1:** `PUT /api/v1/leads/{id}/status` tra 400 "invalid JSON" — script gui `{ status: ... }`, backend doi `status_code`.

**Loi 2:** `POST /api/v1/leads/{id}/convert` tra 404 khi `sale1` chuyen doi lead cua CEO. Nguyên nhân: BOLA guard — chi chu lead moi doi duoc trang thai/chuyen doi lead cua nguoi khac.

**Sua:** gui `{ status_code = $target }`; luu token tao lead vao `$leadTokens` va dung chung token do cho buoc chuyen doi.

### Buoc 4 - Nap lai du lieu demo

**Lenh:** `powershell -ExecutionPolicy Bypass -File scripts/seed-demo.ps1`

**Ket qua:** 35 doi tuong tao — 3 nguon data, 16 lead, 7 khach hang, 3 chien dich, 3 dong chi phi quang cao, 3 but toan hoa hong.

**Kiem chung funnel:** `total_leads=17, reached_out=16, learned=7, deposited=7, converted=7, total_spend=2250000, total_revenue=175000000, CPL=132352.94, CAC=321428.57, ROI=7777.78`.

### Buoc 5 - Them claim `email` vao access token

**Suy nghi ky thuat:** trinh duyet hien thi cot "Tai khoan" trong nhat ky kiem toan la `BUSINESS_USER` (ten loai actor) thay vi email. Truy van ClickHouse cho bi `actor_email` rong o 100% dong co nguoi goi that, chi dong co san `sale@kiemthu.apexfintech.test` co email. Nguyên nhuan: token khong mang email, `TokenClaims` cua IAM chi co `sub` (user_id), va Leads chi lay `actor_id`.

**Quyet dinh:** them claim `email` vao token IAM, doc claim do o `services/leads/internal/transport/httpapi/token.go`, gan vao `domain.Actor.Email`, ghi vao `ev.ActorEmail` o `telemetry.go`.

**Ly do khong sua tai gateway:** Gateway khong ghi `outbox_audit_events` (ranh giới so huu du lieu theo skill 03), va khong can email cho quyet dinh routing.

**Lenh:** `go build ./...` o `services/leads` va `services/iam` -> thanh cong. `go test ./...` -> iam 5 package ok, leads 3 package ok.

**Kiem chung:** `GET /api/v1/audit-logs` tra `"actor_email":"ceo@apex.test"`.

### Buoc 6 - Frontend: dropdown nguon data

**Suy nghi ky thuat:** form tao chien dich va nhap chi phi quang cao yeu cau nguoi dung nhap `source_id` la con so. Backend da co `GET /api/v1/lead-sources` (them o cac luot truoc) nhung frontend chua dung.

**Sua:** them hook `useLeadSources()` vao `web/src/entities/lead/api.ts`; `MarketingGrowthPage.tsx` chuyen o nhap ID thanh `select`, va cot bang hien thi ten nguon thay vi ma so.

**Gap:** hook tra danh sach rong thay vi loi man hinh khi backend tra 403 (nhan vien cap 6 khong xem duoc danh sach nguon).

### Buoc 7 - Kiem chung UI thuc te tren trinh duyet

**Lenh:** `browser_navigate` toi `http://127.0.0.1:5173/`, dang nhap `marketing@apex.test`.

**Ket qua:**
- Login thanh cong, chuyen huong ve `/`.
- Trang `/marketing`: dropdown "Nguon data" hien thi 3 ten nguon that; bang chien dich hien thi "Facebook Ads Qua Huong" thay vi `4`.
- Tab "Phieu chuyen doi": hien thi dung 7 buoc voi so lieu 17 / 16 / 7 / 7 / 7 / 0 / 0, CPL 132.352,94, CAC 321.428,57, ROI 7777.78%.

**Loi phat hien khi thu trang `/admin/audit` voi token marketing:** hien thi "Khong tra cuu duoc nhat ky. Ban co the chua co quyen audit.inspect." — dung thiet ke (Marketing khong co quyen audit).

**Linh do:** dang nhap `ceo@apex.test` thi tu chuyen huong `/admin/` (dung quy tac tach portal). Trang `/admin/audit` tai 828 dong nhat ky tu ClickHouse.

### Buoc 8 - Cap nhat skill 12 va nhat ky

Xem muc 7.

### Buoc 9 - Tach cong Gateway theo HTTP method

**Suy nghi ky thuat:** nguoi dung CRM cap quan ly (L2-L4) mo man hinh "Phan bo data"
o cong CRM, man hinh nay chi doc. Nhung route `/api/v1/distribution` va
`/api/v1/org-nodes` trong bang dinh tuyen cua Gateway deu gan `Portal: PortalAdmin`
⇒ backend tra 403.

**Phuong an:**
1. *Mo `GET` cho ca hai cong, giu ghi chi Admin.* Can them khai bao method vao
   bang dinh tuyen.
2. *Bo han ch Portal tren cac route nay.* Sai — thao tacc ghi chinh sach phan bo
   la cau hinh toan he thong, khong duoc lo sang cong nghiep vu.

**Chon phuong an 1.** Mo rong `RouteSpec` voi truong `Methods []string`, va
`Route.AllowsMethod(method)` kiem tra. `Router.Match(path, method)` bo sung tham
so method. Route khong khai bao `Methods` thi nhan moi method (giu nguyen hanh
vi cho phia sau).

**Sua:**
- `services/gateway-bff/internal/domain/route.go`: them `Methods []string` vao
  `Route`, them `AllowsMethod`.
- `services/gateway-bff/internal/domain/routing.go`: tach `/api/v1/org-nodes` va
  `/api/v1/distribution` thanh hai dong — dong `GET` khong gioi han cong, dong
  con lai gan `PortalAdmin`.
- `services/gateway-bff/internal/transport/httpapi/proxy.go`: truyen `r.Method`
  vao `router.Match`.

**Kiem chung:** build thanh cong. `go test ./...` cua gateway-bff xanh. Kiem
chung thuc te tren trinh duyet: `ceo@apex.test` vao `/admin/distribution` hien
bang chinh sach; `sale1@apex.test` vao `/crm/distribution` doc duoc, khong loi
403.

### Buoc 10 - Sua 3 loi frontend

Chi doc code khong lo ra loi nay; phai dung trinh duyet that.

**Loi 1 — link sidebar bi lap basepath.** Bam "Nhat ky kiem toan" trong cong
Admin ra `/admin/admin/audit`; ben cong CRM ra `/crm/crm/leads`.

*Nguyen nhan:* `NavigationFor` (IAM) tra `href` la duong dan day du tren trinh
duyet (`/admin/audit`). TanStack Router co `basepath: "/admin"` nen khi
`to="/admin/audit"` no ghi them basepath mot lan nua.

*Sua:* `Sidebar.tsx` them `toInternal(href)` loai `router.basepath` truoc khi
truyen vao `to`. Truong hop `href === base` thi tra `"/"`.

**Loi 2 — CEO dang nhap sai cong khong bi chan.** CEO vao `/crm/login` thi
dang nhap duoc va thay menu cua cong Admin, vi frontend khong so sanh manifest
voi cong dang mo.

*Sua:* tao hook `web/src/shared/hooks/usePortalRedirect.ts` nhan tham so `expected`
(`"crm"` hoac `"admin"`). Hook doc manifest, neu `manifest.portal !== expected` thi
`window.location.replace("/admin/" | "/crm/")`. Gan hook vao `AppShell` (CRM) va
`AdminShell` (Admin).

**Loi 3 — nut dang xuat khong chuyen trang.** `logout()` chi xoa token trong
`sessionStorage`, nguoi dung van o trang hien tai va thay man hinh trong.

*Sua:* `Topbar.tsx` goi `window.location.replace("/crm/login" | "/admin/login")`
sau khi `logout()` hoan tat. Duong dan chon theo `window.location.pathname`.

**Kiem chung:** `npm run build` va `npm run typecheck` khong loi. `npm test -- --run`
2 file / 12 test ok. Trinh duyet: xem tat ca menu item cua ca hai cong, khong con
duong dan lap basepath; dang nhap CEO vao `/crm/login` bi day sang `/admin/`;
bam "Dang xuat" ve dung trang dang nhup.

### Buoc 11 - Dung chung 3 man hinh giua hai cong

**Van de:** "Cay to chuc", "Marketing & Hoa hong" va "Trung tam thong bao" ton tai
o ca hai cong nhung code lai viet hai ban. Hai ban se lech nhau theo thoi gian.

*Sua:* chuyen 3 component vao `web/src/pages/shared/`, gan vao ca `router.ts`
va `router.admin.ts`. Backend loc pham vi du lieu theo quyen, nen mot component
phuc vu duoc ca hai cong.

**Luu y:** pham vi hien thi du lieu van khac nhau theo quyen (CEO thay toan bo
cay, nhan vien chi thay nhanh cua minh) — do backend quyet dinh, khong phai
frontend.

### Buoc 12 - Seed `pool_access_scopes` va `pool_rate_limit_policies`

**Van de:** `GET /api/v1/pool` tra 403 cho nhan vien sales. Do engine kho so Rust
doc hai bang cau hinh `pool_access_scopes` va `pool_rate_limit_policies` de gan
pham vi va han muc nhan. Hai bang nay khong co API public (la cau hinh noi bo),
nen script khong nap duoc qua HTTP.

*Sua:* `scripts/seed-demo.ps1` them muc 7 ghi truc tiep qua `psql`:
- `pool_access_scopes`: `OWN_TREE` cho nut goc (t1), `OWN_DEPT` cho nut Ban/Phong,
  `OWN_TEAM` cho nhom.
- `pool_rate_limit_policies`: `GLOBAL`, 10 luot nhan moi 3600 giay.
- Cap nhat 6 lead de `is_in_pool = true`, kem `pool_org_path` va
  `owner_user_id = NULL` (so trong kho, chua ai nhan).

**Kiem chung:** man hinh `/crm/pool` hien 3 so trong kho. `GET /api/v1/pool` voi
token cua `sale1@apex.test` tra 200 kem 3 item.

### Buoc 13 - Chan token cua phien lam viec khoi git

**Van de:** `git status` liet ke `.run/ceo_token.txt`, `.run/hr_token.txt`,
`.run/sale1_token.txt`, `.run/login.json` — la access token cua tai khoan demo.
Neu commit, token phai doi nhung van chay.

*Sua:* them `.run/` va `.tools/` vao `.gitignore`.

**Kiem chung:** `git check-ignore -v .run/ceo_token.txt .tools/protoc.zip` → ca hai
da bi ignore. `git status --short` khong con hien `.run/` va `.tools/`.

### Buoc 14 - Kiem chung lai toan bo he thong

| Lenh | Ket qua |
|---|---|
| `go test ./...` (iam, leads, notify, gateway-bff) | tat ca ok |
| `cargo test` (5 crate Rust, env tro toi ha tang that) | domain 13, routing 28, pool 27, sla 44, audit 26 — xanh |
| `cd web && npm run build` | thanh cong |
| `cd web && npm run typecheck` | khong loi |
| `cd web && npm test -- --run` | 2 file, 12 test ok |
| `scripts/verify-e2e.ps1` | 6 tai khoan dang nhap OK; 18 endpoint 200; tach cong theo method dung; logout -> 401 |
| `gitleaks detect --source . --no-banner` | 54 commit, khong phat hien secret |
| Trinh duyet | 2 cong, 18 man hinh, khong loi 403 tren man hinh doc |

## 5. Kiem chung

### 5.1 Kiem chung da pass

| Lenh | Ket qua |
|---|---|
| `go build ./...` (leads, iam) | thanh cong |
| `go test ./...` (iam) | 5 package ok |
| `go test ./...` (leads) | 3 package ok |
| `go test ./...` (notify, gateway-bff) | tat ca ok |
| `cargo test` (5 crate Rust, voi env DB/Valkey/ClickHouse that) | domain 13, routing 28, pool 27, sla 44, audit 26 — toan bo ok |
| `cd web && npm run build` | `tsc -b && vite build` thanh cong, 210 module |
| `cd web && npm run typecheck` | khong loi |
| `cd web && npm test -- --run` | 2 file, 12 test ok |
| `scripts/verify-e2e.ps1` | 6 tai khoan dang nhap OK; 18 endpoint 200; tach cong theo method dung (GD KD: GET 200 / POST 403); logout -> 401 |
| `scripts/seed-demo.ps1` | 35 doi tuong tao |
| `gitleaks detect --source . --no-banner` | 54 commit, khong phat hien secret |
| Trinh duyet | 2 cung, 18 man hinh; phieu chuyen doi 17/16/7/7/7; audit doc 963 dong; cay to chuc 8/8 nut; kho so 3 so |

> **Luu y ve lenh kiem chung Rust:** test tich hop can bien moi truong tro toi ha tang that
> (`POOL_TEST_DATABASE_URL`, `SLA_TEST_DATABASE_URL`, `ROUTING_TEST_DATABASE_URL`,
> `LEADS_TEST_DATABASE_URL`, `AUDIT_TEST_DATABASE_URL`, `*_VALKEY_URL`,
> `ROUTING_TEST_KAFKA_BROKERS`, `AUDIT_TEST_CLICKHOUSE_*`). Khong dat thi test panic
> ngay, khong phai test hong. Gia tri lay tu `infra/compose/.env` + port host.

### 5.2 Chua kiem chung

- **Docker image cho app**: van chua build duoc. He thong hien chay native.
- **Test E2E WebSocket** qua Nginx toi `/api/v1/ws/notify`.
- **Grafana dashboard** cho Gateway.
- **Nhanh deactivate/reactivate** cua IAM (co the xac nhan thu cong bang dev-login + `token_version`).
- **Refresh token xoan vong** — `session/refresh` hien chi lam moi phien trong Valkey.

## 6. Viec con lai va rui ro

### 6.1 Viec con lai

1. Test E2E WebSocket qua Nginx.
2. Grafana dashboard cho Gateway.
3. Dong goi app thanh Docker image.
4. Terraform / K8s manifests.
5. Refresh token xoan vong theo `yeucau.md` §5.6.

### 6.2 Rui ro

| Rui ro | Muc do | Ghi chu |
|---|---|---|
| `PortalFor` lap o 2 service | Thap | `gateway-bff/internal/transport/httpapi/token.go` va `iam/internal/domain/capability.go`. Phai sua ca hai khi doi quy tac |
| Hop dong `gw:tv:` chi bang quy uoc | Thap | Da ghi o skill 12 muc 2.2.1 va chu thich ca hai file `valkeycache` |
| Claim `email` trong token | Thap | Token cu khong co claim nay nen nhat ky cu van co `actor_email` rong. Khong phai loi |
| Reset du lieu demo | Thap | `seed-demo.ps1` khong idempotent theo duyet — chay lai se bao "trung SĐT" va bo qua |
| Bang cau hinh kho so go truc tiep qua `psql` | Thap | `pool_access_scopes` va `pool_rate_limit_policies` khong co API public. Script nay la noi duy nhat nap chung. Can chay lai neu database bi reset |
| Basepath cua TanStack Router | Trung binh | `basepath` vua la noi bo vua la duong dan browser. Pass `item.href` (duong dan day du) vao `to` se ra `/crm/crm/leads`. `Sidebar.tsx` loai basepath truoc khi truyen `to`. Khi them man hinh moi, phai kiem tra link khong lap basepath |

### 6.3 Cau hoi dang cho nguoi dung tra loi

Khong co cau hoi dang mo trong phiens nay.

## 7. Cap nhat trang thai he thong

### 7.1 Cap nhat `.ai/skills/12-trang-thai-he-thong.md`

- Muc 1.1: chuyen trang thai 4 service Go + web sang "Chay thay (native)".
- Muc 2.1: bo sung cac duong dan moi vao bang dinh tuyen cua Gateway (`/auth/dev`, `/session/logout`, `/session/refresh`, `/lead-sources`, `/customers`, `/audit-logs`, `/distribution/*`, `/marketing/*`, `/pool`). Sua lai cot "Cong" cho `/api/v1/org-nodes`, `/api/v1/distribution/*`, `/api/v1/pool` de phan anh co tach theo method. Them quyet dinh thiet ke ve `RouteSpec.Methods`.
- Muc 2.2: them endpoint IAM moi vao bang; them claim `email` vao danh sach claim.
- Muc 2.5 (moi): cach chay he thong bang tien trinh native — 4 script va bang cong chay.
- Muc 5.1 (viet lai): ma tran 18 man hinh cua ca hai cong, tach theo duong dan that tren trinh duyet.
- Muc 5.2 (moi): bang 3 loi frontend da sua.
- Muc 5.3 (moi): nguyen tac dung chung man hinh giua hai cong.
- Muc 7: dong 1 va 2 chuyen trang thai; them dong 9 (phieu chuyen doi) va 10 (con tro nil trong `any`); dong 8 chuyen "Da xu ly"; them dong 11 (tach cong theo method) va 12 (bang cau hinh kho so).
- Muc 8: viet lai danh sach viec con lai cho phu hop voi thuc te.
- Muc 9: them dong lich su phien 20 va 20b.

---

# PHIEN 21: SUA KENH WEBSOCKET, CHuyen huong cong, KIEM CHUNG LAI

- Ngay: 2026-12-01
- Trang thai: Hoan tat
- Pham vi: Phat hien va sua 3 loi that trong kenh thong bao thoi gian thuc (WebSocket), bo sung chuyen huong cong cho CRM, them kiem chung WebSocket vao script E2E.

## 1. Yeu cau cua nguoi dung

`tiepe` — tiep tuc cac buoc con lai cua phien 20. Viec con lai duoc ghi trong
skill 12 muc 8 la "Test E2E WebSocket qua Nginx toi `/api/v1/ws/notify`".

## 2. Loi phat hien

### 2.1 Kenh WebSocket chua BAO GIO chay duoc

Kiem chung bang raw socket (khong dung `curl`, vi `curl` giu ket noi mo sau khi
bắt tay thanh cong nen lenh khong ket thuc):

| Tang | Ket qua |
|---|---|
| Gateway :8080 | 401 `CHUA_XAC_THUC` — "Thieu token dang nhap" |
| Notify :8083 (truc tiep) | 401 `PHIEN_KHONG_HOP_LE` |

**Nguyen nhuan goc 1 — route bi boc middleware sai.**

`services/notify/internal/transport/httpapi/router.go` khai:

```go
mux.Handle("GET /api/v1/ws/notify", auth(http.HandlerFunc(h.WebSocket(hub))))
```

Middleware `requireAuth` lay token tu header `Authorization`. Nhung trinh duyet
**khong** duoc gui header tuy bien trong yeu cau WebSocket (RFC 6455 chi cho
phep mot so header dinh san). Handler `h.WebSocket` lay token tu query string
`?token=` — nhung handler do **khong bao gio** chay duoc, vi middleware da
tra 401 truoc.

**Nguyen nhuan goc 2 — `statusRecorder` thieu `http.Hijacker`.**

WebSocket upgrade can `http.Hijacker` de gianh quyen doc/ghi truc tiep tren
socket. `statusRecorder` (middleware ghi nhat ky truy cap) chi embed
`http.ResponseWriter`, nen khong phai `http.Hijacker`. Thu vien WebSocket tra
500 khi khong hijack duoc.

**Nguyen nhuan goc 3 — Gateway chi doc token tu header.**

`bearerToken(r)` trong Gateway doc `Authorization`. Route WebSocket phai doc
token tu query string. Gateway cung phai chuyen tiep nguyen ven query string
xuong duoi (no da lam bang `RawQuery`).

**Nguyen nhuan goc 4 — proxy Vite thieu `ws: true`.**

`web/vite.config.ts` khai `proxy: { "/api": { target, changeOrigin } }` nhung
khong bat `ws: true`, nen `http-proxy` khong nang cap connection len HTTP/2 cho
WebSocket. Trinh duyet keo WebSocket toi Vite khong bao gio duoc 101.

### 2.2 Access token bi ghi vao access log cua Nginx

Khi kiểm chung qua Nginx that, access log ghi nguyen query string:

```
"GET /api/v1/ws/notify?token=eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9..." 502
```

Day la access token cua nguoi dung nam trong log tren dia. Gateway va Notify
khong bi loi (chi ghi path da chuan hoa, khong ghi query string).

### 2.3 `usePortalRedirect` chua duoc goi trong `AppShell`

`AdminShell` goi `usePortalRedirect("admin")` nhung `AppShell` (cua cong CRM)
khong goi. Hieu qua: CEO dang nhap o `/crm/login` se bi giu nguyen trong bundle
CRM thay vi duoc day sang bundle Admin. Phat hien khi chay `npm run typecheck`:
`TS6133: 'usePortalRedirect' is declared but its value is never read`.

## 3. Thay doi da thuc hien

| File | Thay doi |
|---|---|
| `services/notify/internal/transport/httpapi/router.go` | Bo `auth()` khoi route WebSocket; handler tu xac minh token tu query |
| `services/notify/internal/transport/httpapi/middleware.go` | `statusRecorder` hien thuc `http.Hijacker` va `http.Flusher` |
| `services/notify/internal/transport/httpapi/websocket_test.go` | Moi: 2 test tich hop (bắt tay 101, tu choi token rong/hong) |
| `services/gateway-bff/internal/domain/route.go` | Them `Route.TokenInQuery` va ghi chu ly do |
| `services/gateway-bff/internal/domain/routing.go` | Them `RouteSpec.TokenInQuery`; route `/api/v1/ws` bat co nay |
| `services/gateway-bff/internal/transport/httpapi/token.go` | Them `queryToken` va `requestToken(r, route)` |
| `services/gateway-bff/internal/transport/httpapi/proxy.go` | Dung `requestToken` thay `bearerToken` |
| `services/gateway-bff/internal/domain/route_test.go` | Them `TestRouteWebSocketNhanTokenTrongQuery` |
| `web/vite.config.ts` | Bat `ws: true` cho proxy `/api` |
| `web/src/widgets/app-shell/AppShell.tsx` | Bo sung `usePortalRedirect("crm")` |
| `infra/docker/web/nginx.conf` | `access_log off` cho block `/api/v1/ws/` va `/ws/` |
| `scripts/verify-e2e.ps1` | Them muc 5: kiem chung WebSocket bang raw socket |

## 4. Ky thuc dung de kiem chung WebSocket

Khong dung `curl` de kiem chung WebSocket trong script: `curl` giu ket noi mo
sau khi bắt tay thanh cong (HTTP 101) nen lenh khong bao gio ket thuc. Script
dung `System.Net.Sockets.TcpClient` de gui raw HTTP request:

```
GET /api/v1/ws/notify?token=... HTTP/1.1
Host: 127.0.0.1:8080
Upgrade: websocket
Connection: Upgrade
Sec-WebSocket-Version: 13
Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==
```

## 5. Ket qua kiem chung

| Hang | Ket qua |
|---|---|
| `go test ./...` (iam, leads, notify, gateway-bff) | tat ca xanh, voi `NOTIFY_TEST_ADMIN_URL` tro toi PostgreSQL that |
| `npm run typecheck` | khong loi (sau khi bo sung `usePortalRedirect("crm")`) |
| `npm run build` | thanh cong |
| `npm test -- --run` | 2 file, 12 test ok |
| `scripts/verify-e2e.ps1` | 6 tai khoan OK; 18 endpoint 200; tach cong theo method dung; logout -> 401; **WebSocket: 101 / 401 / 401** |
| WebSocket qua Gateway :8080 | token hop le -> 101; thieu token -> 401; token hong -> 401 |
| WebSocket qua Vite :5173 | token hop le -> 101; thieu token -> 401 |
| WebSocket qua Nginx that (container `nginxinc/nginx-unprivileged:1.27-alpine`) | token hop le -> 101; thieu token -> 401; access log **khong con** ghi token |
| 16 duong dan frontend | `/crm/*` (7) va `/admin/*` (9) deu tra 200 |
| Trinh duyet | CEO dang nhap o `/crm/login` -> tu chuyen sang `/admin/`, menu dung 9 muc, khong lap basepath |
| Trinh duyet | Sale L5 dang nhap o `/crm/login` -> giu o `/crm/`, menu chi 5 muc theo cap quyen |
| Trinh duyet | `/admin/audit` doc 1006 dong nhat ky tu ClickHouse |
| Trinh duyet | `/crm/pool` tra 3 so, `phone_masked` = `*****` (zero-leakage) |

### 5.1 Ma tran quyen CRM kiem chung bang HTTP

| Tai khoan | `/leads` | `/customers` | `/notifications` | `/pool` | `/users` | `/marketing/funnel` | `/distribution/policies` | `/org-nodes` |
|---|---|---|---|---|---|---|---|---|
| Sale L5 | 200 | 200 | 200 | 200 | 403 | 403 | 403 | 403 |
| GD KD L2 | 200 | 200 | 200 | 200 | 403 | - | **200** | **200** |

## 6. Viec con lai

1. Grafana dashboard cho Gateway.
2. Test tu dong cho nhanh deactivate/reactivate.
3. Dong goi app thanh Docker image.
4. Terraform / K8s manifests.
5. Refresh token xoan vong theo `yeucau.md` §5.6.
6. **Client WebSocket o frontend** — backend da chay, nhung `web/src` chua co ma
   ket noi toi `/api/v1/ws/notify` (chi co comment trong `main.crm.tsx`).

## 6b. Phat hien them: consumer Kafka bi rebalance loop

### 6b.1 Hien tuong

`apex-distribution` chet ngay khi khoi dong, bao loi:

```
AssignmentStrategyNotSupported("")
```

Broker log cho thay group `apex-distribution` co **5 thanh vien cung luc**,
generation tang lien tuc 1 → 3 → 5 → 7 → 9 (rebalance lien tuc, khong bao gio
on dinh). Log cua samsa ghi `0 members, "" protocol, "" leader`.

### 6b.2 Nguyen nhan

Client cua `samsa` 0.1.8 **khong kiem tra `error_code`** cua `JoinGroup` va
`SyncGroup` (dong comment trong `samsa-0.1.8/src/consumer_group.rs`). Khi broker
tra loi, client bo qua va vong lap join lai. Ket qua: vong lap join khong duong,
`protocol_name` rong, va `assignor::assign` tra loi vi khong ho tro strategy rong.

**Nguon goc cua vong lap**: khi mot process bi dung giua chung (vi du script
`run-native.ps1` bi treo roi chay lai), thanh vien cu con tren broker chua het
session timeout. Lan chay sau ghep them thanh vien moi, broker rebalance lien tuc.
Thanh vien moi khong bao gio duoc broker chon lam leader, nen no khong bao gio
nhan danh sach phan bo phan vung.

### 6b.3 Cach sua

- `scripts/run-native.ps1`: them ham `Clear-KafkaConsumerGroups` goi
  `kafka-consumer-groups.sh --delete` cho `apex-distribution`, `apex-sla`,
  `apex-notify` truoc khi khoi dong lai cong. Xoa group chi xoa metadata cua
  consumer, khong xoa du lieu trong topic va khong xoa offset da commit.
- Sau khi xoa group, broker log cho thay `Stabilized group apex-distribution
  generation 1 with 1 members` — on dinh ngay lan join dau, khong con vong lap.

### 6b.4 Ghi chu ve hanh vi cua samsa

`apex-sla` cung chay cung topic `crm.leads.lifecycle` nhung **khac group**, nen
hai engine doc cung mot topic ma khong tranh nhau phan vung.

## 7. Cap nhat trang thai he thong

### 7.1 Cap nhat `.ai/skills/12-trang-thai-he-thong.md`

- Muc 2.4: them quy tac xac thuc cua kenh WebSocket (token qua query string, khong
  boc `auth()`, can `http.Hijacker`, khong ghi token vao log).
- Muc 7: dong 4 chuyen "Da xu ly" (kem mo ta 4 tang sua); them dong 13 (token bi
  ghi vao log Nginx) va 14 (`usePortalRedirect` chua goi trong `AppShell`).
- Muc 8: bo muc 1 (da xong), them muc 6 (client WebSocket o frontend).
- Muc 9: them dong lich su phien 21.

### 7.2 Ghi chu them cho skill 12

- `scripts/run-native.ps1` co them buoc `Clear-KafkaConsumerGroups`. Buoc nay bat
  buoc khi sua loi rebalance loop cua consumer Kafka (xem muc 6b cua nhap ky
  phien nay).

---

# PHIEN 22: HOAN THIEN KENH THONG BAO THOI GIAN THUC O FRONTEND

- Ngay: 2026-12-01
- Trang thai: Hoan tat
- Pham vi: Viet client WebSocket o frontend, day badge thong bao realtime, xac
  nhan bang trinh duyet that.

## 1. Yeu cau cua nguoi dung

`tiepe` — tiep tuc viec con lai duoc ghi trong skill 12 muc 8: "Client
WebSocket o frontend — backend da chay, nhung `web/src` chua co ma ket noi toi
`/api/v1/ws/notify`".

## 2. Hien trang truoc khi sua

Kiem tra `web/src` bang `Grep`: khong co file nao chua `WebSocket` hay
`ws/notify`. Chi co comment trong `main.crm.tsx` ("manifest da duoc lam moi qua
WebSocket") va `entities/manifest/api.ts` ("Backend phat WS event
`crm.policy.updated` khi chinh sach doi"). Hai comment do tro toi mot tinh
nang chua ton tai.

Ha tang backend da chay duoc (phiên 21), nhung khong co client nao ket noi.
Chuong thong bao tren thanh tren chi hien thi so lieu lay tu
`GET /api/v1/notifications/unread-count` khi tai trang — nguoi dung khong thay
thong bao moi neu khong tai lai trang.

## 3. Quyet dinh thiet ke

### 3.1 Token phai di qua query string

Trinh duyet khong cho gui header tuy bien trong yeu cau WebSocket (RFC 6455).
Backend (`services/notify/internal/transport/httpapi/websocket.go`) doc token
tu `?token=`; Gateway (`services/gateway-bff/internal/domain/routing.go`) khai
route `/api/v1/ws` voi `TokenInQuery: true` nen cung doc token tu query string.

Client phai dung dung quy uoc do. Neu dua token vao header `Authorization`,
Gateway tra 401 truoc khi request toi duoi.

### 3.2 Client viet bang `EventTarget`, khong phai callback

`NotifySocket` phat su kien qua `EventTarget` (`notify:open`, `notify:message`,
`notify:close`). Ly do: `EventTarget` la giao dien chuan cua trinh duyet, de
hook React bat su kien ma khong phai tu dinh nghia them mot loai su kien rieng.

### 3.3 Ket noi lai co tre

`NotifySocket` giu ket noi, va khi ket noi dong thi cho 3 giay roi thu lai.
Khi ket noi lai thanh cong, hook lam moi manifest: du lieu co the da cu trong
luc mat ket noi.

Khong dung `setInterval` de polling. Polling ton tai them tai nguyen cua
request HTTP va khong duoc phong ra. Bai kiem chung o muc 6 do la bang chung:
chi 3 lan goi `unread-count` trong suot thoi gian thu, khong tang theo chu ky.

### 3.4 Badge duoc day tu backend, khong phai do frontend tinh

`Hub.PushUnreadCount` da ton tai nhung **khong ai goi**. `refreshBadge` chi
ghi vao cache Valkey.

**Sua:** them `PushUnreadCount` vao interface `service.PushSender`, va goi no
trong `refreshBadge`. Ham `refreshBadge` chay sau moi thao tac lam doi so thong
bao chua doc: co thong bao moi, danh dau da doc, ghim hay xoa. Sau khi sua,
`refreshBadge` phai doc PostgreSQL va ghi cache **va** day badge, nen bo
`if s.badge == nil { return }` o dau ham — neu khong, khi cache bi loi thi
badge cung khong duoc day.

### 3.5 Chuong tro thanh tren thanh link, khong phai nut

Nut "Chuong" cu khong lam gi. Doi thanh `Link` tro toi `/notifications`, kem
badge so dem chua doc. Badge hien thi tren goc phai cua nut, gioi han `99+`.

## 4. Thay doi da thuc hien

| File | Thay doi |
|---|---|
| `web/src/shared/api/ws-client.ts` | Moi. `NotifySocket`, `notifySocketUrl`, `isNotifyEnvelope`, `NOTIFY_NAMESPACE` |
| `web/src/shared/api/ws-client.test.ts` | Moi. 7 test ve duong dan va phan giao thuc |
| `web/src/shared/hooks/useNotifySocket.ts` | Moi. Hook React lam moi cache khi co su kien |
| `web/src/widgets/app-shell/AppShell.tsx` | Goi `useNotifySocket()` |
| `web/src/widgets/app-shell/AdminShell.tsx` | Goi `useNotifySocket()` |
| `web/src/widgets/app-shell/Topbar.tsx` | Chuong thanh `Link` + badge so dem chua doc |
| `services/notify/internal/service/notification.go` | `PushSender` them `PushUnreadCount`; `refreshBadge` day badge toi hub |

## 5. Loi phat hien khi sua

**Loi 1 — `StrReplace` khong khop.** Thay doi comment trong file Go that bai
nhieu lan. Nguyen nhan: file duoc doc voi dau dong `//` co dau tieng Viet, va
`StrReplace` so sanh theo byte. Khi `StrReplace` that bai, dung
`[System.IO.File]::ReadAllLines` de xem tung dong, va ghi lai bang
`WriteAllLines` + `WriteAllText` (de chuan hoa LF).

**Loi 2 — file Go bi doi line ending.** `WriteAllLines` tren Windows ghi CRLF,
trong khi quy tac du an yeu cau LF. Sau moi lan ghi bang PowerShell phai chay
`WriteAllText` voi `-replace "\r\n", "\n"`.

**Loi 3 — file TypeScript co BOM.** `Set-Content -Encoding UTF8` tren
PowerShell 5.1 them BOM. Phai ghi bang `[System.Text.UTF8Encoding]::new($false)`.

**Loi 4 — `NotifySocket` khong expose `EventTarget`.** Ban dau `target` la
`private`, nen hook React khong goi `addEventListener` duoc. Doi thanh `readonly
events: EventTarget` public.

**Loi 5 — ham `refreshBadge` mat khoi `s.badge == nil`.** Sau khi them
`PushUnreadCount`, ham phai doc PostgreSQL bat ke cache co hay khong. Neu
giữ `if s.badge == nil { return }` o dau, khi cache Valkey loi thi badge
khong duoc day — phai bo khoi dau ham va kiem tra cache o cuoi.

## 6. Ket qua kiem chung

| Hang | Ket qua |
|---|---|
| `npm run typecheck` | khong loi |
| `npm run build` | thanh cong, 215 module |
| `npm test -- --run` | 3 file, 19 test ok |
| `go test ./...` (notify) | service 15.4s, httpapi 16.7s — xanh |
| `scripts/verify-e2e.ps1` | 6 tai khoan OK; 18 endpoint 200; WebSocket 101/401/401 |
| WebSocket giu ket noi (raw TCP, 12 giay) | `HANDSHAKE OK: 101 Switching Protocols`, ket noi song sot |
| Trinh duyet | CEO dang nhap o `/crm/login` -> tu chuyen sang `/admin/` |
| Trinh duyet | Badge chuong hien `Thong bao, 17 chua doc` |
| Trinh duyet | Tao lead moi -> badge tu tang 16 -> 17 **khong reload trang** |
| Trinh duyet | So lan goi `unread-count` = 3 sau 25 giay — khong polling |
| Trinh duyet | `/admin/notifications` hien thong bao moi o dau danh sach ("Nguon: FB", 09:08) |

### 6.1 Bang chung WebSocket that su

Chuong thong bao tang tu 16 -> 17 ngay sau khi tao lead qua API, ma trang
khong reload. Muon chung minh day khong phai polling, do so lan goi
`GET /api/v1/notifications/unread-count` bang `performance.getEntriesByType`:

```json
[{"start":508},{"start":108488},{"start":108499}]
```

Ba lan goi: mot luc dau tien, hai lan luc moi chay tay lai trang. Sau khi cho
them 25 giay, van con 3 — khong co polling theo chu ky.

## 7. Cap nhat trang thai he thong

- Muc 2.4: them quy tac client WebSocket o frontend (token qua query string,
  khong polling, badge do backend day).
- Muc 7: them dong 16 (client WebSocket chua co) va 17 (badge khong duoc day).
- Muc 8: bo muc 6 (da xong).
- Muc 9: them dong lich su phien 22.
