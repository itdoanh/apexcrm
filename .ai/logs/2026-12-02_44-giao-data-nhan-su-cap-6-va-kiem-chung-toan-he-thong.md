# NHAT KY PHIEN 44: GIAO DATA TRUC TIEP CHO NHAN SU CAP 6 VA KIEM CHUNG TOAN HE THONG

- Ngay: 2026-12-02
- Trang thai: Hoan tat
- Pham vi: `crates/apex-domain-rs`, `crates/apex-routing-rs`, `crates/apex-sla-rs`, `services/leads`, `web`

## 1. Yeu cau cua nguoi dung

> "hien tai cac data duoc phan ban phai biet no ket thuc o dau vi du khi den cap duoi
> la sale thi k duoc hien ban can chia data ma phai ban vua nhan duoc 1 data moi va
> sale co the xem, doi trang thai,.... voi data do chi tiet nhu trong yeucau"

> "tiep"

Yeu cau tach thanh hai phan:

1. **Data phai ket thuc o dau.** Khi doi chay phan bo den cap duoi la cap 6 (sale),
   lead phai duoc gan thang cho **cau nhan vien** (`owner_user_id = staff_user_id`),
   khong dung lai o cap quan ly. Sale phai nhan duoc thong bao "Ban vua nhan duoc
   1 data moi".
2. **Sale phai lam duoc viec voi data do**: xem, doi trang thai, doi bien danh,
   ghi chu cham soc, xem dong thoi gian — chi tiet nhu trong yeucau.

## 2. Cach hieu va quyet dinh

- Buoc cuoi cua dong chay phan bo khong phai la mot **nut cay to chuc** (L1..L5) ma
  la **mot nguoi dung** (`users` voi `level = 6`, thuoc mot nut nhom). Vay can mot
  bien moi trong domain: `KetThucDongChay::GiaoNhanSu { node_id, cap, user_id }`.
- Dieu kien giao cho nhan su (ca ba deu phai dung):
  1. Dong chay dung o mot nut (khong phai hop thu thu cong).
  2. Nut do co nhan su cap 6 dang hoat dong.
  3. Chinh sach hieu luc tai nut do co `allow_subordinate_auto_mode = TRUE` **va**
     `target_level` bang cap 6.
- Vong tron (round robin) cua nhan su phai dung **khoa Valkey rieng**
  (`apex:dist:swrr:staff:{tree}:{node}:{source}`) de khong lam nhau vo con vong
  tron cua node.
- Ghi chu cham soc phai **append-only**: them vao `lead_activities` voi
  `action = "GHI_CHU"`, khong co duong sua hay xoa.

## 3. Ke hoach

1. Domain (`apex-domain-rs`): them `StaffMember`, `KetThucDongChay::GiaoNhanSu`,
   `ChonNhanSu`, `cascade_with_staff`.
2. Routing (`apex-routing-rs`): nap danh sach nhan su cap 6 tu IAM, chon nhan su
   bang SWRR voi khoa Valkey rieng, gan `owner_user_id` cho nhan su va phat su
   kien `crm.leads.distributed` voi `recipient_user_id` la nhan su.
3. Lead service (`services/leads`): them `POST /api/v1/leads/{id}/notes`.
4. Frontend (`web`): them hook mutation va giao dien ghi chu / doi trang thai /
   doi bien danh trong panel chi tiet.
5. Kiem chung that: Go test voi PostgreSQL that, Rust test voi Valkey + Kafka that,
   web typecheck + test + build.

## 4. Nhat ky thuc hien

### 4.1. Domain routing (`crates/apex-domain-rs/src/routing.rs`)

- Them `StaffMember { user_id, org_node_id, org_path, weight }`.
- Them `KetThucDongChay::GiaoNhanSu { node_id, cap, user_id }`.
- Them `ChonNhanSu` trait va `ChonNhanSuDauTien` (bo chon gia lap cho test).
- Them `valid_staff_targets(staff, node_id)` — loc nhan su thuoc dung nut.
- Them `cascade_with_staff(...)`: boc `cascade` roi them buoc cuoi chon nhan su.
- Them `DiemBatDau { path, node_id }` de gom hai tham so bat dau, tranh clippy
  `too_many_arguments` (gioi han 7 tham so).

### 4.2. Routing engine (`crates/apex-routing-rs`)

- `store.rs`: `TreeSnapshot` them `pub staff: Vec<StaffMember>`; truy van nap nhan su
  cap 6 dang hoat dong (khong bi khoa) ben duoi cac nut khong bi chan.
- `lib.rs`: them `chon_nhan_su_nhan_duoc(...)` va `swrr_state_key_nhan_su(...)`;
  noi `ket_thuc_cuoi` vao hai diem ket thuc cua dong chay.
- `phan_bo.rs`: them `KetQuaPhanBo::DaGiaoChoNhanSu`; khi ket thuc la
  `GiaoNhanSu` thi gan `owner_user_id = user_id`, ghi `lead_activities` voi
  `nguoi_nhan_user_id`, va phat `crm.leads.distributed` voi
  `recipient_user_id = user_id`.

### 4.3. Lead service (`services/leads`)

- `internal/domain/lead.go`: them `MaxNoteLength = 2000` va `NormalizeNote`.
- `internal/service/note.go`: them `AddNote(ctx, actor, id, in AddNoteInput)`,
  kiem tra `CanAccess` (BOLA) truoc khi ghi.
- `internal/transport/httpapi/note.go`: handler `AddNote`.
- `internal/transport/httpapi/router.go`: dang ky `POST /api/v1/leads/{id}/notes`.

### 4.4. Frontend (`web`)

- `src/entities/lead/api.ts`: them `useChangeLeadStatus`, `useUpdateLead`,
  `useAddNote` kem invalidate cache React Query.
- `src/pages/crm/LeadsWorkspacePage.tsx`: `LeadInspector` va `LeadActions` cho
  phep doi trang thai truc tiep (co xem truoc bo dem), sua bien danh, va ghi chu
  (phim tat `Ctrl+Enter`).

### 4.5. Sua hai loi ton tai san (khong lien quan truc tiep)

Hai loi duoc phat hien khi chay kiem chung that. **Cai hai deu la loi that, khong
phai loi do boi thay doi cua phien nay** — da xac nhan bang cach `git stash` va chay
lai tren ma nguon goc: ket qua giong het.

**Loi 1 — Test Go cua service Lead chon sai cay.**

Migration `0015_status_theo_cay.sql` tach danh muc trang thai va luat SLA **theo
cay**. Nhung helper seed trong test (`seedPlainStatus`, `seedCounterStatus`) van
chen vao cay mac dinh (`tree_id = 0`), trong khi nguoi goi trong test o cay 1.
Ket qua: moi use case doc theo cay tra ve "khong tim thay" (404).

Da sua: them hang so `testTreeID = 1` va truyen `tree_id` vao ca hai helper
seed (`services/leads/internal/transport/httpapi/status_test.go` va
`handler_integration_test.go`).

**Loi 2 — Bo test cua crate SLA khong ap migration 0015.**

`crates/apex-sla-rs/tests/integration.rs` chi ap migration 0001..0008, nen DB
kiem thu `apexcrm_sla_test` khong co cot `statuses.tree_id`. Worker SLA lai truy
vay luat theo `tree_id` va noi `statuses` theo cay, nen **16/19 test fail** voi
loi cot khong ton tai.

Da sua:
- Them `LEADS_SCHEMA_0015` vao danh sach migration ap dung.
- `tao_trang_thai` va `tao_luat` nhan them tham so `tree_id` va chen dung cay.
- `hen_gio_da_den_han` nhan them `tree_id` (truoc day hard-code `tree_id: 1`, sai
  voi cay thu thuc cua lead).

## 5. Kiem chung

Hien truong: PostgreSQL 17 (cong 55432), Valkey (56379), Kafka (59092) — container
`apexcrm-fintech-dev-*` dang chay.

| Kiem chung | Lenh | Ket qua |
|---|---|---|
| Test ghi chu moi | `go test ./internal/transport/httpapi/ -run TestGhiChu` | 3/3 **PASS** |
| Toan bo service Lead | `go test ./...` (co `LEADS_TEST_ADMIN_URL`) | **PASS** — httpapi 41.6s |
| Service IAM | `go test ./...` (co `IAM_TEST_ADMIN_URL`) | **PASS** — httpapi 133.9s, repository 68.2s |
| Service Notify | `go test ./...` (co `NOTIFY_TEST_ADMIN_URL`) | **PASS** |
| Toan bo Rust workspace | `cargo test --workspace` (Valkey + Kafka that) | **PASS** — 191 test |
| Clippy | `cargo clippy --workspace --all-targets -- -D warnings` | **PASS** |
| Dinh dang Rust | `cargo fmt --all -- --check` | **PASS** |
| Web typecheck | `npm run typecheck` | **0 loi** |
| Web test | `npm run test -- --run` | 38/38 **PASS** |
| Web build | `npm run build` | **PASS** |

### 5.1. Xac nhan chuoi thong bao day du

`crm.leads.distributed` voi `recipient_user_id = staff_user_id` ->
`services/notify/internal/platform/kafka/consumer.go` ghi nhan `EventCodeLeadAssignedToMe`
-> mang `LEAD_ASSIGNED_TO_ME` -> `services/notify/internal/domain/policy.go` bat buoc
bat, giao tuc thoi, bat am thanh.

### 5.2. Phat hien nguyen nhan cac lan CHAY FAIL truoc (chi tiet vuc thuc ngay 03/12)

Khi chay lai toan bo bo test, **mot so test bi fail o lan chay dau** du ma nguon
khong doi. Truoc khi sua, phai tim ra nguyen nhan goc chu khong sua trieu chung.
Hai nguyen nhan da xac nhan:

**1. Chay SONG SONG Rust va Go tren cung DB/Valkey kiem thu.**

`cargo test --workspace` (co Kafka) va `go test ./...` cua service Lead chay
dong thoi trong cac lan chay truoc, cung dung `apexcrm_leads_test` / Valkey
`127.0.0.1:56379`. Cac test deu ghi vao cung bang `leads`, cung bo dem SWRR va
cung bang `outbox_events`, nen:

- `apex-routing-rs` (integration): 3 test fail —
  `chia_deu_data_giua_cac_nhan_su_trong_nhom`, `nhan_su_nghi_viec_khong_duoc_nhan_data`,
  `phan_bo_giao_thang_cho_nhan_su_cap_6`. Test `phan_bo_giao_thang_cho_nhan_su_cap_6`
  doi `so_buoc` mong doi `1` nhung thuc te la `3` — vi mot test khac da ghi vao
  cung con trong SWRR.
- `apex-routing-rs` (kafka_consumer): 3 test fail.
- `services/leads` (httpapi): 8 test fail voi 404 `KHONG_TIM_THAY` — test Go
  chay trong khi test Rust vua ghi de ban ghi lead.

Khi chay **tung bo rieng** (Rust truoc, Go sau), tat ca deu xanh. Khong phai
loi logic cua ma nguon.

> **Bai hoc (vao quy trinh kiem chung)**: cac bo test dung chung DB/Valkey
> kiem thu **phai chay tuan tu**, khong chay song song. Cac bien moi cho
> `cargo test --workspace`:
> `ROUTING_TEST_DATABASE_URL`, `LEADS_TEST_DATABASE_URL`,
> `ROUTING_TEST_VALKEY_URL`, `ROUTING_TEST_KAFKA_BROKERS`, `POOL_TEST_DATABASE_URL`,
> `POOL_TEST_VALKEY_URL`, `AUDIT_TEST_DATABASE_URL`, `AUDIT_TEST_CLICKHOUSE_URL`,
> `AUDIT_TEST_CLICKHOUSE_WRITER_USER`, `AUDIT_TEST_CLICKHOUSE_WRITER_PASSWORD`,
> `AUDIT_TEST_CLICKHOUSE_USER`, `AUDIT_TEST_CLICKHOUSE_PASSWORD`, `SLA_TEST_DATABASE_URL`,
> `SLA_TEST_VALKEY_URL`.

**2. Test SLA thieu migration 0015.**

Da sua o muc 4.5 (Loi 2). Khac biet: `apexcrm_sla_test` duoc tao **truoc**
migration 0015 nen thieu cot `statuses.tree_id` va `status_sla_rules.tree_id`.
Bo test Rust nay tu ap migration nen khong con phu thuoc trang thai DB cu.

### 5.3. Ket qua kiem chung LAN CUOI (03/12/2026, chay tuan tu)

| Kiem chung | Lenh | Ket qua |
|---|---|---|
| Rust - routing integration | `cargo test -p apex-routing-rs --test integration` | **23/23 PASS** (11.46s) |
| Rust - toan workspace | `cargo test --workspace` | **PASS**, 0 fail |
| Rust - clippy | `cargo clippy --workspace --all-targets -- -D warnings` | **PASS** (sach) |
| Rust - dinh dang | `cargo fmt --all -- --check` | **PASS** (sach) |
| Go - Leads | `go test ./... -count=1` | **PASS** — httpapi 46.9s |
| Go - IAM | `go test ./... -count=1` | **PASS** — httpapi 121.6s, repository 95.0s |
| Go - Notify | `go test ./... -count=1` | **PASS** — service 5.1s, httpapi 7.6s |
| Go - vet + gofmt | `gofmt -l .` / `go vet ./...` | **PASS** (sach) |
| Web - typecheck | `npm run typecheck` | **0 loi** |
| Web - test | `npm run test -- --run` | **38/38 PASS** |
| Web - build | `npm run build` | **PASS** (built in 3.41s) |

**Soat loi va bao mat (skill 08):**

- `gitleaks detect` tren lich su git: 22 phat hien, **tat ca da ton tai tu truoc phien
  nay** va nam o `.ai/logs/`, `scripts/verify-e2e.ps1`,
  `services/iam/internal/platform/totp/totp_test.go` — khong co file nao trong
  phien nay. Cac file nay khong duoc day len remote `apexfintech` (`.ai/`) hoac
  la gia tri mau/placeholder.
- Quet thu muc lam viec: 32 phat hien, tat ca o `.run/` (token tam cua phien lam
  viec, da lo trong `.gitignore`), `infra/compose/.env` (da lo), `.ai/logs/`,
  `scripts/verify-e2e.ps1`, `totp_test.go` — **khong co phat hien nao trong cac
  file sua doi cua phien nay**.
- Khong co `TODO`/`FIXME` trong diff cua phien nay.
- Cac file van ban: UTF-8 khong BOM, xuong dong LF (da kiem bang `ReadAllBytes`).

**Da sua them:** `services/leads/internal/domain/lead.go` them `NormalizeNote`
dung `utf8.RuneCountInString` de dem ky tu (tieng Viet co dau), `MaxNoteLength =
2000`.
## 6. Viec con lai va rui ro

- **Rui ro**: `apexcrm_sla_test` va cac DB kiem thu khac trong may dev duoc tao
  **truoc** migration 0015 nen thieu cot `tree_id`. Bo test Rust da tu ap dung
  migration 0015 nen khong con phu thuoc trang thai cua DB cu. Neu can tao lai DB
  kiem thu, phai chay migration day du.
- **Da xac nhan** (03/12): bo test Rust chay tuan tu tren may dev deu xanh (muc 5.3).
- **Chua lam**: chay lai bo test Rust tren CI voi DB moi (`cargo test --workspace`
  tren `apexcrm` trong CI da co san migration 0015 nen se qua).
- **Chua lam**: kiem chung thu cong tren giao dien web voi du lieu that (da kiem
  chung tang ky chuc nang qua test; phan giao dien can nguoi dung xac nhan).

## 7. Commit va dong bo hai remote (03/12/2026)

PO duyet commit + dong bo.

| Buoc | Ket qua |
|---|---|
| `git add` 18 file cua phien nay | Khong co file ngoai le (khong `.env`, khong token) |
| `git commit -F` (nhan danh `itdoanh <157219955+itdoanh@users.noreply.github.com>`) | Commit `d8d43bb` — "feat: giao data truc tiep cho nhan su cap 6 va them ghi chu cham soc" |
| `python scripts/sync_remotes.py --dry-run` | Cay len `apexfintech`: **562 file**, da lo `.ai`, `.cursor`, `AGENTS.md`, `docs/PENDING-QUESTIONS*.md`, `yeucau.md` |
| `python scripts/sync_remotes.py` | Tao commit public `137e1d7`; da day `main:main` len `itdoanh`, `public:main` len `apexfintech` |

**Kiem chung sau khi day ( tren cay da day, khong phai local):**

- `git ls-tree -r apexfintech/main` = **562 file**; quet toan bo cay (ke ca
  comment trong ma nguon) **khong co mot tham chieu nao** toi `yeucau.md`,
  `.ai/`, `AGENTS.md`, `docs/PENDING-QUESTIONS` ⇒ khong lo thong tin file noi bo.
- `git ls-tree -r itdoanh/main` = **624 file**; van con day du `.ai/logs/`,
  `AGENTS.md`, `yeucau.md` (chi `itdoanh` moi duoc co).
- Cac file moi (`services/leads/internal/service/note.go`,
  `internal/transport/httpapi/note.go`, `note_test.go`) co tren **ca hai** remote.
- `git ls-remote`: `apexfintech/main` = `137e1d7`, `itdoanh/main` = `d8d43bb`.

**Khac biet ghi nhat ky:** commit tren remote `apexfintech` khong phai commit
`d8d43bb` ma la `137e1d7` — do `scripts/sync_remotes.py` tao commit moi tren
nhanh `public` (khong sao chep lich su `main`) theo quy tac skill 10.

## 7. Cap nhat trang thai he thong

Xem `.ai/skills/12-trang-thai-he-thong.md`.



