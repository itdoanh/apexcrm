-- Migration 0003: liên kết lead với nguồn cụ thể của cây tổ chức.
--
-- `source_code` chỉ là kênh nhập (WEBHOOK, FILE_IMPORT) nên không đủ để chọn
-- chính sách phân bổ. Chính sách phân bổ tham chiếu `lead_sources.id`, nên lead
-- phải giữ `source_id` để động cơ phân bổ biết áp dụng chính sách nào.
--
-- Cột nullable: lead tạo tay qua API không thuộc nguồn nào thì để trống, khi đó
-- động cơ phân bổ áp dụng chính sách chung (source_id IS NULL).

ALTER TABLE leads
    ADD COLUMN source_id BIGINT NULL REFERENCES lead_sources(id);

CREATE INDEX idx_leads_source ON leads (tree_id, source_id) WHERE source_id IS NOT NULL;
