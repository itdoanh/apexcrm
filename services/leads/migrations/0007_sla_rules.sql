-- Migration 0007: luật SLA cho từng trạng thái.
--
-- Theo `yeucau.md` §3.4.C (Động cơ Sự kiện Thời gian Tự động - SLA Automation Engine)
-- và `docs/04-pool-engine-security.md` §2.3.
--
-- Mỗi trạng thái trong màn hình cấu hình Admin có thể gắn một hoặc nhiều luật SLA.
-- Luật SLA là cặp (điều kiện kích hoạt) → (hành động tự động).
--
-- Ví dụ thực tế đúng yêu cầu:
-- - Luật 1: `Đang chăm sóc` > 7 ngày không cập nhật → cảnh báo Sales & Trưởng nhóm.
-- - Luật 2: `Không nghe máy (Lần 1)` > 1 giờ không cập nhật → nhắc gọi lại;
--   > 24 giờ không cập nhật → tự thu hồi đẩy về Kho Nhóm.

-- Luật SLA gắn với một trạng thái cụ thể.
--
-- `status_code` tham chiếu `statuses.status_code` (mã chữ) thay vì `status_id` vì
-- luật SLA có hiệu lực toàn hệ thống, áp dụng cho mọi cây tổ chức. Khi Admin đổi
-- mã trạng thái thì phải cập nhật luật theo cùng transaction.
CREATE TABLE status_sla_rules (
    id                    BIGSERIAL    PRIMARY KEY,
    -- Mã trạng thái mà luật này theo dõi.
    status_code           VARCHAR(64)  NOT NULL,
    -- Bậc đếm cụ thể mà luật này áp dụng. NULL nghĩa là áp dụng cho mọi bậc của
    -- trạng thái đếm, ví dụ luật "Không nghe máy > 24 giờ" áp dụng cho cả Lần 1/2/3.
    counter_step          INT          NULL CHECK (counter_step IS NULL OR counter_step > 0),
    -- Thời gian không có cập nhật mới để kích hoạt luật, tính bằng phút.
    duration_minutes      INT          NOT NULL CHECK (duration_minutes > 0),
    -- Chỉ tính trong giờ hành chính (thứ 2 đến thứ 6, 08:00-17:00 giờ Việt Nam) hay
    -- tính liên tục 24/7.
    business_hours_only   BOOLEAN      NOT NULL DEFAULT FALSE,
    -- Múi giờ dùng để xác định giờ hành chính. Lưu cố định để không phụ thuộc múi giờ
    -- của máy chủ chạy worker.
    timezone              VARCHAR(64)  NOT NULL DEFAULT 'Asia/Ho_Chi_Minh',

    -- Hành động tự động. Một luật chính là một hành động, nhiều luật cho cùng một
    -- trạng thái tạo thành nhiều hành động.
    action_type           VARCHAR(40)  NOT NULL CHECK (action_type IN (
                            'NOTIFY_OWNER', 'NOTIFY_MANAGER',
                            'AUTO_RETURN_TO_POOL', 'ADJUST_HIDDEN_SCORE')),
    -- Đích khi thu hồi về kho: TEAM | DEPT | BLOCK | TREE | COMPANY_ROOT.
    -- Chỉ có ý nghĩa với action_type = 'AUTO_RETURN_TO_POOL'.
    return_pool_scope     VARCHAR(20)  NULL CHECK (return_pool_scope IS NULL OR return_pool_scope IN (
                            'TEAM', 'DEPT', 'BLOCK', 'TREE', 'COMPANY_ROOT')),
    -- Điểm ẩn cộng/trừ khi điều chỉnh. Chỉ có ý nghĩa với ADJUST_HIDDEN_SCORE.
    hidden_score_delta    SMALLINT     NULL,
    -- Thứ tự ưu tiên khi nhiều luật cùng kích hoạt trong một lần quét.
    priority              INT          NOT NULL DEFAULT 100,
    is_active             BOOLEAN      NOT NULL DEFAULT TRUE,
    created_by_admin_id   UUID         NOT NULL,
    created_at            TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at            TIMESTAMPTZ  NOT NULL DEFAULT NOW(),

    CONSTRAINT chk_sla_action_params CHECK (
        (action_type = 'AUTO_RETURN_TO_POOL' AND return_pool_scope IS NOT NULL AND hidden_score_delta IS NULL) OR
        (action_type = 'ADJUST_HIDDEN_SCORE' AND hidden_score_delta IS NOT NULL AND return_pool_scope IS NULL) OR
        (action_type IN ('NOTIFY_OWNER', 'NOTIFY_MANAGER') AND return_pool_scope IS NULL AND hidden_score_delta IS NULL)
    )
);

-- Truy vấn chính của worker: các luật đang có hiệu lực cho một mã trạng thái,
-- sắp theo thứ tự ưu tiên.
CREATE INDEX idx_sla_rules_status ON status_sla_rules (status_code, priority, id)
    WHERE is_active = TRUE;

-- Nhật ký các lần SLA đã kích hoạt. Ghi lại để Admin tra "data nào bị thu hồi vì
-- lý do nào" và để kiểm chứng không bắn trùng.
CREATE TABLE sla_trigger_log (
    id                BIGSERIAL    PRIMARY KEY,
    rule_id           BIGINT       NOT NULL REFERENCES status_sla_rules(id),
    lead_id           UUID         NOT NULL REFERENCES leads(id),
    -- Phiên bản trạng thái lúc hẹn giờ. Nếu trạng thái đã đổi thì lần kích hoạt
    -- bị bỏ qua, nên cột này giúp đối chiếu.
    status_version    INT          NOT NULL,
    action_type       VARCHAR(40)  NOT NULL,
    -- Trạng thái thực thi: FIRED (đã chạy) | SKIPPED_VERSION (trạng thái đã đổi) |
    -- SKIPPED_DUPLICATE (luật này đã chạy với phiên bản trạng thái này rồi).
    outcome           VARCHAR(40)  NOT NULL CHECK (outcome IN (
                        'FIRED', 'SKIPPED_VERSION', 'SKIPPED_DUPLICATE', 'FAILED')),
    detail            JSONB        NOT NULL DEFAULT '{}'::jsonb,
    triggered_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

-- Chống chạy trùng: mỗi (rule, lead, status_version) chỉ được kích hoạt một lần.
-- Ràng buộc UNIQUE này là lớp bảo vệ cuối cùng, không thay thế cho việc kiểm tra
-- `status_version` trong worker.
CREATE UNIQUE INDEX uq_sla_trigger_once
    ON sla_trigger_log (rule_id, lead_id, status_version);

CREATE INDEX idx_sla_trigger_lead ON sla_trigger_log (lead_id, id);
CREATE INDEX idx_sla_trigger_time ON sla_trigger_log (triggered_at DESC);
