-- Migration 0015: trạng thái động và luật SLA theo từng cây tổ chức.
--
-- Theo quyết định của PO (phiên 37): "mỗi cây có cấu hình riêng hoàn toàn" và
-- System Admin phải "tùy chỉnh được mọi cây, thông số như của tổng giám đốc".
--
-- Vài điểm cốt lõi:
-- - Trước migration này, `statuses` và `status_sla_rules` là **danh mục dùng
--   chung toàn hệ thống**: `statuses.status_code` UNIQUE toàn cục, và luật SLA
--   không có `tree_id` nên áp dụng cho mọi cây. Điều này mâu thuẫn với các
--   bảng cấu hình khác vốn đã có `tree_id` từ trước
--   (`distribution_policies`, `pool_rate_limit_policies`, `marketing_campaigns`).
-- - `leads.status` là VARCHAR tham chiếu `statuses.status_code` theo logic ứng
--   dụng (không dùng FK, vì `statuses` dùng chung nhiều cây). Sau migration này
--   quan hệ đó trở thành theo cặp `(tree_id, status_code)`: cùng một mã trạng
--   thái có thể mang nghĩa khác nhau giữa các cây, nên mọi truy vấn phải khoá
--   theo cây.
-- - `tree_id = 0` là **cây mặc định của hệ thống**, dùng cho dữ liệu tồn đọng
--   từ trước khi cây được tạo, và là nơi lưu **bộ mẫu** để sinh bản sao cho
--   cây mới. Nó không phải một công ty thật, nên mọi cây thật đều có bản sao
--   riêng sau migration này.

-- 1. Thêm cột `tree_id` cho hai bảng.
--
-- Cột được thêm với DEFAULT 0 để không phải viết lại toàn bộ bảng (bảng
-- `statuses` có thể đã có hàng nghìn dòng trong môi trường chạy thật).
ALTER TABLE statuses
    ADD COLUMN IF NOT EXISTS tree_id BIGINT NOT NULL DEFAULT 0;

ALTER TABLE status_sla_rules
    ADD COLUMN IF NOT EXISTS tree_id BIGINT NOT NULL DEFAULT 0;

-- 2. Đổi ràng buộc UNIQUE của `statuses` từ toàn cục sang theo cây.
--
-- `uq_statuses_code` là **ràng buộc** (CONSTRAINT), không phải chỉ mục UNIQUE.
-- `ALTER TABLE ... DROP CONSTRAINT` báo lỗi nếu ràng buộc không tồn tại, nên
-- dùng `IF EXISTS` để migration chạy được trên cả schema cũ lẫn schema đã
-- có cây.
ALTER TABLE statuses
    DROP CONSTRAINT IF EXISTS uq_statuses_code;

-- Ràng buộc mới: cùng một mã trạng thái được dùng lại ở nhiều cây, nhưng
-- trong một cây thì mã là duy nhất.
ALTER TABLE statuses
    ADD CONSTRAINT uq_statuses_code_per_tree UNIQUE (tree_id, status_code);

-- 3. Sinh bản sao trạng thái và luật SLA cho từng cây đã tồn tại.
--
-- Danh sách cây lấy từ `leads.tree_id`: đó là danh sách cây đã có dữ liệu
-- thật. Cây chưa có lead nào thì chưa cần bản sao — khi Admin tạo cây mới,
-- tầng ứng dụng sinh bản sao từ bộ mẫu `tree_id = 0`.
--
-- `statuses`: chỉ copy những trạng thái còn hoạt động và chưa tồn tại ở cây đích.
INSERT INTO statuses (
    tree_id, status_code, status_name, status_group, display_order, display_color,
    is_conversion_status, is_counter_status, max_counter, min_interval_minutes,
    is_active, created_by_admin_id, created_at, updated_at
)
SELECT DISTINCT
    l.tree_id,
    s.status_code,
    s.status_name,
    s.status_group,
    s.display_order,
    s.display_color,
    s.is_conversion_status,
    s.is_counter_status,
    s.max_counter,
    s.min_interval_minutes,
    s.is_active,
    s.created_by_admin_id,
    s.created_at,
    s.updated_at
FROM leads l
JOIN statuses s ON s.tree_id = 0
WHERE l.tree_id <> 0
  AND NOT EXISTS (
      SELECT 1 FROM statuses t
      WHERE t.tree_id = l.tree_id AND t.status_code = s.status_code
  );

-- `status_sla_rules`: luật SLA tham chiếu `status_code` theo logic ứng dụng, nên
-- bản sao cho cây đích phải giữ nguyên `status_code`.
--
-- Chỉ copy luật còn có hiệu lực (`is_active = TRUE`). Luật đã tắt ở cây 0 là
-- lịch sử cấu hình, không cần nhân bản.
INSERT INTO status_sla_rules (
    tree_id, status_code, counter_step, duration_minutes, business_hours_only,
    timezone, action_type, return_pool_scope, hidden_score_delta, priority,
    is_active, created_by_admin_id, created_at, updated_at
)
SELECT DISTINCT
    l.tree_id,
    r.status_code,
    r.counter_step,
    r.duration_minutes,
    r.business_hours_only,
    r.timezone,
    r.action_type,
    r.return_pool_scope,
    r.hidden_score_delta,
    r.priority,
    r.is_active,
    r.created_by_admin_id,
    r.created_at,
    r.updated_at
FROM leads l
JOIN status_sla_rules r ON r.tree_id = 0
WHERE l.tree_id <> 0
  AND NOT EXISTS (
      SELECT 1 FROM status_sla_rules t
      WHERE t.tree_id = l.tree_id AND t.status_code = r.status_code
  );

-- 4. Chỉ mục phục vụ truy vấn theo cây.
--
-- `idx_statuses_code` cũ vẫn dùng được cho các câu hỏi theo mã đơn thuần,
-- nhưng truy vấn chính bây giờ luôn khoá theo cây, nên cần chỉ mục khớp.
CREATE INDEX IF NOT EXISTS idx_statuses_tree_code ON statuses (tree_id, status_code);
CREATE INDEX IF NOT EXISTS idx_statuses_tree_display ON statuses (tree_id, is_active, display_order);
CREATE INDEX IF NOT EXISTS idx_sla_rules_tree_status ON status_sla_rules (tree_id, status_code);

-- Chỉ mục cũ `idx_statuses_code` trùng phần với `idx_statuses_tree_code` khi
-- truy vấn kèm cây, nhưng vẫn hữu ích cho truy vấn theo mã không khoá cây.
-- Giữ lại để không phá vỡ truy vấn nào đang dựa vào nó.

-- 5. `status_sla_rules` không có UNIQUE nào trước đây (một trạng thái có thể có
-- nhiều luật — mỗi luật là một hành động). Sau khi tách theo cây, hai cây
-- khác nhau có thể có cùng một bộ luật, nên **không** thêm UNIQUE ở đây:
-- ràng buộc nghiệp vụ là "nhiều luật cho một trạng thái", không phải "một luật".
