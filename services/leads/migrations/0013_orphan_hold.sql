-- Migration 0013: trang thai treo ORPHAN_HOLD cho data cua nhan su nghi viec.
--
-- Theo `yeucau.md` §2.4.4: "Data dang om cua nhan su nghi viec: Chuyen vao trang
-- thai treo co kiem soat (ORPHAN_HOLD gan nhan 'Thuoc NV da nghi viec'), van
-- neo tai nhanh cua nhan su do. Cap tren truc tiep (Truong nhom / Truong phong /
-- Quan ly Ban...) nhan thong bao de chon: (a) Chuyen thu cong tung data cho
-- tung sale cu the, hoac (b) Chuyen hang loat (Batch Transfer) ve Kho so cua
-- Nhom/Phong."
--
-- Vai diem cot loi:
-- - Lead nghi viec KHONG bi day ngay ve kho so. No van nam trong danh sach
--   cham soc cua nhan su (de lich su cham soc khong bi mat), nhung nhan su do da
--   khong con quyen truy cap (token_version da tang => da bi day vang).
--   Vay lead phai duoc danh dau "treo" de khong ai nham la data dang cham soc
--   binh thuong, va de cap tren biet can xu ly.
-- - Lead treo VAN CO chu so huu (`owner_user_id` = nhan su nghi viec). Cac cot
--   `owner_*` khong bi xoa, vi `lead_ownership_history` va `lead_activities` phai
--   giu nguyen duong dan cua nhan su de khong mat dau vet lich su.
-- - Khong dung `is_in_pool` de bieu dien trang thai treo: lead treo KHONG nam
--   trong kho so, nen `is_in_pool` van FALSE va `pool_org_path` van NULL. Rang
--   buoc `chk_leads_pool_path` cua migration 0004 duoc ton tai nguyen.
--
-- Co `orphan_hold_user_id` rieng cho biet nhan su nao da nghi viec ma dang
-- giu data. Khong nen dung `owner_user_id` cho muc dich nay vi cot do doi truc tiep
-- khi cap tren chuyen data cho nguoi khac.

ALTER TABLE leads
    ADD COLUMN is_orphan_hold       BOOLEAN     NOT NULL DEFAULT FALSE,
    ADD COLUMN orphan_hold_user_id  UUID        NULL,
    ADD COLUMN orphan_hold_at       TIMESTAMPTZ NULL;

-- Lead treo thi phai biet nhan su nao da nghi viec. Nguoc lai, lead khong treo
-- thi khong duoc co thong tin treo.
ALTER TABLE leads
    ADD CONSTRAINT chk_leads_orphan_hold CHECK (
        (is_orphan_hold = FALSE AND orphan_hold_user_id IS NULL AND orphan_hold_at IS NULL) OR
        (is_orphan_hold = TRUE  AND orphan_hold_user_id IS NOT NULL AND orphan_hold_at IS NOT NULL)
    );

-- Chi muc phuc vu truy van danh sach data treo theo nhanh (cap tren xu ly
-- ban giao). Lead treo khong nam trong kho so nen chi muc nay phuc vu rieng cho
-- chuc nang ban giao.
CREATE INDEX idx_leads_orphan_hold ON leads (tree_id, owner_org_path, orphan_hold_at DESC)
    WHERE is_orphan_hold = TRUE;

-- Chi muc phuc vu truy van theo nhan su nghi viec (de xem duy nhat data ho
-- dang giu truoc khi ban giao).
CREATE INDEX idx_leads_orphan_user ON leads (tree_id, orphan_hold_user_id)
    WHERE is_orphan_hold = TRUE;

-- Bang ghi nhat ky rieng cho qua trinh ban giao data cua nhan su nghi viec.
--
-- `lead_activities` dung cho lich su cham soc cua lead. Qua trinh ban giao la
-- mot su kien quan tri, danh cho cap tren, nen dung bang rieng de:
-- - Truy van duoc "data treo cua nhan su X" ma khong can quet lai dong hoat
--   dong cua tung lead.
-- - Luu duoc hai muc chuyen doc lap: chuyen thu cong tung data cho tung sale,
--   va chuyen hang loat ve kho so.
CREATE TABLE orphan_hold_transfers (
    id              BIGSERIAL    PRIMARY KEY,
    tree_id         BIGINT       NOT NULL,
    -- Nhan su da nghi viec, chu so huu cu cua lead.
    orphan_user_id  UUID         NOT NULL,
    lead_id         UUID         NOT NULL REFERENCES leads(id),
    -- Loai ban giao: 'MANUAL_TO_USER' va 'BATCH_TO_POOL'.
    transfer_type   VARCHAR(30)  NOT NULL CHECK (transfer_type IN ('MANUAL_TO_USER', 'BATCH_TO_POOL')),
    -- Nguoi nhan sau khi ban giao. Rong khi chuyen ve kho so.
    to_user_id      UUID         NULL,
    to_org_node_id  BIGINT       NULL,
    to_org_path     LTREE        NULL,
    -- Kho so nhan lead khi chuyen hang loat. Rong khi chuyen cho nguoi.
    pool_org_path   LTREE        NULL,
    -- Nguoi thuc hien ban giao (cap tren).
    actor_user_id   UUID         NOT NULL,
    detail          JSONB        NOT NULL DEFAULT '{}'::jsonb,
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_orphan_hold_transfers_user ON orphan_hold_transfers (tree_id, orphan_user_id, created_at DESC);
CREATE INDEX idx_orphan_hold_transfers_lead ON orphan_hold_transfers (lead_id, id);
