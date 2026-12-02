-- Module Marketing: chiến dịch, chi phí quảng cáo, sổ cái hoa hồng 3 nguồn.
--
-- Theo `yeucau.md` §2 mục 2 (Khối Marketing), nhân sự Marketing bộ sổ cái
-- hoa hồng 3 nguồn: tuyển dụng nội bộ, khách đạt điều kiện (CPA), doanh số.
--
-- Bút toán hoa hồng là append-only: trạng thái điểm từ PENDING sang APPROVED
-- rồi PAID, không quay ngược, để lịch sử đối soát không bị sửa đổi.

CREATE TABLE IF NOT EXISTS marketing_campaigns (
    id             UUID        PRIMARY KEY,
    tree_id        BIGINT      NOT NULL,
    source_id      BIGINT      NOT NULL REFERENCES lead_sources(id) ON DELETE RESTRICT,
    name           VARCHAR(200) NOT NULL,
    channel        VARCHAR(50)  NOT NULL DEFAULT '',
    tracking_code  VARCHAR(120) NOT NULL DEFAULT '',
    status         VARCHAR(20)  NOT NULL DEFAULT 'DRAFT'
                   CHECK (status IN ('DRAFT', 'RUNNING', 'PAUSED', 'ENDED')),
    budget         NUMERIC(18,2) NOT NULL DEFAULT 0 CHECK (budget >= 0),
    started_at     TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    ended_at       TIMESTAMPTZ  NOT NULL DEFAULT NOW() + INTERVAL '90 days',
    created_at     TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_marketing_campaigns_tree ON marketing_campaigns (tree_id, status);
CREATE INDEX IF NOT EXISTS idx_marketing_campaigns_source ON marketing_campaigns (source_id);

-- Chi phí quảng cáo nhập theo ngày, để hệ thống tính CPL và ROI nhất quán với
-- số lead và số khách chuyển đổi trong cùng ngày.
CREATE TABLE IF NOT EXISTS marketing_ad_spend (
    id          UUID        PRIMARY KEY,
    tree_id     BIGINT      NOT NULL,
    source_id   BIGINT      NOT NULL REFERENCES lead_sources(id) ON DELETE RESTRICT,
    spend_date  DATE        NOT NULL,
    amount      NUMERIC(18,2) NOT NULL CHECK (amount >= 0),
    currency    VARCHAR(3)  NOT NULL DEFAULT 'VND',
    channel     VARCHAR(50)  NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_marketing_ad_spend_source_date UNIQUE (source_id, spend_date, channel)
);

CREATE INDEX IF NOT EXISTS idx_marketing_ad_spend_tree_date ON marketing_ad_spend (tree_id, spend_date DESC);

-- Sổ cái hoa hồng 3 nguồn.
CREATE TABLE IF NOT EXISTS marketing_commission_entries (
    id                 UUID        PRIMARY KEY,
    tree_id            BIGINT      NOT NULL,
    user_id            UUID        NOT NULL,
    stream             VARCHAR(20)  NOT NULL
                       CHECK (stream IN ('RECRUIT', 'CPA', 'REVENUE')),
    reference          VARCHAR(120) NOT NULL DEFAULT '',
    description        VARCHAR(500) NOT NULL DEFAULT '',
    amount             NUMERIC(18,2) NOT NULL CHECK (amount >= 0),
    currency           VARCHAR(3)   NOT NULL DEFAULT 'VND',
    formula            VARCHAR(500) NOT NULL DEFAULT '',
    status             VARCHAR(20)  NOT NULL DEFAULT 'PENDING'
                       CHECK (status IN ('PENDING', 'APPROVED', 'PAID')),
    period             VARCHAR(7)   NOT NULL DEFAULT '',
    occurred_at        TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    approved_by_user_id UUID       NOT NULL,
    approved_at        TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_marketing_commission_user ON marketing_commission_entries (tree_id, user_id, period);
CREATE INDEX IF NOT EXISTS idx_marketing_commission_status ON marketing_commission_entries (tree_id, status, period);
CREATE INDEX IF NOT EXISTS idx_marketing_commission_stream ON marketing_commission_entries (tree_id, stream, period);

-- Ràng buộc: kỳ đối soát phải rỗng hoặc đúng định dạng YYYY-MM.
ALTER TABLE marketing_commission_entries
    DROP CONSTRAINT IF EXISTS ck_marketing_commission_entries_period;
ALTER TABLE marketing_commission_entries
    ADD CONSTRAINT ck_marketing_commission_entries_period
    CHECK (period = '' OR period ~ '^[0-9]{4}-[0-9]{2}$');
