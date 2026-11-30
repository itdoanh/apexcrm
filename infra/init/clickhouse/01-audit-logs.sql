-- Lược đồ Audit Log bất biến trên ClickHouse (yeucau.md §4 tầng 3, docs/06 phân hệ 8).
--
-- Bảng này là nơi lưu trữ cuối cùng của toàn bộ nhật ký hệ thống. Hai đặc tính
-- bắt buộc theo tài liệu:
--
-- 1. **Bất biến (append-only).** Chỉ có quyền INSERT và SELECT, không có
--    ALTER/UPDATE/DELETE/DROP. Muốn xoá dữ liệu thì Admin vận hành phải tự chạy
--    `ALTER TABLE ... DROP PARTITION`. Cấu hình quyền nằm ở `02-user-insert-only.sh`.
-- 2. **Phân vùng theo tháng.** `PARTITION BY toYYYYMM(occurred_at)` để quản lý
--    TTL và xoá từng tháng một, đồng thời tránh sinh quá nhiều partition như khi
--    chia theo ngày.
--
-- Cột `occurred_at` lưu theo múi giờ `Asia/Ho_Chi_Minh` đúng như `docs/06` quy định.
-- Thời điểm ghi vào bảng là thời điểm hành động xảy ra, không phải thời điểm
-- consumer nhận được sự kiện.
--
-- VỀ CỘT `ip_address` (quyết định quan trọng, đã kiểm chứng trên ClickHouse
-- 24.8): cột lưu dạng `String`, KHÔNG dùng kiểu `IPv4` của ClickHouse.
--
-- Lý do không dùng `IPv4`: người dùng di động tại Việt Nam (4G/5G Viettel,
-- VNPT, MobiFone) hiện nay được cấp địa chỉ IPv6 mặc định. Nếu cột có kiểu
-- `IPv4`, một request đi qua IPv6 sẽ làm lô `INSERT` bị lỗi parse
-- (`CANNOT_PARSE_IPV6`) và kẹt cả lô nhật ký.
--
-- Lý do không dùng thẳng kiểu `IPv6` của ClickHouse: kiểu `IPv6` không chấp nhận
-- chuỗi rỗng, mà hệ thống ghi chuỗi rỗng khi không xác định được IP (request
-- qua proxy không có `X-Forwarded-For`, hay sự kiện tầng 2 không có ngữ cảnh
-- truy cập). Dùng `Nullable(IPv6)` thì lô ghi vẫn lỗi khi gặp chuỗi rỗng, vì
-- crate `clickhouse` ghi theo định dạng RowBinary dạng nhị phân cho cột typed.
--
-- Vì vậy giải pháp là hai lớp:
-- 1. `ip_address String`: cột lưu trữ chính. Luôn nhận được cả IPv4 lẫn IPv6,
--    kể cả chuỗi rỗng. Không bao giờ làm hỏng lô ghi.
-- 2. `ip_address_v6 Nullable(IPv6)`: cột MATERIALIZED tính tự động bằng
--    `toIPv6OrNull(ip_address)`. Cho phép truy vấn và lọc theo địa chỉ dạng
--    nhị phân, và tự chuyển IPv4 thành dạng IPv4-mapped (`::ffff:a.b.c.d`).
--    Chuỗi rỗng hoặc chuỗi không phải IP cho ra `NULL`.
--
-- Cột vật lý chỉ có `ip_address`; `ip_address_v6` do ClickHouse tự tính nên
-- consumer Rust không cần (và không được) ghi vào.

-- Script init của ClickHouse chạy `clickhouse-client` mà không chỉ định database,
-- nên mặc định là `default`. Chuyển sang database `audit` để bảng nằm đúng nơi.
CREATE DATABASE IF NOT EXISTS audit;
USE audit;

CREATE TABLE IF NOT EXISTS audit_logs
(
    occurred_at     DateTime64(3, 'Asia/Ho_Chi_Minh'),
    event_id       UUID,
    event_type     LowCardinality(String),
    tree_id        Int64,
    actor_type     LowCardinality(String),
    actor_id       UUID,
    actor_email    String,
    actor_org_path String,
    action         LowCardinality(String),
    resource_type  LowCardinality(String),
    resource_id    String,
    http_method    LowCardinality(String),
    http_path      String,
    http_status    UInt16,
    -- Cột lưu trữ chính. Xem giải thích dài ở đầu file.
    ip_address     String,
    -- Cột tính tự động, phục vụ truy vấn theo địa chỉ. Xem giải thích ở trên.
    ip_address_v6  Nullable(IPv6) MATERIALIZED toIPv6OrNull(ip_address),
    user_agent     String,
    device_id      String,
    before_json    String,
    after_json     String,
    changed_fields Array(String),
    risk_flag      UInt8,
    latency_ms     UInt32
)
ENGINE = MergeTree
PARTITION BY toYYYYMM(occurred_at)
ORDER BY (actor_type, actor_id, occurred_at)
-- TTL chỉ chấp nhận biểu thức trả về Date hoặc DateTime, nên phải ép
-- `occurred_at` (DateTime64) về DateTime trước khi cộng khoảng thời gian.
TTL toDateTime(occurred_at) + INTERVAL 7 YEAR
SETTINGS index_granularity = 8192;
