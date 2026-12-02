-- Migration 0006: so thu tu phien dang nhap cho moi nguoi dung.
--
-- `yeucau.md` §5.4 yeu cau: "khi HR chuyen nhan su sang INACTIVE, tang
-- `token_version` trong Redis -> lap tuc dang xuat dong thoi ca Web lan Mobile".
--
-- Coi `token_version` la so thu tu phien cua nguoi dung:
--   - Moi lan nguoi dung ROI KHOI trang thai ACTIVE, so nay tang them 1.
--   - Access token mang claim `token_version` cua thoi diem cap.
--   - Gateway/BFF doc gia tri hien hanh trong Valkey va so sanh voi claim.
--     Token nao co claim nho hon gia tri hien hanh deu bi tu choi.
--
-- Gia tri nguon su that nam trong PostgreSQL (bang nay). Valkey chi luu ban sao
-- de Gateway doc nhanh khong phai goi IAM moi request. Mat Valkey thi mat ban
-- sao, khong mat lich su thu hoi phien.
--
-- Quy tac tang gia tri:
--   - Tao ho so moi: 0 (chua tung co phien nao).
--   - ActivateByHR / Reactivate: KHONG tang o lan activate dau tien.
--   - Deactivate (ACTIVE -> INACTIVE): tang 1. Day la yeu cau cua yeucau.md §5.4.
--   - Reactivate (INACTIVE -> ACTIVE): tang 1 them. Token cu da phat truoc khi
--     nghi viec van mang version cu, nen phai tang them mot lan nua de token cu
--     khong song lai khi nhan su duoc tuyen lai.

ALTER TABLE users
    ADD COLUMN token_version BIGINT NOT NULL DEFAULT 0;

-- Chi so phuc vu truy van "danh sach nhan su vua bi thu hoi phieng", de bao cao
-- va doi soat nhan su.
CREATE INDEX idx_users_token_version ON users (token_version)
    WHERE token_version > 0;
