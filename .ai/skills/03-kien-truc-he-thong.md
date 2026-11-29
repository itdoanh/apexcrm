# SKILL 03: KIẾN TRÚC HỆ THỐNG

## Mục đích

Giữ ranh giới giữa các phân hệ đúng như `yeucau.md` §5 và `docs/06`. Ngăn code trộn nghiệp vụ, trộn ngôn ngữ, hoặc tạo hai nguồn sự thật.

## Ngôn ngữ theo phân hệ (bất di bất dịch)

| Phân hệ | Ngôn ngữ | Thư mục đề xuất |
|---|---|---|
| Edge Gateway và BFF | Envoy (Lua) và Go | `services/gateway-bff/` |
| IAM và cây tổ chức | Go | `services/iam/` |
| Lead CRUD và nhập liệu | Go | `services/leads/` |
| Distribution Engine | Rust | `crates/apex-routing-rs/` |
| Data Pool Engine | Rust | `crates/apex-pool-rs/` |
| SLA và Automation | Rust | `crates/apex-sla-rs/` |
| Notification Center | Rust (Aggregator) và Go (WebTransport Hub) | `crates/apex-notify-rs/`, `services/notification-hub/` |
| Audit Log | Go (Outbox Relay) và Rust (Batch Consumer) | `services/audit-outbox/`, `crates/apex-audit-rs/` |
| HR, Ops, Admin | Go | `services/hr-ops/` |
| Frontend | React 19, TypeScript | `web/` |
| Logic dùng chung | Rust | `crates/apex-domain-rs/` |

Thư mục này là đề xuất ban đầu. Khi tạo phân hệ mới phải ghi vào nhật ký và cập nhật bảng này.

## Quy tắc ranh giới

1. **Mỗi phân hệ sở hữu dữ liệu của mình.** Phân hệ khác chỉ đọc qua gRPC, không truy cập thẳng bảng của phân hệ khác.
2. **Giao tiếp.** Trong nội bộ: gRPC có mTLS, hợp đồng Protobuf quản lý bằng Buf. Ra ngoài: Connect-RPC hoặc REST theo OpenAPI.
3. **Sự kiện.** Kafka topic theo mẫu `crm.<phân_hệ>.<sự_kiện>` (ví dụ `crm.iam.user_activated`, `crm.leads.ingested`). Mọi event có `event_id`, `occurred_at`, `schema_version`.
4. **Audit.** Mọi thay đổi nghiệp vụ ghi vào `outbox_audit_events` trong cùng transaction với dữ liệu nghiệp vụ. Không ghi audit sau khi commit.
5. **Logic thuật toán chỉ có một bản.** SWRR, chuẩn hóa SĐT, tính hoa hồng nằm trong `apex-domain-rs`. Backend Rust và WASM cho frontend cùng biên dịch từ crate này. Không viết lại bằng JavaScript.
6. **Tiền và tỷ lệ dùng số thập phân chính xác.** Rust dùng `rust_decimal`. Go dùng kiểu decimal có độ chính xác cố định hoặc số nguyên đơn vị nhỏ nhất. Không dùng `float64` và `number` của JavaScript cho tiền.
7. **Thời gian lưu UTC.** Hiển thị theo múi giờ `Asia/Ho_Chi_Minh`.

## Bảo mật dữ liệu cá nhân (PII)

- Số điện thoại lưu mã hóa. Tìm kiếm qua HMAC-SHA256 blind index. Không lưu SĐT thô trong log, trace, hay event.
- Phân quyền theo cây tổ chức (BOLA guard): mọi truy vấn bản ghi phải lọc theo `owner_org_path` hoặc quyền tương ứng. Không tin ID do client gửi.
- Admin hệ thống và user nghiệp vụ dùng hai issuer JWT khác nhau (`yeucau.md` §2.1).
- Log không chứa token, mật khẩu, khóa, PII.

## Trạng thái và thời gian

- Dùng state machine có kiểm tra chuyển trạng thái hợp lệ. Không cho phép ghi đè trạng thái tùy ý.
- Trạng thái động có `status_version` để chống bắn nhầm SLA (`docs/06`, phân hệ 6).

## Hiệu năng là yêu cầu

Các chỉ tiêu trong `docs/06` (ví dụ phân bổ một lead dưới 0.5 ms, claim lead P99 dưới 60 ms) là yêu cầu kiểm chứng được. Khi triển khai, phải có benchmark hoặc test đo được, không chỉ ghi trong tài liệu.

## Khi thiết kế mới

- Ghi quyết định vào nhật ký và, nếu ảnh hưởng nhiều phân hệ, đề xuất bổ sung vào `docs/`.
- Ưu tiên giải pháp đã có trong stack. Thêm công nghệ mới cần người dùng duyệt.
