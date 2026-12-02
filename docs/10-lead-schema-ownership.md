# HỢP ĐỒNG SỞ HỮU SCHEMA BẢNG `leads`

**Mục tiêu:** quy định rõ ai được quyền định nghĩa và ghi vào bảng `leads`, để
không xảy ra tình trạng nhiều service cùng sửa schema của một bảng.

**Cơ sở:** yêu cầu nghiệp vụ §2, §3, §5.3; `docs/06-technology-stack.md` phân hệ 3, 4, 5, 6.

---

## 1. NGUYÊN TẮC

Bảng `leads` nằm trong PostgreSQL 17 của service Lead (`services/leads`).

> **`services/leads` (Go) là CHỦ SỞ HỮU DUY NHẤT (Single Owner) của schema bảng
> `leads`.**

Mọi service khác chỉ được **đọc** và **cập nhật đúng các cột trạng thái được
phân quyền** dưới đây. Không service nào khác được tạo, sửa, xoá cột, chỉ mục
hay ràng buộc của bảng `leads`.

### 1.1. Vì sao cần quy định này

Nếu không có chủ sở hữu duy nhất, mỗi lần bảng `leads` thêm cột mới sẽ phải
sửa và biên dịch lại toàn bộ các crate Rust có truy vấn bảng này, đồng thời
mọi service đều có thể tạo chỉ mục trùng lặp trên cùng một bảng. Quy định
này biến việc đổi schema thành thay đổi có kiểm soát: chỉ có một chỗ cần sửa.

### 1.2. Vì sao các service Rust vẫn được ghi vào `leads`

Các động cơ Rust cần cập nhật trạng thái một cách **nguyên tử** (atomic), và
việc đó chỉ đạt được khi ghi thẳng trong cùng một transaction PostgreSQL với
điều kiện kiểm tra. Nếu chuyển sang hướng "Rust cập nhật con trỏ trên Valkey
rồi bắn sự kiện để Go cập nhật sau", tính nguyên tử bị mất, và bản thân động
trễ tổng thể cũng không giảm (xem phân tích độ trễ ở `docs/06` phân hệ 4).

Vì vậy nguyên tắc là: **Rust ghi đúng cột của mình, Go giữ quyền định nghĩa
schema.** Ranh giới nằm ở *cột được ghi*, không nằm ở *service nào ghi*.

---

## 2. HỢP ĐỒNG CỘT

### 2.1. `services/leads` (Go) — chủ sở hữu

Được phép:

- Thêm, sửa, xoá cột, chỉ mục, ràng buộc của bảng `leads`.
- `INSERT` lead mới.
- Cập nhật **mọi** cột: trạng thái, thông tin liên hệ, nguồn, điểm ẩn, hồ sơ
  khách hàng, vòng sở hữu, lịch sử chăm sóc.
- Phát sự kiện Kafka và ghi outbox.

### 2.2. `apex-routing-rs` (Rust) — phân bổ

Được phép cập nhật đúng các cột sau, trong một câu `UPDATE` có điều kiện phiên
bản:

| Cột | Ý nghĩa |
|-----|----------|
| `owner_user_id` | Người được giao lead |
| `owner_org_node_id` | Nút tổ chức chủ sở hữu |
| `owner_org_path` | Đường dẫn tổ chức chủ sở hữu |
| `version` | Đồng bộ phiên bản tối ưu (CAS) |
| `updated_at` | Mốc thời gian cập nhật |

Câu lệnh phải giữ điều kiện `WHERE id = $1 AND version = $2` để không ghi đè
kết quả của một lần phân bổ khác.

Không được cập nhật `status_version`, `is_in_pool`, `pool_org_path` hay bất kỳ
cột nào của kho số.

### 2.3. `apex-pool-rs` (Rust) — kho số

Được phép cập nhật đúng các cột sau:

| Cột | Ý nghĩa |
|-----|----------|
| `is_in_pool` | Lead đang nằm trong kho |
| `pool_org_path` | Kho đang chứa lead |
| `pool_priority_rank` | Thứ hạng ưu tiên trong kho |
| `entered_pool_at` | Thời điểm vào kho |
| `claimed_at` | Thời điểm được nhận |
| `owner_user_id` | Người nhận (khi rời kho) |
| `owner_org_node_id` | Nút tổ chức chủ sở hữu (khi rời kho) |
| `owner_org_path` | Đường dẫn chủ sở hữu (khi rời kho) |
| `returned_count` | Số lần đã bị thu hồi |
| `status_version` | Tăng khi trạng thái vòng sở hữu đổi |
| `version` | Đồng bộ phiên bản tối ưu (CAS) |
| `updated_at` | Mốc thời gian cập nhật |

Câu lệnh phải giữ điều kiện `WHERE is_in_pool = TRUE` (khi rời kho) hoặc
`WHERE is_in_pool = FALSE` (khi vào kho), cùng ràng buộc
`chk_leads_pool_path` của PostgreSQL.

### 2.4. `apex-sla-rs` (Rust) — SLA và thu hồi

Được phép cập nhật đúng các cột sau:

| Cột | Ý nghĩa |
|-----|----------|
| `is_in_pool` | Lead được thu hồi về kho |
| `pool_org_path` | Kho đích khi thu hồi |
| `pool_priority_rank` | Ưu tiên trong kho |
| `entered_pool_at` | Thời điểm vào kho (tính lại từ đầu) |
| `claimed_at` | Xoá khi thu hồi |
| `owner_user_id` | Xoá khi thu hồi (quyền truy cập bị thu hồi tức thì) |
| `owner_org_node_id` | Xoá khi thu hồi |
| `owner_org_path` | Xoá khi thu hồi |
| `returned_count` | Tăng 1 mỗi lần thu hồi |
| `status_version` | Tăng để các hẹn giờ SLA cũ bị bỏ qua |
| `version` | Đồng bộ phiên bản tối ưu (CAS) |
| `updated_at` | Mốc thời gian cập nhật |
| `hidden_score` | Điều chỉnh điểm ẩn theo hành động `ADJUST_SCORE` |

Sau khi thu hồi, `status_version` **phải** tăng. Đây là cơ chế chống bắn
nhầm: hẹn giờ SLA cũ đã lưu `status_version` cũ, nên worker sẽ bỏ qua thay vì
chạy hành động trên trạng thái không còn đúng.

### 2.5. `apex-notify-rs` (Rust) — đã hợp nhất vào Go

Không còn tồn tại sau khi hợp nhất. Xem `docs/06` phân hệ 7.

---

## 3. CÁC BẢNG KHÁC

### 3.1. Bảng do một service sở hữu riêng

| Bảng | Chủ sở hữu | Ghi chú |
|------|------------|---------|
| `leads`, `lead_activities`, `lead_sources`, `outbox_events`, `outbox_audit_events` | `services/leads` (Go) | |
| `pool_access_scopes`, `pool_rate_limit_policies`, `pool_claim_activities`, `statuses`, `status_sla_rules`, `sla_trigger_log` | `services/leads` (Go) | Động cơ Rust chỉ đọc/ghi bản ghi của chính mình theo hợp đồng cột ở mục 2 |
| `distribution_policies`, `distribution_node_blocks` | `apex-routing-rs` (Rust) | Có migration riêng trong `crates/apex-routing-rs/migrations/` |
| `notification_policies`, `notification_events`, `user_notifications`, `notification_broadcasts`, `notification_broadcast_reads`, `user_notification_unread_counts`, `outbox_events` | `services/notify` (Go) | DB riêng của service Notify |
| `users`, `org_nodes`, `org_trees`, `org_node_feature_flags`, `system_feature_flags` | `services/iam` (Go) | DB riêng của IAM |

### 3.2. Cột `status_version` — cột dùng chung có chủ sở hữu riêng

`status_version` là cột **chung** giữa phân bổ, kho số và SLA. Quy tắc:

- Chỉ `services/leads` (Go) được **tăng** `status_version` khi đổi trạng thái
  nghiệp vụ (đổi trạng thái lead).
- Các động cơ Rust được **tăng** `status_version` khi thay đổi **vòng sở hữu**
  (vào kho, rời kho, thu hồi). Đây là điều kiện bắt buộc để hẹn giờ SLA cũ
  không bắn nhầm.

Cả hai trường hợp đều là "tăng phiên bản trạng thái", nên không xung đột.

---

## 4. QUY TRÌNH ĐỔI SCHEMA BẢNG `leads`

1. Thêm file migration mới trong `services/leads/migrations/` theo đúng thứ tự
   đánh số. **Không** thêm file migration trong thư mục `crates/`.
2. Cập nhật yêu cầu nghiệp vụ §5.3 nếu cột thuộc nhóm danh mục cốt lõi.
3. Kiểm tra các crate Rust có truy vấn bảng `leads`:
   - `crates/apex-routing-rs/src/phan_bo.rs`
   - `crates/apex-pool-rs/src/claim.rs`
   - `crates/apex-pool-rs/src/tra_kho.rs`
   - `crates/apex-pool-rs/src/kho.rs`
   - `crates/apex-sla-rs/src/action.rs`
   - `crates/apex-sla-rs/src/worker.rs`
   - `crates/apex-sla-rs/src/consumer.rs`
   Nếu cột mới ảnh hưởng tới câu truy vấn `SELECT` của các crate này thì cập
   nhật chúng trong cùng lần thay đổi.
4. Chạy kiểm chứng: `go test -race ./...` (trong `services/leads`) và
   `cargo test --workspace` (trong `crates`).

### 4.1. Về việc kiểm tra SQL lúc biên dịch

Các crate Rust dùng `sqlx::query` / `sqlx::query_as` (không phải macro có dấu
`!` như `sqlx::query!`). Nghĩa là **SQL không được kiểm tra lúc biên dịch**:
câu truy vấn hỏng chỉ lộ ra lúc chạy. Lợi ích của lựa chọn này là crate Rust
không phụ thuộc vào trạng thái schema cụ thể của DB Lead tại thời điểm biên
dịch, nên việc đổi schema không làm hỏng bản build của crate khác.

Đổi lại, mọi câu truy vấn phải được kiểm thử tích hợp trên PostgreSQL thật.
Các test tích hợp của crate Rust áp schema bằng `include_str!` trực tiếp từ
file migration của `services/leads/migrations/`, nên chúng tự động theo kịp
thay đổi schema:

```rust
const LEADS_SCHEMA: &str = include_str!("../../../services/leads/migrations/0001_init_leads.sql");
```

Khi thêm migration mới, **phải** bổ sung `include_str!` tương ứng vào test tích
hợp của các crate liên quan, nếu không test sẽ chạy trên schema cũ và có thể
báo độ giả.

---

## 5. DANH SÁCH CRATE RUST ĐỌC/GHI BẢNG `leads`

| Crate | File | Thao tác | Cột được ghi |
|-------|------|----------|---------------|
| `apex-routing-rs` | `src/phan_bo.rs` | `UPDATE` | Theo mục 2.2 |
| `apex-pool-rs` | `src/claim.rs` | `UPDATE` | Theo mục 2.3 |
| `apex-pool-rs` | `src/tra_kho.rs` | `UPDATE` | Theo mục 2.3 |
| `apex-pool-rs` | `src/kho.rs` | `SELECT` | Không ghi |
| `apex-pool-rs` | `src/store.rs` | `SELECT` (bảng chính sách kho) | Không ghi bảng `leads` |
| `apex-sla-rs` | `src/action.rs` | `UPDATE` | Theo mục 2.4 |
| `apex-sla-rs` | `src/worker.rs` | `SELECT` | Không ghi |
| `apex-sla-rs` | `src/consumer.rs` | `SELECT` | Không ghi |

---

## 6. KIỂM CHỨNG TỰ ĐỘNG

Hợp đồng này được kiểm chứng bằng cách đọc mã nguồn: mỗi câu `UPDATE leads` trong
thư mục `crates/` phải chỉ chứa các cột thuộc mục 2 tương ứng. Kiểm tra thủ
tụng mỗi lần đổi schema trong quy trình mục 4.

Khi thêm một crate Rust mới có truy vấn bảng `leads`, phải cập nhật bảng ở mục 5.
