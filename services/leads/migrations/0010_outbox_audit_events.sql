-- Outbox kiểm toán: ghi nhật ký bất biến hai tầng của `yeucau.md` §4.
--
-- Mọi dòng ở đây được ghi TRONG CÙNG transaction với nghiệp vụ, nên nghiệp vụ
-- thành công là chắc chắn có nhật ký (Zero-Omission). Không ghi audit sau khi
-- commit vì khi đó có thể xảy ra trường hợp nghiệp vụ thành công nhưng mất log.
--
-- Đường ống nhật ký: crate Rust (`apex-audit-rs`) đọc thẳng bảng này bằng
-- `FOR UPDATE SKIP LOCKED`, gom lô rồi ghi vào ClickHouse bảng `audit_logs`.
-- Không có chặng trung gian qua Kafka. Xem `docs/11-audit-pipeline.md`.
--
-- Bảng này khác `outbox_events` (migration 0001) ở chỗ: nó dùng riêng một cột
-- `event_id` UUID duy nhất và lưu trạng thái trước/sau dạng JSONB để dựng
-- được So sánh Trước/Sau (Visual JSON Diff) mà `yeucau.md` §4 tầng 2 yêu cầu.

CREATE TABLE outbox_audit_events (
    id              BIGSERIAL     PRIMARY KEY,
    event_id        UUID          NOT NULL UNIQUE,
    event_type      VARCHAR(64)   NOT NULL,
    tree_id         BIGINT        NOT NULL DEFAULT 0,

    -- Người thực hiện. `actor_id` rỗng khi `actor_type = 'SYSTEM'`.
    actor_type      VARCHAR(20)   NOT NULL CHECK (actor_type IN ('ADMIN', 'BUSINESS_USER', 'SYSTEM')),
    actor_id        UUID          NULL,
    actor_email     VARCHAR(255)  NOT NULL DEFAULT '',
    actor_org_path  LTREE         NULL,

    action          VARCHAR(64)   NOT NULL,
    resource_type   VARCHAR(40)   NOT NULL,
    resource_id     VARCHAR(64)   NOT NULL DEFAULT '',

    -- Tầng 1: telemetry truy cập. Rỗng với sự kiện tầng 2.
    http_method     VARCHAR(10)   NOT NULL DEFAULT '',
    http_path       VARCHAR(512)  NOT NULL DEFAULT '',
    http_status     INT           NOT NULL DEFAULT 0,
    ip_address      VARCHAR(45)   NOT NULL DEFAULT '',
    user_agent      VARCHAR(512)  NOT NULL DEFAULT '',
    device_id       VARCHAR(128)  NOT NULL DEFAULT '',

    -- Tầng 2: thay đổi trạng thái nghiệp vụ. Rỗng với sự kiện tầng 1.
    before_state    JSONB         NULL,
    after_state     JSONB         NULL,
    changed_fields  TEXT[]        NOT NULL DEFAULT '{}',

    -- Cờ rủi ro: 401/403/429 và truy cập vượt phạm vi dữ liệu.
    risk_flag       SMALLINT      NOT NULL DEFAULT 0 CHECK (risk_flag BETWEEN 0 AND 255),
    latency_ms      INT           NOT NULL DEFAULT 0 CHECK (latency_ms >= 0),

    occurred_at     TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    published_at    TIMESTAMPTZ   NULL,
    attempts        INT           NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    last_error      TEXT          NOT NULL DEFAULT ''
);

-- Relay luôn quét các dòng chưa publish theo thứ tự id tăng dần.
-- Chỉ crate Rust `apex-audit-rs` quét bảng này (không có relay Go nữa), và nó
-- dùng `FOR UPDATE SKIP LOCKED` nên nhiều bản sao chạy song song không đụng
-- trùng dòng.
CREATE INDEX idx_outbox_audit_chua_gui ON outbox_audit_events (id) WHERE published_at IS NULL;
-- Phục vụ truy vấn nhật ký theo thời gian khi cần kiểm tra trực tiếp trong PostgreSQL.
CREATE INDEX idx_outbox_audit_occurred ON outbox_audit_events (occurred_at DESC);
-- Phục vụ truy vấn "ai đã làm gì" trong nhánh cây.
CREATE INDEX idx_outbox_audit_actor ON outbox_audit_events (tree_id, actor_id, occurred_at DESC)
    WHERE actor_id IS NOT NULL;
