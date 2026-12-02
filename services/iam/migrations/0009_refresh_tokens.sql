-- Migration 0009: refresh token xoay vong, gan device_id.
--
-- `yeucau.md` §5.4 yeu cau:
--   "Access Token JWT (han 15 phut, chua user_id, portal_type, token_version,
--    level, dept_fn) + Refresh Token xoay vong (Rotation) gan device_id
--    (luu HttpOnly Secure SameSite Cookie tren Web; luu Keychain/Keystore
--    ma hoa tren Mobile)."
--
-- Ban goc cua refresh token nam trong PostgreSQL. Ban do client chi giu
-- secret de dung mot lan; server luu hash SHA-256 cua secret nen bi lo database
-- cung khong the dung lai duoc refresh token.
--
-- Co che xoay vong (rotation) va phat hien dung lai (reuse detection):
--
--   1. Moi lan cap refresh token, server sinh mot `family_id` moi. Cac dong
--      trong cung mot family la cac dong doi cua nhau qua cac lan lam moi.
--   2. Khi client lam moi, refresh token cu duoc danh dau `used_at` va bi thay
--      the bang mot dong moi trong cung family.
--   3. Neu mot refresh token DA DUNG bi trinh lai, do la dau hieu token bi
--      copy. Server thu hoi ca family va buoc dang nhap lai. Day la lop bao ve
--      thu hai sau `token_version` (dung cho viec thu hoi toan he thong).
--
-- `token_version` luu lai so thu tu phien tai luc cap refresh token. Khi nhan
-- su nghi viec, so thu tu phien tang, refresh token dang co cung khong con
-- hop le — dong thoi ca thiet bi dang mo.

CREATE TABLE refresh_tokens (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id       UUID        NOT NULL REFERENCES users(id),
    -- family_id nhom cac dong doi cua nhau qua cac lan lam moi.
    --
    -- Khi phat hien dung lai, ca family bi thu hoi. Khong co cot nay thi chi
    -- co the thu hoi tung dong mot, va refresh token bi copy van dung duoc.
    family_id     UUID        NOT NULL,
    -- device_id dinh danh thiet bi dang dang nhap.
    --
    -- Web: client sinh mot UUID, luu o localStorage va gui kem header
    -- `X-Device-Id`. Mobile: luu trong Keychain/Keystore. Refresh token cua
    -- thiet bi khac khong lay duoc refresh token cua thiet bi nay.
    device_id     VARCHAR(128) NOT NULL,
    -- token_hash la hash SHA-256 cua secret (phan sau dau cham cua token).
    --
    -- Luu hash chu khong luu secret: bi lo database cung khong dung lai duoc.
    token_hash    CHAR(64)    NOT NULL UNIQUE,
    -- token_version la so thu tu phien luc cap. Khi khac, refresh token bi
    -- tu choi ngay.
    token_version BIGINT      NOT NULL,
    expires_at    TIMESTAMPTZ NOT NULL,
    used_at       TIMESTAMPTZ,
    revoked_at    TIMESTAMPTZ,
    -- replaced_by tro toi dong thay the khi xoay vong.
    replaced_by   UUID REFERENCES refresh_tokens(id),
    -- user_agent va ip giup nhan biet thiet bi nao dang mo phien.
    user_agent    TEXT,
    ip_address    TEXT,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_refresh_tokens_device_not_empty CHECK (device_id <> '')
);

-- Truy van chinh: liet ke phien dang hoat dong cua mot nguoi dung.
CREATE INDEX idx_refresh_tokens_user ON refresh_tokens (user_id)
    WHERE revoked_at IS NULL AND used_at IS NULL;

-- Truy van khi phat hien dung lai: thu hoi ca family.
CREATE INDEX idx_refresh_tokens_family ON refresh_tokens (family_id);

-- Don dep: dong da het han.
CREATE INDEX idx_refresh_tokens_expiry ON refresh_tokens (expires_at);
