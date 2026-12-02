-- Migration 0010: tai khoan System Admin va xac thuc hai yeu to (2FA).
--
-- `yeucau.md` §2.1 va `docs/02` §1.1: tai khoan System Admin:
--   - Nam HOAN TOAN ngoai cay to chuc kinh doanh.
--   - Truy cap qua cong rieng `admin-crm.apexfintech.vn`.
--   - Xac thuc: Email/Password + BAT BUOC 2FA (TOTP/Passkey).
--   - JWT issuer rieng: `apex-admin-system`.
--
-- Vì vay tai khoan nay khong dung bang `users` (bang cua nguoi dung nghiep vu).
-- No nam o bang rieng `system_admins`, khong co `tree_id`, khong co
-- `org_path`, khong co `employee_code`: System Admin khong so huu du lieu
-- khach hang, khong om lead, khong nhan hoa hong.
--
-- Hash mat khau dung argon2id, dinh dang PHC chuan:
--
--     $argon2id$v=19$m=65536,t=3,p=4$<salt-b64>$<hash-b64>
--
-- KHONG dung bcrypt, scrypt hay MD5/SHA thuong cho mat khau
-- (`.ai/skills/08-soat-loi-va-bao-mat.md` muc E).
--
-- Bi mat TOTP luu duoi dang ma hoa AES-256-GCM (nonce + ciphertext), khoa
-- lay tu bien moi truong `IAM_ADMIN_TOTP_KEY`. Luu ban ro thi mat database
-- cung khong duoc ma dang nhap gia.

CREATE TABLE system_admins (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email         VARCHAR(255) NOT NULL UNIQUE,
    full_name     VARCHAR(255) NOT NULL,
    -- password_hash la chuoi PHC argon2id. KHONG bao gio luu mat khau ro.
    password_hash TEXT        NOT NULL,
    -- totp_secret_encrypted la bi mat TOTP da ma hoa AES-256-GCM.
    --
    -- NULL khi tai khoan chua bat 2FA. Tai khoan co 2FA bat buoc nen khong
    -- duoc cap access token khi cot NULL.
    totp_secret_encrypted BYTEA,
    -- totp_enabled bat 2FA. Chi tai khoan co totp_secret_encrypted moi bat
    -- duoc.
    totp_enabled  BOOLEAN     NOT NULL DEFAULT FALSE,
    -- totp_confirmed_at la thoi diem nguoi dung xac nhan ma TOTP dau tien.
    --
    -- Khoa tao moi duoc cap secret nhung chua xac nhan thi con la
    -- `totp_confirmed_at IS NULL`: khi do, thao tac xac nhan bat buoc.
    totp_confirmed_at TIMESTAMPTZ,
    -- is_active cho biet tai khoan con duoc phep dang nhap.
    --
    -- Khoa tai khoan khong xoa ban ghi: giu lai lich su thao tac va ca nhan
    -- ky (yeucau.md §2.1: "moi hoat dong, su kien cua moi tai khoan phai duoc
    -- log het").
    is_active     BOOLEAN     NOT NULL DEFAULT TRUE,
    -- token_version la so thu tu phien, cung co che voi tai khoan nghiep vu.
    --
    -- Tang gia tri nay khi dang xuat hoac khoa tai khoan se thu hoi ngay
    -- moi access token da cap.
    token_version BIGINT      NOT NULL DEFAULT 0,
    -- last_login_at va last_login_ip ghi lai lan dang nhap gan nhat.
    last_login_at TIMESTAMPTZ,
    last_login_ip TEXT,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    -- Tai khoan phai co mat khau va khong duoc rong.
    CONSTRAINT chk_system_admins_password_hash_not_empty CHECK (password_hash <> ''),
    -- Tai khoan bat 2FA phai co bi mat TOTP da ma hoa.
    CONSTRAINT chk_system_admins_totp_has_secret CHECK (
        NOT totp_enabled OR totp_secret_encrypted IS NOT NULL
    ),
    -- Tai khoan da xac nhan 2FA phai co moc thoi diem xac nhan.
    CONSTRAINT chk_system_admins_totp_confirmed CHECK (
        totp_confirmed_at IS NULL OR totp_enabled
    )
);

-- Truy van chinh: tim tai khoan theo email khi dang nhap.
--
-- UNIQUE tren email da tao san index duy nhat, nen index nay dung cho
-- truy van danh sach tai khoan theo trang thai.
CREATE INDEX idx_system_admins_active ON system_admins (is_active)
    WHERE is_active;

-- Truy van danh sach tai khoan co 2FA chua xac nhan (phai xac nhan truocc
-- khi duoc cap token).
CREATE INDEX idx_system_admins_totp_unconfirmed ON system_admins (created_at)
    WHERE totp_enabled AND totp_confirmed_at IS NULL;

-- Nhat ky dang nhap cua System Admin.
--
-- `docs/02` §1.1: "Moi hanh dong bat buoc ghi vao Audit Log + Alert tuc thoi
-- neu xay ra hanh dong nguy hiem". Bang nay luu lai tung lan dang nhap
-- (thanh cong, that bai, dung 2FA sai) de System Admin cap cao xem duoc
-- "chi tiet login history" theo `docs/02` §1.1.
CREATE TABLE system_admin_login_logs (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    admin_id      UUID REFERENCES system_admins(id),
    email         VARCHAR(255) NOT NULL,
    -- outcome la ket qua cua lan dang nhap.
    --
    -- Gia tri: SUCCESS, INVALID_PASSWORD, INVALID_TOTP, TOTP_REQUIRED,
    -- ACCOUNT_DISABLED.
    outcome       VARCHAR(32) NOT NULL,
    ip_address    TEXT,
    user_agent    TEXT,
    -- device_id dinh danh thiet bi, giong luong refresh token cua tai khoan
    -- nghiep vu.
    device_id     VARCHAR(128),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_system_admin_login_logs_outcome CHECK (
        outcome IN ('SUCCESS', 'INVALID_PASSWORD', 'INVALID_TOTP', 'TOTP_REQUIRED', 'ACCOUNT_DISABLED')
    )
);

-- Truy van lich su dang nhap theo tai khoan, va tra cuu danh sach dang nhap
-- that bai (dau hieu mot khoang thoi gian co nguoi do mat khau).
CREATE INDEX idx_system_admin_login_logs_admin ON system_admin_login_logs (admin_id, created_at DESC);

CREATE INDEX idx_system_admin_login_logs_created ON system_admin_login_logs (created_at DESC);
