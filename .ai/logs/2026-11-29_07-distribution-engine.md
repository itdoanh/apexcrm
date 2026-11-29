# NHẬT KÝ PHIÊN 07: ĐỘNG CƠ PHÂN BỔ LEAD (MILESTONE 2)

- Ngày: 2026-11-29
- Trạng thái: Đang làm (đã xong kiểm thử tích hợp, còn chờ người dùng trả lời câu hỏi chủ sở hữu lead)
- Phạm vi: `crates/apex-routing-rs` (store, state, route, migrations, integration test). Chưa làm Kafka.

## 1. Yêu cầu của người dùng

- "đọc tất cả file liên quan và làm tiếp đi" (15:32, 29/11/2026).
- Yêu cầu nền từ các phiên trước: làm tiếp Milestone 2, kiểm thử thật với PostgreSQL 17 và Valkey 8, không mock. Thiếu thông tin thì hỏi lại.

## 2. Cách hiểu và quyết định

- Test tích hợp đọc cấu hình kết nối từ biến môi trường `ROUTING_TEST_DATABASE_URL` và `ROUTING_TEST_VALKEY_URL`. Mật khẩu PostgreSQL lấy từ `infra/compose/.env` lúc chạy, không ghi vào source.
- DB kiểm thử riêng `apexcrm_routing_test` trên cổng 55432, Valkey trên cổng 56379.
- Schema IAM được áp vào DB kiểm thử bằng cách đọc file migration thật. Mỗi migration có một bảng đánh dấu. Nếu bảng đó đã tồn tại thì bỏ qua. Việc này giữ advisory lock `884422117` để các test song song không đua nhau.
- Việc chủ sở hữu lead (`leads.owner_user_id`, NOT NULL) khi phân bổ tới nút tổ chức chưa được quyết định. `route()` hiện chỉ trả về nút đích (`Decision::Assign { node_id }`). Gán người phụ trách sẽ làm sau khi người dùng trả lời.

## 3. Kế hoạch

| Bước | Nội dung | Trạng thái |
|------|----------|-----------|
| 1 | Migration phân bổ `0001`, `0002` | Xong |
| 2 | `store.rs`: nạp cây và chính sách từ PostgreSQL | Xong |
| 3 | `state.rs`: SWRR trạng thái trên Valkey với CAS | Xong |
| 4 | `route()` điều phối | Xong |
| 5 | Test tích hợp 6 kịch bản trên DB và Valkey thật | Xong |
| 6 | `cargo fmt --check`, `clippy -D warnings`, `cargo test --workspace` | Xong |
| 7 | Gán chủ sở hữu lead, Kafka consumer/producer | Chờ người dùng |
| 8 | Đồng bộ hai remote bằng `scripts/sync_remotes.py` | Chưa làm |

## 4. Nhật ký thực hiện

- Xóa đoạn closure `them` thừa và `let _ = them;` trong `dung_cay` của `tests/integration.rs`.
- Lần chạy test đầu: fail vì thiếu biến môi trường. Sau khi đặt biến, fail vì schema IAM và schema phân bổ không idempotent khi test chạy song song.
- Thêm `ap_dung_schema_mot_lan` với advisory lock và kiểm tra bảng đánh dấu cho từng migration. Lần chạy sau fail vì bảng `distribution_node_blocks` chưa có. Bản sửa lần đầu chưa được ghi vào file, phải áp lại. Sau khi áp lại, cả 6 test pass.
- `store.rs`: thêm alias `KhoaTrongSo`, `DanhSachTrongSo`, `DongChinhSach` để clippy `type_complexity` không báo lỗi.
- Chạy `cargo fmt --all` để định dạng lại các file mới.

## 5. Kiểm chứng

- `cargo test --package apex-routing-rs --test integration` với PostgreSQL 17 (127.0.0.1:55432, DB `apexcrm_routing_test`) và Valkey (127.0.0.1:56379): 6/6 pass, gồm test 300 lượt đồng thời cho ra đúng 100/100/100.
- `cargo fmt --all -- --check`: exit 0.
- `cargo clippy --workspace --all-targets -- -D warnings`: không có lỗi.
- `cargo test --workspace`: apex-domain-rs 13/13 unit, apex-routing-rs 6/6 unit, 6/6 integration.
- Chưa kiểm chứng: chạy race detector (MinGW), Kafka, luồng gán chủ sở hữu lead.

## 6. Việc còn lại và rủi ro

- Câu hỏi chờ người dùng: khi lead được phân bổ tới nút tổ chức (ví dụ nhóm L5), chọn người phụ trách theo cách nào?
  - Gợi ý: (a) trưởng nhóm của nút đích; (b) giữ người tạo lead cho đến khi có người nhận thủ công; (c) chọn người quản lý của nút đích.
- Kafka consumer `crm.leads.lead_created` và producer `crm.leads.distributed`: chưa làm, chờ câu trả lời ở trên.
- Rủi ro: test tích hợp dùng chung DB `apexcrm_routing_test`. Chạy nhiều tiến trình cùng lúc vẫn an toàn nhờ advisory lock, nhưng dữ liệu test sẽ tích lũy theo thời gian.
- Chưa đồng bộ remote. Không đẩy file `.ai/` lên remote `apexfintech`.
