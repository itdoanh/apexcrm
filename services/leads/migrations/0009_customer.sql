-- Migration 0009: bảng khách hàng và giao dịch khách hàng.
--
-- Theo `yeucau.md` §3.4.D (Luồng Chuyển đổi Data → Khách hàng) và §5.3 (danh mục
-- dữ liệu Phân 3: Nhóm Khách hàng, Doanh thu & Hoa hồng 3 nguồn Marketing).
--
-- Vài điểm cốt lõi:
-- - Lead gốc và khách hàng là hai phân hệ riêng. Lead gốc là dữ liệu tiếp cận
--   mới; khách hàng là khách đã có giao dịch tài chính. Một khách hàng có thể
--   đã mua trước đó, nên khách hàng không có một lead gốc duy nhất:
--   `origin_lead_id` chỉ ghi lead đầu tiên tạo ra khách hàng.
-- - `amount` và các cột `total_*` dùng NUMERIC(18,2) để số tiền chính xác tuyệt
--   đối. Không dùng float: cộng dồn tiền phải đúng đến đồng.
-- - `leads.customer_id` trỏ tới khách hàng sau khi chuyển đổi. Lead đã chuyển
--   đổi không quay lại kho số nữa (`is_converted_customer = TRUE`).

-- Khách hàng chính thức của hệ thống.
--
-- `customer_code` định dạng KH-YYYYMM-XXXXX: YYYYMM là tháng chuyển đổi, XXXXX là
-- số thứ tự trong tháng đó. Mã này là định danh nghiệp vụ mà người dùng nhắc ra,
-- nên sinh từ sequence để không trùng.
CREATE TABLE customers (
    id                      UUID         PRIMARY KEY,
    tree_id                 BIGINT       NOT NULL,
    -- Lead gốc đã tạo ra khách hàng này. NULL khi khách hàng đến từ nguồn khác.
    origin_lead_id          UUID         NULL REFERENCES leads(id),
    -- Mã khách hàng nghiệp vụ: KH-YYYYMM-XXXXX.
    customer_code           VARCHAR(20)  NOT NULL,
    full_name               VARCHAR(200) NOT NULL DEFAULT '',
    -- Số điện thoại giống lead: chỉ lưu bản mã hoá và chỉ mục HMAC.
    phone_encrypted         BYTEA        NOT NULL,
    phone_hash              BYTEA        NOT NULL,
    phone_masked            VARCHAR(32)  NOT NULL DEFAULT '',
    -- Mã tài khoản MXV / CQG, nếu khách đã cung cấp.
    mxv_account_code        VARCHAR(64)  NULL,
    cqg_account_code        VARCHAR(64)  NULL,
    -- Nhân viên sales phụ trách chính.
    primary_sales_user_id   UUID         NULL,
    -- Nhân viên marketing phụ trách (nguồn của hoa hồng nguồn 2 và 3).
    marketing_owner_id      UUID         NULL,
    -- Tổng doanh thu khóa học. NUMERIC để chính xác tuyệt đối.
    total_course_revenue    NUMERIC(18,2) NOT NULL DEFAULT 0 CHECK (total_course_revenue >= 0),
    -- Tổng ký quỹ đã nộp (Margin).
    total_margin_deposited  NUMERIC(18,2) NOT NULL DEFAULT 0 CHECK (total_margin_deposited >= 0),
    -- Tổng khối lượng lô đã giao dịch. NUMERIC(14,4) cho khối lượng có phần thập phân.
    total_lots_traded       NUMERIC(14,4) NOT NULL DEFAULT 0 CHECK (total_lots_traded >= 0),
    -- Phân hạng khách hàng.
    customer_tier           VARCHAR(30)  NOT NULL DEFAULT 'MOI',
    -- Thời điểm chuyển đổi từ lead sang khách hàng.
    converted_at            TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_at              TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at              TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_customers_code UNIQUE (customer_code),
    CONSTRAINT uq_customers_phone_per_tree UNIQUE (tree_id, phone_hash)
);

-- Chỉ mục phục vụ danh sách khách hàng theo cây và theo sales phụ trách.
CREATE INDEX idx_customers_tree ON customers (tree_id, converted_at DESC, id DESC);
CREATE INDEX idx_customers_sales ON customers (primary_sales_user_id, converted_at DESC);
CREATE INDEX idx_customers_marketing ON customers (marketing_owner_id, converted_at DESC);
CREATE INDEX idx_customers_phone_hash ON customers (phone_hash);

-- Giao dịch tài chính của khách hàng.
--
-- Mỗi giao dịch đều ghi `evidence_s3_key` trỏ tới ảnh biên lai chuyển khoản trên
-- S3/MinIO. `verify_status` cho phép kế toán đối soát sau: giao dịch mới tạo ở
-- trạng thái PENDING, kế toán xác nhận rồi chuyển sang VERIFIED.
CREATE TABLE customer_transactions (
    id                  UUID         PRIMARY KEY,
    customer_id         UUID         NOT NULL REFERENCES customers(id),
    -- Lead phát sinh giao dịch (có thể NULL khi khách hàng giao dịch lại).
    lead_id             UUID         NULL REFERENCES leads(id),
    -- Loại giao dịch.
    tx_type             VARCHAR(40)  NOT NULL CHECK (tx_type IN (
                            'COURSE_DEPOSIT', 'COURSE_FULL', 'MARGIN_DEPOSIT',
                            'MARGIN_WITHDRAW', 'TRADING_LOT_FEE')),
    -- Số tiền. NUMERIC(18,2) để chính xác tuyệt đối, không dùng float.
    amount              NUMERIC(18,2) NOT NULL CHECK (amount >= 0),
    -- Đơn vị tiền tệ.
    currency            VARCHAR(3)   NOT NULL DEFAULT 'VND',
    -- Khối lượng lô (chỉ dùng với giao dịch lô).
    lot_volume          NUMERIC(14,4) NULL,
    -- Khoá của ảnh biên lai trên S3/MinIO.
    evidence_s3_key     VARCHAR(512) NULL,
    -- Người ghi nhận giao dịch.
    recorded_by_user_id UUID         NOT NULL,
    -- Người đối soát xác nhận.
    verified_by_user_id UUID         NULL,
    verify_status       VARCHAR(20)  NOT NULL DEFAULT 'PENDING' CHECK (verify_status IN (
                            'PENDING', 'VERIFIED', 'REJECTED')),
    -- Thời điểm phát sinh giao dịch theo người ghi nhận.
    occurred_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_at          TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_customer_tx_customer ON customer_transactions (customer_id, occurred_at DESC, id DESC);
CREATE INDEX idx_customer_tx_lead ON customer_transactions (lead_id);
CREATE INDEX idx_customer_tx_pending ON customer_transactions (verify_status, occurred_at DESC)
    WHERE verify_status = 'PENDING';

-- Liên kết lead với khách hàng sau khi chuyển đổi.
--
-- `customer_id` cho phép NULL: lead chưa chuyển đổi vẫn NULL. Các lead đã chuyển
-- đổi không quay lại kho số (migration 0005 lọc bằng `is_converted_customer`).
ALTER TABLE leads
    ADD COLUMN customer_id UUID NULL REFERENCES customers(id);

CREATE INDEX idx_leads_customer ON leads (customer_id) WHERE customer_id IS NOT NULL;

-- Sequence sinh mã khách hàng KH-YYYYMM-XXXXX.
--
-- Mã gồm tháng chuyển đổi và số thứ tự trong tháng. Sequence cấp phát theo thứ tự
-- tăng dần, và mã được gắn tay theo tháng nên khởi động lại sequence mỗi tháng là
-- không cần: bộ đếm chạy liên tục, và số thứ tự vẫn là duy nhất trong tháng đó vì
-- mã gồm cả tháng.
CREATE SEQUENCE customer_code_seq;

-- Hàm sinh mã khách hàng theo định dạng KH-YYYYMM-XXXXX.
--
-- Dùng `to_char` trên thời điểm hiện tại theo múi giờ giờ phân bố. Sequence đảm
-- bảo phần sau là duy nhất trong toàn hệ thống.
CREATE FUNCTION customer_code_next(p_created_at TIMESTAMPTZ DEFAULT NOW())
RETURNS VARCHAR(20)
LANGUAGE sql
VOLATILE
AS $$
    SELECT 'KH-' || to_char(p_created_at AT TIME ZONE 'Asia/Ho_Chi_Minh', 'YYYYMM')
           || '-' || lpad(nextval('customer_code_seq')::TEXT, 5, '0');
$$;

-- Mỗi khách hàng mới có một mã. Sequence bắt đầu từ 1.
SELECT setval('customer_code_seq', 1, false);
