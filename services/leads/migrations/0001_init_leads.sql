-- Lược đồ Lead giai đoạn 1: bảng lead, lịch sử thao tác, outbox sự kiện.
-- Theo yeucau.md (mục Lead, Zero-Trust PII, BOLA Guard) và docs/01-business-analysis.md §2.2.
-- SĐT chỉ lưu dạng mã hóa AES-256-GCM (phone_encrypted) và chỉ mục HMAC (phone_hash). Không lưu SĐT thô.

CREATE EXTENSION IF NOT EXISTS ltree;

CREATE TABLE leads (
    id                  UUID         PRIMARY KEY,
    tree_id             BIGINT       NOT NULL,
    phone_encrypted     BYTEA        NOT NULL,
    phone_hash          BYTEA        NOT NULL CHECK (octet_length(phone_hash) = 32),
    phone_masked        VARCHAR(32)  NOT NULL,
    alias_name          VARCHAR(255) NOT NULL DEFAULT '',
    info                JSONB        NOT NULL DEFAULT '{}'::jsonb,
    source_code         VARCHAR(64)  NOT NULL,
    status              VARCHAR(64)  NOT NULL,
    owner_user_id       UUID         NOT NULL,
    owner_org_node_id   BIGINT       NOT NULL,
    owner_org_path      LTREE        NOT NULL,
    created_by_user_id  UUID         NOT NULL,
    version             INT          NOT NULL DEFAULT 1 CHECK (version >= 1),
    created_at          TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_leads_phone_per_tree UNIQUE (tree_id, phone_hash)
);

-- Phục vụ BOLA guard cho cấp quản lý: owner_org_path <@ nhánh của người xem.
CREATE INDEX idx_leads_org_path ON leads USING GIST (owner_org_path);
-- Phục vụ danh sách của nhân viên cấp 6 và keyset pagination theo (created_at, id).
CREATE INDEX idx_leads_owner_keyset ON leads (tree_id, owner_user_id, created_at DESC, id DESC);
CREATE INDEX idx_leads_tree_keyset ON leads (tree_id, created_at DESC, id DESC);

CREATE TABLE lead_activities (
    id            BIGSERIAL    PRIMARY KEY,
    lead_id       UUID         NOT NULL REFERENCES leads(id),
    actor_user_id UUID         NOT NULL,
    action        VARCHAR(64)  NOT NULL,
    detail        JSONB        NOT NULL DEFAULT '{}'::jsonb,
    created_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_lead_activities_lead ON lead_activities (lead_id, id);

CREATE TABLE outbox_events (
    id            BIGSERIAL    PRIMARY KEY,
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
