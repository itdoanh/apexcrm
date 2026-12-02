//! Kiểm thử tích hợp động cơ SLA.
//!
//! Chạy cần các biến môi trường:
//! - `SLA_TEST_DATABASE_URL`: DB kiểm thử SLA.
//! - `SLA_TEST_VALKEY_URL`: Valkey thật.
//!
//! Test dùng dữ liệu thật trong PostgreSQL và Valkey, không mock.
//!
//! **Cô lập giữa các test**: hàng đợi SLA là một khóa SortedSet duy nhất cho
//! toàn hệ thống, đúng như `docs/06` phân hệ 6 quy định. Vì vậy các test phải chạy
//! với `--test-threads=1` để không xoá hàng đợi của nhau. Mỗi test dùng một mã
//! trạng thái riêng và một cây tổ chức riêng, nên luật SLA của test này không lẫn
//! vào luật của test khác.
//!
//! **Cô lập với hệ thống đang chạy**: worker SLA của môi trường dev dùng chung
//! Valkey và sẽ `ZPOPMIN` mất hẹn giờ của bộ test. Vì vậy bộ test này dùng khóa
//! hàng đợi riêng (`sla:queue:test`), tách hoàn toàn khỏi worker đang chạy.

use std::sync::atomic::{AtomicU64, Ordering};
use std::time::{SystemTime, UNIX_EPOCH};

use apex_sla_rs::action::{self, LeadSla};
use apex_sla_rs::queue::{self, HenGio};
use apex_sla_rs::rule::{self, LuatSla};
use apex_sla_rs::worker::{self, Worker};
use chrono::{DateTime, Datelike, Duration, Timelike, Utc};
use redis::aio::MultiplexedConnection;
use sqlx::PgPool;

const LEADS_SCHEMA: &str = include_str!("../../../services/leads/migrations/0001_init_leads.sql");
const LEADS_SCHEMA_0002: &str =
    include_str!("../../../services/leads/migrations/0002_import_webhook.sql");
const LEADS_SCHEMA_0003: &str =
    include_str!("../../../services/leads/migrations/0003_lead_source.sql");
const LEADS_SCHEMA_0004: &str = include_str!("../../../services/leads/migrations/0004_pool.sql");
const LEADS_SCHEMA_0005: &str =
    include_str!("../../../services/leads/migrations/0005_pool_converted_customer.sql");
const LEADS_SCHEMA_0006: &str =
    include_str!("../../../services/leads/migrations/0006_status_dong.sql");
const LEADS_SCHEMA_0007: &str =
    include_str!("../../../services/leads/migrations/0007_sla_rules.sql");
const LEADS_SCHEMA_0008: &str =
    include_str!("../../../services/leads/migrations/0008_lead_owner_nullable_sla_constraint.sql");
const LEADS_SCHEMA_0015: &str =
    include_str!("../../../services/leads/migrations/0015_status_theo_cay.sql");
const IAM_SCHEMA: &str = include_str!("../../../services/iam/migrations/0001_init_schema.sql");
const IAM_SCHEMA_0004: &str =
    include_str!("../../../services/iam/migrations/0004_org_node_manager.sql");

static DEM: AtomicU64 = AtomicU64::new(0);

/// Khoá SortedSet riêng cho bộ test này.
///
/// Worker SLA của môi trường dev chạy cùng Valkey và dùng khoá `sla:queue`. Nếu
/// bộ test dùng chung khoá đó thì worker sẽ `ZPOPMIN` mất hẹn giờ của test, khiến
/// test fail một cách ngẫu nhiên. Vì vậy bộ test dùng khoá riêng, tách hoàn toàn
/// khỏi worker đang chạy.
const KHOA_HANG_DOI_VALKEY: &str = "sla:queue:test";

/// Khoá hàng đợi SLA cho tới khi test hiện tại xong.
///
/// Hàng đợi `sla:queue` là một khóa dùng chung cho toàn hệ thống, nên chỉ một test
/// được phép đụng vào nó tại một thời điểm. Khoá này làm các test chạy song song vẫn
/// an toàn mà không cần ép `--test-threads=1`.
///
/// Dùng `tokio::sync::Mutex` vì khoá được giữ qua các điểm `await`, mà
/// `std::sync::Mutex` thì không (và clippy cũng chặn cách dùng đó).
static KHOA_HANG_DOI: tokio::sync::Mutex<()> = tokio::sync::Mutex::const_new(());

/// Lấy khoá hàng đợi SLA.
///
/// Dùng `unwrap_or_else` để **không** dùng `expect` trên `PoisonError`: khi một
/// test panics thì khoá bị "ngộ độc", và nếu các test sau dùng `expect` thì chúng
/// cũng panics theo dây chuyền, che mất nguyên nhân thật của lỗi đầu tiên.
/// Thay vào đó, khoá bị ngộ độc vẫn được dùng lại như khoá thường.
async fn khoa_hang_doi() -> tokio::sync::MutexGuard<'static, ()> {
    KHOA_HANG_DOI.lock().await
}

/// Áp danh sách migration một lần duy nhất, dùng khóa tư vấn để các test chạy song
/// song không xung đột.
async fn ap_dung_schema(pool: &PgPool) {
    let mut tx = pool.begin().await.expect("mở transaction schema");
    sqlx::query("SELECT pg_advisory_xact_lock($1)")
        .bind(884422120_i64)
        .execute(&mut *tx)
        .await
        .expect("khóa schema");
    for (dau, cau) in [
        ("org_trees", IAM_SCHEMA),
        ("org_nodes.manager_user_id", IAM_SCHEMA_0004),
        ("leads", LEADS_SCHEMA),
        ("lead_sources", LEADS_SCHEMA_0002),
        ("leads.source_id", LEADS_SCHEMA_0003),
        ("pool_access_scopes", LEADS_SCHEMA_0004),
        ("leads.is_converted_customer", LEADS_SCHEMA_0005),
        ("statuses", LEADS_SCHEMA_0006),
        ("status_sla_rules", LEADS_SCHEMA_0007),
        // Migration 0008 nới ràng buộc NOT NULL của ba cột chủ sở hữu. Cột
        // `leads.owner_user_id` đã tồn tại từ migration 0001, nên phải kiểm tra
        // **nullability** chứ không kiểm tra sự tồn tại của cột.
        ("leads.owner_user_id:nullable", LEADS_SCHEMA_0008),
        // Migration 0015 tách danh mục trạng thái và luật SLA theo cây tổ chức.
        // Worker SLA truy vấn luật theo `tree_id` và nối `statuses` theo cây, nên
        // bộ test bắt buộc phải có cột này, nếu không mọi truy vấn sẽ lỗi cột.
        ("statuses.tree_id", LEADS_SCHEMA_0015),
        ("status_sla_rules.tree_id", LEADS_SCHEMA_0015),
    ] {
        let da_co: bool = sqlx::query_scalar(
            "SELECT CASE
                WHEN $1 LIKE '%.%:nullable'
                    THEN NOT EXISTS (SELECT 1 FROM information_schema.columns
                                     WHERE table_name = split_part(split_part($1, ':', 1), '.', 1)
                                       AND column_name = split_part(split_part($1, ':', 1), '.', 2)
                                       AND is_nullable = 'NO')
                WHEN $1 LIKE '%.%'
                    THEN EXISTS (SELECT 1 FROM information_schema.columns
                                 WHERE table_name = split_part($1, '.', 1)
                                   AND column_name = split_part($1, '.', 2))
                ELSE to_regclass($1) IS NOT NULL END",
        )
        .bind(dau)
        .fetch_one(&mut *tx)
        .await
        .expect("kiểm tra schema");
        if !da_co {
            // Schema lấy từ file migration qua `include_str!` nên là hằng số tĩnh
            // đã được kiểm soát, không chứa dữ liệu người dùng.
            sqlx::raw_sql(sqlx::AssertSqlSafe(cau))
                .execute(&mut *tx)
                .await
                .unwrap_or_else(|e| panic!("áp dụng schema {dau}: {e}"));
        }
    }
    tx.commit().await.expect("hoàn tất schema");
}

async fn ket_noi_db() -> PgPool {
    let url = std::env::var("SLA_TEST_DATABASE_URL").expect("thiếu biến SLA_TEST_DATABASE_URL");
    let pool = PgPool::connect(&url)
        .await
        .expect("kết nối PostgreSQL kiểm thử SLA");
    ap_dung_schema(&pool).await;
    pool
}

async fn ket_noi_valkey() -> MultiplexedConnection {
    let url = std::env::var("SLA_TEST_VALKEY_URL").expect("thiếu biến SLA_TEST_VALKEY_URL");
    let client = redis::Client::open(url).expect("địa chỉ Valkey hợp lệ");
    client
        .get_multiplexed_async_connection()
        .await
        .expect("kết nối Valkey thật")
}

/// Tạo worker SLA trỏ tới khoá hàng đợi riêng của bộ test.
///
/// `Worker::new` lấy khoá từ biến môi trường `SLA_QUEUE_KEY`. Bộ test dùng
/// khoá riêng nên không dựa vào biến môi trường, vì biến môi trường dùng chung
/// cho mọi tiến trình test trong cùng một lần chạy.
fn worker_voi_khoa(leads: PgPool) -> Worker {
    let mut worker = Worker::new(leads);
    worker.khoa_hang_doi = KHOA_HANG_DOI_VALKEY.to_owned();
    worker
}

/// Mã số thứ tự duy nhất cho mỗi lần chạy, tránh trùng tên.
fn ma_unique() -> u64 {
    let nano = SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .expect("đồng hồ hệ thống")
        .as_nanos();
    let stt = DEM.fetch_add(1, Ordering::SeqCst);
    u64::try_from(nano ^ (u128::from(stt) << 32)).unwrap_or(nano as u64)
}

/// Mã trạng thái riêng cho mỗi test, để các luật SLA không lẫn vào nhau.
fn ma_trang_thai() -> String {
    format!("SLAT{}", ma_unique())
}

/// Một cây tổ chức nhỏ: nhóm L5 chứa kho.
///
/// Gốc đường dẫn ltree phải khác nhau giữa các test, vì toán tử `<@` của ltree coi
/// "t1" là cha của mọi "t1.k...".
async fn tao_cay(pool: &PgPool) -> (i64, i64, String) {
    let ma = format!("SLA{}", ma_unique());
    let tree_id: i64 =
        sqlx::query_scalar("INSERT INTO org_trees (code, name) VALUES ($1, $1) RETURNING id")
            .bind(&ma)
            .fetch_one(pool)
            .await
            .expect("tạo cây tổ chức");
    let goc = format!("r{}", ma_unique());
    let duong_dan = format!("{goc}.n{}", ma_unique());
    let node_id: i64 = sqlx::query_scalar(
        "INSERT INTO org_nodes (tree_id, org_path, node_name, department_function)
         VALUES ($1, $2::text::ltree, 'Nhóm', 'SALES') RETURNING id",
    )
    .bind(tree_id)
    .bind(&duong_dan)
    .fetch_one(pool)
    .await
    .expect("tạo nút nhóm");
    (tree_id, node_id, duong_dan)
}

/// Tạo một người dùng trong bảng `users` của IAM.
async fn tao_nguoi_dung(pool: &PgPool, tree_id: i64, node_id: i64, duong_dan: &str) -> String {
    let email = format!("sla{}@kiemthu.apexfintech.test", ma_unique());
    sqlx::query_scalar(
        "INSERT INTO users (email, full_name, status, is_active, tree_id, org_node_id, org_path, level)
         VALUES ($1, 'Kiểm thử SLA', 'ACTIVE', TRUE, $2, $3, $4::text::ltree, 6)
         RETURNING id::text",
    )
    .bind(&email)
    .bind(tree_id)
    .bind(node_id)
    .bind(duong_dan)
    .fetch_one(pool)
    .await
    .expect("tạo người dùng kiểm thử")
}

/// Gán quản lý trực tiếp cho một nút tổ chức.
async fn gan_quan_ly(pool: &PgPool, node_id: i64, user_id: &str) {
    sqlx::query("UPDATE org_nodes SET manager_user_id = $2::uuid WHERE id = $1")
        .bind(node_id)
        .bind(user_id)
        .execute(pool)
        .await
        .expect("gán quản lý cho nút");
}

/// Tạo một trạng thái động trong danh mục.
///
/// Danh mục trạng thái là **theo cây** (migration 0015), nên trạng thái phải được
/// tạo ở đúng cây của lead, nếu không worker sẽ không nối được lead với trạng
/// thái và mọi hành động SLA sẽ bị bỏ qua.
async fn tao_trang_thai(pool: &PgPool, tree_id: i64, ma: &str, ten: &str, la_trang_thai_dem: bool) {
    let max_counter = if la_trang_thai_dem { Some(3_i32) } else { None };
    sqlx::query(
        "INSERT INTO statuses (tree_id, status_code, status_name, status_group, is_counter_status,
                               max_counter, min_interval_minutes, created_by_admin_id)
         VALUES ($1, $2, $3, 'CONTACT_ATTEMPT', $4, $5, 0, gen_random_uuid())",
    )
    .bind(tree_id)
    .bind(ma)
    .bind(ten)
    .bind(la_trang_thai_dem)
    .bind(max_counter)
    .execute(pool)
    .await
    .expect("tạo trạng thái");
}

/// Tạo một luật SLA.
///
/// Luật SLA cũng là **theo cây** (migration 0015): worker tìm luật theo `tree_id`
/// của lead, nên luật phải được tạo ở đúng cây đó.
#[allow(clippy::too_many_arguments)]
async fn tao_luat(
    pool: &PgPool,
    tree_id: i64,
    status_code: &str,
    counter_step: Option<i32>,
    duration_minutes: i32,
    action_type: &str,
    return_pool_scope: Option<&str>,
    hidden_score_delta: Option<i16>,
) -> i64 {
    sqlx::query_scalar(
        "INSERT INTO status_sla_rules
            (tree_id, status_code, counter_step, duration_minutes, business_hours_only, timezone,
             action_type, return_pool_scope, hidden_score_delta, created_by_admin_id)
         VALUES ($1, $2, $3, $4, FALSE, 'Asia/Ho_Chi_Minh', $5, $6, $7, gen_random_uuid())
         RETURNING id",
    )
    .bind(tree_id)
    .bind(status_code)
    .bind(counter_step)
    .bind(duration_minutes)
    .bind(action_type)
    .bind(return_pool_scope)
    .bind(hidden_score_delta)
    .fetch_one(pool)
    .await
    .expect("tạo luật SLA")
}

/// Tạo một lead đang được nhân viên giữ.
#[allow(clippy::too_many_arguments)]
async fn tao_lead(
    pool: &PgPool,
    tree_id: i64,
    node_id: i64,
    duong_dan: &str,
    chu_so_huu: &str,
    status: &str,
    status_version: i32,
    counter: i32,
) -> String {
    let stt = ma_unique();
    sqlx::query_scalar(
        "INSERT INTO leads
         (id, tree_id, phone_encrypted, phone_hash, phone_masked, source_code, status,
          status_version, no_answer_count, last_counter_at,
          owner_user_id, owner_org_node_id, owner_org_path, created_by_user_id, version,
          is_in_pool, hidden_score)
         VALUES (gen_random_uuid(), $1, $2, decode(md5($3) || md5($4), 'hex'),
                 '09****01', 'WEBHOOK', $5, $6, $7, NOW(),
                 $8::uuid, $9, $10::text::ltree, $8::uuid, 1, FALSE, 500)
         RETURNING id::text",
    )
    .bind(tree_id)
    .bind(vec![1_u8; 40])
    .bind(format!("{stt}a"))
    .bind(format!("{stt}b"))
    .bind(status)
    .bind(status_version)
    .bind(counter)
    .bind(chu_so_huu)
    .bind(node_id)
    .bind(duong_dan)
    .fetch_one(pool)
    .await
    .expect("tạo lead")
}

/// Xoá toàn bộ hẹn giờ SLA trong hàng đợi, để các test không ảnh hưởng nhau.
async fn don_hang_doi(valkey: &mut MultiplexedConnection) {
    let _: i64 = redis::cmd("DEL")
        .arg(KHOA_HANG_DOI_VALKEY)
        .query_async(valkey)
        .await
        .expect("xoá hàng đợi SLA");
}

/// Dựng một hẹn giờ đã đến hạn.
///
/// `tree_id` phải là cây của lead: worker dùng nó để tìm luật SLA theo cây và để
/// xác định kho đích khi thu hồi.
fn hen_gio_da_den_han(
    lead_id: &str,
    tree_id: i64,
    rule_id: i64,
    status_version: i32,
    status: &str,
) -> HenGio {
    HenGio {
        id: format!("{lead_id}:{rule_id}:{status_version}"),
        lead_id: lead_id.to_owned(),
        rule_id,
        status_version,
        trigger_at: Utc::now() - Duration::minutes(1),
        counter_step: None,
        status_code: status.to_owned(),
        tree_id,
        status_changed_at: Utc::now() - Duration::hours(2),
        timezone: "Asia/Ho_Chi_Minh".to_owned(),
    }
}

/// Kịch bản: hẹn giờ đến hạn thì hành động `NOTIFY_OWNER` chạy và ghi sự kiện.
///
/// Đây là luồng cốt lõi của động cơ SLA: hẹn giờ trôi qua thời điểm kích hoạt thì
/// hệ thống gửi cảnh báo cho Sales phụ trách.
#[tokio::test(flavor = "multi_thread", worker_threads = 4)]
async fn hen_gio_den_han_thong_bao_chu_so_huu() {
    let _khoa = khoa_hang_doi().await;
    let leads = ket_noi_db().await;
    let mut valkey = ket_noi_valkey().await;
    don_hang_doi(&mut valkey).await;

    let (tree_id, node_id, duong_dan) = tao_cay(&leads).await;
    let nguoi = tao_nguoi_dung(&leads, tree_id, node_id, &duong_dan).await;
    let trang_thai = ma_trang_thai();
    tao_trang_thai(&leads, tree_id, &trang_thai, "Đang chăm sóc", false).await;
    let rule_id = tao_luat(
        &leads,
        tree_id,
        &trang_thai,
        None,
        60,
        rule::HANH_DONG_THONG_BAO_CHU,
        None,
        None,
    )
    .await;

    let lead_id = tao_lead(
        &leads,
        tree_id,
        node_id,
        &duong_dan,
        &nguoi,
        &trang_thai,
        5,
        0,
    )
    .await;

    let hen = hen_gio_da_den_han(&lead_id, tree_id, rule_id, 5, &trang_thai);
    queue::them_hen_gio(&mut valkey, KHOA_HANG_DOI_VALKEY, &hen)
        .await
        .expect("thêm hẹn giờ");

    let worker = worker_voi_khoa(leads.clone());
    let tom_tat = worker
        .quet_mot_luot(&mut valkey, Utc::now())
        .await
        .expect("quét hàng đợi");
    assert_eq!(tom_tat.da_chay, 1, "hành động phải chạy");
    assert_eq!(tom_tat.bo_qua_luat, 0, "không được bỏ qua");

    // Sự kiện phải nằm trong outbox với topic SLA.
    let so_su_kien: i64 = sqlx::query_scalar(
        "SELECT count(*) FROM outbox_events
         WHERE partition_key = $1 AND event_type = $2 AND topic = $3",
    )
    .bind(&lead_id)
    .bind(action::SU_KIEN_THONG_BAO_CHU)
    .bind(action::TOPIC_SLA)
    .fetch_one(&leads)
    .await
    .expect("đếm sự kiện");
    assert_eq!(so_su_kien, 1, "phải ghi một sự kiện thông báo");

    // Nhật ký kích hoạt phải ghi lại kết quả.
    let (outcome,): (String,) = sqlx::query_as(
        "SELECT outcome FROM sla_trigger_log WHERE lead_id = $1::uuid AND rule_id = $2",
    )
    .bind(&lead_id)
    .bind(rule_id)
    .fetch_one(&leads)
    .await
    .expect("đọc nhật ký kích hoạt");
    assert_eq!(outcome, "FIRED", "nhật ký phải ghi đã kích hoạt");
}

/// Kịch bản: trạng thái đã đổi thì hẹn giờ cũ không được bắn.
///
/// Đây là cơ chế `status_version` mà `yeucau.md` §3.4.A nêu rõ: "`status_version`
/// tăng mỗi lần đổi trạng thái giúp SLA Worker không bắn nhầm cảnh báo cho trạng thái
/// cũ".
#[tokio::test(flavor = "multi_thread", worker_threads = 4)]
async fn doi_trang_thai_thi_hen_gio_cu_khong_ban() {
    let _khoa = khoa_hang_doi().await;
    let leads = ket_noi_db().await;
    let mut valkey = ket_noi_valkey().await;
    don_hang_doi(&mut valkey).await;

    let (tree_id, node_id, duong_dan) = tao_cay(&leads).await;
    let nguoi = tao_nguoi_dung(&leads, tree_id, node_id, &duong_dan).await;
    let trang_thai = ma_trang_thai();
    let trang_thai_moi = ma_trang_thai();
    tao_trang_thai(&leads, tree_id, &trang_thai, "Đang chăm sóc", false).await;
    tao_trang_thai(&leads, tree_id, &trang_thai_moi, "Đang liên hệ", false).await;
    let rule_id = tao_luat(
        &leads,
        tree_id,
        &trang_thai,
        None,
        60,
        rule::HANH_DONG_THONG_BAO_CHU,
        None,
        None,
    )
    .await;

    // Lead đang ở trạng thái mới với phiên bản 7.
    let lead_id = tao_lead(
        &leads,
        tree_id,
        node_id,
        &duong_dan,
        &nguoi,
        &trang_thai_moi,
        7,
        0,
    )
    .await;

    // Hẹn giờ cũ gắn với phiên bản 5 và trạng thái cũ.
    let hen = hen_gio_da_den_han(&lead_id, tree_id, rule_id, 5, &trang_thai);
    queue::them_hen_gio(&mut valkey, KHOA_HANG_DOI_VALKEY, &hen)
        .await
        .expect("thêm hẹn giờ");

    let worker = worker_voi_khoa(leads.clone());
    let tom_tat = worker
        .quet_mot_luot(&mut valkey, Utc::now())
        .await
        .expect("quét hàng đợi");
    assert_eq!(tom_tat.da_chay, 0, "không được chạy hành động");
    assert_eq!(
        tom_tat.bo_qua_doi_trang_thai, 1,
        "phải bỏ qua vì trạng thái đã đổi"
    );
    assert_eq!(tom_tat.bo_qua_luat, 0, "không phải bỏ qua vì luật");

    // Không được sinh ra sự kiện thông báo.
    let so_su_kien: i64 =
        sqlx::query_scalar("SELECT count(*) FROM outbox_events WHERE partition_key = $1")
            .bind(&lead_id)
            .fetch_one(&leads)
            .await
            .expect("đếm sự kiện");
    assert_eq!(so_su_kien, 0, "không được phát sự kiện cho trạng thái cũ");

    // Nhật ký phải ghi nhận là bỏ qua vì phiên bản trạng thái.
    let (outcome,): (String,) = sqlx::query_as(
        "SELECT outcome FROM sla_trigger_log WHERE lead_id = $1::uuid AND rule_id = $2",
    )
    .bind(&lead_id)
    .bind(rule_id)
    .fetch_one(&leads)
    .await
    .expect("đọc nhật ký kích hoạt");
    assert_eq!(
        outcome, "SKIPPED_VERSION",
        "nhật ký phải ghi bỏ qua phiên bản"
    );
}

/// Kịch bản: hành động `AUTO_RETURN_TO_POOL` thu hồi lead về kho và xoá quyền sở hữu.
///
/// `yeucau.md` §3.4.C yêu cầu: "Tự động thu hồi data về Kho số, ghi log hệ thống
/// `SYSTEM_SLA_RECLAIM`, xóa quyền truy cập của sale đó tức thì".
#[tokio::test(flavor = "multi_thread", worker_threads = 4)]
async fn sla_tu_dong_trai_lead_ve_kho() {
    let _khoa = khoa_hang_doi().await;
    let leads = ket_noi_db().await;
    let mut valkey = ket_noi_valkey().await;
    don_hang_doi(&mut valkey).await;

    let (tree_id, node_id, duong_dan) = tao_cay(&leads).await;
    let nguoi = tao_nguoi_dung(&leads, tree_id, node_id, &duong_dan).await;
    let trang_thai = ma_trang_thai();
    tao_trang_thai(&leads, tree_id, &trang_thai, "Không nghe máy", true).await;
    let rule_id = tao_luat(
        &leads,
        tree_id,
        &trang_thai,
        None,
        1440,
        rule::HANH_DONG_TRA_VE_KHO,
        Some("TEAM"),
        None,
    )
    .await;

    let lead_id = tao_lead(
        &leads,
        tree_id,
        node_id,
        &duong_dan,
        &nguoi,
        &trang_thai,
        2,
        1,
    )
    .await;

    let hen = hen_gio_da_den_han(&lead_id, tree_id, rule_id, 2, &trang_thai);
    queue::them_hen_gio(&mut valkey, KHOA_HANG_DOI_VALKEY, &hen)
        .await
        .expect("thêm hẹn giờ");

    let worker = worker_voi_khoa(leads.clone());
    let tom_tat = worker
        .quet_mot_luot(&mut valkey, Utc::now())
        .await
        .expect("quét hàng đợi");
    assert_eq!(tom_tat.da_chay, 1, "hành động phải chạy");

    let (trong_kho, chu_so_huu, path_kho, so_lan_tra): (bool, Option<String>, Option<String>, i32) =
        sqlx::query_as(
            "SELECT is_in_pool, owner_user_id::text, pool_org_path::text, returned_count
             FROM leads WHERE id = $1::uuid",
        )
        .bind(&lead_id)
        .fetch_one(&leads)
        .await
        .expect("đọc lead");

    assert!(trong_kho, "lead phải quay lại kho");
    assert_eq!(
        chu_so_huu, None,
        "quyền sở hữu của sale phải bị xoá tức thì"
    );
    assert_eq!(
        path_kho.as_deref(),
        Some(duong_dan.as_str()),
        "phải vào kho của nhóm"
    );
    assert_eq!(so_lan_tra, 1, "số lần bị trả phải tăng");

    // Lịch sử sở hữu phải ghi loại `SLA_RECLAIMED`.
    let (change_type,): (String,) = sqlx::query_as(
        "SELECT change_type FROM lead_ownership_history WHERE lead_id = $1::uuid ORDER BY id DESC LIMIT 1",
    )
    .bind(&lead_id)
    .fetch_one(&leads)
    .await
    .expect("đọc lịch sử sở hữu");
    assert_eq!(change_type, "SLA_RECLAIMED", "phải ghi log SLA_RECLAIMED");

    // Sự kiện thu hồi phải được phát.
    let so_su_kien: i64 = sqlx::query_scalar(
        "SELECT count(*) FROM outbox_events
         WHERE partition_key = $1 AND event_type = $2",
    )
    .bind(&lead_id)
    .bind(action::SU_KIEN_THAU_HOI_KHO)
    .fetch_one(&leads)
    .await
    .expect("đếm sự kiện");
    assert_eq!(so_su_kien, 1, "phải phát sự kiện thu hồi kho");
}

/// Kịch bản: hành động `ADJUST_HIDDEN_SCORE` cộng điểm ẩn và không vượt trần.
#[tokio::test(flavor = "multi_thread", worker_threads = 4)]
async fn sla_dieu_chinh_diem_an() {
    let _khoa = khoa_hang_doi().await;
    let leads = ket_noi_db().await;
    let mut valkey = ket_noi_valkey().await;
    don_hang_doi(&mut valkey).await;

    let (tree_id, node_id, duong_dan) = tao_cay(&leads).await;
    let nguoi = tao_nguoi_dung(&leads, tree_id, node_id, &duong_dan).await;
    let trang_thai = ma_trang_thai();
    tao_trang_thai(&leads, tree_id, &trang_thai, "Đang chăm sóc", false).await;
    let rule_id = tao_luat(
        &leads,
        tree_id,
        &trang_thai,
        None,
        60,
        rule::HANH_DONG_DIEU_CHINH_DIEM_AN,
        None,
        Some(-100),
    )
    .await;

    let lead_id = tao_lead(
        &leads,
        tree_id,
        node_id,
        &duong_dan,
        &nguoi,
        &trang_thai,
        1,
        0,
    )
    .await;

    let hen = hen_gio_da_den_han(&lead_id, tree_id, rule_id, 1, &trang_thai);
    queue::them_hen_gio(&mut valkey, KHOA_HANG_DOI_VALKEY, &hen)
        .await
        .expect("thêm hẹn giờ");

    let worker = worker_voi_khoa(leads.clone());
    let tom_tat = worker
        .quet_mot_luot(&mut valkey, Utc::now())
        .await
        .expect("quét hàng đợi");
    assert_eq!(tom_tat.da_chay, 1, "hành động phải chạy");

    let (diem,): (i16,) = sqlx::query_as("SELECT hidden_score FROM leads WHERE id = $1::uuid")
        .bind(&lead_id)
        .fetch_one(&leads)
        .await
        .expect("đọc điểm ẩn");
    assert_eq!(diem, 400, "điểm ẩn phải giảm 100 từ 500");
}

/// Kịch bản: điểm ẩn không được vượt quá trần 1000.
#[tokio::test(flavor = "multi_thread", worker_threads = 4)]
async fn sla_dieu_chinh_diem_an_khong_vuot_tran() {
    let _khoa = khoa_hang_doi().await;
    let leads = ket_noi_db().await;
    let mut valkey = ket_noi_valkey().await;
    don_hang_doi(&mut valkey).await;

    let (tree_id, node_id, duong_dan) = tao_cay(&leads).await;
    let nguoi = tao_nguoi_dung(&leads, tree_id, node_id, &duong_dan).await;
    let trang_thai = ma_trang_thai();
    tao_trang_thai(&leads, tree_id, &trang_thai, "Đang chăm sóc", false).await;
    let rule_id = tao_luat(
        &leads,
        tree_id,
        &trang_thai,
        None,
        60,
        rule::HANH_DONG_DIEU_CHINH_DIEM_AN,
        None,
        Some(900),
    )
    .await;

    let lead_id = tao_lead(
        &leads,
        tree_id,
        node_id,
        &duong_dan,
        &nguoi,
        &trang_thai,
        1,
        0,
    )
    .await;

    let hen = hen_gio_da_den_han(&lead_id, tree_id, rule_id, 1, &trang_thai);
    queue::them_hen_gio(&mut valkey, KHOA_HANG_DOI_VALKEY, &hen)
        .await
        .expect("thêm hẹn giờ");

    let worker = worker_voi_khoa(leads.clone());
    worker
        .quet_mot_luot(&mut valkey, Utc::now())
        .await
        .expect("quét hàng đợi");

    let (diem,): (i16,) = sqlx::query_as("SELECT hidden_score FROM leads WHERE id = $1::uuid")
        .bind(&lead_id)
        .fetch_one(&leads)
        .await
        .expect("đọc điểm ẩn");
    assert_eq!(diem, 1000, "điểm ẩn phải bị chặn ở trần 1000");
}

/// Kịch bản: hành động `NOTIFY_MANAGER` gửi cảnh báo cho quản lý trực tiếp.
#[tokio::test(flavor = "multi_thread", worker_threads = 4)]
async fn sla_thong_bao_quan_ly_truc_tiep() {
    let _khoa = khoa_hang_doi().await;
    let leads = ket_noi_db().await;
    let mut valkey = ket_noi_valkey().await;
    don_hang_doi(&mut valkey).await;

    let (tree_id, node_id, duong_dan) = tao_cay(&leads).await;
    let nguoi = tao_nguoi_dung(&leads, tree_id, node_id, &duong_dan).await;
    let quan_ly = tao_nguoi_dung(&leads, tree_id, node_id, &duong_dan).await;
    gan_quan_ly(&leads, node_id, &quan_ly).await;
    let trang_thai = ma_trang_thai();
    tao_trang_thai(&leads, tree_id, &trang_thai, "Đang chăm sóc", false).await;
    let rule_id = tao_luat(
        &leads,
        tree_id,
        &trang_thai,
        None,
        60,
        rule::HANH_DONG_THONG_BAO_QUAN_LY,
        None,
        None,
    )
    .await;

    let lead_id = tao_lead(
        &leads,
        tree_id,
        node_id,
        &duong_dan,
        &nguoi,
        &trang_thai,
        1,
        0,
    )
    .await;

    let hen = hen_gio_da_den_han(&lead_id, tree_id, rule_id, 1, &trang_thai);
    queue::them_hen_gio(&mut valkey, KHOA_HANG_DOI_VALKEY, &hen)
        .await
        .expect("thêm hẹn giờ");

    let worker = worker_voi_khoa(leads.clone());
    let tom_tat = worker
        .quet_mot_luot(&mut valkey, Utc::now())
        .await
        .expect("quét hàng đợi");
    assert_eq!(tom_tat.da_chay, 1, "hành động phải chạy");

    // Sự kiện phải trỏ tới quản lý, không phải sales.
    let (nguoi_nhan,): (String,) = sqlx::query_as(
        "SELECT payload->'payload'->>'recipient_user_id'
         FROM outbox_events WHERE partition_key = $1 AND event_type = $2",
    )
    .bind(&lead_id)
    .bind(action::SU_KIEN_THONG_BAO_QUAN_LY)
    .fetch_one(&leads)
    .await
    .expect("đọc sự kiện");
    assert_eq!(nguoi_nhan, quan_ly, "phải thông báo cho quản lý trực tiếp");
}

/// Kịch bản: hẹn giờ chưa đến hạn thì không được lấy khỏi hàng đợi.
#[tokio::test(flavor = "multi_thread", worker_threads = 4)]
async fn hen_gio_chua_den_han_thi_giu_nguyen_trong_hang_doi() {
    let _khoa = khoa_hang_doi().await;
    let leads = ket_noi_db().await;
    let mut valkey = ket_noi_valkey().await;
    don_hang_doi(&mut valkey).await;

    let (tree_id, node_id, duong_dan) = tao_cay(&leads).await;
    let nguoi = tao_nguoi_dung(&leads, tree_id, node_id, &duong_dan).await;
    let trang_thai = ma_trang_thai();
    tao_trang_thai(&leads, tree_id, &trang_thai, "Đang chăm sóc", false).await;
    let rule_id = tao_luat(
        &leads,
        tree_id,
        &trang_thai,
        None,
        60,
        rule::HANH_DONG_THONG_BAO_CHU,
        None,
        None,
    )
    .await;

    let lead_id = tao_lead(
        &leads,
        tree_id,
        node_id,
        &duong_dan,
        &nguoi,
        &trang_thai,
        1,
        0,
    )
    .await;

    // Hẹn giờ còn 1 giờ nữa mới đến hạn.
    let mut hen = hen_gio_da_den_han(&lead_id, tree_id, rule_id, 1, &trang_thai);
    hen.trigger_at = Utc::now() + Duration::hours(1);
    queue::them_hen_gio(&mut valkey, KHOA_HANG_DOI_VALKEY, &hen)
        .await
        .expect("thêm hẹn giờ");

    let worker = worker_voi_khoa(leads.clone());
    let tom_tat = worker
        .quet_mot_luot(&mut valkey, Utc::now())
        .await
        .expect("quét hàng đợi");
    assert_eq!(tom_tat.da_lay, 0, "không được lấy hẹn giờ chưa đến hạn");
    assert_eq!(
        queue::dem_hen_gio(&mut valkey, KHOA_HANG_DOI_VALKEY)
            .await
            .expect("đếm hẹn giờ"),
        1,
        "hẹn giờ phải còn trong hàng đợi"
    );
}

/// Kịch bản: nhiều worker chạy song song thì mỗi hẹn giờ chỉ được chạy đúng một lần.
///
/// Đây là bảo đảm "không thực thi trùng action" của `docs/06` phân hệ 6, nhờ `ZPOPMIN`
/// nguyên tử cộng với ràng buộc UNIQUE `(rule_id, lead_id, status_version)`.
#[tokio::test(flavor = "multi_thread", worker_threads = 8)]
async fn nhieu_worker_chay_song_song_thi_chi_chay_mot_lan() {
    let _khoa = khoa_hang_doi().await;
    let leads = ket_noi_db().await;
    let mut valkey = ket_noi_valkey().await;
    don_hang_doi(&mut valkey).await;

    let (tree_id, node_id, duong_dan) = tao_cay(&leads).await;
    let nguoi = tao_nguoi_dung(&leads, tree_id, node_id, &duong_dan).await;
    let trang_thai = ma_trang_thai();
    tao_trang_thai(&leads, tree_id, &trang_thai, "Đang chăm sóc", false).await;
    let rule_id = tao_luat(
        &leads,
        tree_id,
        &trang_thai,
        None,
        60,
        rule::HANH_DONG_THONG_BAO_CHU,
        None,
        None,
    )
    .await;

    let lead_id = tao_lead(
        &leads,
        tree_id,
        node_id,
        &duong_dan,
        &nguoi,
        &trang_thai,
        1,
        0,
    )
    .await;

    let hen = hen_gio_da_den_han(&lead_id, tree_id, rule_id, 1, &trang_thai);
    queue::them_hen_gio(&mut valkey, KHOA_HANG_DOI_VALKEY, &hen)
        .await
        .expect("thêm hẹn giờ");

    // 8 worker cùng quét hàng đợi song song, mỗi worker một kết nối Valkey riêng.
    let valkey_url = std::env::var("SLA_TEST_VALKEY_URL").expect("thiếu biến SLA_TEST_VALKEY_URL");
    let mut tasks = Vec::new();
    for _ in 0..8 {
        let url = valkey_url.clone();
        let leads = leads.clone();
        tasks.push(tokio::spawn(async move {
            let client = redis::Client::open(url).expect("địa chỉ Valkey hợp lệ");
            let mut valkey = client
                .get_multiplexed_async_connection()
                .await
                .expect("kết nối Valkey");
            let worker = worker_voi_khoa(leads);
            worker
                .quet_mot_luot(&mut valkey, Utc::now())
                .await
                .expect("quét hàng đợi")
        }));
    }

    let mut tong_chay = 0_usize;
    for task in tasks {
        let tom_tat = task.await.expect("tác vụ quét không được lỗi");
        tong_chay += tom_tat.da_chay;
    }

    assert_eq!(tong_chay, 1, "chỉ đúng một worker được chạy hành động");

    let so_su_kien: i64 = sqlx::query_scalar(
        "SELECT count(*) FROM outbox_events
         WHERE partition_key = $1 AND event_type = $2",
    )
    .bind(&lead_id)
    .bind(action::SU_KIEN_THONG_BAO_CHU)
    .fetch_one(&leads)
    .await
    .expect("đếm sự kiện");
    assert_eq!(so_su_kien, 1, "chỉ phát một sự kiện");
}

/// Kịch bản: luật SLA có thể gắn riêng cho một bậc đếm.
///
/// `yeucau.md` §3.4.C nêu rõ luật có thể chỉ định riêng từng bậc như
/// "Không nghe máy - Lần 1" hay "Lần 3".
#[tokio::test(flavor = "multi_thread", worker_threads = 4)]
async fn luat_chi_ap_dung_cho_mot_bac_dem() {
    let _khoa = khoa_hang_doi().await;
    let leads = ket_noi_db().await;
    let mut valkey = ket_noi_valkey().await;
    don_hang_doi(&mut valkey).await;

    let (tree_id, node_id, duong_dan) = tao_cay(&leads).await;
    let nguoi = tao_nguoi_dung(&leads, tree_id, node_id, &duong_dan).await;
    let trang_thai = ma_trang_thai();
    tao_trang_thai(&leads, tree_id, &trang_thai, "Không nghe máy", true).await;
    // Luật chỉ áp dụng cho bậc đếm 3.
    let rule_id = tao_luat(
        &leads,
        tree_id,
        &trang_thai,
        Some(3),
        60,
        rule::HANH_DONG_THONG_BAO_CHU,
        None,
        None,
    )
    .await;

    // Lead đang ở bậc đếm 1 nên luật không khớp.
    let lead_id = tao_lead(
        &leads,
        tree_id,
        node_id,
        &duong_dan,
        &nguoi,
        &trang_thai,
        1,
        1,
    )
    .await;

    let hen = hen_gio_da_den_han(&lead_id, tree_id, rule_id, 1, &trang_thai);
    queue::them_hen_gio(&mut valkey, KHOA_HANG_DOI_VALKEY, &hen)
        .await
        .expect("thêm hẹn giờ");

    let worker = worker_voi_khoa(leads.clone());
    let tom_tat = worker
        .quet_mot_luot(&mut valkey, Utc::now())
        .await
        .expect("quét hàng đợi");
    assert_eq!(
        tom_tat.da_chay, 0,
        "luật chỉ áp dụng cho bậc 3 mà lead đang ở bậc 1"
    );
    assert_eq!(tom_tat.bo_qua_luat, 1, "phải bỏ qua vì bậc đếm không khớp");
}

/// Kịch bản: hẹn giờ được tạo đúng cho lead theo luật SLA đang có hiệu lực.
#[tokio::test(flavor = "multi_thread", worker_threads = 4)]
async fn hen_gio_theo_luat_sla_dang_hieu_luc() {
    let _khoa = khoa_hang_doi().await;
    let leads = ket_noi_db().await;
    let mut valkey = ket_noi_valkey().await;
    don_hang_doi(&mut valkey).await;

    let (tree_id, node_id, duong_dan) = tao_cay(&leads).await;
    let nguoi = tao_nguoi_dung(&leads, tree_id, node_id, &duong_dan).await;
    let trang_thai = ma_trang_thai();
    tao_trang_thai(&leads, tree_id, &trang_thai, "Đang chăm sóc", false).await;
    tao_luat(
        &leads,
        tree_id,
        &trang_thai,
        None,
        60,
        rule::HANH_DONG_THONG_BAO_CHU,
        None,
        None,
    )
    .await;
    tao_luat(
        &leads,
        tree_id,
        &trang_thai,
        None,
        1440,
        rule::HANH_DONG_TRA_VE_KHO,
        Some("TEAM"),
        None,
    )
    .await;

    let lead_id = tao_lead(
        &leads,
        tree_id,
        node_id,
        &duong_dan,
        &nguoi,
        &trang_thai,
        3,
        0,
    )
    .await;

    let bat_dau: DateTime<Utc> = Utc::now();
    let so_hen = worker::hen_cho_lead(
        &leads,
        &mut valkey,
        KHOA_HANG_DOI_VALKEY,
        &worker::NguonHen {
            lead_id: lead_id.clone(),
            status_code: trang_thai.clone(),
            status_version: 3,
            status_changed_at: bat_dau,
            tree_id,
            counter_step: None,
        },
    )
    .await
    .expect("hẹn giờ");
    assert_eq!(so_hen, 2, "phải hẹn cho cả hai luật");

    assert_eq!(
        queue::dem_hen_gio(&mut valkey, KHOA_HANG_DOI_VALKEY)
            .await
            .expect("đếm hẹn giờ"),
        2,
        "hàng đợi phải chứa hai hẹn giờ"
    );
}

/// Kịch bản: hẹn giờ có thời điểm kích hoạt đúng theo thời lượng của luật.
#[tokio::test(flavor = "multi_thread", worker_threads = 4)]
async fn thoi_diem_kich_hoat_dung_theo_thoi_luong_luat() {
    let _khoa = khoa_hang_doi().await;
    let leads = ket_noi_db().await;
    let mut valkey = ket_noi_valkey().await;
    don_hang_doi(&mut valkey).await;

    let (tree_id, node_id, duong_dan) = tao_cay(&leads).await;
    let nguoi = tao_nguoi_dung(&leads, tree_id, node_id, &duong_dan).await;
    let trang_thai = ma_trang_thai();
    tao_trang_thai(&leads, tree_id, &trang_thai, "Đang chăm sóc", false).await;
    tao_luat(
        &leads,
        tree_id,
        &trang_thai,
        None,
        1440,
        rule::HANH_DONG_TRA_VE_KHO,
        Some("TEAM"),
        None,
    )
    .await;

    let lead_id = tao_lead(
        &leads,
        tree_id,
        node_id,
        &duong_dan,
        &nguoi,
        &trang_thai,
        1,
        0,
    )
    .await;

    let bat_dau = Utc::now();
    worker::hen_cho_lead(
        &leads,
        &mut valkey,
        KHOA_HANG_DOI_VALKEY,
        &worker::NguonHen {
            lead_id: lead_id.clone(),
            status_code: trang_thai.clone(),
            status_version: 1,
            status_changed_at: bat_dau,
            tree_id,
            counter_step: None,
        },
    )
    .await
    .expect("hẹn giờ");

    let hen = queue::lay_hen_gio_den_han(
        &mut valkey,
        KHOA_HANG_DOI_VALKEY,
        Utc::now() + Duration::days(2),
        10,
    )
    .await
    .expect("lấy hẹn giờ");
    assert_eq!(hen.len(), 1, "phải lấy được một hẹn giờ");
    let lech = (hen[0].trigger_at - bat_dau).num_minutes();
    assert_eq!(lech, 1440, "phải kích hoạt sau đúng 1440 phút");
}

/// Kịch bản: lead đã thành khách hàng giao dịch không được thu hồi về kho nữa.
#[tokio::test(flavor = "multi_thread", worker_threads = 4)]
async fn lead_da_chuyen_doi_khong_bi_thu_hoi_ve_kho() {
    let _khoa = khoa_hang_doi().await;
    let leads = ket_noi_db().await;
    let mut valkey = ket_noi_valkey().await;
    don_hang_doi(&mut valkey).await;

    let (tree_id, node_id, duong_dan) = tao_cay(&leads).await;
    let nguoi = tao_nguoi_dung(&leads, tree_id, node_id, &duong_dan).await;
    let trang_thai = ma_trang_thai();
    tao_trang_thai(&leads, tree_id, &trang_thai, "Không nghe máy", true).await;
    let rule_id = tao_luat(
        &leads,
        tree_id,
        &trang_thai,
        None,
        1440,
        rule::HANH_DONG_TRA_VE_KHO,
        Some("TEAM"),
        None,
    )
    .await;

    let lead_id = tao_lead(
        &leads,
        tree_id,
        node_id,
        &duong_dan,
        &nguoi,
        &trang_thai,
        1,
        1,
    )
    .await;
    sqlx::query("UPDATE leads SET is_converted_customer = TRUE WHERE id = $1::uuid")
        .bind(&lead_id)
        .execute(&leads)
        .await
        .expect("đánh dấu đã chuyển đổi");

    let hen = hen_gio_da_den_han(&lead_id, tree_id, rule_id, 1, &trang_thai);
    queue::them_hen_gio(&mut valkey, KHOA_HANG_DOI_VALKEY, &hen)
        .await
        .expect("thêm hẹn giờ");

    let worker = worker_voi_khoa(leads.clone());
    let tom_tat = worker
        .quet_mot_luot(&mut valkey, Utc::now())
        .await
        .expect("quét hàng đợi");
    assert_eq!(tom_tat.da_chay, 0, "không được thu hồi lead đã chuyển đổi");
    assert_eq!(tom_tat.bo_qua_luat, 1, "phải bỏ qua vì đã chuyển đổi");

    let (trong_kho,): (bool,) = sqlx::query_as("SELECT is_in_pool FROM leads WHERE id = $1::uuid")
        .bind(&lead_id)
        .fetch_one(&leads)
        .await
        .expect("đọc lead");
    assert!(!trong_kho, "lead đã chuyển đổi không được vào kho");
}

/// Kịch bản: hành động SLA không được làm lộ dữ liệu nhạy cảm trong sự kiện.
#[tokio::test(flavor = "multi_thread", worker_threads = 4)]
async fn su_kien_sla_khong_lo_du_lieu_nhay_cam() {
    let _khoa = khoa_hang_doi().await;
    let leads = ket_noi_db().await;
    let mut valkey = ket_noi_valkey().await;
    don_hang_doi(&mut valkey).await;

    let (tree_id, node_id, duong_dan) = tao_cay(&leads).await;
    let nguoi = tao_nguoi_dung(&leads, tree_id, node_id, &duong_dan).await;
    let trang_thai = ma_trang_thai();
    tao_trang_thai(&leads, tree_id, &trang_thai, "Đang chăm sóc", false).await;
    let rule_id = tao_luat(
        &leads,
        tree_id,
        &trang_thai,
        None,
        60,
        rule::HANH_DONG_THONG_BAO_CHU,
        None,
        None,
    )
    .await;

    let lead_id = tao_lead(
        &leads,
        tree_id,
        node_id,
        &duong_dan,
        &nguoi,
        &trang_thai,
        1,
        0,
    )
    .await;

    let hen = hen_gio_da_den_han(&lead_id, tree_id, rule_id, 1, &trang_thai);
    queue::them_hen_gio(&mut valkey, KHOA_HANG_DOI_VALKEY, &hen)
        .await
        .expect("thêm hẹn giờ");

    let worker = worker_voi_khoa(leads.clone());
    worker
        .quet_mot_luot(&mut valkey, Utc::now())
        .await
        .expect("quét hàng đợi");

    let (chuoi,): (String,) =
        sqlx::query_as("SELECT payload::text FROM outbox_events WHERE partition_key = $1")
            .bind(&lead_id)
            .fetch_one(&leads)
            .await
            .expect("đọc sự kiện");
    assert!(
        !chuoi.contains("phone_encrypted"),
        "không được lộ dữ liệu mã hóa SĐT"
    );
    assert!(!chuoi.contains("phone_hash"), "không được lộ chỉ mục trùng");
    assert!(
        !chuoi.contains("hidden_score"),
        "điểm ẩn không được lộ qua sự kiện thông báo"
    );
}

/// Kịch bản: luật không còn hiệu lực thì hẹn giờ không được chạy.
#[tokio::test(flavor = "multi_thread", worker_threads = 4)]
async fn luat_mat_hieu_luc_thi_hen_gio_khong_chay() {
    let _khoa = khoa_hang_doi().await;
    let leads = ket_noi_db().await;
    let mut valkey = ket_noi_valkey().await;
    don_hang_doi(&mut valkey).await;

    let (tree_id, node_id, duong_dan) = tao_cay(&leads).await;
    let nguoi = tao_nguoi_dung(&leads, tree_id, node_id, &duong_dan).await;
    let trang_thai = ma_trang_thai();
    tao_trang_thai(&leads, tree_id, &trang_thai, "Đang chăm sóc", false).await;
    let rule_id = tao_luat(
        &leads,
        tree_id,
        &trang_thai,
        None,
        60,
        rule::HANH_DONG_THONG_BAO_CHU,
        None,
        None,
    )
    .await;

    let lead_id = tao_lead(
        &leads,
        tree_id,
        node_id,
        &duong_dan,
        &nguoi,
        &trang_thai,
        1,
        0,
    )
    .await;

    // Vô hiệu hoá luật sau khi đã hẹn giờ.
    sqlx::query("UPDATE status_sla_rules SET is_active = FALSE WHERE id = $1")
        .bind(rule_id)
        .execute(&leads)
        .await
        .expect("vô hiệu hoá luật");

    let hen = hen_gio_da_den_han(&lead_id, tree_id, rule_id, 1, &trang_thai);
    queue::them_hen_gio(&mut valkey, KHOA_HANG_DOI_VALKEY, &hen)
        .await
        .expect("thêm hẹn giờ");

    let worker = worker_voi_khoa(leads.clone());
    let tom_tat = worker
        .quet_mot_luot(&mut valkey, Utc::now())
        .await
        .expect("quét hàng đợi");
    assert_eq!(tom_tat.da_chay, 0, "luật mất hiệu lực thì không được chạy");
    assert_eq!(tom_tat.bo_qua_luat, 1, "phải bỏ qua vì luật mất hiệu lực");
}

/// Kịch bản: đọc một luật SLA theo mã trả về đúng thông tin cấu hình.
#[tokio::test(flavor = "multi_thread", worker_threads = 4)]
async fn doc_luat_sla_tra_ve_dung_cau_hinh() {
    let leads = ket_noi_db().await;

    let (tree_id, _node_id, _duong_dan) = tao_cay(&leads).await;
    let trang_thai = ma_trang_thai();
    let rule_id = tao_luat(
        &leads,
        tree_id,
        &trang_thai,
        Some(2),
        90,
        rule::HANH_DONG_TRA_VE_KHO,
        Some("DEPT"),
        None,
    )
    .await;

    let luat = worker::doc_luat(&leads, rule_id)
        .await
        .expect("đọc luật")
        .expect("luật tồn tại");
    assert_eq!(luat.status_code, trang_thai);
    assert_eq!(luat.counter_step, Some(2));
    assert_eq!(luat.duration_minutes, 90);
    assert_eq!(luat.action_type, rule::HANH_DONG_TRA_VE_KHO);
    assert_eq!(luat.return_pool_scope.as_deref(), Some("DEPT"));
    assert!(luat.is_active);
}

/// Kịch bản: đọc trạng thái lead cho SLA trả về đủ thông tin hành động cần.
#[tokio::test(flavor = "multi_thread", worker_threads = 4)]
async fn doc_lead_sla_tra_ve_dung_thong_tin() {
    let leads = ket_noi_db().await;

    let (tree_id, node_id, duong_dan) = tao_cay(&leads).await;
    let nguoi = tao_nguoi_dung(&leads, tree_id, node_id, &duong_dan).await;
    let trang_thai = ma_trang_thai();
    tao_trang_thai(&leads, tree_id, &trang_thai, "Đang chăm sóc", false).await;

    let lead_id = tao_lead(
        &leads,
        tree_id,
        node_id,
        &duong_dan,
        &nguoi,
        &trang_thai,
        9,
        0,
    )
    .await;

    let lead: LeadSla = worker::doc_lead(&leads, &lead_id)
        .await
        .expect("đọc lead")
        .expect("lead tồn tại");
    assert_eq!(lead.status, trang_thai);
    assert_eq!(lead.status_version, 9);
    assert_eq!(lead.owner_user_id.as_deref(), Some(nguoi.as_str()));
    assert_eq!(lead.owner_org_path.as_deref(), Some(duong_dan.as_str()));
    assert!(!lead.is_converted_customer);
}

/// Kịch bản: hẹn giờ trùng cùng luật và cùng phiên bản trạng thái chỉ có một bản.
///
/// Lệnh `ZADD` ghi đè theo thành viên nên hẹn lại không sinh ra hàng đợi rác.
#[tokio::test(flavor = "multi_thread", worker_threads = 4)]
async fn hen_gio_trung_chi_co_mot_ban() {
    let _khoa = khoa_hang_doi().await;
    let leads = ket_noi_db().await;
    let mut valkey = ket_noi_valkey().await;
    don_hang_doi(&mut valkey).await;

    let (tree_id, node_id, duong_dan) = tao_cay(&leads).await;
    let nguoi = tao_nguoi_dung(&leads, tree_id, node_id, &duong_dan).await;
    let trang_thai = ma_trang_thai();
    tao_trang_thai(&leads, tree_id, &trang_thai, "Đang chăm sóc", false).await;
    let rule_id = tao_luat(
        &leads,
        tree_id,
        &trang_thai,
        None,
        60,
        rule::HANH_DONG_THONG_BAO_CHU,
        None,
        None,
    )
    .await;

    let lead_id = tao_lead(
        &leads,
        tree_id,
        node_id,
        &duong_dan,
        &nguoi,
        &trang_thai,
        1,
        0,
    )
    .await;

    let hen = hen_gio_da_den_han(&lead_id, tree_id, rule_id, 1, &trang_thai);
    queue::them_hen_gio(&mut valkey, KHOA_HANG_DOI_VALKEY, &hen)
        .await
        .expect("thêm hẹn giờ");
    queue::them_hen_gio(&mut valkey, KHOA_HANG_DOI_VALKEY, &hen)
        .await
        .expect("thêm lại hẹn giờ");

    assert_eq!(
        queue::dem_hen_gio(&mut valkey, KHOA_HANG_DOI_VALKEY)
            .await
            .expect("đếm hẹn giờ"),
        1,
        "hẹn giờ trùng phải chỉ còn một bản"
    );
}

/// Kịch bản: xoá hẹn giờ khỏi hàng đợi khi không còn cần.
#[tokio::test(flavor = "multi_thread", worker_threads = 4)]
async fn xoa_hen_gio_khoi_hang_doi() {
    let _khoa = khoa_hang_doi().await;
    let leads = ket_noi_db().await;
    let mut valkey = ket_noi_valkey().await;
    don_hang_doi(&mut valkey).await;

    let (tree_id, node_id, duong_dan) = tao_cay(&leads).await;
    let nguoi = tao_nguoi_dung(&leads, tree_id, node_id, &duong_dan).await;
    let trang_thai = ma_trang_thai();
    tao_trang_thai(&leads, tree_id, &trang_thai, "Đang chăm sóc", false).await;
    let rule_id = tao_luat(
        &leads,
        tree_id,
        &trang_thai,
        None,
        60,
        rule::HANH_DONG_THONG_BAO_CHU,
        None,
        None,
    )
    .await;

    let lead_id = tao_lead(
        &leads,
        tree_id,
        node_id,
        &duong_dan,
        &nguoi,
        &trang_thai,
        1,
        0,
    )
    .await;

    let hen = hen_gio_da_den_han(&lead_id, tree_id, rule_id, 1, &trang_thai);
    queue::them_hen_gio(&mut valkey, KHOA_HANG_DOI_VALKEY, &hen)
        .await
        .expect("thêm hẹn giờ");
    assert!(
        queue::xoa_hen_gio(&mut valkey, KHOA_HANG_DOI_VALKEY, &hen)
            .await
            .expect("xoá hẹn giờ")
    );
    assert_eq!(
        queue::dem_hen_gio(&mut valkey, KHOA_HANG_DOI_VALKEY)
            .await
            .expect("đếm hẹn giờ"),
        0,
        "hàng đợi phải trống"
    );
}

/// Kịch bản: tính thời điểm kích hoạt của luật giờ hành chính trong crate.
///
/// Luật chỉ tính giờ hành chính phải bỏ qua cuối tuần, nên thời điểm kích hoạt
/// luôn rơi vào khung 08:00-17:00 ngày làm việc.
#[tokio::test(flavor = "multi_thread", worker_threads = 4)]
async fn thoi_diem_kich_hoat_luat_gio_hanh_chinh_rhoi_vao_khung_lam_viec() {
    use chrono::TimeZone;

    let luat = LuatSla {
        id: 1,
        status_code: "DANG_CHAM_SOC".to_owned(),
        counter_step: None,
        duration_minutes: 120,
        business_hours_only: true,
        timezone: "Asia/Ho_Chi_Minh".to_owned(),
        action_type: rule::HANH_DONG_THONG_BAO_CHU.to_owned(),
        return_pool_scope: None,
        hidden_score_delta: None,
        priority: 100,
        is_active: true,
    };

    // 2026-03-14 là thứ bảy. Kích hoạt phải rơi vào ngày làm việc kế tiếp.
    let bat_dau = Utc.with_ymd_and_hms(2026, 3, 14, 1, 0, 0).unwrap();
    let ket_qua = rule::tinh_thoi_diem_kich_hoat(&luat, bat_dau).expect("tính được");
    let gio_vn = ket_qua.with_timezone(&chrono_tz::Tz::Asia__Ho_Chi_Minh);
    assert!(
        gio_vn.weekday().num_days_from_monday() < 5,
        "phải kích hoạt vào ngày làm việc"
    );
    assert!(
        gio_vn.hour() >= 8 && gio_vn.hour() < 17,
        "phải kích hoạt trong khung giờ hành chính, lúc {gio_vn}"
    );
}
