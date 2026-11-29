-- Lược đồ IAM giai đoạn 1: cây tổ chức ltree, người dùng, link mời, nhật ký kiểm toán.
-- Theo docs/02-account-hierarchy-design.md (phần đã triển khai trong giai đoạn 1).

CREATE EXTENSION IF NOT EXISTS ltree;

CREATE TABLE org_trees (
    id                BIGSERIAL PRIMARY KEY,
    code              VARCHAR(50)  NOT NULL UNIQUE,
    name              VARCHAR(255) NOT NULL,
    is_bootstrap_mode BOOLEAN      NOT NULL DEFAULT TRUE,
    created_at        TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE TABLE org_nodes (
    id                  BIGSERIAL PRIMARY KEY,
    tree_id             BIGINT       NOT NULL REFERENCES org_trees(id),
    org_path            LTREE        NOT NULL,
    node_name           VARCHAR(255) NOT NULL,
    department_function VARCHAR(50)  NOT NULL,
    is_active           BOOLEAN      NOT NULL DEFAULT TRUE,
    created_at          TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_org_nodes_path_per_tree UNIQUE (tree_id, org_path)
);

CREATE INDEX idx_org_nodes_path ON org_nodes USING GIST (org_path);

CREATE SEQUENCE employee_code_seq START 1;

CREATE TABLE users (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    google_sub          VARCHAR(256) UNIQUE,
    email               VARCHAR(255) NOT NULL UNIQUE,
    full_name           VARCHAR(255) NOT NULL DEFAULT '',
    employee_code       VARCHAR(32)  UNIQUE,
    tree_id             BIGINT REFERENCES org_trees(id),
    org_node_id         BIGINT REFERENCES org_nodes(id),
    org_path            LTREE,
    level               INT CHECK (level BETWEEN 1 AND 6),
    level_code          VARCHAR(20),
    department_function VARCHAR(50),
    status              VARCHAR(50)  NOT NULL CHECK (status IN (
                            'NEW', 'PENDING_DEPT_APPROVAL', 'PENDING_HR_APPROVAL', 'ACTIVE', 'INACTIVE')),
    is_active           BOOLEAN      NOT NULL DEFAULT FALSE,
    created_at          TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    activated_at        TIMESTAMPTZ,
    updated_at          TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_users_active_matches_status CHECK (is_active = (status = 'ACTIVE'))
);

CREATE INDEX idx_users_org_path ON users USING GIST (org_path);
CREATE INDEX idx_users_status ON users (status);

CREATE TABLE invite_links (
    id                         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    token                      VARCHAR(32) NOT NULL UNIQUE,
    created_by_user_id         UUID        NOT NULL REFERENCES users(id),
    created_by_level           INT         NOT NULL,
    target_org_node_id         BIGINT      NOT NULL REFERENCES org_nodes(id),
    target_department_function VARCHAR(50) NOT NULL,
    default_level              INT         NOT NULL CHECK (default_level BETWEEN 1 AND 6),
    max_uses                   INT CHECK (max_uses > 0),
    current_uses               INT         NOT NULL DEFAULT 0 CHECK (current_uses >= 0),
    is_active                  BOOLEAN     NOT NULL DEFAULT TRUE,
    created_at                 TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at                 TIMESTAMPTZ NOT NULL,
    CONSTRAINT chk_invite_uses CHECK (max_uses IS NULL OR current_uses <= max_uses)
);

CREATE TABLE audit_events (
    id         BIGSERIAL PRIMARY KEY,
    actor_id   UUID REFERENCES users(id),
    action     VARCHAR(64)  NOT NULL,
    target_id  VARCHAR(128) NOT NULL,
    detail     JSONB        NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);
