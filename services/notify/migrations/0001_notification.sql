-- Migration 0001: Trung tam Thong bao Da tang.
--
-- Theo `yeucau.md` §8 (He thong thong bao da tang va Trung tam thong bao) va
-- `docs/05` (He thong thong bao da tang). Ban nay mo ta duoc mo hinh fan-out lai:
--
-- - `notification_broadcasts`: thong bao toan he thong, bao tri, cong ty. Chi luu
--   MOT ban ghi, doc fan-out (fan-out on read) khi nguoi dung mo trung tam thong bao.
-- - `notification_broadcast_reads`: danh dau da doc, ghi mot dong khi nguoi dung
--   that su bam doc.
-- - `user_notifications`: thong bao ca nhan (data moi, luong, SLA, duyet nhan su).
--   Ghi fan-out (fan-out on write) ngay khi su kien xay ra.
-- - `notification_events`: bo dem cho bo gom tin (Digest Aggregator) chong bao thong bao.
-- - `notification_policies`: chinh sach 3 tang.
-- - `user_notification_unread_counts`: dem chua doc theo danh muc, phuc vu badge.
--
-- Vai diem cot loi:
-- - Bang nay thuoc DB rieng cua service Notify, khong dung chung DB Lead. Vay vay
--   `recipient_user_id` khong tao khoa ngoai toi bang `users` cua IAM: moi service
--   co DB rieng, va `users` nam o DB IAM. Tham chieu chinh sach 3 tang dung
--   `target_org_path` (ltree) va `target_user_id` (UUID thuoc) ma khong can FK.
-- - Rang buoc UNIQUE cua `notification_policies` dung bieu thuc `COALESCE` de
--   tranh truong hop NULL khong duoc xem la trung nhau trong PostgreSQL.
-- - `user_notifications` CHUA partition trong giai doan 1. Uoc luong < 5 trieu dong
--   nam, mot bang + chi muc du la du. Khi vuot ~20 trieu dong thi chuyen sang
--   `PARTITION BY RANGE (created_at)` theo thang; luc do khoa chinh phai chua cot
--   partition va bo REFERENCES toi bang khac.
-- - `outbox_events` la bang outbox rieng cua service Notify, giong cau truc bang
--   cua service Lead. No giu su kien `crm.notifications.created` de relay day
--   len Kafka, giup frontend theo doi bang listener.

CREATE EXTENSION IF NOT EXISTS ltree;

-- Chinh sach thong bao 3 tang.
--
-- `scope_type`:
-- - `GLOBAL_ADMIN`: cau hinh goc cua System Admin, ap dung cho toan he thong.
-- - `ORG_NODE_ANCESTOR`: cau hinh cua cap tren cho nhanh vien duoi trong nhanh.
-- - `USER_PERSONAL`: lua chon ca nhan cua nguoi dung.
CREATE TABLE notification_policies (
    id                      BIGSERIAL    PRIMARY KEY,
    scope_type              VARCHAR(40)  NOT NULL CHECK (scope_type IN (
                                'GLOBAL_ADMIN', 'ORG_NODE_ANCESTOR', 'USER_PERSONAL')),
    -- Ma su kien, ví dụ `MANUAL_DATA_ARRIVED`, `AUTO_DATA_DISTRIBUTED`,
    -- `LEAD_ASSIGNED_TO_ME`, `SLA_COMPLIANCE_ALERT`.
    event_code              VARCHAR(100) NOT NULL,
    -- Nguoi dat chinh sach.
    defined_by_actor_id     UUID         NOT NULL,
    -- Cap bac cua nguoi dat, 1 la cao nhat (CEO).
    defined_by_level        SMALLINT     NOT NULL CHECK (defined_by_level BETWEEN 1 AND 6),
    -- Nhanh to chuc ma chinh sach ap dung. NULL voi `GLOBAL_ADMIN` va `USER_PERSONAL`.
    target_org_path         LTREE        NULL,
    -- Nguoi dung ma chinh sach ap dung. NULL voi hai pham vi con lai.
    target_user_id          UUID         NULL,
    -- Chinh sach co bat khong.
    is_enabled              BOOLEAN      NOT NULL DEFAULT TRUE,
    -- Che do giao: REALTIME | DIGEST_5M | DIGEST_15M | DIGEST_HOURLY | OFF.
    delivery_mode           VARCHAR(30)  NOT NULL CHECK (delivery_mode IN (
                                'REALTIME', 'DIGEST_5M', 'DIGEST_15M', 'DIGEST_HOURLY', 'OFF')),
    -- Kenh giao: {"in_app":true,"sound":true,"vibration":true,"web_push":false,"mobile_push":false}
    channels                JSONB        NOT NULL DEFAULT '{"in_app":true,"sound":true,"vibration":true,"web_push":false,"mobile_push":false}'::jsonb,
    -- Khoa cap duoi khong duoc tu sua.
    lock_subordinate_override BOOLEAN     NOT NULL DEFAULT FALSE,
    created_at              TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at              TIMESTAMPTZ  NOT NULL DEFAULT NOW(),

    -- Rang buoc NULL-safe: PostgreSQL coi NULL khong bang NULL, nen dung
    -- `NULLS NOT DISTINCT` de dam bao mot pham vi + ma su kien chi co mot dong
    -- chinh sach. Khu vuc NULL-safe dong thoi dam bao mot nguoi dung chi co mot
    -- chinh sach ca nhan cho mot ma su kien, vi `target_org_path` luon NULL voi
    -- pham vi `USER_PERSONAL`.
    CONSTRAINT uq_notification_policies UNIQUE NULLS NOT DISTINCT (
        scope_type, event_code, defined_by_actor_id,
        target_org_path, target_user_id
    ),
    -- Pham vi khac `USER_PERSONAL` thi phai co nhanh to chuc.
    CONSTRAINT chk_notification_policies_scope CHECK (
        (scope_type = 'USER_PERSONAL' AND target_user_id IS NOT NULL AND target_org_path IS NULL)
     OR (scope_type = 'ORG_NODE_ANCESTOR' AND target_org_path IS NOT NULL AND target_user_id IS NULL)
     OR (scope_type = 'GLOBAL_ADMIN' AND target_org_path IS NULL AND target_user_id IS NULL)
    )
);

CREATE INDEX idx_notification_policies_event ON notification_policies (event_code, scope_type);
CREATE INDEX idx_notification_policies_path ON notification_policies USING GIST (target_org_path);
CREATE INDEX idx_notification_policies_user ON notification_policies (target_user_id)
    WHERE target_user_id IS NOT NULL;

-- Thong bao toan he thong (fan-out on read).
CREATE TABLE notification_broadcasts (
    id                          UUID         PRIMARY KEY,
    -- Danh muc thong bao: SYSTEM_GLOBAL | SYSTEM_MAINTENANCE | COMPANY_ANNOUNCEMENT.
    category                    VARCHAR(100) NOT NULL,
    -- Pham vi nhan: GLOBAL | TREE | ORG_SUBTREE | DEPT_FUNCTION.
    target_scope                VARCHAR(40)  NOT NULL CHECK (target_scope IN (
                                    'GLOBAL', 'TREE', 'ORG_SUBTREE', 'DEPT_FUNCTION')),
    -- Nhanh to chuc nhan, khi pham vi la TREE hoac ORG_SUBTREE.
    target_org_path             LTREE        NULL,
    -- Chuc nang phong ban nhan, khi pham vi la DEPT_FUNCTION.
    target_department_function  VARCHAR(50)  NULL,
    title                       VARCHAR(500) NOT NULL,
    -- Noi dung Markdown. HTML bi loai de tranh XSS; frontend render bang
    -- thu vien sanitize voi allowlist tag.
    body_markdown               TEXT         NOT NULL DEFAULT '',
    -- File dinh kem: {"icon":"...","images":["..."],"links":["..."]}
    attachments_json            JSONB        NOT NULL DEFAULT '{}'::jsonb,
    -- Muc uu tien: CRITICAL | HIGH | NORMAL | LOW.
    priority                    VARCHAR(20)  NOT NULL DEFAULT 'NORMAL' CHECK (priority IN (
                                    'CRITICAL', 'HIGH', 'NORMAL', 'LOW')),
    -- Thoi diem bat dau hien thi.
    starts_at                   TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    -- Thoi diem het han. Bang nay bi quet va xoa sau khi het han.
    expires_at                  TIMESTAMPTZ  NULL,
    created_by_admin_id         UUID         NOT NULL,
    created_at                  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),

    CONSTRAINT chk_notification_broadcasts_scope CHECK (
        (target_scope IN ('GLOBAL', 'TREE') AND target_org_path IS NULL)
     OR (target_scope = 'ORG_SUBTREE' AND target_org_path IS NOT NULL)
     OR (target_scope = 'DEPT_FUNCTION' AND target_department_function IS NOT NULL)
    )
);

CREATE INDEX idx_notification_broadcasts_expires ON notification_broadcasts (expires_at);
CREATE INDEX idx_notification_broadcasts_scope ON notification_broadcasts (target_scope, category);
CREATE INDEX idx_notification_broadcasts_path ON notification_broadcasts USING GIST (target_org_path);

-- Danh dau da doc cho thong bao broadcast.
CREATE TABLE notification_broadcast_reads (
    broadcast_id  UUID        NOT NULL REFERENCES notification_broadcasts(id) ON DELETE CASCADE,
    user_id       UUID        NOT NULL,
    read_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (broadcast_id, user_id)
);

CREATE INDEX idx_notification_broadcast_reads_user ON notification_broadcast_reads (user_id, read_at DESC);

-- Thong bao ca nhan (fan-out on write).
CREATE TABLE user_notifications (
    id                UUID         PRIMARY KEY,
    recipient_user_id UUID         NOT NULL,
    category          VARCHAR(100) NOT NULL,
    event_code        VARCHAR(100) NOT NULL,
    priority          VARCHAR(20)  NOT NULL DEFAULT 'NORMAL' CHECK (priority IN (
                        'CRITICAL', 'HIGH', 'NORMAL', 'LOW')),
    title             VARCHAR(500) NOT NULL,
    summary           TEXT         NOT NULL DEFAULT '',
    -- Du lieu chi tiet: {"action_url":"/leads","lead_id":"...","batch_count":12}
    payload_json      JSONB        NOT NULL DEFAULT '{}'::jsonb,
    is_read           BOOLEAN      NOT NULL DEFAULT FALSE,
    read_at           TIMESTAMPTZ  NULL,
    is_pinned         BOOLEAN      NOT NULL DEFAULT FALSE,
    created_at        TIMESTAMPTZ  NOT NULL DEFAULT NOW(),

    CONSTRAINT chk_user_notifications_read CHECK (
        (is_read = FALSE AND read_at IS NULL) OR (is_read = TRUE AND read_at IS NOT NULL)
    )
);

-- Truy van danh sach theo nguoi nhan va thoi gian, dung keyset pagination.
CREATE INDEX idx_user_notifications_recipient ON user_notifications (recipient_user_id, created_at DESC, id DESC);
CREATE INDEX idx_user_notifications_unread ON user_notifications (recipient_user_id, is_read)
    WHERE is_read = FALSE;
CREATE INDEX idx_user_notifications_category ON user_notifications (recipient_user_id, category, created_at DESC);

-- Bo dem cho bo gom tin (Digest Aggregator).
--
-- Do lai da duoc gom (`aggregated_into_notification_id`) hoac da bi bo qua
-- (`discarded_at`) thi khong duoc quet lai.
CREATE TABLE notification_events (
    id                BIGSERIAL    PRIMARY KEY,
    event_code        VARCHAR(100) NOT NULL,
    user_id           UUID         NOT NULL,
    org_path          LTREE        NULL,
    event_data        JSONB        NOT NULL DEFAULT '{}'::jsonb,
    event_timestamp   TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    -- Thong bao da gom su kien nay vao.
    aggregated_into_notification_id UUID NULL,
    -- Su kien bi bo qua do che do giao la OFF.
    discarded_at      TIMESTAMPTZ  NULL
);

CREATE INDEX idx_notification_events_pending ON notification_events (event_code, user_id, event_timestamp)
    WHERE aggregated_into_notification_id IS NULL AND discarded_at IS NULL;
CREATE INDEX idx_notification_events_aggregated ON notification_events (aggregated_into_notification_id)
    WHERE aggregated_into_notification_id IS NOT NULL;

-- Dem thong bao chua doc theo danh muc. Phuc vu badge tren topbar.
--
-- Gia tri nay la ban sao, nguon su that la bang `user_notifications`. No duoc
-- cap nhat trong cung transaction khi tao hoac doc thong bao.
CREATE TABLE user_notification_unread_counts (
    user_id        UUID        PRIMARY KEY,
    total_unread   INT         NOT NULL DEFAULT 0 CHECK (total_unread >= 0),
    data_unread    INT         NOT NULL DEFAULT 0 CHECK (data_unread >= 0),
    payroll_unread INT         NOT NULL DEFAULT 0 CHECK (payroll_unread >= 0),
    system_unread  INT         NOT NULL DEFAULT 0 CHECK (system_unread >= 0),
    company_unread INT         NOT NULL DEFAULT 0 CHECK (company_unread >= 0),
    hr_sla_unread  INT         NOT NULL DEFAULT 0 CHECK (hr_sla_unread >= 0),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Outbox rieng cua service Notify.
--
-- Cung cau truc voi `outbox_events` cua service Lead: relay doc cac dong chua
-- publish roi day len Kafka topic `crm.notifications.created`.
CREATE TABLE outbox_events (
    id            BIGSERIAL    PRIMARY KEY,
    event_id      UUID         NOT NULL UNIQUE,
    event_type    VARCHAR(128) NOT NULL,
    topic         VARCHAR(255) NOT NULL,
    partition_key VARCHAR(128) NOT NULL,
    payload       JSONB        NOT NULL,
    created_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    published_at  TIMESTAMPTZ  NULL,
    attempts      INT          NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    last_error    TEXT         NOT NULL DEFAULT ''
);

CREATE INDEX idx_outbox_events_chua_gui ON outbox_events (id) WHERE published_at IS NULL;
