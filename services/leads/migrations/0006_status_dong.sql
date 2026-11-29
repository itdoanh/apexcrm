-- Migration 0006: trạng thái động, đếm "Không nghe máy" và lịch sử sở hữu lead.
--
-- Theo `yeucau.md` §3.4.A (cấu trúc bản ghi data) và §3.4.B (trạng thái động + đếm
-- Không nghe máy 1/2/3 + chống gian lận), `docs/04-pool-engine-security.md` §2.3.
--
-- Vài điểm cốt lõi:
-- - Bảng `leads` hiện có cột `status` kiểu VARCHAR, là mã trạng thái dạng chữ. Bảng
--   `statuses` là danh mục trạng thái động mà Admin CRUD, nên `leads.status` tham chiếu
--   `statuses.status_code` theo logic ứng dụng (không dùng FK vì `statuses` là bảng
--   dùng chung cho nhiều cây tổ chức còn `leads.status` thuộc từng cây).
-- - Bộ đếm `no_answer_count` được theo dõi **theo từng chu kỳ sở hữu của từng sale**:
--   khi lead đổi chủ sở hữu thì chu kỳ đếm bắt đầu lại. Vì vậy bộ đếm cùng mốc thời
--   gian bấm gần nhất nằm trên `leads`, còn lịch sử từng lần bấm nằm ở
--   `lead_ownership_history` và `lead_activities`.
-- - `min_interval_minutes` là khoảng cách tối thiểu giữa hai lần bấm cùng trạng thái đếm
--   trong cùng một chu kỳ sở hữu. Đây là cơ chế chống gian lận do Admin cấu hình.

-- Danh mục trạng thái động. System Admin có toàn quyền thêm/sửa/sắp xếp/ẩn
-- (yeucau.md §3.4.B). Trạng thái thuộc nhóm tài chính có `is_conversion_status = TRUE`
-- để mở Modal Xác nhận Giao dịch (yeucau.md §3.4.D).
CREATE TABLE statuses (
    id                    BIGSERIAL    PRIMARY KEY,
    status_code           VARCHAR(64)  NOT NULL,
    status_name           VARCHAR(100) NOT NULL,
    -- Nhóm trạng thái: CONTACT_ATTEMPT | QUALIFICATION | CONVERSION.
    status_group          VARCHAR(50)  NOT NULL DEFAULT 'CONTACT_ATTEMPT'
                          CHECK (status_group IN ('CONTACT_ATTEMPT', 'QUALIFICATION', 'CONVERSION')),
    -- Thứ tự hiển thị trên dropdown, số nhỏ hiển thị trước.
    display_order         INT          NOT NULL DEFAULT 0,
    -- Màu badge, là nguồn sự thật cho giao diện (frontend không hard-code map màu).
    display_color         VARCHAR(20)  NOT NULL DEFAULT 'neutral',
    -- Trạng thái thuộc nhóm tài chính, mở Modal giao dịch khi chuyển sang.
    is_conversion_status  BOOLEAN      NOT NULL DEFAULT FALSE,
    -- Trạng thái đếm: mỗi lần bấm sẽ tự tăng bậc "Lần 1", "Lần 2", "Lần 3".
    is_counter_status     BOOLEAN      NOT NULL DEFAULT FALSE,
    -- Trần số lần đếm. NULL nghĩa là không giới hạn.
    max_counter           INT          NULL CHECK (max_counter IS NULL OR max_counter > 0),
    -- Ít nhất N phút giữa hai lần bấm cùng trạng thái đếm trong một chu kỳ sở hữu.
    min_interval_minutes  INT          NOT NULL DEFAULT 0 CHECK (min_interval_minutes >= 0),
    -- Ẩn trạng thái khỏi dropdown nhưng không xoá, để dữ liệu lịch sử còn đọc được.
    is_active             BOOLEAN      NOT NULL DEFAULT TRUE,
    created_by_admin_id   UUID         NOT NULL,
    created_at            TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at            TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_statuses_code UNIQUE (status_code),
    -- Trạng thái đếm thì phải có trần, và không đếm thì không được có trần.
    CONSTRAINT chk_statuses_counter CHECK (
        (is_counter_status = FALSE AND max_counter IS NULL) OR
        (is_counter_status = TRUE  AND max_counter IS NOT NULL)
    )
);

CREATE INDEX idx_statuses_display ON statuses (is_active, display_order);
CREATE INDEX idx_statuses_code ON statuses (status_code);
CREATE INDEX idx_statuses_counter ON statuses (status_code) WHERE is_counter_status = TRUE;

-- Lịch sử sở hữu lead: ghi lại mọi lần gán, chuyển nhân sự, trả kho và nhận lại.
-- `yeucau.md` §3.4.A yêu cầu "Lịch sử toàn phần": sự kiện gán/chuyển nhân sự & cấp bậc,
-- lịch sử trả kho/nhận kho. Bảng này giữ chu kỳ sở hữu để đếm "Không nghe máy" biết
-- bộ đếm phải bắt đầu lại từ đâu khi lead đổi chủ.
CREATE TABLE lead_ownership_history (
    id                BIGSERIAL    PRIMARY KEY,
    lead_id           UUID         NOT NULL REFERENCES leads(id),
    -- Chủ sở hữu trước đó. NULL nghĩa là lead vừa được nhận từ kho hoặc vừa tạo.
    from_user_id      UUID         NULL,
    -- Chủ sở hữu sau đó.
    to_user_id        UUID         NULL,
    -- Cấp bậc của chủ sở hữu sau đó, để báo cáo theo cấp.
    to_org_node_id    BIGINT       NULL,
    to_org_path       LTREE        NULL,
    -- Loại chuyển đổi sở hữu.
    change_type       VARCHAR(40)  NOT NULL CHECK (change_type IN (
                        'CREATED', 'ASSIGNED', 'TRANSFERRED', 'RETURNED_TO_POOL',
                        'CLAIMED_FROM_POOL', 'SLA_RECLAIMED', 'CONVERTED_TO_CUSTOMER')),
    -- Bộ đếm "Không nghe máy" tính đến thời điểm chuyển đổi, để audit được
    -- vì sao chu kỳ sở hữu mới bắt đầu từ số nào.
    counter_at_change INT          NOT NULL DEFAULT 0,
    actor_user_id     UUID         NULL,
    detail            JSONB        NOT NULL DEFAULT '{}'::jsonb,
    occurred_at       TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_lead_ownership_lead ON lead_ownership_history (lead_id, id);
CREATE INDEX idx_lead_ownership_to_user ON lead_ownership_history (to_user_id, id);

-- Bộ đếm chống gian lận trên lead. Hai cột này phục vụ cơ chế `auto_increment_counter`:
-- `no_answer_count` là bậc đếm hiện tại trong chu kỳ sở hữu, còn
-- `last_counter_at` là mốc thời gian bấm gần nhất để chặn spam theo
-- `min_interval_minutes` của trạng thái đếm.
--
-- Ràng buộc CHECK bắt buộc đồng bộ: có bộ đếm thì phải có mốc thời gian.
ALTER TABLE leads
    ADD COLUMN no_answer_count INT NOT NULL DEFAULT 0 CHECK (no_answer_count >= 0),
    ADD COLUMN last_counter_at   TIMESTAMPTZ NULL,
    ADD CONSTRAINT chk_leads_counter CHECK (
        no_answer_count = 0 OR last_counter_at IS NOT NULL
    );

-- Hoạt động cấp hệ thống (tạo/sửa trạng thái trong danh mục) không gắn với một lead
-- cụ thể nên `lead_id` phải cho phép rỗng. Ràng buộc khóa ngoại vẫn còn nên lead_id
-- rỗng không làm hỏng dữ liệu.
ALTER TABLE lead_activities
    ALTER COLUMN lead_id DROP NOT NULL;

-- Trạng thái động được tham chiếu bằng mã chữ (`leads.status`), nên cần tra cứu nhanh
-- theo mã để hiển thị tên và nhận diện trạng thái đếm.
CREATE INDEX idx_leads_status ON leads (tree_id, status);
