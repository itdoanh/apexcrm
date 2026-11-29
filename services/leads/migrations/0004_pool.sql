-- Migration 0004: kho số đa tầng và giới hạn nhận số.
--
-- Theo yeucau.md §3.3 (Kho số Hierarchical Data Pool) và docs/04-pool-engine-security.md.
--
-- Vài điểm cốt lõi:
-- - `is_in_pool` và `pool_org_path` quyết định lead đang nằm ở kho nào. Kho lồng ghép
--   đọc bằng toán tử ltree `<@`: kho cấp Phòng thấy cả kho Phòng lẫn kho các Nhóm con.
-- - `pool_priority_rank` và `entered_pool_at` là cặp khóa keyset pagination.
-- - Không có `deleted_at` trên bảng `leads`: vô hiệu hóa dùng mềm qua `archived_at`.
-- - Mọi người dùng đều có thể tự tạo data riêng, nên `pool_access_scopes` cho phép
--   cấp trên mở phạm vi kho cho từng cá nhân.

ALTER TABLE leads
    ADD COLUMN is_in_pool             BOOLEAN      NOT NULL DEFAULT FALSE,
    ADD COLUMN pool_org_path          LTREE        NULL,
    ADD COLUMN pool_priority_rank     SMALLINT     NULL,
    ADD COLUMN entered_pool_at        TIMESTAMPTZ  NULL,
    ADD COLUMN claimed_at             TIMESTAMPTZ  NULL,
    ADD COLUMN returned_count         INT          NOT NULL DEFAULT 0 CHECK (returned_count >= 0),
    ADD COLUMN marketing_owner_id     UUID         NULL,
    ADD COLUMN hidden_score           SMALLINT     NULL CHECK (hidden_score BETWEEN 0 AND 1000),
    ADD COLUMN current_status_id      BIGINT       NULL,
    ADD COLUMN status_version         INT          NOT NULL DEFAULT 0 CHECK (status_version >= 0),
    ADD COLUMN archived_at            TIMESTAMPTZ  NULL;

-- Lead đang nằm trong kho thì `pool_org_path` bắt buộc có, và ngược lại.
-- Ràng buộc này chặn trạng thái nửa vời: lead bị đánh dấu vào kho mà không có đường dẫn
-- sẽ không bao giờ hiện với bất kỳ ai.
ALTER TABLE leads
    ADD CONSTRAINT chk_leads_pool_path CHECK (
        (is_in_pool = FALSE AND pool_org_path IS NULL) OR
        (is_in_pool = TRUE  AND pool_org_path IS NOT NULL)
    );

-- Lead đã vào kho thì phải có thời điểm vào kho, để xếp hạng theo thời gian chờ.
ALTER TABLE leads
    ADD CONSTRAINT chk_leads_entered_pool CHECK (
        is_in_pool = FALSE OR entered_pool_at IS NOT NULL
    );

-- Chỉ mục phục vụ danh sách kho số: phạm vi ltree (GIST) và thứ tự keyset (BTREE).
-- Hai chỉ mục tách vì BTREE không hỗ trợ toán tử `<@` của ltree, còn GIST không phục vụ ORDER BY.
CREATE INDEX idx_leads_pool_gi ON leads USING GIST (pool_org_path)
    WHERE is_in_pool = TRUE;
CREATE INDEX idx_leads_pool_rank ON leads (pool_priority_rank DESC, entered_pool_at ASC, id ASC)
    WHERE is_in_pool = TRUE;

-- Phạm vi kho được cấp cho từng cá nhân hoặc từng nút tổ chức.
-- Mặc định theo yêu cầu gốc: nhân sự chỉ thấy kho nhóm của mình (OWN_TEAM).
--
-- Đối tượng được cấp phạm vi là hoặc một người dùng (UUID) hoặc một nút tổ chức (BIGINT),
-- nên dùng hai cột riêng thay vì một cột đa kiểu. Ràng buộc CHECK bắt buộc đúng một
-- trong hai cột được đặt, nên không thể trỏ tới đối tượng không tồn tại.
CREATE TABLE pool_access_scopes (
    id                BIGSERIAL    PRIMARY KEY,
    tree_id           BIGINT       NOT NULL,
    subject_type      VARCHAR(20)  NOT NULL CHECK (subject_type IN ('ORG_NODE', 'USER')),
    subject_user_id   UUID         NULL,
    subject_node_id   BIGINT       NULL,
    scope_level       VARCHAR(20)  NOT NULL CHECK (scope_level IN (
                        'OWN_TEAM', 'OWN_DEPT', 'OWN_BLOCK', 'OWN_TREE', 'COMPANY_ROOT')),
    granted_by_user_id UUID        NOT NULL,
    is_active         BOOLEAN      NOT NULL DEFAULT TRUE,
    created_at        TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    UNIQUE (tree_id, subject_type, subject_user_id, subject_node_id, scope_level),
    CONSTRAINT chk_pool_scope_subject CHECK (
        (subject_type = 'USER'    AND subject_user_id IS NOT NULL AND subject_node_id IS NULL) OR
        (subject_type = 'ORG_NODE' AND subject_node_id IS NOT NULL AND subject_user_id IS NULL)
    )
);

CREATE INDEX idx_pool_access_scopes_user ON pool_access_scopes (tree_id, subject_user_id)
    WHERE subject_type = 'USER' AND is_active = TRUE;
CREATE INDEX idx_pool_access_scopes_node ON pool_access_scopes (tree_id, subject_node_id)
    WHERE subject_type = 'ORG_NODE' AND is_active = TRUE;

-- Giới hạn nhận số do Admin cấu hình. Không hard-code 10/3600 trong code hay trong Lua.
CREATE TABLE pool_rate_limit_policies (
    id                       BIGSERIAL    PRIMARY KEY,
    tree_id                  BIGINT       NOT NULL,
    scope_type               VARCHAR(30)  NOT NULL CHECK (scope_type IN (
                                 'GLOBAL', 'BY_LEVEL', 'BY_TREE', 'BY_USER')),
    scope_ref                VARCHAR(64)  NULL,
    max_claims_per_burst     INT          NOT NULL DEFAULT 10 CHECK (max_claims_per_burst > 0),
    cooldown_duration_seconds INT         NOT NULL DEFAULT 3600 CHECK (cooldown_duration_seconds > 0),
    max_active_leads_cap     INT          NULL CHECK (max_active_leads_cap IS NULL OR max_active_leads_cap > 0),
    is_active                BOOLEAN      NOT NULL DEFAULT TRUE,
    updated_by_admin_id      UUID         NOT NULL,
    updated_at               TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    UNIQUE (tree_id, scope_type, scope_ref)
);

-- `scope_ref` NULL cho GLOBAL là hợp lệ, nên UNIQUE phải dùng NULLS NOT DISTINCT.
CREATE UNIQUE INDEX uq_pool_rate_limit_scope
    ON pool_rate_limit_policies (tree_id, scope_type, scope_ref) NULLS NOT DISTINCT;

-- Nhật ký riêng cho thao tác trên kho số. `lead_activities` dùng chung cho lịch sử chăm sóc,
-- nên hành động kho số ghi vào bảng này để truy vấn kho không bị lẫn với hoạt động khác.
CREATE TABLE pool_claim_activities (
    id            BIGSERIAL    PRIMARY KEY,
    lead_id       UUID         NOT NULL REFERENCES leads(id),
    actor_user_id UUID         NOT NULL,
    action        VARCHAR(40)  NOT NULL CHECK (action IN ('CLAIM_POOL', 'RETURN_POOL')),
    detail        JSONB        NOT NULL DEFAULT '{}'::jsonb,
    created_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_pool_claim_activities_lead ON pool_claim_activities (lead_id, id);
