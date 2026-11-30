-- Migration 03: đổi cột `ip_address` của bảng `audit.audit_logs` sang kiểu có
-- thể truy vấn theo địa chỉ nhị phân, đồng thời giữ nguyên khả năng ghi chuỗi
-- rỗng.
--
-- Bối cảnh: xem giải thích dài trong `01-audit-logs.sql`.
--
-- Vì sao không đổi thẳng kiểu của cột `ip_address`:
-- - `IPv4` không nhận địa chỉ IPv6, mà người dùng di động Việt Nam hiện được
--   cấp IPv6 mặc định. Một lô `INSERT` gặp IPv6 sẽ lỗi `CANNOT_PARSE_IPV6`
--   và kẹt cả lô nhật ký.
-- - `IPv6` (kể cả `Nullable(IPv6)`) không nhận chuỗi rỗng. Hệ thống ghi chuỗi
--   rỗng khi không xác định được IP, và crate `clickhouse` ghi cột typed theo
--   định dạng RowBinary dạng nhị phân nên chuỗi rỗng cũng gây lỗi lô ghi.
--
-- Vì vậy giữ `ip_address String` làm cột lưu trữ chính, và thêm cột
-- `ip_address_v6 Nullable(IPv6)` tính tự động bằng `toIPv6OrNull(ip_address)`.
-- Cột này cho phép lọc và nhóm theo địa chỉ dạng nhị phân mà không làm hỏng
-- dữ liệu đã ghi và không làm hỏng lô ghi mới.
--
-- Script này idempotent: chạy lại nhiều lần vẫn cho kết quả giống nhau.
--
-- Với cơ sở dữ liệu đã tồn tại, script init của ClickHouse KHÔNG chạy lại
-- (chỉ chạy khi khởi tạo volume lần đầu). Vì vậy cần chạy thủ công:
--   docker exec apexcrm-fintech-dev-clickhouse-1 \
--     clickhouse-client --multiquery < infra/init/clickhouse/03-alter-ip-address.sql
-- hoặc dùng `clickhouse-client --query "..."` với nội dung tương đương.

ALTER TABLE audit.audit_logs
    ADD COLUMN IF NOT EXISTS ip_address_v6 Nullable(IPv6)
    MATERIALIZED toIPv6OrNull(ip_address);
