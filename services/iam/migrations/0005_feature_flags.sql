-- Migration 0005: bang coa tat nang theo nut to chuc va toan he thong.
-- Day la "Phase 1 Readiness Hook" theo yeucau.md §9.2, cho phep bat tat kep
-- cac tinh nang Giai doan 3 (nham tin noi bo) ma khong phai sua lai bang du lieu
-- da co khi len Giai doan 3.
--
-- Co che bat tat kep (theo docs/02 §6.1):
--   - System Admin bat tai mot nut (enabled_by_admin).
--   - Cap quan ly tuong ung bat tai mot nut (enabled_by_manager).
--   - Chi khi ca hai deu bat thi tinh nang moi mo cho nhanh vien cua nhanh do.

CREATE TABLE org_node_feature_flags (
    id                 BIGSERIAL PRIMARY KEY,
    org_node_id        BIGINT      NOT NULL REFERENCES org_nodes(id) ON DELETE CASCADE,
    feature_key        VARCHAR(50) NOT NULL,
    enabled_by_admin   BOOLEAN     NOT NULL DEFAULT FALSE,
    enabled_by_manager BOOLEAN     NOT NULL DEFAULT FALSE,
    config_json        JSONB       NOT NULL DEFAULT '{}'::jsonb,
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_org_node_feature UNIQUE (org_node_id, feature_key)
);

CREATE INDEX idx_org_node_feature_flags_node ON org_node_feature_flags (org_node_id);

-- Bang coa tat nang toan he thong. Nguon su that cho UI Capability Manifest.
CREATE TABLE system_feature_flags (
    feature_key         VARCHAR(50) PRIMARY KEY,
    is_enabled          BOOLEAN     NOT NULL DEFAULT FALSE,
    config_json         JSONB       NOT NULL DEFAULT '{}'::jsonb,
    updated_by_admin_id UUID        REFERENCES users(id),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Khoa tat nang cho Giai doan 3 theo yeucau.md §9.2.
INSERT INTO system_feature_flags (feature_key, is_enabled) VALUES
    ('INTERNAL_MESSAGING', FALSE),
    ('DIRECT_CHAT_BY_CODE', FALSE),
    ('CREATE_CUSTOM_GROUP', FALSE),
    ('OCR_BIEND_LAI', TRUE),
    ('WEBGPU_CHARTS', TRUE);
