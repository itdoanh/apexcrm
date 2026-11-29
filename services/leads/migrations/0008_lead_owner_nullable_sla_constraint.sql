-- Migration 0008: cho phép lead nằm kho không có chủ sở hữu, và biến chỉ mục UNIQUE
-- của nhật ký SLA thành ràng buộc để dùng được `ON CONFLICT ON CONSTRAINT`.
--
-- Theo `yeucau.md` §3.4.C: hành động `AUTO_RETURN_TO_POOL` phải "xóa quyền truy cập
-- của sale đó tức thì", và `docs/06` phân hệ 6 yêu cầu "không thực thi trùng action".
--
-- Vài điểm cốt lõi:
-- - Migration 0001 khai báo `owner_user_id`, `owner_org_node_id`, `owner_org_path` là
--   `NOT NULL`. Nhưng lead nằm trong kho số thì **không có chủ sở hữu**: nó chưa ai
--   nhận. Migration 0004 đã thêm cột `is_in_pool` nhưng không nới lỏng ràng buộc cũ,
--   nên mọi thao tác "trả về kho" đều không thể xoá chủ sở hữu. Vì vậy ba cột này
--   phải cho phép NULL.
-- - Ràng buộc `chk_leads_pool_path` của migration 0004 đã loại trạng thái nửa vời:
--   lead nằm kho thì phải có `pool_org_path`, lead không nằm kho thì phải không có.
--   Ba cột chủ sở hữu không thuộc ràng buộc đó, nên việc nới NULL không làm hỏng nó.
-- - `uq_sla_trigger_once` là **chỉ mục UNIQUE**, không phải ràng buộc. Câu lệnh
--   `ON CONFLICT ON CONSTRAINT uq_sla_trigger_once` chỉ chấp nhận tên ràng buộc, nên
--   đổi thành `ON CONFLICT (rule_id, lead_id, status_version)` là cách đúng và không
--   phụ thuộc tên. Tuy nhiên tên ràng buộc rõ ràng giúp log và `pg_constraint` dễ tra.

-- 1. Lead nằm kho không có chủ sở hữu.
--
-- `owner_user_id` cho phép NULL vì lead trong kho chưa ai nhận. `owner_org_node_id`
-- và `owner_org_path` cũng cho phép NULL vì cùng lý do: khi lead vừa được nhận từ
-- kho thì nó chưa có chủ, và các bản ghi lịch sử sở hữu vẫn phải ghi được.
ALTER TABLE leads
    ALTER COLUMN owner_user_id     DROP NOT NULL,
    ALTER COLUMN owner_org_node_id DROP NOT NULL,
    ALTER COLUMN owner_org_path    DROP NOT NULL;

-- Chỉ mục GIST trên `owner_org_path` không nhận NULL, nên phải bỏ ràng buộc NOT NULL
-- mà giữ chỉ mục: PostgreSQL bỏ qua các dòng có NULL trong chỉ mục GIST.
--
-- `idx_leads_owner_keyset` dùng cho danh sách của nhân viên: khi lead nằm kho thì
-- `owner_user_id` NULL nên không khớp điều kiện `owner_user_id = $1`, đúng như mong
-- muốn (nhân viên không thấy lead nằm kho của người khác).

-- 2. Chỉ mục UNIQUE của nhật ký SLA thành ràng buộc UNIQUE.
--
-- `ON CONFLICT ON CONSTRAINT` yêu cầu một **ràng buộc** có tên. Chỉ mục UNIQUE không
-- phải ràng buộc, nên câu lệnh đó báo lỗi "constraint does not exist" khi chạy trên
-- schema cũ. Đổi thành ràng buộc UNIQUE với cùng tên thì cả hai cách viết đều
-- dùng được, và tên `uq_sla_trigger_once` vẫn giữ nguyên để các câu lệnh hiện có
-- trong crate `apex-sla-rs` tiếp tục chạy đúng.
DROP INDEX IF EXISTS uq_sla_trigger_once;

ALTER TABLE sla_trigger_log
    ADD CONSTRAINT uq_sla_trigger_once UNIQUE (rule_id, lead_id, status_version);

-- Chỉ mục phục vụ truy vấn theo lead và theo thời điểm kích hoạt vẫn giữ nguyên.
CREATE INDEX IF NOT EXISTS idx_sla_trigger_lead ON sla_trigger_log (lead_id, id);
CREATE INDEX IF NOT EXISTS idx_sla_trigger_time ON sla_trigger_log (triggered_at DESC);
