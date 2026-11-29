-- Lược đồ phân bổ lead giai đoạn 1: chính sách phân bổ, đích hợp lệ và trạng thái con trỏ SWRR.
-- Theo docs/03 mục 2 (Policy Engine) và yeucau.md mục 3.2.
-- Chính sách được lưu gắn với nút tổ chức (org_nodes của IAM) qua org_node_id và org_path.

CREATE EXTENSION IF NOT EXISTS ltree;

-- Một chính sách áp dụng cho một nút phạm vi và một nguồn (hoặc mọi nguồn khi source_id IS NULL).
CREATE TABLE distribution_policies (
    id                          BIGSERIAL    PRIMARY KEY,
    tree_id                     BIGINT       NOT NULL,
    scope_org_node_id           BIGINT       NOT NULL,
    scope_org_path              LTREE        NOT NULL,
    source_id                   BIGINT       NULL,
    defined_by_user_id          UUID         NOT NULL,
    defined_by_level            SMALLINT     NOT NULL CHECK (defined_by_level BETWEEN 1 AND 6),
    routing_mode                VARCHAR(32)  NOT NULL CHECK (routing_mode IN (
                                    'AUTO_ROUND_ROBIN', 'AUTO_WEIGHTED', 'MANUAL', 'DIRECT_PASSTHROUGH')),
    target_level                SMALLINT     NOT NULL CHECK (target_level BETWEEN 1 AND 6),
    locked_levels               SMALLINT[]   NOT NULL DEFAULT '{}',
    allow_subordinate_auto_mode BOOLEAN      NOT NULL DEFAULT FALSE,
    is_active                   BOOLEAN      NOT NULL DEFAULT TRUE,
    created_at                  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at                  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_distribution_policies_scope_source UNIQUE NULLS NOT DISTINCT (scope_org_node_id, source_id)
);

CREATE INDEX idx_distribution_policies_path ON distribution_policies USING GIST (scope_org_path);

-- Trọng số của từng nút đích khi routing_mode = AUTO_WEIGHTED.
CREATE TABLE distribution_policy_targets (
    policy_id       BIGINT  NOT NULL REFERENCES distribution_policies(id) ON DELETE CASCADE,
    target_node_id  BIGINT  NOT NULL,
    weight          INT     NOT NULL CHECK (weight BETWEEN 1 AND 1000),
    PRIMARY KEY (policy_id, target_node_id)
);

-- Bản sao trạng thái SWRR để khôi phục khi Valkey mất dữ liệu. Nguồn chính là Valkey.
CREATE TABLE distribution_state (
    policy_id     BIGINT       PRIMARY KEY REFERENCES distribution_policies(id) ON DELETE CASCADE,
    current_state JSONB        NOT NULL DEFAULT '{}'::jsonb,
    updated_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);
