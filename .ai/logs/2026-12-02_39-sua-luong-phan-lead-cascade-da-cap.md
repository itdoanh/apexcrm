# NHẬT KÝ PHIÊN 39: SỬA TOÀN BỘ HỆ THỐNG PHÂN LEAD THÀNH LUỒNG CASCADE ĐA CẤP

- Ngày: 2026-12-02
- Trạng thái: Đã đọc đặc tả và mã nguồn, xác định 6 khiếm khuyết, bắt đầu sửa
- Phạm vi: `crates/apex-domain-rs`, `crates/apex-routing-rs`, `services/notify`, `services/leads`, `services/iam`

## 1. Yêu cầu của người dùng

> "kiểm tra và sửa toàn bộ hệ thống phân lead phải hoạt động như trong yeucau đó là
> luồng phân khi có 1 lead mới sẽ gắn vào 1 cây. sau đó phân cho từng cấp dưới (ở
> cấp nào nếu tự động chia đc bật thì lead cứ tự động được đẩy xuống dưới còn cấp
> nào k tự động chia thì giữ ở cấp đó và thông báo và cấp đó có phần vào gán cho cấp
> dưới hoặc nhân viên"

Tóm tắn thành quy tắc nghiệp vụ:

1. Lead mới **gắn vào một cây** (cây tổ chức của nguồn).
2. Lead được **phân cho từng cấp dưới**, theo thứ tự từ trên xuống.
3. **Cấp nào bật tự động chia** → lead **tự động đẩy xuống cấp dưới tiếp**.
4. **Cấp nào không bật tự động chia** → lead **giữ ở cấp đó**, **thông báo** cho
   người phụ trách cấp đó.
5. Cấp đang giữ lead có **phần vào để gán cho cấp dưới hoặc nhân viên**.

## 2. Đối chiếu với đặc tả

- `yeucau.md` §3.2.A: dòng chảy `Marketing Source → CEO (L1) → GĐ Khối (L2) →
  Quản lý Ban (L3) → Trưởng phòng (L4) → Trưởng nhóm (L5) → Nhân sự (L6)`.
- `yeucau.md` §3.2.A-3: "Phân bổ Thủ công (Manual Holding Queue): Data dừng lại tại
  hộp thư đến của cấp đó để quản lý tự tích chọn chia tay cho cấp dưới."
- `yeucau.md` §3.2.B + `docs/03` §4: khóa cấp trung gian khi xuyên tầng.
- `yeucau.md` §8.3 (bảng loại 4A/4B/4C): thông báo "có data mới chờ chia thủ
  công", "đã tự động chia data", "vừa được giao data".

## 3. Khiếm khuyết đã phát hiện (sau khi đọc mã nguồn)

### K1. Luồng dừng ở một cấp, không cascade xuống (nghiêm trọng nhất)

`crates/apex-routing-rs/src/lib.rs` — hàm `route()` chọn **một** nút đích rồi
kết thúc. Cụ thể:

```rust
let scoped = routing::effective_policy(req.policies, req.actor_path, source_id)
    .ok_or(DomainError::KhongCoDichHopLe)?;
...
let targets = swrr_targets(&snap, scoped, &valid)?;
```

Sau khi chọn được nút đích, không có bước nào xem lại chính sách **của nút đích**
để đẩy tiếp. Hệ quả: lead được gán cho nút GĐ Khối (L2) thì **dừng ở đó**,
không tiếp tục tới Ban (L3) → Phòng (L4) → Nhóm (L5) → Nhân viên (L6).

Đây là sai lệch cốt lõi so với yêu cầu "lead cứ tự động được đẩy xuống dưới".

### K2. Chế độ thủ công giữ ở cấp SAI

`crates/apex-routing-rs/src/lib.rs`:

```rust
RoutingMode::Manual => Ok(Decision::HoldForManual {
    holder_node_id: req.actor_node_id,   // ← nút của người TẠO lead
}),
```

Yêu cầu: giữ ở cấp **nào không bật tự động chia**. Mã hiện tại giữ ở nút của
người tạo lead, không phải nút có chính sách `MANUAL`. Với lead tạo bởi nhân viên
Marketing (L3), lead nằm lại ở hộp thư Marketing thay vì hộp thư của cấp quản
lý nào đó trong đường xuống.

### K3. Không có bước "gắn lead vào cây" rõ ràng

Lead được tạo với `owner_org_node_id = actor.OrgNodeID` (nút của người tạo), và
`owner_user_id = actor.UserID`. Khi người tạo là nhân viên (L6) hoặc Marketing
(L3), lead đã "rơi" vào giữa cây thay vì bắt đầu từ gốc cây rồi đi xuống.

Engine đọc `lead.owner_org_path` làm `actor_path` nên về mặt kỹ thuật vẫn tìm
được chính sách của tổ tiên, nhưng:
- Bước chọn đích dùng `scope_path` của chính sách nên vẫn đúng;
- **Nhưng** chính sách `MANUAL` của cấp trên sẽ không được áp dụng đúng vì
  `actor_node_id` sai (xem K2);
- Và người nhận thông báo là người tạo, không phải cấp quản lý (`docs/03` §3.3).

### K4. Thông báo "chờ chia thủ công" gửi cho NGƯỜI TẠO lead, không phải cấp quản lý

`services/notify/internal/platform/kafka/consumer.go`:

```go
case EventLeadCreated:
    recipient = p.OwnerUserID      // ← người tạo lead
    eventCode = EventCodeManualDataArrived
```

Yêu cầu `yeucau.md` §8.3 loại 4A: thông báo cho **cấp quản lý** đang giữ data
để họ vào chia. Sự kiện `crm.leads.hold_enqueued` (do engine Rust phát ra khi giữ
lead ở hộp thư) **không hề được Notify xử lý**.

### K5. Không phát sự kiện `LEAD_ASSIGNED_TO_ME`

`yeucau.md` §8.3 loại 4C yêu cầu thông báo "Sales vừa được giao data mới (báo tức
thời kèm chuông để gọi ngay trong 5 phút vàng)". Mã sự kiện `LEAD_ASSIGNED_TO_ME`
đã có trong danh mục (`services/notify/internal/domain/catalog.go`) nhưng **không
nơi nào phát ra**. Sự kiện `crm.leads.distributed` hiện được map sang
`AUTO_DATA_DISTRIBUTED` (dành cho cấp quản lý) thay vì `LEAD_ASSIGNED_TO_ME`
(dành cho người nhận).

### K6. `target_level = 6` không dùng được

`org_nodes` chứa các nút tổ chức L1..L5; nhân viên L6 là **user**, không phải
node. Nhưng `routing::valid_targets` lọc theo `n.level == target_level` với level
lấy từ **số đoạn của đường dẫn ltree**:

```rust
pub(crate) fn level_from_path(path: &str) -> Result<Level, Error> {
    let depth = path.split('.').count();
```

Nên node L5 có đường dẫn `t1.d2.d3.d4.d5` → depth 5. Muốn gán tới nhân viên
(L6) thì `target_level` phải là 6, mà không có node nào có depth 6 → luôn
`KhongCoDichHopLe`.

Cách sửa đúng: cấp nhận data cuối cùng là **người dùng** (L6), mà người dùng
thuộc về một node tổ chức. Vậy nút đích ở cấp nhóm (L5) được gán cho **quản lý
trực tiếp** của nhóm — đúng như `phan_bo.rs` đang làm (`find_direct_manager`).
Nói cách khác, tầng L6 là "người nhận", không phải "nút đích".

## 4. Quyết định thiết kế

### Q1. Cascade là gì, chính xác

Một lần phân bổ = đi từ **nút vào** xuống, tại mỗi bước:

```
vòng lặp:
  policy = chính sách hiệu lực cho (nút hiện tại, nguồn)
  nếu policy là MANUAL:
      → giữ ở nút hiện tại, trả về HoldForManual{ nút hiện tại }
  nếu policy là AUTO_ROUND_ROBIN / AUTO_WEIGHTED / DIRECT_PASSTHROUGH:
      đích = chọn bằng SWRR trong các node cấp policy.target_level
              thuộc cây con của nút hiện tại
      nếu đích không có node con ở cấp kế tiếp cần đi tới:
          → giao cho quản lý trực tiếp của đích, kết thúc
      nếu không thể đi tiếp (đã tới cấp đích cuối):
          → giao cho quản lý trực tiếp của đích, kết thúc
      nếu đi tiếp được:
          nút hiện tại = đích, lặp lại
```

Điểm mấu chốt: **chính sách được tra cứu theo nút hiện tại**, không phải theo
nút gốc. Nhờ vậy mỗi cấp quyết định độc lập: cấp nào bật tự động thì lead
đẩy xuống, cấp nào tắt thì lead dừng ở đó.

### Q2. Vì sao không dùng `effective_policy` theo đường dẫn tổ tiên nữa

`routing::effective_policy(policies, actor_path, source_id)` chọn chính sách
**sâu nhất** trên đường đi từ gốc tới nút hiện tại. Cơ chế này đúng cho
**tính quyền cấu hình** (cấp dưới bị cấp trên khóa thì không được sửa).

Nhưng với **cascade**, mỗi cấp cần chính sách **của chính nó**:
- Chính sách ở nút L2 quyết định L2 → L3.
- Chính sách ở nút L3 quyết định L3 → L4.

Nếu dùng `effective_policy` (sâu nhất thắng) thì chính sách L3 sẽ "nuốt" chính
sách L2 và L2 không bao giờ được áp dụng. Vì vậy cascade phải dùng một hàm khác:
**chính sách gắn đúng tại nút hiện tại** (ưu tiên nguồn cụ thể trên cùng nút).

Quyền khóa cấp trên (`check_locked_by_ancestor`) vẫn giữ nguyên vai trò: nó quyết
định cấp nào **không được cấu hình**, chứ không quyết định dòng chảy.

### Q3. Ai là "người nhận" khi lead dừng lại ở một cấp

Theo `docs/03` §3.3 và `phan_bo.rs`, người nhận là **quản lý trực tiếp** của nút
(`org_nodes.manager_user_id`). Hộp thư neo tại **nút có chính sách MANUAL**, và
quản lý nút đó là người được thông báo.

### Q4. Sự kiện mới

Bổ sung sự kiện Kafka rõ ràng cho từng mốc của dòng chảy:

| Sự kiện | Bắt | Ý nghĩa | Người nhận |
|---|---|---|---|
| `crm.leads.hold_enqueued` | giữ ở hộp thư | data chờ chia thủ công | quản lý nút giữ |
| `crm.leads.distributed` | giao cho người nhận | data đã tới người nhận | người nhận (L6) |
| `crm.leads.cascade_step` | mỗi bước tự động | đã tự động đẩy xuống 1 cấp | quản lý cấp vừa đẩy |

`crm.leads.distributed` hiện được map sang `AUTO_DATA_DISTRIBUTED`. Để đúng
`yeucau.md` §8.3 thì:
- `AUTO_DATA_DISTRIBUTED` (loại 4B) → nhận bởi **cấp quản lý** vừa đẩy data xuống.
- `LEAD_ASSIGNED_TO_ME` (loại 4C) → nhận bởi **người nhận cuối cùng**.

Vì vậy phát thêm `crm.leads.cascade_step` cho mỗi bước tự động (mang
`recipient_user_id` = quản lý của nút vừa đẩy), và giữ `crm.leads.distributed`
cho giao cuối cùng (mang `owner_user_id` = người nhận).

### Q5. Không đổi schema bảng `leads`

`docs/10-lead-schema-ownership.md` §2.2: `apex-routing-rs` chỉ được ghi
`owner_user_id`, `owner_org_node_id`, `owner_org_path`, `version`, `updated_at`.
Cascade không cần thêm cột nào.

`lead_holds` cần thêm cột để biết **nút nào đang giữ** khi cascade dừng ở
giữa chừng — nhưng `lead_holds` đã có `holder_org_node_id` và
`holder_org_path`. Không cần thêm cột.

## 5. Kế hoạch thực hiện

| Bước | Nội dung | File |
|---|---|---|
| 1 | Thêm `policy_at_node` vào domain: chính sách gắn đúng tại một nút | `crates/apex-domain-rs/src/routing.rs` |
| 2 | Thêm `cascade` thuần: đi từ nút này xuống, dừng ở MANUAL hoặc tới đích cuối | `crates/apex-domain-rs/src/routing.rs` |
| 3 | Thêm `Step`/`Outcome` mô tả kết quả cascade | `crates/apex-domain-rs/src/routing.rs` |
| 4 | Viết lại `route()` của engine để chạy cascade, lưu SWRR theo từng cấp | `crates/apex-routing-rs/src/lib.rs` |
| 5 | `phan_bo.rs`: ghi nhật ký từng bước, phát `cascade_step`, giữ đúng nút MANUAL | `crates/apex-routing-rs/src/phan_bo.rs` |
| 6 | Notify: xử lý `hold_enqueued` + `cascade_step`, map đúng mã sự kiện | `services/notify/internal/platform/kafka/consumer.go` |
| 7 | Notify: thêm nội dung thông báo cho từng loại | `services/notify/internal/domain/content.go` |
| 8 | Test: unit domain + integration engine cascade | `crates/apex-domain-rs`, `crates/apex-routing-rs/tests` |
| 9 | Test: Notify decode + nội dung | `services/notify` |
| 10 | Cập nhật `docs/03`, `.ai/skills/12-trang-thai-he-thong.md`, nhật ký phiên | |

## 6. Phạm vi không đụng tới

- Không đổi mô hình quyền 3 tầng (`capability_resolve.go`).
- Không đổi cơ chế khóa cấp (`locked_levels`, `check_locked_by_ancestor`).
- Không đổi kho số (`apex-pool-rs`) và SLA (`apex-sla-rs`).
- Không đổi schema bảng `leads`.

---

# PHẦN 2: ĐÃ THỰC HIỆN (cập nhật cuối phiên)

## 7. Kết quả theo từng khiếm khuyết

| Mã | Vấn đề | Cách sửa | File |
|---|---|---|---|
| K1 | Dòng chảy dừng ở một cấp | `route()` chạy vòng lặp cascade đa tầng, mỗi cấp tra chính sách của chính nó, cập nhật SWRR trên Valkey theo từng cấp | `crates/apex-routing-rs/src/lib.rs` |
| K2 | Giữ ở cấp sai | `KetThucDongChay::DungLai` trả về **nút có chính sách MANUAL**, không phải nút người tạo lead | `crates/apex-domain-rs/src/routing.rs` |
| K3 | Không gắn lead vào cây | Thêm `entry_point()`: dòng chảy bắt đầu từ **nút cao nhất có chính sách** trên đường dẫn tới nút người tạo | `crates/apex-domain-rs/src/routing.rs` |
| K4 | Thông báo gửi cho người tạo | Sự kiện `crm.leads.hold_enqueued` mang `recipient_user_id` = **quản lý nút giữ hộp thư**; Notify decode thành `MANUAL_DATA_ARRIVED` | `crates/apex-routing-rs/src/phan_bo.rs`, `services/notify/internal/platform/kafka/consumer.go` |
| K5 | Không phát `LEAD_ASSIGNED_TO_ME` | `crm.leads.distributed` → `LEAD_ASSIGNED_TO_ME` (người nhận cuối); thêm `crm.leads.cascade_step` → `AUTO_DATA_DISTRIBUTED` (quản lý cấp vừa đẩy) | `services/notify/internal/platform/kafka/consumer.go`, `crates/apex-routing-rs/src/phan_bo.rs` |
| K6 | `target_level = 6` không dùng được | Tài liệu hoá: **L6 là người nhận, không phải nút đích**. Nút đích L5 giao cho quản lý trực tiếp | `crates/apex-routing-rs/src/phan_bo.rs` |

## 8. Thay đổi chi tiết

### 8.1 `crates/apex-domain-rs`

- `src/error.rs`: thêm `NutKhongTonTaiTheoDuongDan(String)` (lỗi cũ `NutKhongTonTai(i64)` không mang được đường dẫn ltree).
- `src/routing.rs`:
  - `policy_at_node(policies, path, source_id)` — chính sách gắn **đúng tại nút**, ưu tiên nguồn cụ thể trên cùng nút.
  - `policy_for_cascade(policies, path, source_id)` — chính sách của nút, kế thừa từ tổ tiên gần nhất khi nút không có.
  - `entry_point(policies, path, source_id)` — nút cao nhất có chính sách trên đường dẫn.
  - `cascade_targets(nodes, path, level)` — nút đích hợp lệ trong cây con ở cấp chỉ định.
  - Enum `Buoc` (`DayXuong` / `DungLai` / `KetThuc`), `KetThucDongChay` (`Het` / `DungLai`), struct `DongChay`.
  - Trait `ChonDich` + `ChonDauTien` để test được thuật toán không cần DB.
  - Hàm thuần `cascade(...)` — toàn bộ thuật toán dòng chảy nằm ở tầng domain, không gắn với I/O.

### 8.2 `crates/apex-routing-rs`

- `src/lib.rs`:
  - `route()` giữ chữ ký cũ (tương thích ngược), thêm `route_tren_snap()` chạy cascade trên ảnh chụp cây.
  - Mỗi cấp của cascade có **khoá SWRR riêng** trên Valkey → mỗi cấp xoay vòng đều, không dồn cục bộ.
  - `Decision` giữ nguyên để caller cũ không hỏng, thêm `From<&DongChay>` để test kiểm tra được cả hai kiểu.
- `src/phan_bo.rs`:
  - `ghi_nhat_ky_cac_buoc()` — ghi `lead_activities` cho từng bước và phát `crm.leads.cascade_step`.
  - `cho_lead_vao_hop_thu()` — ghi `lead_holds` tại **đúng nút giữ**, kèm `recipient_user_id` = quản lý nút giữ.
  - `KetQuaPhanBo::DaGiao` / `ChoThuCong` mang thêm `so_buoc` để truy vết số bước đã đi.

### 8.3 `services/notify`

- `internal/platform/kafka/consumer.go`:
  - Thêm 3 hằng sự kiện: `EventHoldEnqueued`, `EventCascadeStep`; đổi `EventDistributed` thành `LEAD_ASSIGNED_TO_ME`.
  - `payloadEnvelope` thêm `RecipientUserID`, `RecipientOrgPath`, `HolderOrgPath`, `HolderOrgNodeID`, `TargetOrgPath`, `TargetOrgNodeID`.
  - `Decode()` phân nhánh 6 loại sự kiện, mỗi loại có người nhận và mã thông báo riêng.
- `internal/platform/kafka/consumer_test.go`: 4 test mới (chờ chia, chờ chia không có người nhận, đẩy xuống cấp dưới, đã phân bố đổi mã).

### 8.4 `services/iam`

- `internal/domain/capability.go`: thêm mục menu `crm.holds` → `/crm/distribution/queue`, điều kiện hiển thị là `lead.read.branch` (cấp quản lý L1..L5).

### 8.5 `web/` (React)

- `src/entities/leads/holds.ts` (mới): kiểu dữ liệu + hook `useLeadHolds` / `useAssignLeadHolds`.
- `src/pages/crm/HoldQueuePage.tsx` (mới): màn hình hộp thư — bảng chọn data, chọn người nhận theo 2 dạng (cấp dưới / nhân viên), nút gửi.
- `src/app/router.ts`: đăng ký route `/distribution/queue`.
- `src/widgets/app-shell/Sidebar.tsx`: icon cho mục `crm.holds`.

## 9. Kiểm chứng đã chạy

| Hạng mục | Lệnh | Kết quả |
|---|---|---|
| Unit domain | `cargo test` (apex-domain-rs) | **18/18 pass** |
| Unit routing | `cargo test --lib` (apex-routing-rs) | **20/20 pass** |
| Compile integration | `cargo test --no-run` (apex-routing-rs) | **OK** (5 test cascade mới) |
| Clippy | `cargo clippy --all-targets` (domain + routing) | **0 cảnh báo** |
| Build workspace | `cargo build --workspace` | **OK** |
| Go notify | `go test ./...` | **OK** |
| Go iam | `go test ./...` | **OK** |
| Go leads | `go test ./...` | **OK** |
| Go gateway | `go test ./...` | **OK** |
| Web test | `npm test -- --run` | **38/38 pass** |
| Web typecheck | `npx tsc --noEmit` | **0 lỗi** |

> Test integration cần PostgreSQL + Valkey thật (`ROUTING_TEST_DATABASE_URL`,
> `LEADS_TEST_DATABASE_URL`, `ROUTING_TEST_VALKEY_URL`). Chưa chạy được trong phiên
> này vì hạ tầng kiểm thử chưa bật.

## 10. Ghi chú vận hành

- **Điểm vào của dòng chảy thay đổi hành vi.** Trước phiên 39, dòng chảy bắt đầu từ nút của người tạo lead. Nay bắt đầu từ nút cao nhất có chính sách. Hệ quả: lead do nhân viên sâu trong cây tạo vẫn đi qua chính sách ở gốc — đúng `yeucau.md` §3.2.A. Test `chinh_sach_to_tien_duoc_ke_thua` đã cập nhật theo hành vi mới.
- **`crm.leads.distributed` đổi mã thông báo.** Từ `AUTO_DATA_DISTRIBUTED` sang `LEAD_ASSIGNED_TO_ME`. Sự kiện cũ đã nằm trong topic sẽ được đọc lại với mã mới — người nhận nhận thông báo "bạn vừa được giao data" thay vì "hệ thống vừa tự động chia data". Đúng ý `yeucau.md` §8.3 loại 4C.
- **`lead.assign` chưa dùng ở tầng Gateway.** Route `/api/v1/holds` yêu cầu `lead.read.branch`; service Lead tự kiểm tra `actor.IsStaff()` để chặn nhân viên L6. Nên quyền chia của cấp quản lý là hợp lệ.
