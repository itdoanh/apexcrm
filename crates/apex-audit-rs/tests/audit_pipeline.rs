//! Kiểm thử tích hợp đường ống nhật ký kiểm toán: PostgreSQL outbox → Rust → ClickHouse.
//!
//! Chạy cần các biến môi trường:
//! - `AUDIT_TEST_DATABASE_URL`: PostgreSQL có bảng `outbox_audit_events`.
//! - `AUDIT_TEST_CLICKHOUSE_URL`: địa chỉ ClickHouse, ví dụ `http://127.0.0.1:58123`.
//! - `AUDIT_TEST_CLICKHOUSE_USER`: tài khoản quản trị, dùng để đọc lại và kiểm
//!   chứng kết quả.
//! - `AUDIT_TEST_CLICKHOUSE_PASSWORD`: mật khẩu của tài khoản quản trị.
//! - `AUDIT_TEST_CLICKHOUSE_WRITER_USER`: tài khoản chỉ có quyền `INSERT` và
//!   `SELECT`, đúng tài khoản mà consumer Rust dùng khi chạy thật.
//! - `AUDIT_TEST_CLICKHOUSE_WRITER_PASSWORD`: mật khẩu của tài khoản ghi.
//!
//! Test dùng bảng outbox thật và kiểm chứng ba tính chất bắt buộc của kiến trúc
//! nhật ký bất biến:
//!
//! 1. Dòng outbox được ghi vào ClickHouse và được đánh dấu `published_at`.
//! 2. Tầng 2 giữ nguyên `before_state`, `after_state` và `changed_fields`.
//! 3. Tài khoản ghi không có quyền sửa dữ liệu đã ghi.

use std::sync::atomic::{AtomicU64, Ordering};
use std::time::{Duration, SystemTime, UNIX_EPOCH};

use apex_audit_rs::batch::{BatchWriter, ClickHouseWriter, DongAuditLog};
use apex_audit_rs::event::SuKienKiemToan;
use apex_audit_rs::outbox::{BoDocOutbox, CauHinh};
use clickhouse::{Client, Row};
use sqlx::postgres::PgPoolOptions;
use sqlx::{PgPool, Row as SqlxRow};

static DEM: AtomicU64 = AtomicU64::new(0);

/// Kết nối PostgreSQL kiểm thử.
///
/// Test chạy trong schema riêng (`audit_test`) để không tranh chấp với
/// consumer `apex-audit-rs` đang chạy thật. Cả hai cùng đọc bảng
/// `outbox_audit_events` và đánh dấu `published_at`; nếu dùng chung schema
/// thì consumer có thể đọc mất dòng của test trước khi test kịp kiểm chứng.
///
/// `search_path` phải được đặt trong `after_connect` chứ không phải bằng
/// câu lệnh `SET` thủ công: pool có nhiều kết nối, mà `SET` chỉ có hiệu lực
/// trên kết nối đã dùng để chạy lệnh đó. Bộ đọc outbox tự mở kết nối riêng,
/// nên nếu không đặt `search_path` ở mức pool thì nó sẽ quét nhầm bảng của
/// hệ thống đang chạy thật.
async fn ket_noi_db() -> PgPool {
    let url = std::env::var("AUDIT_TEST_DATABASE_URL").expect("thiếu biến AUDIT_TEST_DATABASE_URL");
    let pool = PgPoolOptions::new()
        .max_connections(4)
        .after_connect(|conn, _| {
            Box::pin(async move {
                sqlx::query(DAT_SEARCH_PATH)
                    .execute(conn)
                    .await?;
                Ok(())
            })
        })
        .connect(&url)
        .await
        .expect("kết nối PostgreSQL kiểm thử");

    sqlx::query(CAU_TAO_SCHEMA)
        .execute(&pool)
        .await
        .expect("tạo schema kiểm thử");
    sqlx::raw_sql(CAU_TAO_BANG)
        .execute(&pool)
        .await
        .expect("tạo bảng outbox trong schema kiểm thử");

    pool
}

/// `search_path` cho mọi kết nối của pool kiểm thử.///
/// Phải đặt trong `after_connect` chứ không phải bằng câu lệnh `SET` thủ
/// công: pool có nhiều kết nối, mà `SET` chỉ có hiệu lực trên kết nối đã
/// dùng để chạy lệnh đó. Bộ đọc outbox tự mở kết nối riêng, nên nếu không
/// đặt `search_path` ở mức pool thì nó sẽ quét nhầm bảng của hệ thống đang
/// chạy thật.
const DAT_SEARCH_PATH: &str = "SET search_path TO audit_test, public";

/// Lệnh tạo schema kiểm thử nếu chưa có.
const CAU_TAO_SCHEMA: &str = "CREATE SCHEMA IF NOT EXISTS audit_test";

/// Tạo bảng outbox riêng cho schema kiểm thử.
///
/// Cấu trúc bảng giữ nguyên so với `services/leads/migrations/0010_outbox_audit_events.sql`.
/// Schema riêng được xoá trước khi tạo để mỗi lần chạy đều sạch.
///
/// Dùng `raw_sql` vì `query` chỉ chạy được một câu lệnh chuẩn bị (prepared
/// statement), còn PostgreSQL không cho phép nhiều câu lệnh trong một
/// prepared statement.
const CAU_TAO_BANG: &str = r#"
DROP TABLE IF EXISTS audit_test.outbox_audit_events;
CREATE TABLE audit_test.outbox_audit_events (
    id              BIGSERIAL     PRIMARY KEY,
    event_id        UUID          NOT NULL UNIQUE,
    event_type      VARCHAR(64)   NOT NULL,
    tree_id         BIGINT        NOT NULL DEFAULT 0,
    actor_type      VARCHAR(20)   NOT NULL CHECK (actor_type IN ('ADMIN', 'BUSINESS_USER', 'SYSTEM')),
    actor_id        UUID          NULL,
    actor_email     VARCHAR(255)  NOT NULL DEFAULT '',
    actor_org_path  LTREE         NULL,
    action          VARCHAR(64)   NOT NULL,
    resource_type   VARCHAR(40)   NOT NULL,
    resource_id     VARCHAR(64)   NOT NULL DEFAULT '',
    http_method     VARCHAR(10)   NOT NULL DEFAULT '',
    http_path       VARCHAR(512)  NOT NULL DEFAULT '',
    http_status     INT           NOT NULL DEFAULT 0,
    ip_address      VARCHAR(45)   NOT NULL DEFAULT '',
    user_agent      VARCHAR(512)  NOT NULL DEFAULT '',
    device_id       VARCHAR(128)  NOT NULL DEFAULT '',
    before_state    JSONB         NULL,
    after_state     JSONB         NULL,
    changed_fields  TEXT[]        NOT NULL DEFAULT '{}',
    risk_flag       SMALLINT      NOT NULL DEFAULT 0 CHECK (risk_flag BETWEEN 0 AND 255),
    latency_ms      INT           NOT NULL DEFAULT 0 CHECK (latency_ms >= 0),
    occurred_at     TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    published_at    TIMESTAMPTZ   NULL,
    attempts        INT           NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    last_error      TEXT          NOT NULL DEFAULT ''
);
"#;

/// Tạo client ClickHouse dùng tài khoản quản trị để đọc lại và kiểm chứng kết quả.
fn client_doc() -> Client {
    let url =
        std::env::var("AUDIT_TEST_CLICKHOUSE_URL").expect("thiếu biến AUDIT_TEST_CLICKHOUSE_URL");
    let user =
        std::env::var("AUDIT_TEST_CLICKHOUSE_USER").expect("thiếu biến AUDIT_TEST_CLICKHOUSE_USER");
    let password = std::env::var("AUDIT_TEST_CLICKHOUSE_PASSWORD")
        .expect("thiếu biến AUDIT_TEST_CLICKHOUSE_PASSWORD");
    Client::default()
        .with_url(url)
        .with_database("audit")
        .with_user(user)
        .with_password(password)
}

/// Tạo client ClickHouse dùng tài khoản chỉ có quyền ghi (`INSERT` + `SELECT`).
///
/// Đây là tài khoản consumer Rust dùng khi chạy thật, theo `docs/06` phân hệ 8.
fn client_ghi() -> Client {
    let url =
        std::env::var("AUDIT_TEST_CLICKHOUSE_URL").expect("thiếu biến AUDIT_TEST_CLICKHOUSE_URL");
    let user = std::env::var("AUDIT_TEST_CLICKHOUSE_WRITER_USER")
        .expect("thiếu biến AUDIT_TEST_CLICKHOUSE_WRITER_USER");
    let password = std::env::var("AUDIT_TEST_CLICKHOUSE_WRITER_PASSWORD")
        .expect("thiếu biến AUDIT_TEST_CLICKHOUSE_WRITER_PASSWORD");
    Client::default()
        .with_url(url)
        .with_database("audit")
        .with_user(user)
        .with_password(password)
}

/// Mã sự kiện duy nhất cho mỗi lần chạy, theo định dạng UUID hợp lệ.
///
/// Cột `event_id` của ClickHouse có kiểu `UUID`, nên mã phải đúng 8-4-4-4-12
/// ký tự thập lục phân.
fn event_id() -> String {
    let nano = SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .expect("đồng hồ hệ thống")
        .as_nanos();
    let stt = DEM.fetch_add(1, Ordering::SeqCst);
    let phan_1 = (nano as u64) & 0xFFFF_FFFF;
    let phan_2 = (nano as u64 >> 32) & 0xFFFF;
    format!("{phan_1:08x}-{phan_2:04x}-7000-8000-{stt:012x}")
}

/// Chèn một dòng vào bảng outbox kiểm toán và trả về `id` của dòng đó.
async fn chen_outbox(pool: &PgPool, id_su_kien: &str) -> i64 {
    let id: i64 = sqlx::query_scalar(
        "INSERT INTO outbox_audit_events
           (event_id, event_type, tree_id, actor_type, actor_id, actor_email, actor_org_path,
            action, resource_type, resource_id,
            http_method, http_path, http_status, ip_address, user_agent, device_id,
            before_state, after_state, changed_fields, risk_flag, latency_ms, occurred_at)
         VALUES ($1::uuid, 'crm.leads.status_changed', 42, 'BUSINESS_USER',
                 '11111111-1111-4111-8111-111111111111'::uuid, 'sale@kiemthu.apexfintech.test',
                 't1.d2.b3.p4.g5'::text::ltree, 'DOI_TRANG_THAI', 'LEAD',
                 '33333333-3333-4333-8333-333333333333'::uuid,
                 'GET', '/api/v1/leads', 200, '10.0.0.9', 'curl/8', 'thiet-bi-1',
                 '{\"status_code\":\"MOI_TIEP_NHAN\"}'::jsonb,
                 '{\"status_code\":\"DANG_LIEN_HE\"}'::jsonb,
                 ARRAY['status_code'], 0, 17, NOW())
         RETURNING id",
    )
    .bind(id_su_kien)
    .fetch_one(pool)
    .await
    .expect("chèn dòng outbox kiểm toán");
    id
}

/// Kiểm tra dòng outbox đã được đánh dấu `published_at` hay chưa.
async fn da_published(pool: &PgPool, id: i64) -> bool {
    let hang = sqlx::query("SELECT published_at FROM outbox_audit_events WHERE id = $1")
        .bind(id)
        .fetch_one(pool)
        .await
        .expect("đọc trạng thái outbox");
    hang.get::<Option<chrono::DateTime<chrono::Utc>>, _>("published_at")
        .is_some()
}

/// Một dòng đọc lại từ ClickHouse để kiểm chứng.
#[derive(Debug, Clone, Row, serde::Deserialize)]
#[allow(dead_code)]
struct DongDoc {
    #[serde(with = "clickhouse::serde::uuid")]
    event_id: uuid::Uuid,
    event_type: String,
    actor_type: String,
    actor_email: String,
    action: String,
    resource_type: String,
    resource_id: String,
    http_method: String,
    http_path: String,
    http_status: u16,
    ip_address: String,
    device_id: String,
    before_json: String,
    after_json: String,
    changed_fields: Vec<String>,
    risk_flag: u8,
    latency_ms: u32,
}

/// Đếm số dòng có `event_id` cụ thể trong ClickHouse.
async fn dem_dong(client: &Client, event_id: &str) -> u64 {
    client
        .query("SELECT count() FROM audit_logs WHERE event_id = ?")
        .bind(event_id)
        .fetch_one::<u64>()
        .await
        .expect("đếm dòng nhật ký")
}

/// Đọc dòng nhật ký theo `event_id`.
async fn doc_dong(client: &Client, event_id: &str) -> Option<DongDoc> {
    client
        .query(
            "SELECT event_id, event_type, actor_type, actor_email, action, resource_type,
                    resource_id, http_method, http_path, http_status, ip_address, device_id,
                    before_json, after_json, changed_fields, risk_flag, latency_ms
             FROM audit_logs WHERE event_id = ?",
        )
        .bind(event_id)
        .fetch_optional::<DongDoc>()
        .await
        .expect("đọc dòng nhật ký")
}

/// Kịch bản chính: dòng outbox được ghi vào ClickHouse và đánh dấu đã ghi.
///
/// Kiểm chứng đồng thời tầng 1 (telemetry truy cập) và tầng 2 (thay đổi trạng
/// thái nghiệp vụ có `before_state`/`after_state`/`changed_fields`).
#[tokio::test(flavor = "multi_thread", worker_threads = 4)]
async fn dong_outbox_duoc_ghi_vao_clickhouse() {
    let pool = ket_noi_db().await;

    // Consumer ghi bằng tài khoản chỉ có quyền `INSERT` + `SELECT`, đúng như
    // khi chạy thật. Đọc lại kết quả bằng tài khoản quản trị.
    let writer = ClickHouseWriter::tu_client(client_ghi());
    writer.kiem_tra().await.expect("kết nối ClickHouse");

    let id = event_id();
    let id_outbox = chen_outbox(&pool, &id).await;

    let cfg = CauHinh {
        kich_thuoc_lo: 100,
        chu_ky_quet: Duration::from_millis(200),
    };

    // Gọi trực tiếp một lô để lỗi (nếu có) lộ ra ngay, thay vì phải chờ vòng
    // lặp nền rồi chỉ biết kết quả là "không có dòng nào".
    let bo_doc = BoDocOutbox::moi(pool.clone(), cfg);
    let so_dong = bo_doc
        .xu_ly_mot_lot(&writer)
        .await
        .expect("ghi lô nhật ký kiểm toán");
    assert!(so_dong > 0, "phải có ít nhất một dòng được ghi");

    let client = client_doc();
    let co_dong = dem_dong(&client, &id).await > 0;
    assert!(co_dong, "dòng outbox phải được ghi vào ClickHouse");
    assert!(
        da_published(&pool, id_outbox).await,
        "dòng outbox phải được đánh dấu published_at sau khi ghi thành công"
    );

    // Kiểm tra nội dung dòng đã ghi.
    let dong = doc_dong(&client, &id).await.expect("đọc dòng nhật ký");
    assert_eq!(dong.event_type, "crm.leads.status_changed");
    assert_eq!(dong.actor_type, "BUSINESS_USER");
    assert_eq!(dong.actor_email, "sale@kiemthu.apexfintech.test");
    assert_eq!(dong.action, "DOI_TRANG_THAI");
    assert_eq!(dong.resource_type, "LEAD");
    assert_eq!(dong.resource_id, "33333333-3333-4333-8333-333333333333");
    assert_eq!(dong.http_method, "GET");
    assert_eq!(dong.http_path, "/api/v1/leads");
    assert_eq!(dong.http_status, 200);
    assert_eq!(dong.ip_address, "10.0.0.9");
    assert_eq!(dong.device_id, "thiet-bi-1");
    assert_eq!(dong.latency_ms, 17);

    // Tầng 2: giữ nguyên trạng thái trước/sau để dựng Visual JSON Diff.
    assert_eq!(dong.before_json, r#"{"status_code":"MOI_TIEP_NHAN"}"#);
    assert_eq!(dong.after_json, r#"{"status_code":"DANG_LIEN_HE"}"#);
    assert_eq!(dong.changed_fields, vec!["status_code".to_owned()]);
}

/// Kịch bản: tài khoản ghi nhật ký không có quyền sửa dữ liệu đã ghi.
///
/// `docs/06` phân hệ 8 quy định tài khoản ClickHouse của consumer chỉ có
/// `INSERT` và `SELECT`. Nếu vô tình cấp thêm quyền sửa, dấu vết nhật ký có
/// thể bị xoá, nên tính chất bất biến phải được kiểm chứng bằng hành vi thật.
#[tokio::test(flavor = "multi_thread", worker_threads = 2)]
async fn tai_khoan_ghi_khong_sua_duoc_du_lieu_nhat_ky() {
    // Ghi bằng tài khoản chỉ có `INSERT` + `SELECT`.
    let writer = ClickHouseWriter::tu_client(client_ghi());
    writer.kiem_tra().await.expect("kết nối ClickHouse");

    let client = client_doc();
    let id = event_id();
    let su_kien = SuKienKiemToan::giai_ma(
        serde_json::json!({
            "event_id": id,
            "event_type": "API_REQUEST",
            "occurred_at": "2026-11-30T02:00:00Z",
            "actor_type": "SYSTEM",
            "action": "TRUY_CAP_API",
            "resource_type": "API",
            "http_method": "GET",
            "http_path": "/api/v1/leads",
            "http_status": 200
        })
        .to_string()
        .as_bytes(),
    )
    .expect("giải mã sự kiện");
    let dong = DongAuditLog::tu_su_kien(&su_kien).expect("chuyển đổi dòng");
    writer
        .ghi(std::slice::from_ref(&dong))
        .await
        .expect("ghi dòng nhật ký");
    assert!(dem_dong(&client, &id).await > 0, "dòng phải được ghi");

    // Tài khoản ghi không được xoá dòng đã ghi.
    let ket_qua = client_ghi()
        .query("ALTER TABLE audit_logs DELETE WHERE event_id = ?")
        .bind(&id)
        .execute()
        .await;
    assert!(
        ket_qua.is_err(),
        "tài khoản ghi nhật ký không được có quyền xoá dữ liệu đã ghi"
    );

    // Tài khoản ghi cũng không được sửa dữ liệu đã ghi.
    let ket_qua = client_ghi()
        .query("ALTER TABLE audit_logs UPDATE risk_flag = 99 WHERE event_id = ?")
        .bind(&id)
        .execute()
        .await;
    assert!(
        ket_qua.is_err(),
        "tài khoản ghi nhật ký không được có quyền sửa dữ liệu đã ghi"
    );

    // Dòng vẫn còn nguyên sau khi lệnh xoá bị từ chối.
    assert!(
        dem_dong(&client, &id).await > 0,
        "dòng nhật ký phải còn nguyên"
    );
}
