-- Migration 0011: cap quyen theo nut to chuc, co ke thua xuong cay.
--
-- Yeu cau nguoi dung: "O cac cap khong hien cac quyen minh duoc cap hay khong
-- duoc cap ma anh di, chi khi cap tren bat quyen thi moi co quyen do va cap
-- tren co the quyet dinh ca quyen cua cac cap duoi trong cay".
--
-- Nguyen tac:
--   - Moi quyen duoc gan TAI MOT NUT, khong gan theo cap bac hay bo phan.
--   - Quyen bat o nut cha -> ke thua xuong toan bo nhanh con (subtree).
--   - Cap tren co the TAT quyen cua cap duoi: `effect = 'DENY'` thay the
--     quyen ke thua.
--   - Nut cha co the BAN quyen cho nut con mot cach tuy bien (overrides).
--
-- Doi voi nguoi dung la con cua nguoi cap quyen, quyen hieu luc la ket qua
-- ghep cua chuoi nut: tu nut goc toi nut dang xet, quyen cua nut gan gan
-- nhat co the la DENY (chan) hoac GRANT (cho phep). Neu nut dang xet khong
-- gan quyen nao -> ke thua quyen cua nut cha gan tiep (mac dinh: theo cap
-- bac + bo phan hien co).
--
-- Voi quyen co tinh chat "co the ban cho cap duoi" (delegate), nguoi cap quyen
-- chi cap duoc quyen do khi quyen do dang mo o nut cha. Vi du: khong the cap
-- quyen "xem lead toan bo cay" cho mot nut con neu nut do khong co quyen do.
--
-- Bang nay KHONG lien quan den tai khoan System Admin: tai khoan quan tri he
-- thong nam o bang `system_admins`, tach biet hoan toan (migration 0010).

CREATE TABLE org_node_capabilities (
    id            BIGSERIAL PRIMARY KEY,
    org_node_id   BIGINT      NOT NULL REFERENCES org_nodes(id) ON DELETE CASCADE,
    -- capability la ma quyen, dung dung bo ma nhu trong domain.CapabilityFor
    -- (vi du "lead.read.branch").
    capability    VARCHAR(64) NOT NULL,
    -- effect la tac dong cua ban ghi nay.
    --
    -- GRANT: cap quyen cho nhanh cua nut nay.
    -- DENY : chan quyen cho nhanh cua nut nay, ke ca khi nut cha da cap.
    effect        VARCHAR(8)  NOT NULL DEFAULT 'GRANT',
    -- granted_by_user_id la nguoi cap quyen. NULL khi la System Admin thao tac
    -- qua cong quan tri (ngoai cay to chuc).
    granted_by_user_id UUID    REFERENCES users(id) ON DELETE SET NULL,
    -- updated_at la thoi diem cap nhat gan nhat.
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_org_node_capability UNIQUE (org_node_id, capability),
    CONSTRAINT chk_org_node_capability_effect CHECK (effect IN ('GRANT', 'DENY'))
);

-- Truy van hieu luc quyen theo nhanh: lay moi ban ghi cua nut va cac nut cha.
CREATE INDEX idx_org_node_capabilities_node ON org_node_capabilities (org_node_id);

-- Truy van theo quyen (dung de kiem tra "quyen nay co dang mo o nut nao").
CREATE INDEX idx_org_node_capabilities_capability ON org_node_capabilities (capability);

-- Nhat ky thay doi quyen.
--
-- `yeucau.md` §2.1: moi hoat dong cua moi tai khoan phai duoc log het. Doi
-- quyen la hanh dong dac biet, nen luu lai lai co the tra cuu nguoi nao da
-- cap quyen cho ai, vao luc nao.
CREATE TABLE org_node_capability_audit (
    id              BIGSERIAL PRIMARY KEY,
    org_node_id     BIGINT      NOT NULL,
    capability      VARCHAR(64) NOT NULL,
    effect          VARCHAR(8)  NOT NULL,
    previous_effect VARCHAR(8),
    actor_user_id   UUID,
    actor_admin_id  UUID,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_org_node_capability_audit_effect CHECK (
        effect IN ('GRANT', 'DENY')
    )
);

CREATE INDEX idx_org_node_capability_audit_node ON org_node_capability_audit (org_node_id, created_at DESC);
