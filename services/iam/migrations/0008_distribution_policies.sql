-- Bảng chính sách phân bổ data cho Policy Engine (`docs/03`, mục 2).
--
-- Chính sách được lưu trong DB IAM, cùng cơ sở dữ liệu với cây tổ chức, vì
-- động cơ phân bổ Rust đọc `org_nodes` và `distribution_policies` từ cùng một
-- nơi. Không có JOIN xuyên DB.
--
-- Quy ước: `source_id = 0` nghĩa là chính sách áp dụng cho MỌI nguồn. Giá
-- trị 0 được chọn thay vì NULL để ràng buộc UNIQUE đơn giản và để truy vấn
-- hiệu lực không cần COALESCE.

CREATE TABLE IF NOT EXISTS distribution_policies (
    id                          BIGSERIAL    PRIMARY KEY,
    tree_id                     BIGINT       NOT NULL,
    scope_org_node_id           BIGINT       NOT NULL,
    scope_org_path              LTREE        NOT NULL,
    source_id                   BIGINT       NOT NULL DEFAULT 0,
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
    CONSTRAINT uq_distribution_policies_scope_source UNIQUE (scope_org_node_id, source_id)
);

CREATE INDEX IF NOT EXISTS idx_distribution_policies_tree ON distribution_policies (tree_id, is_active);
CREATE INDEX IF NOT EXISTS idx_distribution_policies_path ON distribution_policies USING GIST (scope_org_path);

-- Trọng số của từng nút đích khi routing_mode = AUTO_WEIGHTED.
CREATE TABLE IF NOT EXISTS distribution_policy_targets (
    policy_id       BIGINT  NOT NULL REFERENCES distribution_policies(id) ON DELETE CASCADE,
    target_node_id  BIGINT  NOT NULL,
    weight          INT     NOT NULL CHECK (weight BETWEEN 1 AND 1000),
    PRIMARY KEY (policy_id, target_node_id)
);

-- Bản sao trạng thái SWRR để khôi phục khi Valkey mất dữ liệu. Nguồn chính là Valkey.
CREATE TABLE IF NOT EXISTS distribution_state (
    policy_id     BIGINT       PRIMARY KEY REFERENCES distribution_policies(id) ON DELETE CASCADE,
    current_state JSONB        NOT NULL DEFAULT '{}'::jsonb,
    updated_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

-- Nút tổ chức đang bị khóa nhận data (Operations tạm khóa). Xóa dòng để mở lại.
CREATE TABLE IF NOT EXISTS distribution_node_blocks (
    org_node_id BIGINT       PRIMARY KEY,
    blocked_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);
