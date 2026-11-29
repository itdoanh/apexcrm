-- Migration 0002: nguồn webhook, lô nhập dữ liệu (file CSV/Excel và webhook), nhật ký từng dòng.
-- Theo yeucau.md mục 3.1 (Import Excel/CSV, Webhook riêng theo nguồn) và chống trùng bằng chỉ mục HMAC.

-- Nguồn webhook. Chủ nguồn và nhánh tổ chức được chụp tại thời điểm tạo để lead webhook có đúng chủ sở hữu.
CREATE TABLE lead_sources (
    id                  BIGSERIAL    PRIMARY KEY,
    tree_id             BIGINT       NOT NULL,
    name                VARCHAR(255) NOT NULL,
    source_type         VARCHAR(32)  NOT NULL CHECK (source_type IN ('WEBHOOK')),
    owner_user_id       UUID         NOT NULL,
    owner_level         SMALLINT     NOT NULL CHECK (owner_level BETWEEN 1 AND 5),
    owner_org_node_id   BIGINT       NOT NULL,
    owner_org_path      LTREE        NOT NULL,
    webhook_token       VARCHAR(64)  NOT NULL UNIQUE,
    webhook_secret_enc  BYTEA        NOT NULL,
    is_active           BOOLEAN      NOT NULL DEFAULT TRUE,
    created_at          TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_lead_sources_tree ON lead_sources (tree_id);

-- Một lần nhập: file tải lên hoặc một request webhook. idempotency_key chỉ có với webhook.
CREATE TABLE import_batches (
    id                  BIGSERIAL    PRIMARY KEY,
    tree_id             BIGINT       NOT NULL,
    source_id           BIGINT       NULL REFERENCES lead_sources(id),
    channel             VARCHAR(16)  NOT NULL CHECK (channel IN ('FILE', 'WEBHOOK')),
    idempotency_key     VARCHAR(128) NULL,
    created_by_user_id  UUID         NOT NULL,
    file_name           VARCHAR(255) NOT NULL DEFAULT '',
    merge_mode          VARCHAR(32)  NOT NULL CHECK (merge_mode IN ('SKIP_EXISTING', 'MERGE_EXISTING')),
    total_rows          INT          NOT NULL CHECK (total_rows >= 0),
    created_count       INT          NOT NULL DEFAULT 0 CHECK (created_count >= 0),
    merged_count        INT          NOT NULL DEFAULT 0 CHECK (merged_count >= 0),
    skipped_count       INT          NOT NULL DEFAULT 0 CHECK (skipped_count >= 0),
    error_count         INT          NOT NULL DEFAULT 0 CHECK (error_count >= 0),
    created_at          TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_import_batches_idempotency UNIQUE (source_id, idempotency_key)
);

CREATE INDEX idx_import_batches_tree ON import_batches (tree_id, created_at DESC);

-- Kết quả từng dòng. Không lưu SĐT: thông điệp lỗi chỉ mô tả lỗi, không chứa giá trị thô.
CREATE TABLE import_logs (
    id          BIGSERIAL    PRIMARY KEY,
    batch_id    BIGINT       NOT NULL REFERENCES import_batches(id) ON DELETE CASCADE,
    row_number  INT          NOT NULL,
    outcome     VARCHAR(16)  NOT NULL CHECK (outcome IN ('CREATED', 'MERGED', 'SKIPPED', 'ERROR')),
    message     TEXT         NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_import_logs_batch ON import_logs (batch_id, row_number);
