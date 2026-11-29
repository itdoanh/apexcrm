-- Transactional Outbox cho sự kiện IAM: mỗi dòng được ghi trong cùng transaction với nghiệp vụ.
-- Relay đọc các dòng chưa gửi (published_at IS NULL) và đẩy sang Kafka. Theo yeucau.md (Zero-Omission).

CREATE TABLE outbox_events (
    id            BIGSERIAL PRIMARY KEY,
    event_id      UUID         NOT NULL UNIQUE,
    event_type    VARCHAR(128) NOT NULL,
    topic         VARCHAR(255) NOT NULL,
    partition_key VARCHAR(128) NOT NULL,
    payload       JSONB        NOT NULL,
    created_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    published_at  TIMESTAMPTZ,
    attempts      INT          NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    last_error    TEXT         NOT NULL DEFAULT ''
);

CREATE INDEX idx_outbox_events_chua_gui ON outbox_events (id) WHERE published_at IS NULL;
