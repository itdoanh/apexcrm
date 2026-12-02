-- Migration 0011: denh danh nhanh cua khach hang.
--
-- `customers` chi luu `primary_sales_user_id` va `marketing_owner_id`, nen khong
-- the suy ra duoc nhanh cua chu so huu ma khong join sang bang `users` (bang cua
-- IAM, service Lead khong duoc truy cap bang cua service khac).
--
-- Vay `owner_org_path` luu lai nhanh ltree cua chu so huu tai thoi diem chuyen
-- doi. Dung no de ap dung BOLA guard khi doc danh sach khach hang: quan ly
-- cap 1..5 thay khach hang co `owner_org_path <@` nhanh cua ho.
--
-- Cot nullable: khach hang den tu nguon khac (khong co lead goc) thi khong co
-- nhanh, va nhanh rong nghia la khong ai duoc gan nhin thay.
ALTER TABLE customers
    ADD COLUMN owner_org_path LTREE NULL;

-- Phuc vu loc theo nhanh (BOLA guard) va phan trang theo (converted_at, id).
CREATE INDEX idx_customers_owner_path ON customers USING GIST (owner_org_path);

-- Phuc vu doc danh sach theo chu so huu trong mot nhanh.
CREATE INDEX idx_customers_owner_keyset ON customers (tree_id, owner_org_path, converted_at DESC, id DESC);
