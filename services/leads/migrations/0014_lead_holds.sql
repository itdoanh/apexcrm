-- Migration 0014: hộp thư chờ chia thủ công (MANUAL Holding Queue).
--
-- Theo `yeucau.md` §3.2.A-3 và `docs/03-data-distribution-engine.md` §3.3:
-- "Phân bổ Thủ công (Manual Holding Queue): Data dừng lại tại hộp thư đến của
-- cấp đó để quản lý tự tích chọn chia tay cho cấp dưới."
--
-- Vài điểm cốt lõi:
-- - Bảng `lead_holds` là hộp thư. Mỗi lead đang chờ chia nằm trong đúng một
--   hộp thư (nút tổ chức giữ data), nên ràng buộc UNIQUE theo lead.
-- - Lead được ghi trạng thái `PENDING_MANUAL_DISTRIBUTION` khi vào hộp thư. Đây
--   là trạng thái trong danh mục trạng thái động (migration 0006), được chèn
--   bởi `defaultStatuses` của service Lead.
-- - `original_status` lưu trạng thái trước khi vào hộp thư, để khi chia xong
--   lead về lại trạng thái ban đầu thay vì trạng thái "chờ chia".
-- - Hộp thư neo tại `holder_org_path` (ltree) nên cấp trên nhìn thấy hộp thư của
--   mọi nhánh con: phạm vi lọc là `holder_org_path <@ org_path` của người xem.
--
-- Không dùng `is_in_pool` để biểu diễn hộp thư: lead trong hộp thư CHƯA được
-- ai nhận, nhưng nó cũng chưa nằm kho số (kho số là nơi nhân sự tự đi nhận).
-- Vì vậy `is_in_pool` vẫn FALSE và `pool_org_path` vẫn NULL, đúng ràng buộc
-- `chk_leads_pool_path` của migration 0004.

CREATE TABLE IF NOT EXISTS lead_holds (
    id                  BIGSERIAL    PRIMARY KEY,
    tree_id             BIGINT       NOT NULL,
    lead_id             UUID         NOT NULL REFERENCES leads(id),
    -- Nút tổ chức giữ hộp thư. Hộp thư thuộc về cấp đang xử lý phân bổ.
    holder_org_node_id  BIGINT       NOT NULL,
    holder_org_path     LTREE        NOT NULL,
    -- Nguồn của data, để quản lý lọc theo lô nguồn khi chia.
    source_id           BIGINT       NULL,
    source_code         VARCHAR(64)  NOT NULL DEFAULT '',
    -- Trạng thái hộp thư: 'PENDING' | 'ASSIGNED' | 'CANCELLED'.
    status              VARCHAR(20)  NOT NULL DEFAULT 'PENDING'
                        CHECK (status IN ('PENDING', 'ASSIGNED', 'CANCELLED')),
    -- Trạng thái của lead trước khi vào hộp thư, để khôi phục khi chia xong.
    original_status     VARCHAR(64)  NOT NULL,
    created_at          TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    -- Thông tin lúc chia: người nhận, thời điểm và người thực hiện.
    assigned_at         TIMESTAMPTZ  NULL,
    assigned_to_user_id UUID         NULL,
    assigned_to_org_node_id BIGINT   NULL,
    assigned_to_org_path    LTREE    NULL,
    actor_user_id       UUID         NULL,
    -- Một lead chỉ nằm trong một hộp thư tại một thời điểm.
    CONSTRAINT uq_lead_holds_lead UNIQUE (lead_id),
    -- Đã chia thì phải có người nhận và thời điểm chia.
    CONSTRAINT chk_lead_holds_assigned CHECK (
        status <> 'ASSIGNED' OR (assigned_at IS NOT NULL AND assigned_to_user_id IS NOT NULL)
    )
);

-- Truy vấn hộp thư theo phạmvi cây và trạng thái, mới nhất trước.
CREATE INDEX IF NOT EXISTS idx_lead_holds_queue ON lead_holds (tree_id, status, holder_org_path, created_at DESC);
-- Truy vấn hộp thư của một nguồn cụ thể.
CREATE INDEX IF NOT EXISTS idx_lead_holds_source ON lead_holds (tree_id, source_id) WHERE status = 'PENDING';
-- Truy vấn lịch sử chia của một người nhận.
CREATE INDEX IF NOT EXISTS idx_lead_holds_assigned ON lead_holds (assigned_to_user_id, assigned_at DESC);
