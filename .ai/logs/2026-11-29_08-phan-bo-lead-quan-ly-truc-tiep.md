# NHẬT KÝ PHIÊN 08: PHÂN BỔ LEAD VỚI QUẢN LÝ TRỰC TIẾP (MILESTONE 2 - TIẾP)

- Ngày: 2026-11-29
- Trạng thái: Pipeline phân bổ và kiểm thử tích hợp đã xong, chờ Kafka consumer/producer (bước 4)
- Phạm vi: IAM migration 0004, tra cứu quản lý trực tiếp, `phan_bo_lead`, integration test trên hai DB

## 1. Yêu cầu của người dùng

- "tiếp" / "đọc các file liên quan, phần trc đó đang làm dở và làm tiếp" (tiếp tục phân bổ lead với quản lý trực tiếp của nút đích).
- Quy định: khi lead được phân bổ tới một nút tổ chức (ví dụ nhóm L5), người phụ trách là quản lý trực tiếp của nút đích.

## 2. Quyết định kiến trúc

### 2.1 Database: IAM và Leads tách riêng
- Hai service có cấu hình riêng `IAM_DATABASE_URL` và `LEADS_DATABASE_URL`. Mỗi service tự tạo `schema_migrations` và `outbox_events`, nên gộp chung một DB sẽ va chạm bảng.
- Đã tạo DB dev `apexcrm_iam` và `apexcrm_leads` trong container `apexcrm-fintech-dev-postgres-1` (cổng 55432). Không sửa migration đã có.
- Test dùng `ROUTING_TEST_DATABASE_URL` (IAM + phân bổ) và `LEADS_TEST_DATABASE_URL` (Leads), cùng `ROUTING_TEST_VALKEY_URL`.

### 2.2 Source
- Pipeline nhận `source_id` (số, `lead_sources.id`) làm tham số, không suy ra từ `source_code` (chuỗi).

### 2.3 Quản lý trực tiếp
- `org_nodes.manager_user_id UUID REFERENCES users(id)` (nullable), có index.
- `store::find_direct_manager` trả quản lý khi `users.is_active = TRUE`. Nút không có quản lý hoặc quản lý đã nghỉ việc đều coi là thiếu quản lý.
- Thiếu quản lý: lead giữ chủ sở hữu, ghi `lead_activities.action = 'THIEU_QUAN_LY'`, không phát outbox.

## 3. Thực hiện

| Hạng mục | File | Trạng thái |
|---|---|---|
| Migration IAM 0004 | `services/iam/migrations/0004_org_node_manager.sql` | Xong |
| Tra cứu quản lý, nút, đường dẫn | `crates/apex-routing-rs/src/store.rs` | Xong |
| Pipeline `phan_bo_lead` | `crates/apex-routing-rs/src/phan_bo.rs` | Xong |
| Lỗi `LeadKhongTonTai`, `LeadDoiPhienBan`, `NutKhongTonTai` | `crates/apex-routing-rs/src/lib.rs` | Xong |
| Integration test phân bổ (4 kịch bản) | `crates/apex-routing-rs/tests/integration.rs` | Xong |

Kịch bản test:
1. Giao cho quản lý trực tiếp đang hoạt động: chủ sở hữu, version (1 -> 2), `PHAN_BO_TU_DONG`, outbox `crm.leads.distributed`.
2. Nút không có quản lý: `THIEU_QUAN_LY`, lead không đổi.
3. Quản lý đã nghỉ việc (`is_active = FALSE`): coi như thiếu quản lý.
4. Lead bị ghi bởi tiến trình khác: giữ khóa dòng để buộc UPDATE chờ, sau đó trả `LeadDoiPhienBan`, không ghi đè.

Lưu ý: kịch bản 4 chờ đúng trạng thái khóa trong `pg_stat_activity`, không dựa vào thời gian sleep cố định.

## 4. Kết quả kiểm chứng

- `cargo fmt --all`: đã chạy.
- `cargo clippy --workspace --all-targets -- -D warnings`: đạt.
- `cargo test -p apex-routing-rs` với PostgreSQL 55432 và Valkey 56379: 6 unit test + 10 integration test đều pass.

## 5. Việc còn lại

| Bước | Nội dung | Trạng thái |
|---|---|---|
| 4 | Kafka consumer `crm.leads.lead_created` gọi `phan_bo_lead`, relay outbox `crm.leads.distributed` | Chưa làm |
| 5 | Đồng bộ remote bằng `scripts/sync_remotes.py` (không đẩy `.ai/` lên `apexfintech`) | Chưa làm |

Chưa kiểm chứng: chạy `cargo test --workspace` toàn bộ, và race detector (`-race` của Go) cho các phần Go không thuộc phiên này.
