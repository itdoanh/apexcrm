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
    ip_address     String,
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
