-- Migration 0005: cột trạng thái chuyển đổi khách hàng cho kho số.
--
-- Theo `docs/04-pool-engine-security.md` §3.3 và §6.1, mọi câu truy vấn kho số đều
-- lọc `is_converted_customer = FALSE`: một lead đã trở thành khách hàng giao dịch
-- thì không được quay lại kho số, vì kho số là nguồn data tiếp cận khách hàng mới.
--
-- Migration 0004 đã được áp dụng ở môi trường kiểm thử, nên cột này phải nằm ở
-- migration riêng thay vì sửa lại 0004.

ALTER TABLE leads
    ADD COLUMN is_converted_customer BOOLEAN NOT NULL DEFAULT FALSE;

-- Hai chỉ mục kho số phải loại trừ lead đã chuyển đổi, đúng như `docs/04` §6.1.
DROP INDEX IF EXISTS idx_leads_pool_gi;
DROP INDEX IF EXISTS idx_leads_pool_rank;

CREATE INDEX idx_leads_pool_gi ON leads USING GIST (pool_org_path)
    WHERE is_in_pool = TRUE AND is_converted_customer = FALSE;
CREATE INDEX idx_leads_pool_rank ON leads (pool_priority_rank DESC, entered_pool_at ASC, id ASC)
    WHERE is_in_pool = TRUE AND is_converted_customer = FALSE;
