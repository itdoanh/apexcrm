-- Migration 0012: mat khau nhan su, cau hinh thoi gian luu tru dang nhap.
--
-- Yeu cau nguoi dung:
--   1. "Admin co phan cai cho tat ca cac tai khoan nhan vien (bao gom giam
--      doc va o phan rieng la admin) luu trang thai dang nhap trong bao nhieu
--      ngay (Toi da 360 ngay)."
--   2. "Admin co the xem moi thong tin ve moi nhan su va co the doi thong tin,
--      mat khau cua moi tai khoan nhan su."
--   3. "Dang ky van chi hien dang ky bang google va sau khi dang ky duoc phe
--      duyet thanh cong thi tu dong co thong bao dat mat khau moi bam vao ra
--      trang dat mat khau de lan sau co the lua chon dang nhap bang google hoac
--      tai khoan."
--
-- Vì vậy migration này bổ sung:
--
--   - `users.password_hash`: mat khau cua tai khoan nhan su (argon2id PHC).
--     NULL nghĩa là tai khoan chưa dat mat khau, chi dang nhap duoc bang Google.
--
--   - `session_settings`: mot dong cau hinh, luu so ngay luu tru dang nhap
--     cho nhan su (`staff_session_days`) va cho tai khoan quan tri he thong
--     (`admin_session_days`). Hai so nay bien thanh han cua refresh token
--     cap moi. Toi da 360 ngay theo yeu cau.
--
--   - `password_setup_tokens`: token mot lan dung cho trang "dat mat khau".
--     Token duoc gui trong thong bao sau khi ho so duoc phe duyet. Luu hash
--     SHA-256 chu khong luu secret: bi lo database cung khong dung lai duoc.
--
--   - `admin_refresh_tokens`: refresh token cho tai khoan System Admin. Truoc
--     do tai khoan quan tri chi co access token 10 phut, nen mat phai dang nhap
--     lai. Bay giac co refresh token xoay vong giong tai khoan nghiep vu, han
--     lay tu `session_settings.admin_session_days`.

-- ---------------------------------------------------------------------------
-- 1. Mat khau cua tai khoan nhan su.
-- ---------------------------------------------------------------------------

ALTER TABLE users
    ADD COLUMN password_hash TEXT,
    ADD COLUMN password_set_at TIMESTAMPTZ;

-- Hash mat khau khong duoc rong: chuoi PHC argon2id luon dai hon 20 ky tu.
ALTER TABLE users
    ADD CONSTRAINT chk_users_password_hash_not_empty
    CHECK (password_hash IS NULL OR password_hash <> '');

-- ---------------------------------------------------------------------------
-- 2. Cau hinh thoi gian luu tru dang nhap.
-- ---------------------------------------------------------------------------

-- Mot bang, mot dong: cau hinh la thuoc tinh cua toan he thong, khong phai
-- thuoc tinh cua tung cay to chuc. Dung `id = 1` de dam bao chi co mot dong
-- duy nhat.
CREATE TABLE session_settings (
    -- id luon bang 1: rang buoc ben duoi dam bao chi co mot dong.
    id           SMALLINT PRIMARY KEY DEFAULT 1,
    -- staff_session_days la so ngay luu tru dang nhap cho moi tai khoan
    -- nhan su, ke ca giam doc (CEO) va cac cap quan ly khac.
    --
    -- Day la han cua refresh token: moi lan cap token moi, refresh token moi
    -- cung co han moi. Doi gia tri nay khong thu hoi cac phi dang nhap dang
    -- chay — muon thu hoi thi dung co che `token_version`.
    staff_session_days INT NOT NULL DEFAULT 30,
    -- admin_session_days la so ngay luu tru dang nhap cho tai khoan System
    -- Admin. Tach rieng vi quyen cua tai khoan nay rong hon nhieu.
    admin_session_days INT NOT NULL DEFAULT 7,
    -- updated_by la nguoi thuc hien thay doi, phuc vu nhat ky kiem toan.
    updated_by VARCHAR(128),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_session_settings_singleton CHECK (id = 1),
    CONSTRAINT chk_session_settings_staff_days
        CHECK (staff_session_days BETWEEN 1 AND 360),
    CONSTRAINT chk_session_settings_admin_days
        CHECK (admin_session_days BETWEEN 1 AND 360)
);

-- Chen san dong mac dinh. `ON CONFLICT DO NOTHING` de migration chay lai
-- duoc khong loi.
INSERT INTO session_settings (id, staff_session_days, admin_session_days)
VALUES (1, 30, 7)
ON CONFLICT (id) DO NOTHING;

-- ---------------------------------------------------------------------------
-- 3. Token dat mat khau (mot lan dung).
-- ---------------------------------------------------------------------------

CREATE TABLE password_setup_tokens (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    UUID        NOT NULL REFERENCES users(id),
    -- token_hash la hash SHA-256 cua secret (phan sau dau cham cua token).
    --
    -- Luu hash chu khong luu secret: bi lo database cung khong dung lai duoc
    -- token, va link thong bao luon la secret thu.
    token_hash CHAR(64)    NOT NULL UNIQUE,
    -- expires_at la moc het han cua link dat mat khau.
    expires_at TIMESTAMPTZ NOT NULL,
    -- used_at la thoi diem token da duoc dung de dat mat khau.
    used_at    TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_password_setup_tokens_user_not_empty CHECK (user_id IS NOT NULL)
);

-- Truy van chinh: tim token con hieu luc theo hash.
CREATE INDEX idx_password_setup_tokens_user ON password_setup_tokens (user_id);

-- Don dep: xoa token da het han.
CREATE INDEX idx_password_setup_tokens_expiry ON password_setup_tokens (expires_at);

-- ---------------------------------------------------------------------------
-- 4. Refresh token cho tai khoan System Admin.
-- ---------------------------------------------------------------------------

-- Cung co che xoay vong gan device_id nhu tai khoan nghiep vu
-- (`refresh_tokens`, migration 0009), de System Admin khong phai nhap lai
-- mat khau + ma 2FA sau moi 10 phút.
CREATE TABLE admin_refresh_tokens (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    admin_id      UUID        NOT NULL REFERENCES system_admins(id),
    -- family_id nhom cac dong doi cua nhau qua cac lan lam moi. Khi phat
    -- hien dung lai, ca family bi thu hoi.
    family_id     UUID        NOT NULL,
    device_id     VARCHAR(128) NOT NULL,
    token_hash    CHAR(64)    NOT NULL UNIQUE,
    -- token_version la so thu tu phien luc cap. Khi khac, token bi tu choi.
    token_version BIGINT      NOT NULL,
    expires_at    TIMESTAMPTZ NOT NULL,
    used_at       TIMESTAMPTZ,
    revoked_at    TIMESTAMPTZ,
    -- replaced_by tro toi dong thay the khi xoay vong.
    replaced_by   UUID REFERENCES admin_refresh_tokens(id),
    user_agent    TEXT,
    ip_address    TEXT,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_admin_refresh_tokens_device_not_empty CHECK (device_id <> '')
);

CREATE INDEX idx_admin_refresh_tokens_admin ON admin_refresh_tokens (admin_id)
    WHERE revoked_at IS NULL AND used_at IS NULL;

CREATE INDEX idx_admin_refresh_tokens_family ON admin_refresh_tokens (family_id);

CREATE INDEX idx_admin_refresh_tokens_expiry ON admin_refresh_tokens (expires_at);
