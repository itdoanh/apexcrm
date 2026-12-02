-- Migration 0002: Chinh sach thong bao theo cay cho System Admin.
--
-- Yeu cau cua PO (phien 38): moi cay to chuc co bo cau hinh thong bao rieng, va
-- Admin phai "tuy chinh duoc moi cay, moi thong so nhu cua tong giam doc".
--
-- Vi sao bang rieng, khong them cot vao `notification_policies`:
--
-- - `notification_policies` (migration 0001) la cau hinh theo TAI KHOAN:
--   khoa duy nhat la (scope_type, event_code, defined_by_actor_id,
--   target_org_path, target_user_id). Moi pham vi deu gan mot `defined_by_actor_id`
--   la nguoi dat, va pham vi `ORG_NODE_ANCESTOR` gan mot nhanh to chuc.
-- - Cau hinh theo CAY la khai niem khac: mot dong cho ca cay, khong gan nguoi dat
--   la nguoi dung nghiep vu (System Admin nam ngoai cay to chuc, khong co ma ho so
--   trong bang `users`).
-- - Them cot vao `notification_policies` se lam vo UNIQUE NULLS NOT DISTINCT va
--   lam khoa duy nhat, va se lam rong nghiep vu cho ca nguoi dung.
--
-- Vay vay: bang rieng `notification_tree_policies`, va chinh sach theo cay la mot
-- TANG BO SUNG trong chuong trinh phan giai 3 tang, khong thay the tang nao.
--
-- Co so khoa ngoai:
--
-- - `tree_id` khong co khoa ngoai toi bang `org_trees` cua IAM. Ly do giong bang
--   `notification_policies`: moi service co DB rieng, `org_trees` nam o DB IAM.
--   Thay vao do, `tree_id` la khoa logic, va IAM la ben xac thuc: chi IAM moi
--   goi duoc endpoint nay (qua credential noi bo), va IAM da kiem tra cay co
--   ton tai truoc khi goi.
--
-- UNIQUE (tree_id, event_code): mot cay chi co mot cau hinh cho mot ma su kien.
-- Khong co `defined_by_actor_id` trong khoa, vi cau hinh theo cay la cua ca cay.

CREATE TABLE notification_tree_policies (
    id                      BIGSERIAL    PRIMARY KEY,
    -- Cay to chuc ma cau hinh nay ap dung.
    tree_id                 BIGINT       NOT NULL CHECK (tree_id > 0),
    -- Ma su kien, giong voi `notification_policies.event_code`.
    event_code              VARCHAR(100) NOT NULL,
    -- Nguoi dat cau hinh: tai khoan System Admin that.
    --
    -- Ghi lai vi giao dien hien thi "ai da cau hinh cay nay", va de truy vet
    -- khi co khiếu nại. KHONG phai khoa ngoai toi `users` vi System Admin
    -- nam ngoai cay to chuc.
    defined_by_admin_id     UUID         NOT NULL,
    -- Chinh sach co bat khong.
    is_enabled              BOOLEAN      NOT NULL DEFAULT TRUE,
    -- Che do giao: REALTIME | DIGEST_5M | DIGEST_15M | DIGEST_HOURLY | OFF.
    --
    -- Ranh buoc giong het bang `notification_policies.delivery_mode`.
    delivery_mode           VARCHAR(30)  NOT NULL CHECK (delivery_mode IN (
                                'REALTIME', 'DIGEST_5M', 'DIGEST_15M', 'DIGEST_HOURLY', 'OFF')),
    -- Kenh giao: {"in_app":true,"sound":true,"vibration":true,"web_push":false,"mobile_push":false}
    channels                JSONB        NOT NULL DEFAULT '{"in_app":true,"sound":true,"vibration":true,"web_push":false,"mobile_push":false}'::jsonb,
    -- Khoa cap duoi khong duoc tu sua.
    --
    -- Cau hinh theo cay co the khoa cap duoi trong cay (nguoi dung khong duoc
    -- tu tat thong bao cua cay). Do la uu tien cao hon ca cau hinh theo nhanh.
    lock_subordinate_override BOOLEAN     NOT NULL DEFAULT FALSE,
    created_at              TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at              TIMESTAMPTZ  NOT NULL DEFAULT NOW(),

    -- Mot cay chi co mot cau hinh cho mot ma su kien.
    CONSTRAINT uq_notification_tree_policies UNIQUE (tree_id, event_code)
);

-- Truy van chinh: doc cau hinh theo cay cho mot ma su kien cua nhieu cay.
CREATE INDEX idx_notification_tree_policies_event ON notification_tree_policies (event_code, tree_id);

-- Them `tree_id` vao bang dem cho bo gom tin.
--
-- Ly do: bo gom tin phan giai lai chinh sach khi gom (chinh sach co the da doi
-- giua luc su kien xay ra va luc gom). De phan giai dung tang cau hinh theo cay,
-- bo gom can biet su kien do thuoc cay nao.
--
-- NULL cho su kien cu (da gom truoc migration nay): khi do khong co tang cau hinh
-- theo cay nao ap dung, va chinh sach phan gia nhu cu.
ALTER TABLE notification_events
    ADD COLUMN tree_id BIGINT NULL;

-- Chi doc cac su kien da gom cho nhanh co the xuat phat tu moi cay.
--
-- Chi muc nay dung cho bo gom tin quet su kien cho gom theo cay. Cac truy van
-- khac theo `event_code` va `user_id` nen khong gap.
CREATE INDEX idx_notification_events_tree_pending ON notification_events (tree_id, event_code, user_id, event_timestamp)
    WHERE aggregated_into_notification_id IS NULL AND discarded_at IS NULL;
