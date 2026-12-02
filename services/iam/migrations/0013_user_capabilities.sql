-- Migration 0013: cap quyen theo tai khoan (tang ba trong phan quyen).
--
-- Yeu cau nguoi dung: "Admin co the bat tat moi chuc nang chi tiet toan cay hay
-- tung acc. Vi du co the tat phan kinh doanh thi ca cap do hoac ca cay hoac
-- nhung cap duoc chon hoac nhung acc duoc chon se khong thay phan do nua".
--
-- Migration 0011 da co bang `org_node_capabilities` cho tang nut to chuc (va
-- nut goc chinh la tang "toan cay"). Migration nay bo sung tang TAI KHOAN:
-- quyen gan cho mot nguoi cu the, thang moi tang khac.
--
-- Thu tu uu tien (tu cu the den rong):
--
--   TAI KHOAN  >  NUT (gan nhat tren duong di)  >  TOAN CAY  >  MAC DINH THEO CAP
--
-- Bang nay KHONG lien quan den tai khoan System Admin: tai khoan quan tri he
-- thong nam o bang `system_admins`, tach biet hoan toan (migration 0010).
--
-- Co che khoa module: ma quyen co the la ma module (vi du "module.sales").
-- Khi module bi DENY, moi quyen hanh dong thuoc module do bi tat o tang phan
-- quyen (`domain.ApplyModuleGates`), ke ca khi quyen hanh dong do dang duoc
-- cap o tang khac. Nho vay "tat phan kinh doanh cho ca cay" co hieu luc
-- tron ven.

CREATE TABLE user_capabilities (
    id            BIGSERIAL PRIMARY KEY,
    user_id       UUID      NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    -- capability la ma quyen, dung dung bo ma nhu trong domain.IsKnownCapability
    -- (vi du "lead.read.own" hoac "module.sales").
    capability    VARCHAR(64) NOT NULL,
    -- effect la tac dong cua ban ghi nay.
    --
    -- GRANT: cap quyen rieng cho tai khoan nay.
    -- DENY : chan quyen rieng cho tai khoan nay, ke ca khi nut cha da cap.
    effect        VARCHAR(8)  NOT NULL DEFAULT 'GRANT',
    -- granted_by_user_id la nguoi cap quyen. NULL khi la System Admin thao tac
    -- qua cong quan tri (ngoai cay to chuc).
    granted_by_user_id UUID    REFERENCES users(id) ON DELETE SET NULL,
    -- updated_at la thoi diem cap nhat gan nhat.
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_user_capability UNIQUE (user_id, capability),
    CONSTRAINT chk_user_capability_effect CHECK (effect IN ('GRANT', 'DENY'))
);

-- Truy van hieu luc quyen theo mot tai khoan.
CREATE INDEX idx_user_capabilities_user ON user_capabilities (user_id);

-- Truy van theo quyen (dung de kiem tra "quyen nay dang mo o tai khoan nao").
CREATE INDEX idx_user_capabilities_capability ON user_capabilities (capability);

-- Nhat ky thay doi quyen theo tai khoan.
--
-- `yeucau.md` §2.1: moi hoat dong cua moi tai khoan phai duoc log het. Doi
-- quyen la hanh dong dac biet, nen luu lai lai co the tra cuu nguoi nao da
-- cap quyen cho ai, vao luc nao.
CREATE TABLE user_capability_audit (
    id              BIGSERIAL PRIMARY KEY,
    user_id         UUID      NOT NULL,
    capability      VARCHAR(64) NOT NULL,
    effect          VARCHAR(8)  NOT NULL,
    previous_effect VARCHAR(8),
    actor_user_id   UUID,
    actor_admin_id  UUID,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_user_capability_audit_effect CHECK (
        effect IN ('GRANT', 'DENY')
    )
);

CREATE INDEX idx_user_capability_audit_user ON user_capability_audit (user_id, created_at DESC);
