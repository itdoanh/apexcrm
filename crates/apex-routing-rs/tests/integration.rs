//! Kiểm thử tích hợp của động cơ phân bổ và phân bổ lead với PostgreSQL và Valkey thật.
//!
//! Chạy cần các biến môi trường (không có giá trị mặc định chứa mật khẩu):
//! - `ROUTING_TEST_DATABASE_URL`: DB kiểm thử routing (ví dụ `apexcrm_routing_test`).
//! - `LEADS_TEST_DATABASE_URL`: DB kiểm thử leads (ví dụ `apexcrm_leads`).
//! - `ROUTING_TEST_VALKEY_URL`: Valkey thật (ví dụ `redis://127.0.0.1:56379`).
//!
//! Schema `org_nodes` lấy từ migration IAM thật, không tự viết lại.
//! Schema lead lấy từ migration Leads service.

use std::str::FromStr;
use std::sync::atomic::{AtomicU64, Ordering};
use std::time::{SystemTime, UNIX_EPOCH};

use apex_domain_rs::{Buoc, DomainError, KetThucDongChay, Level};
use apex_routing_rs::phan_bo::{KetQuaPhanBo, phan_bo_lead};
use apex_routing_rs::{Actor, Decision, Error, route};
use redis::aio::MultiplexedConnection;
use sqlx::PgPool;
use sqlx::postgres::PgConnectOptions;

const IAM_SCHEMA: &str = include_str!("../../../services/iam/migrations/0001_init_schema.sql");
const IAM_SCHEMA_0002: &str =
    include_str!("../../../services/iam/migrations/0002_vong_doi_nhan_su.sql");
const IAM_SCHEMA_0004: &str =
    include_str!("../../../services/iam/migrations/0004_org_node_manager.sql");
const LEADS_SCHEMA: &str = include_str!("../../../services/leads/migrations/0001_init_leads.sql");
const LEADS_SCHEMA_0002: &str =
    include_str!("../../../services/leads/migrations/0002_import_webhook.sql");
const LEADS_SCHEMA_0003: &str =
    include_str!("../../../services/leads/migrations/0003_lead_source.sql");
const LEADS_SCHEMA_0004: &str = include_str!("../../../services/leads/migrations/0004_pool.sql");
const LEADS_SCHEMA_0006: &str =
    include_str!("../../../services/leads/migrations/0006_status_dong.sql");
const LEADS_SCHEMA_0014: &str =
    include_str!("../../../services/leads/migrations/0014_lead_holds.sql");
const ROUTING_SCHEMA: &str = include_str!("../migrations/0001_distribution_policies.sql");
const ROUTING_BLOCKS: &str = include_str!("../migrations/0002_distribution_node_blocks.sql");

static DEM_CAY: AtomicU64 = AtomicU64::new(0);

fn lv(v: u8) -> Level {
    Level::new(v).expect("cấp kiểm thử hợp lệ")
}

/// Đánh dấu pool của DB Lead bằng một tên ứng dụng riêng cho từng test.
///
/// Hai test kiểm thử khóa dòng lead đều chạy `UPDATE leads` và bị chặn cùng lúc.
/// Nếu test này dò trạng thái chờ khóa mà không lọc theo tên ứng dụng, nó có thể thấy
/// truy vấn bị chặn của test khác rồi tưởng rằng tiến trình của mình đã bị chặn.
/// `application_name` giúp mỗi test chỉ nhìn thấy phiên của chính nó.
fn ten_ung_dung_leads(ten_test: &str) -> String {
    format!("routing-test-{ten_test}")
}

/// Chờ đến khi có phiên của chính test này bị chặn ở `UPDATE leads`.
///
/// Trả `true` nếu đã thấy phiên đang chờ khóa.
///
/// Vì sao phải lọc theo `application_name`: hai test kiểm thử khóa dòng lead chạy
/// song song trong cùng database. Nếu chỉ lọc theo `datname` và mẫu câu lệnh thì
/// test này có thể thấy truy vấn bị chặn của test kia, tưởng rằng tiến trình của
/// mình đã bị chặn, rồi nhả khóa sớm và kiểm chứng sai.
async fn cho_doi_phien_bi_chan(leads: &PgPool, ten_test: &str) -> bool {
    for _ in 0..400 {
        let dang_cho: i64 = sqlx::query_scalar(
            "SELECT count(*) FROM pg_stat_activity
             WHERE wait_event_type = 'Lock' AND query LIKE '%UPDATE leads%'
               AND datname = current_database()
               AND application_name = $1",
        )
        .bind(ten_ung_dung_leads(ten_test))
        .fetch_one(leads)
        .await
        .expect("kiểm tra khóa đang chờ");
        if dang_cho > 0 {
            return true;
        }
        tokio::time::sleep(std::time::Duration::from_millis(25)).await;
    }
    false
}

/// Kết nối DB kiểm thử routing, áp dụng schema IAM và phân bổ.
async fn ket_noi_db() -> PgPool {
    let url =
        std::env::var("ROUTING_TEST_DATABASE_URL").expect("thiếu biến ROUTING_TEST_DATABASE_URL");
    let pool = PgPool::connect(&url)
        .await
        .expect("kết nối PostgreSQL kiểm thử routing");
    ap_dung_schema_routing_mot_lan(&pool).await;
    pool
}

/// Kết nối DB kiểm thử leads, áp dụng schema Leads.
///
/// `ten_test` dùng để đặt `application_name` cho mọi kết nối trong pool, nhờ vậy các
/// test kiểm thử khóa dòng không bắt nhầm truy vấn bị chặn của nhau.
async fn ket_noi_db_leads(ten_test: &str) -> PgPool {
    let url = std::env::var("LEADS_TEST_DATABASE_URL").expect("thiếu biến LEADS_TEST_DATABASE_URL");
    let tuy_chon = PgConnectOptions::from_str(&url)
        .expect("địa chỉ DB kiểm thử leads hợp lệ")
        .application_name(&ten_ung_dung_leads(ten_test));
    let pool = PgPool::connect_with(tuy_chon)
        .await
        .expect("kết nối PostgreSQL kiểm thử leads");
    ap_dung_schema_leads_mot_lan(&pool).await;
    pool
}

/// Áp schema routing một lần duy nhất (IAM + phân bổ).
async fn ap_dung_schema_routing_mot_lan(pool: &PgPool) {
    let mut tx = pool.begin().await.expect("mở transaction schema routing");
    sqlx::query("SELECT pg_advisory_xact_lock(884422117)")
        .execute(&mut *tx)
        .await
        .expect("khóa schema routing");
    // Mỗi migration có một dấu hiệu riêng: cột thêm vào hoặc bảng tạo ra.
    for (ten, dau_hieu, sql) in [
        ("IAM", "org_trees", IAM_SCHEMA),
        ("IAM 0002", "users.deactivated_at", IAM_SCHEMA_0002),
        ("IAM 0004", "org_nodes.manager_user_id", IAM_SCHEMA_0004),
        ("phân bổ", "distribution_policies", ROUTING_SCHEMA),
        ("khóa nút", "distribution_node_blocks", ROUTING_BLOCKS),
    ] {
        let da_co: bool = sqlx::query_scalar(
            "SELECT CASE WHEN $1 LIKE '%.%'
                THEN EXISTS (SELECT 1 FROM information_schema.columns
                             WHERE table_name = split_part($1, '.', 1)
                               AND column_name = split_part($1, '.', 2))
                ELSE to_regclass($1) IS NOT NULL END",
        )
        .bind(dau_hieu)
        .fetch_one(&mut *tx)
        .await
        .expect("kiểm tra schema");
        if !da_co {
            // Schema lấy từ file migration qua `include_str!` nên là hằng số tĩnh
            // đã được kiểm soát, không chứa dữ liệu người dùng.
            sqlx::raw_sql(sqlx::AssertSqlSafe(sql))
                .execute(&mut *tx)
                .await
                .unwrap_or_else(|e| panic!("áp dụng schema {ten}: {e}"));
        }
    }
    tx.commit().await.expect("hoàn tất schema routing kiểm thử");
}

/// Áp schema leads một lần duy nhất.
async fn ap_dung_schema_leads_mot_lan(pool: &PgPool) {
    let mut tx = pool.begin().await.expect("mở transaction schema leads");
    sqlx::query("SELECT pg_advisory_xact_lock(884422118)")
        .execute(&mut *tx)
        .await
        .expect("khóa schema leads");
    for (ten, bang_danh_dau, sql) in [
        ("leads", "leads", LEADS_SCHEMA),
        ("lead_sources", "lead_sources", LEADS_SCHEMA_0002),
        ("leads.source_id", "leads.source_id", LEADS_SCHEMA_0003),
        (
            "leads.status_version",
            "leads.status_version",
            LEADS_SCHEMA_0004,
        ),
        ("lead_activities", "lead_activities", LEADS_SCHEMA_0006),
        ("lead_holds", "lead_holds", LEADS_SCHEMA_0014),
    ] {
        let da_co: bool = sqlx::query_scalar(
            "SELECT CASE WHEN $1 LIKE '%.%'
                THEN EXISTS (SELECT 1 FROM information_schema.columns
                             WHERE table_name = split_part($1, '.', 1)
                               AND column_name = split_part($1, '.', 2))
                ELSE to_regclass($1) IS NOT NULL END",
        )
        .bind(bang_danh_dau)
        .fetch_one(&mut *tx)
        .await
        .expect("kiểm tra schema");
        if !da_co {
            // Schema lấy từ file migration qua `include_str!` nên là hằng số tĩnh
            // đã được kiểm soát, không chứa dữ liệu người dùng.
            sqlx::raw_sql(sqlx::AssertSqlSafe(sql))
                .execute(&mut *tx)
                .await
                .unwrap_or_else(|e| panic!("áp dụng schema {ten}: {e}"));
        }
    }
    tx.commit().await.expect("hoàn tất schema leads kiểm thử");
}

async fn ket_noi_valkey() -> MultiplexedConnection {
    let url = std::env::var("ROUTING_TEST_VALKEY_URL").expect("thiếu biến ROUTING_TEST_VALKEY_URL");
    let client = redis::Client::open(url).expect("địa chỉ Valkey hợp lệ");
    client
        .get_multiplexed_async_connection()
        .await
        .expect("kết nối Valkey thật")
}

/// Cây kiểm thử riêng cho từng test, để test chạy song song không lẫn dữ liệu.
struct Cay {
    tree_id: i64,
    /// Nút GĐ Khối (t1.d2), là phạm vi của chính sách.
    gd_node: i64,
    /// Các nút Trưởng nhóm L5 dưới t1.d2, thứ tự theo id.
    nhom: Vec<i64>,
    /// Nút Ban L3 (t1.d2.b3).
    ban_node: i64,
}

/// Dựng cây thật: CEO (t1, L1) -> GĐ Khối (t1.d2, L2) -> Ban (t1.d2.b3, L3)
/// -> Phòng (t1.d2.b3.p4, L4) -> ba Trưởng nhóm L5.
async fn dung_cay(pool: &PgPool) -> Cay {
    let stt = DEM_CAY.fetch_add(1, Ordering::SeqCst);
    let nano = SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .expect("đồng hồ hệ thống")
        .as_nanos();
    let ma = format!("KT{nano}{stt}");
    let tree_id: i64 =
        sqlx::query_scalar("INSERT INTO org_trees (code, name) VALUES ($1, $1) RETURNING id")
            .bind(&ma)
            .fetch_one(pool)
            .await
            .expect("tạo cây");

    let tao = |path: &'static str, ten: &'static str| async move {
        sqlx::query_scalar::<_, i64>(
            "INSERT INTO org_nodes (tree_id, org_path, node_name, department_function)
             VALUES ($1, $2::text::ltree, $3, 'SALES') RETURNING id",
        )
        .bind(tree_id)
        .bind(path)
        .bind(ten)
        .fetch_one(pool)
        .await
        .expect("tạo nút")
    };
    tao("t1", "Tổng Giám đốc").await;
    let gd_node = tao("t1.d2", "Giám đốc Khối").await;
    let ban_node = tao("t1.d2.b3", "Quản lý Ban").await;
    tao("t1.d2.b3.p4", "Trưởng phòng").await;
    let mut nhom = Vec::new();
    for ma_nhom in ["t1.d2.b3.p4.g5a", "t1.d2.b3.p4.g5b", "t1.d2.b3.p4.g5c"] {
        nhom.push(tao(ma_nhom, "Trưởng nhóm").await);
    }
    Cay {
        tree_id,
        gd_node,
        nhom,
        ban_node,
    }
}

/// Tạo chính sách và trả về id chính sách.
#[allow(clippy::too_many_arguments)]
async fn tao_chinh_sach(
    pool: &PgPool,
    cay: &Cay,
    scope_node: i64,
    scope_path: &str,
    source_id: Option<i64>,
    mode: &str,
    target_level: i16,
    locked: &[i16],
) -> i64 {
    sqlx::query_scalar(
        "INSERT INTO distribution_policies
         (tree_id, scope_org_node_id, scope_org_path, source_id, defined_by_user_id,
          defined_by_level, routing_mode, target_level, locked_levels)
         VALUES ($1, $2, $3::text::ltree, $4, gen_random_uuid(), 1, $5, $6, $7)
         RETURNING id",
    )
    .bind(cay.tree_id)
    .bind(scope_node)
    .bind(scope_path)
    .bind(source_id)
    .bind(mode)
    .bind(target_level)
    .bind(locked)
    .fetch_one(pool)
    .await
    .expect("tạo chính sách")
}

fn actor_gd<'a>(cay: &Cay) -> Actor<'a> {
    Actor {
        tree_id: cay.tree_id,
        node_id: cay.gd_node,
        path: "t1.d2",
        level: lv(2),
    }
}

/// Mỗi test dùng một nguồn riêng để trạng thái SWRR không lẫn giữa các test.
fn nguon_rieng() -> i64 {
    i64::try_from(DEM_CAY.fetch_add(1, Ordering::SeqCst) + 1_000_000)
        .expect("mã nguồn trong phạm vi i64")
}

#[tokio::test]
async fn round_robin_chia_deu_qua_cac_truong_nhom() {
    let pool = ket_noi_db().await;
    let mut valkey = ket_noi_valkey().await;
    let cay = dung_cay(&pool).await;
    let nguon = nguon_rieng();
    tao_chinh_sach(
        &pool,
        &cay,
        cay.gd_node,
        "t1.d2",
        None,
        "AUTO_ROUND_ROBIN",
        5,
        &[],
    )
    .await;

    let mut dem = std::collections::HashMap::new();
    for _ in 0..9 {
        let dong_chay = route(&pool, &mut valkey, actor_gd(&cay), nguon)
            .await
            .expect("phân bổ thành công");
        match Decision::from(&dong_chay) {
            Decision::Assign { node_id } => *dem.entry(node_id).or_insert(0) += 1,
            other => panic!("kỳ vọng Assign, nhận {other:?}"),
        }
    }
    for id in &cay.nhom {
        assert_eq!(dem.get(id), Some(&3), "mỗi nhóm phải nhận đúng 3 lead");
    }
}

#[tokio::test]
async fn trong_so_1_2_3_dung_ti_le_tren_du_lieu_that() {
    let pool = ket_noi_db().await;
    let mut valkey = ket_noi_valkey().await;
    let cay = dung_cay(&pool).await;
    let nguon = nguon_rieng();
    let chinh_sach = tao_chinh_sach(
        &pool,
        &cay,
        cay.gd_node,
        "t1.d2",
        Some(nguon),
        "AUTO_WEIGHTED",
        5,
        &[],
    )
    .await;
    for (i, w) in [1_i32, 2, 3].iter().enumerate() {
        sqlx::query(
            "INSERT INTO distribution_policy_targets (policy_id, target_node_id, weight)
             VALUES ($1, $2, $3)",
        )
        .bind(chinh_sach)
        .bind(cay.nhom[i])
        .bind(w)
        .execute(&pool)
        .await
        .expect("ghi trọng số");
    }

    let mut dem = [0u32; 3];
    for _ in 0..60 {
        let dong_chay = route(&pool, &mut valkey, actor_gd(&cay), nguon)
            .await
            .expect("phân bổ thành công");
        let Decision::Assign { node_id } = Decision::from(&dong_chay) else {
            panic!("kỳ vọng Assign");
        };
        let vi_tri = cay
            .nhom
            .iter()
            .position(|&id| id == node_id)
            .expect("nút trong danh sách");
        dem[vi_tri] += 1;
    }
    assert_eq!(dem, [10, 20, 30], "60 lead phải chia đúng 1:2:3");
}

#[tokio::test]
async fn khoa_cap_tren_chan_nut_cap_thap() {
    let pool = ket_noi_db().await;
    let mut valkey = ket_noi_valkey().await;
    let cay = dung_cay(&pool).await;
    let nguon = nguon_rieng();
    // CEO khóa L3 và L4 cho nguồn này trên nhánh GĐ Khối.
    tao_chinh_sach(
        &pool,
        &cay,
        cay.gd_node,
        "t1.d2",
        Some(nguon),
        "DIRECT_PASSTHROUGH",
        5,
        &[3, 4],
    )
    .await;

    let ban = Actor {
        tree_id: cay.tree_id,
        node_id: cay.ban_node,
        path: "t1.d2.b3",
        level: lv(3),
    };
    let err = route(&pool, &mut valkey, ban, nguon)
        .await
        .expect_err("Ban bị khóa");
    assert!(matches!(
        err,
        Error::Nghiep(DomainError::ChinhSachBiKhoaBoiCapTren(3))
    ));
}

#[tokio::test]
async fn nut_bi_chan_nhan_bi_loai_khoi_dich() {
    let pool = ket_noi_db().await;
    let mut valkey = ket_noi_valkey().await;
    let cay = dung_cay(&pool).await;
    let nguon = nguon_rieng();
    tao_chinh_sach(
        &pool,
        &cay,
        cay.gd_node,
        "t1.d2",
        Some(nguon),
        "AUTO_ROUND_ROBIN",
        5,
        &[],
    )
    .await;
    // Chặn nhóm đầu tiên. Chỉ hai nhóm còn lại nhận lead.
    sqlx::query("INSERT INTO distribution_node_blocks (org_node_id) VALUES ($1)")
        .bind(cay.nhom[0])
        .execute(&pool)
        .await
        .expect("chặn nút");

    for _ in 0..6 {
        let dong_chay = route(&pool, &mut valkey, actor_gd(&cay), nguon)
            .await
            .expect("phân bổ thành công");
        let Decision::Assign { node_id } = Decision::from(&dong_chay) else {
            panic!("kỳ vọng Assign");
        };
        assert_ne!(node_id, cay.nhom[0], "nút bị chặn không được nhận lead");
    }
}

#[tokio::test]
async fn cham_thu_cong_giu_lai_o_hop_cho() {
    let pool = ket_noi_db().await;
    let mut valkey = ket_noi_valkey().await;
    let cay = dung_cay(&pool).await;
    let nguon = nguon_rieng();
    tao_chinh_sach(
        &pool,
        &cay,
        cay.gd_node,
        "t1.d2",
        Some(nguon),
        "MANUAL",
        5,
        &[],
    )
    .await;

    let dong_chay = route(&pool, &mut valkey, actor_gd(&cay), nguon)
        .await
        .expect("phân bổ thành công");
    assert_eq!(
        Decision::from(&dong_chay),
        Decision::HoldForManual {
            holder_node_id: cay.gd_node
        }
    );
}

/// 500 lượt chọn đồng thời trên cùng một chính sách phải chia đúng 100/100/100 cho 300 lượt.
/// Đây là kiểm chứng tranh chấp trạng thái SWRR trên Valkey thật (`docs/06`, claim đồng thời).
#[tokio::test]
async fn nhieu_luot_dong_thoi_khong_mat_va_khong_trung() {
    let pool = ket_noi_db().await;
    let valkey_client = redis::Client::open(
        std::env::var("ROUTING_TEST_VALKEY_URL").expect("thiếu biến ROUTING_TEST_VALKEY_URL"),
    )
    .expect("địa chỉ Valkey hợp lệ");
    let cay = dung_cay(&pool).await;
    let nguon = nguon_rieng();
    tao_chinh_sach(
        &pool,
        &cay,
        cay.gd_node,
        "t1.d2",
        Some(nguon),
        "AUTO_ROUND_ROBIN",
        5,
        &[],
    )
    .await;

    let mut tac_vu = Vec::with_capacity(300);
    for _ in 0..300 {
        let pool = pool.clone();
        let mut conn = valkey_client
            .get_multiplexed_async_connection()
            .await
            .expect("kết nối Valkey thật");
        let tree_id = cay.tree_id;
        let gd_node = cay.gd_node;
        tac_vu.push(tokio::spawn(async move {
            let actor = Actor {
                tree_id,
                node_id: gd_node,
                path: "t1.d2",
                level: lv(2),
            };
            route(&pool, &mut conn, actor, nguon).await
        }));
    }

    let mut dem = std::collections::HashMap::new();
    for t in tac_vu {
        let dong_chay = t
            .await
            .expect("tác vụ không panic")
            .expect("phân bổ thành công");
        let Decision::Assign { node_id } = Decision::from(&dong_chay) else {
            panic!("kỳ vọng Assign");
        };
        *dem.entry(node_id).or_insert(0u32) += 1;
    }
    for id in &cay.nhom {
        assert_eq!(
            dem.get(id),
            Some(&100),
            "mỗi nhóm đúng 100 lượt trong 300 lượt đồng thời"
        );
    }
}

/// Tạo người dùng IAM. `active = true` là trạng thái ACTIVE, ngược lại INACTIVE.
async fn tao_nguoi_dung(iam: &PgPool, active: bool) -> String {
    let stt = DEM_CAY.fetch_add(1, Ordering::SeqCst);
    let email = format!("kt{stt}-{}@kiemthu.apexfintech.test", std::process::id());
    let trang_thai = if active { "ACTIVE" } else { "INACTIVE" };
    sqlx::query_scalar(
        "INSERT INTO users (email, full_name, status, is_active)
         VALUES ($1, 'Kiểm thử', $2, $3) RETURNING id::text",
    )
    .bind(&email)
    .bind(trang_thai)
    .bind(active)
    .fetch_one(iam)
    .await
    .expect("tạo người dùng IAM")
}

/// Tạo một nhân sự cấp 6 thuộc một nút nhóm.
///
/// Nhân sự cấp 6 **không phải nút cây tổ chức** — họ là người dùng thuộc một
/// nút. Đây là điểm khác biệt then chốt so với quản lý (L4/L5) là người dùng
/// được gán vào `org_nodes.manager_user_id`.
async fn tao_nhan_su(iam: &PgPool, tree_id: i64, node_id: i64, path: &str, active: bool) -> String {
    let stt = DEM_CAY.fetch_add(1, Ordering::SeqCst);
    let email = format!(
        "ktnhan_su{stt}-{}@kiemthu.apexfintech.test",
        std::process::id()
    );
    let trang_thai = if active { "ACTIVE" } else { "INACTIVE" };
    sqlx::query_scalar(
        "INSERT INTO users (email, full_name, status, is_active, tree_id, org_node_id, org_path, level)
         VALUES ($1, 'Nhân sự kiểm thử', $2, $3, $4, $5, $6::text::ltree, 6)
         RETURNING id::text",
    )
    .bind(&email)
    .bind(trang_thai)
    .bind(active)
    .bind(tree_id)
    .bind(node_id)
    .bind(path)
    .fetch_one(iam)
    .await
    .expect("tạo nhân sự cấp 6")
}

/// Gán hoặc bỏ quản lý trực tiếp của một nút.
async fn gan_quan_ly(iam: &PgPool, node_id: i64, user: Option<&str>) {
    sqlx::query("UPDATE org_nodes SET manager_user_id = $1::uuid WHERE id = $2")
        .bind(user)
        .bind(node_id)
        .execute(iam)
        .await
        .expect("gán quản lý nút");
}

/// Tạo một lead trong DB Leads, chủ sở hữu ban đầu là `owner`. Trả `(lead_id, version)`.
async fn tao_lead(leads: &PgPool, tree_id: i64, owner: &str, node_id: i64, path: &str) -> String {
    sqlx::query_scalar(
        "INSERT INTO leads
         (id, tree_id, phone_encrypted, phone_hash, phone_masked, source_code, status,
          owner_user_id, owner_org_node_id, owner_org_path, created_by_user_id, version)
         VALUES (gen_random_uuid(), $1, '\\x00'::bytea,
                 decode(md5(random()::text) || md5(random()::text), 'hex'),
                 '09****01', 'FB_KIEMTHU', 'DANG_CHAM_SOC',
                 $2::uuid, $3, $4::text::ltree, $2::uuid, 1)
         RETURNING id::text",
    )
    .bind(tree_id)
    .bind(owner)
    .bind(node_id)
    .bind(path)
    .fetch_one(leads)
    .await
    .expect("tạo lead kiểm thử")
}

/// Lấy `(owner_user_id, owner_org_node_id, version)` hiện tại của lead.
async fn doc_lead_db(leads: &PgPool, lead_id: &str) -> (String, i64, i32) {
    sqlx::query_as(
        "SELECT owner_user_id::text, owner_org_node_id, version FROM leads WHERE id = $1::uuid",
    )
    .bind(lead_id)
    .fetch_one(leads)
    .await
    .expect("đọc lead")
}

async fn dem_nhat_ky(leads: &PgPool, lead_id: &str, hanh_dong: &str) -> i64 {
    sqlx::query_scalar(
        "SELECT count(*) FROM lead_activities WHERE lead_id = $1::uuid AND action = $2",
    )
    .bind(lead_id)
    .bind(hanh_dong)
    .fetch_one(leads)
    .await
    .expect("đếm nhật ký")
}

async fn dem_outbox(leads: &PgPool, lead_id: &str, loai_su_kien: &str) -> i64 {
    sqlx::query_scalar(
        "SELECT count(*) FROM outbox_events WHERE partition_key = $1 AND event_type = $2",
    )
    .bind(lead_id)
    .bind(loai_su_kien)
    .fetch_one(leads)
    .await
    .expect("đếm outbox")
}

/// Chính sách AUTO_WEIGHTED tại GĐ Khối chỉ có một đích là nhóm đầu tiên, nên kết quả xác định.
async fn tao_chinh_sach_mot_dich(pool: &PgPool, cay: &Cay, nguon: i64) {
    let chinh_sach = tao_chinh_sach(
        pool,
        cay,
        cay.gd_node,
        "t1.d2",
        Some(nguon),
        "AUTO_WEIGHTED",
        5,
        &[],
    )
    .await;
    sqlx::query(
        "INSERT INTO distribution_policy_targets (policy_id, target_node_id, weight)
         VALUES ($1, $2, 1)",
    )
    .bind(chinh_sach)
    .bind(cay.nhom[0])
    .execute(pool)
    .await
    .expect("ghi đích duy nhất");
}

/// Dựng cây, chính sách và một lead đang thuộc GĐ Khối. Trả `(cay, nguon, lead_id)`.
async fn chuan_bi_phan_bo(iam: &PgPool, leads: &PgPool) -> (Cay, i64, String) {
    let cay = dung_cay(iam).await;
    let nguon = nguon_rieng();
    tao_chinh_sach_mot_dich(iam, &cay, nguon).await;
    let nguoi_so_huu = tao_nguoi_dung(iam, true).await;
    let lead_id = tao_lead(leads, cay.tree_id, &nguoi_so_huu, cay.gd_node, "t1.d2").await;
    (cay, nguon, lead_id)
}

#[tokio::test]
async fn phan_bo_giao_cho_quan_ly_truc_tiep_cua_nut_dich() {
    let iam = ket_noi_db().await;
    let leads = ket_noi_db_leads("chung").await;
    let mut valkey = ket_noi_valkey().await;
    let (cay, nguon, lead_id) = chuan_bi_phan_bo(&iam, &leads).await;
    let quan_ly = tao_nguoi_dung(&iam, true).await;
    gan_quan_ly(&iam, cay.nhom[0], Some(&quan_ly)).await;

    let ket_qua = phan_bo_lead(&iam, &leads, &mut valkey, &lead_id, Some(nguon))
        .await
        .expect("phân bổ thành công");

    assert_eq!(
        ket_qua,
        KetQuaPhanBo::DaGiao {
            node_id: cay.nhom[0],
            quan_ly_user_id: quan_ly.clone(),
            phien_ban_moi: 2,
            so_buoc: 1,
        }
    );
    let (owner, node, version) = doc_lead_db(&leads, &lead_id).await;
    assert_eq!(owner, quan_ly, "chủ sở hữu phải là quản lý trực tiếp");
    assert_eq!(node, cay.nhom[0]);
    assert_eq!(version, 2, "version tăng đúng một lần");
    assert_eq!(dem_nhat_ky(&leads, &lead_id, "PHAN_BO_TU_DONG").await, 1);
    assert_eq!(
        dem_outbox(&leads, &lead_id, "crm.leads.distributed").await,
        1
    );
}

#[tokio::test]
async fn phan_bo_thieu_quan_ly_giu_nguyen_chu_so_huu() {
    let iam = ket_noi_db().await;
    let leads = ket_noi_db_leads("chung").await;
    let mut valkey = ket_noi_valkey().await;
    let (cay, nguon, lead_id) = chuan_bi_phan_bo(&iam, &leads).await;
    let (owner_truoc, _, _) = doc_lead_db(&leads, &lead_id).await;
    gan_quan_ly(&iam, cay.nhom[0], None).await;

    let ket_qua = phan_bo_lead(&iam, &leads, &mut valkey, &lead_id, Some(nguon))
        .await
        .expect("phân bổ không lỗi kỹ thuật");

    assert_eq!(
        ket_qua,
        KetQuaPhanBo::ThieuQuanLy {
            node_id: cay.nhom[0]
        }
    );
    let (owner, _, version) = doc_lead_db(&leads, &lead_id).await;
    assert_eq!(owner, owner_truoc, "lead giữ nguyên chủ sở hữu");
    assert_eq!(version, 1, "không ghi lead khi thiếu quản lý");
    assert_eq!(dem_nhat_ky(&leads, &lead_id, "THIEU_QUAN_LY").await, 1);
    assert_eq!(
        dem_outbox(&leads, &lead_id, "crm.leads.distributed").await,
        0
    );
}

#[tokio::test]
async fn phan_bo_quan_ly_da_nghi_viec_coi_nhu_thieu() {
    let iam = ket_noi_db().await;
    let leads = ket_noi_db_leads("chung").await;
    let mut valkey = ket_noi_valkey().await;
    let (cay, nguon, lead_id) = chuan_bi_phan_bo(&iam, &leads).await;
    let (owner_truoc, _, _) = doc_lead_db(&leads, &lead_id).await;
    let quan_ly_nghi = tao_nguoi_dung(&iam, false).await;
    gan_quan_ly(&iam, cay.nhom[0], Some(&quan_ly_nghi)).await;

    let ket_qua = phan_bo_lead(&iam, &leads, &mut valkey, &lead_id, Some(nguon))
        .await
        .expect("phân bổ không lỗi kỹ thuật");

    assert_eq!(
        ket_qua,
        KetQuaPhanBo::ThieuQuanLy {
            node_id: cay.nhom[0]
        }
    );
    let (owner, _, version) = doc_lead_db(&leads, &lead_id).await;
    assert_eq!(owner, owner_truoc, "không giao cho người đã nghỉ việc");
    assert_eq!(version, 1);
    assert_eq!(dem_nhat_ky(&leads, &lead_id, "THIEU_QUAN_LY").await, 1);
}

#[tokio::test]
async fn phan_bo_thu_lai_khi_lead_doi_phien_ban_nhung_chu_so_huu_giu_nguyen() {
    let iam = ket_noi_db().await;
    let leads = ket_noi_db_leads("doi-phien-ban").await;
    let valkey = ket_noi_valkey().await;
    let (cay, nguon, lead_id) = chuan_bi_phan_bo(&iam, &leads).await;
    let quan_ly = tao_nguoi_dung(&iam, true).await;
    gan_quan_ly(&iam, cay.nhom[0], Some(&quan_ly)).await;

    // Giữ khóa dòng lead trong một transaction khác, rồi tăng version và chưa commit.
    // Khi phan_bo_lead chạy tới UPDATE sẽ bị chặn. Sau khi commit, điều kiện `version = 1` không còn đúng.
    let mut giu_khoa = leads.begin().await.expect("mở transaction giữ khóa");
    sqlx::query("UPDATE leads SET version = version + 1 WHERE id = $1::uuid")
        .bind(&lead_id)
        .execute(&mut *giu_khoa)
        .await
        .expect("giữ khóa dòng lead");

    let iam_task = iam.clone();
    let leads_task = leads.clone();
    let lead_task = lead_id.clone();
    let mut valkey_task = valkey.clone();
    let tac_vu = tokio::spawn(async move {
        phan_bo_lead(
            &iam_task,
            &leads_task,
            &mut valkey_task,
            &lead_task,
            Some(nguon),
        )
        .await
    });

    // Chờ đến khi tiến trình phân bổ của chính test này bị chặn ở UPDATE.
    let dang_cho = cho_doi_phien_bi_chan(&leads, "doi-phien-ban").await;
    assert!(dang_cho, "phân bổ phải đang chờ khóa dòng lead");

    giu_khoa.commit().await.expect("commit giữ khóa");
    let ket_qua = tac_vu.await.expect("tác vụ phân bổ hoàn tất");

    // Chủ sở hữu không đổi nên phân bổ đọc lại lead và ghi được với phiên bản mới.
    assert_eq!(
        ket_qua.expect("phân bổ thành công sau khi thử lại"),
        KetQuaPhanBo::DaGiao {
            node_id: cay.nhom[0],
            quan_ly_user_id: quan_ly.clone(),
            phien_ban_moi: 3,
            so_buoc: 1,
        }
    );
    let (owner, node, version) = doc_lead_db(&leads, &lead_id).await;
    assert_eq!(owner, quan_ly, "chủ sở hữu phải là quản lý trực tiếp");
    assert_eq!(node, cay.nhom[0]);
    assert_eq!(version, 3, "bước giữ khóa tăng 1, bước giao tăng 1");
    assert_eq!(dem_nhat_ky(&leads, &lead_id, "PHAN_BO_TU_DONG").await, 1);
    assert_eq!(
        dem_outbox(&leads, &lead_id, "crm.leads.distributed").await,
        1
    );
}

#[tokio::test]
async fn phan_bo_tu_choi_ghi_de_khi_nguoi_khac_da_doi_chu_so_huu() {
    let iam = ket_noi_db().await;
    let leads = ket_noi_db_leads("chu-so-huu-da-doi").await;
    let valkey = ket_noi_valkey().await;
    let (cay, nguon, lead_id) = chuan_bi_phan_bo(&iam, &leads).await;
    let quan_ly = tao_nguoi_dung(&iam, true).await;
    gan_quan_ly(&iam, cay.nhom[0], Some(&quan_ly)).await;

    // Người khác đã tự claim lead: giữ khóa dòng, đổi chủ sở hữu và tăng version.
    let nguoi_claim = tao_nguoi_dung(&iam, true).await;
    let mut giu_khoa = leads.begin().await.expect("mở transaction giữ khóa");
    sqlx::query(
        "UPDATE leads SET owner_user_id = $2::uuid, owner_org_node_id = $3,
                          version = version + 1 WHERE id = $1::uuid",
    )
    .bind(&lead_id)
    .bind(&nguoi_claim)
    .bind(cay.gd_node)
    .execute(&mut *giu_khoa)
    .await
    .expect("giữ khóa dòng lead");

    let iam_task = iam.clone();
    let leads_task = leads.clone();
    let lead_task = lead_id.clone();
    let mut valkey_task = valkey.clone();
    let tac_vu = tokio::spawn(async move {
        phan_bo_lead(
            &iam_task,
            &leads_task,
            &mut valkey_task,
            &lead_task,
            Some(nguon),
        )
        .await
    });

    // Chờ đến khi tiến trình phân bổ của chính test này bị chặn ở UPDATE.
    let dang_cho = cho_doi_phien_bi_chan(&leads, "chu-so-huu-da-doi").await;
    assert!(dang_cho, "phân bổ phải đang chờ khóa dòng lead");

    giu_khoa.commit().await.expect("commit giữ khóa");
    let ket_qua = tac_vu.await.expect("tác vụ phân bổ hoàn tất");

    assert!(
        matches!(ket_qua, Err(Error::ChuSoHuuDaDoi { .. })),
        "kỳ vọng ChuSoHuuDaDoi, nhận {ket_qua:?}"
    );
    let (owner, node, version) = doc_lead_db(&leads, &lead_id).await;
    assert_eq!(owner, nguoi_claim, "không được ghi đè chủ sở hữu");
    assert_eq!(node, cay.gd_node);
    assert_eq!(version, 2, "chỉ có bước giữ khóa tăng version");
    assert_eq!(dem_nhat_ky(&leads, &lead_id, "PHAN_BO_TU_DONG").await, 0);
    assert_eq!(
        dem_outbox(&leads, &lead_id, "crm.leads.distributed").await,
        0
    );
}

#[tokio::test]
async fn phan_bo_lai_tren_lead_da_phan_bo_khong_ghi_de() {
    let iam = ket_noi_db().await;
    let leads = ket_noi_db_leads("chung").await;
    let mut valkey = ket_noi_valkey().await;
    let (cay, nguon, lead_id) = chuan_bi_phan_bo(&iam, &leads).await;
    let quan_ly = tao_nguoi_dung(&iam, true).await;
    gan_quan_ly(&iam, cay.nhom[0], Some(&quan_ly)).await;

    let lan_dau = phan_bo_lead(&iam, &leads, &mut valkey, &lead_id, Some(nguon))
        .await
        .expect("phân bổ lần đầu thành công");
    assert!(matches!(lan_dau, KetQuaPhanBo::DaGiao { .. }));

    // Gửi lại cùng sự kiện (Kafka có thể giao lặp): không được ghi đè, không ghi thêm nhật ký.
    let lan_hai = phan_bo_lead(&iam, &leads, &mut valkey, &lead_id, Some(nguon))
        .await
        .expect("phân bổ lần hai không lỗi");
    assert_eq!(
        lan_hai,
        KetQuaPhanBo::DaPhanBo {
            quan_ly_user_id: quan_ly.clone()
        }
    );
    let (owner, node, version) = doc_lead_db(&leads, &lead_id).await;
    assert_eq!(owner, quan_ly, "chủ sở hữu không đổi");
    assert_eq!(node, cay.nhom[0]);
    assert_eq!(version, 2, "không tăng version thêm");
    assert_eq!(dem_nhat_ky(&leads, &lead_id, "PHAN_BO_TU_DONG").await, 1);
    assert_eq!(
        dem_outbox(&leads, &lead_id, "crm.leads.distributed").await,
        1
    );
}

/// Đếm số mục trong hộp thư chờ chia của một lead.
async fn dem_hop_thu(leads: &PgPool, lead_id: &str) -> i64 {
    sqlx::query_scalar("SELECT count(*) FROM lead_holds WHERE lead_id = $1::uuid")
        .bind(lead_id)
        .fetch_one(leads)
        .await
        .expect("đếm hộp thư")
}

/// Đọc `(status, original_status)` của một lead.
async fn doc_trang_thai_lead(leads: &PgPool, lead_id: &str) -> (String, String) {
    let (status, original): (String, String) = sqlx::query_as(
        r#"
        SELECT l.status, COALESCE(h.original_status, '')
        FROM leads l
        LEFT JOIN lead_holds h ON h.lead_id = l.id
        WHERE l.id = $1::uuid
        "#,
    )
    .bind(lead_id)
    .fetch_one(leads)
    .await
    .expect("đọc trạng thái lead");
    (status, original)
}

#[tokio::test]
async fn che_do_thu_cong_dua_lead_vao_hop_thu() {
    let iam = ket_noi_db().await;
    let leads = ket_noi_db_leads("hop-thu").await;
    let mut valkey = ket_noi_valkey().await;

    let cay = dung_cay(&iam).await;
    let nguon = nguon_rieng();
    // Chính sách MANUAL tại GĐ Khối: data dừng lại hộp thư của cấp đó.
    tao_chinh_sach(
        &iam,
        &cay,
        cay.gd_node,
        "t1.d2",
        Some(nguon),
        "MANUAL",
        5,
        &[],
    )
    .await;
    let nguoi_so_huu = tao_nguoi_dung(&iam, true).await;
    let lead_id = tao_lead(&leads, cay.tree_id, &nguoi_so_huu, cay.gd_node, "t1.d2").await;

    let ket_qua = phan_bo_lead(&iam, &leads, &mut valkey, &lead_id, Some(nguon))
        .await
        .expect("phân bổ không lỗi kỹ thuật");

    assert_eq!(
        ket_qua,
        KetQuaPhanBo::ChoThuCong {
            holder_node_id: cay.gd_node,
            so_buoc: 0,
        }
    );

    // Data nằm trong hộp thư của GĐ Khối.
    assert_eq!(dem_hop_thu(&leads, &lead_id).await, 1);
    let (holder, path): (i64, String) = sqlx::query_as(
        "SELECT holder_org_node_id, holder_org_path::text FROM lead_holds WHERE lead_id = $1::uuid",
    )
    .bind(&lead_id)
    .fetch_one(&leads)
    .await
    .expect("đọc hộp thư");
    assert_eq!(holder, cay.gd_node);
    assert_eq!(path, "t1.d2");

    // Lead đổi sang trạng thái chờ chia thủ công, trạng thái cũ được lưu lại.
    let (status, original) = doc_trang_thai_lead(&leads, &lead_id).await;
    assert_eq!(status, "PENDING_MANUAL_DISTRIBUTION");
    assert_eq!(original, "DANG_CHAM_SOC");

    // Không có sự kiện "đã chia": data chưa tới ai.
    assert_eq!(
        dem_outbox(&leads, &lead_id, "crm.leads.distributed").await,
        0
    );
    assert_eq!(
        dem_outbox(&leads, &lead_id, "crm.leads.hold_enqueued").await,
        1
    );
    assert_eq!(
        dem_nhat_ky(&leads, &lead_id, "CHO_PHAN_BO_THU_CONG").await,
        1
    );
}

#[tokio::test]
async fn che_do_thu_cong_khong_dua_lead_vao_hop_thu_hai_lan() {
    let iam = ket_noi_db().await;
    let leads = ket_noi_db_leads("hop-thu-hai-lan").await;
    let mut valkey = ket_noi_valkey().await;

    let cay = dung_cay(&iam).await;
    let nguon = nguon_rieng();
    tao_chinh_sach(
        &iam,
        &cay,
        cay.gd_node,
        "t1.d2",
        Some(nguon),
        "MANUAL",
        5,
        &[],
    )
    .await;
    let nguoi_so_huu = tao_nguoi_dung(&iam, true).await;
    let lead_id = tao_lead(&leads, cay.tree_id, &nguoi_so_huu, cay.gd_node, "t1.d2").await;

    phan_bo_lead(&iam, &leads, &mut valkey, &lead_id, Some(nguon))
        .await
        .expect("phân bổ lần đầu");
    phan_bo_lead(&iam, &leads, &mut valkey, &lead_id, Some(nguon))
        .await
        .expect("phân bổ lần hai không lỗi");

    // Một data chỉ nằm trong một hộp thư.
    assert_eq!(dem_hop_thu(&leads, &lead_id).await, 1);
    assert_eq!(
        dem_nhat_ky(&leads, &lead_id, "CHO_PHAN_BO_THU_CONG").await,
        1
    );
}

// --- Kiểm thử dòng chảy nhiều tầng -------------------------------------
//
// Cây kiểm thử: CEO (t1, L1) -> GĐ Khối (t1.d2, L2) -> Ban (t1.d2.b3, L3)
// -> Phòng (t1.d2.b3.p4, L4) -> ba Trưởng nhóm (L5).
//
// `yeucau.md` §3.2.A: lead mới gắn vào một cây, rồi đi xuống từng cấp. Ở cấp
// nào bật tự động chia thì lead tự động xuống cấp đó; ở cấp nào không bật thì
// lead dừng lại và chờ quản lý chia tay.

/// Tạo chính sách cho một nút bất kỳ trong cây.
async fn tao_chinh_sach_tai(
    pool: &PgPool,
    cay: &Cay,
    scope_node: i64,
    scope_path: &str,
    source_id: Option<i64>,
    mode: &str,
    target_level: i16,
) -> i64 {
    tao_chinh_sach(
        pool,
        cay,
        scope_node,
        scope_path,
        source_id,
        mode,
        target_level,
        &[],
    )
    .await
}

/// Chính sách AUTO ở L2 đẩy xuống L5; chính sách MANUAL ở L4 giữ data lại.
///
/// Đây là kịch bản cốt lõi của `yeucau.md`: cấp bật tự động thì data đi
/// tiếp, cấp không bật thì data dừng và chờ chia tay.
#[tokio::test]
async fn dong_chay_dung_lai_o_cap_bat_tay_khong_bat_tay() {
    let iam = ket_noi_db().await;
    let mut valkey = ket_noi_valkey().await;
    let cay = dung_cay(&iam).await;
    let nguon = nguon_rieng();

    // L2 bật tự động: đẩy data xuống L5.
    tao_chinh_sach_tai(
        &iam,
        &cay,
        cay.gd_node,
        "t1.d2",
        Some(nguon),
        "AUTO_ROUND_ROBIN",
        5,
    )
    .await;
    // L4 không bật tự động: data dừng lại ở hộp thư L4.
    let phong_node: i64 = sqlx::query_scalar(
        "SELECT id FROM org_nodes WHERE tree_id = $1 AND org_path::text = 't1.d2.b3.p4'",
    )
    .bind(cay.tree_id)
    .fetch_one(&iam)
    .await
    .expect("tìm nút phòng");
    tao_chinh_sach_tai(
        &iam,
        &cay,
        phong_node,
        "t1.d2.b3.p4",
        Some(nguon),
        "MANUAL",
        5,
    )
    .await;

    // Người tạo lead đứng ở L4, nhưng dòng chảy bắt đầu ở nút có chính sách
    // cao nhất (L2) vì L1 không có chính sách.
    let actor = Actor {
        tree_id: cay.tree_id,
        node_id: phong_node,
        path: "t1.d2.b3.p4",
        level: lv(4),
    };
    let dong_chay = route(&iam, &mut valkey, actor, nguon)
        .await
        .expect("dòng chảy thành công");

    // Dừng lại ở L4 vì L4 không bật tự động.
    let KetThucDongChay::DungLai { node_id, cap } = dong_chay.ket_thuc else {
        panic!("kỳ vọng dừng lại, nhận {:?}", dong_chay.ket_thuc);
    };
    assert_eq!(node_id, phong_node);
    assert_eq!(cap, lv(4));
}

/// L2 và L3 đều bật tự động: data đi qua nhiều cấp trong một lần phân bổ.
///
/// Bước đi của dòng chảy được ghi lại đủ để truy vết, mỗi bước là một
/// lần đẩy xuống cấp dưới.
#[tokio::test]
async fn dong_chay_đi_qua_nhieu_cap() {
    let iam = ket_noi_db().await;
    let mut valkey = ket_noi_valkey().await;
    let cay = dung_cay(&iam).await;
    let nguon = nguon_rieng();

    // L2 đẩy xuống L3.
    tao_chinh_sach_tai(
        &iam,
        &cay,
        cay.gd_node,
        "t1.d2",
        Some(nguon),
        "AUTO_ROUND_ROBIN",
        3,
    )
    .await;
    // L3 bật tự động: data tiếp tục đi xuống L4 rồi L5.
    tao_chinh_sach_tai(
        &iam,
        &cay,
        cay.ban_node,
        "t1.d2.b3",
        Some(nguon),
        "AUTO_ROUND_ROBIN",
        5,
    )
    .await;

    let actor = actor_gd(&cay);
    let dong_chay = route(&iam, &mut valkey, actor, nguon)
        .await
        .expect("dòng chảy thành công");

    // Dòng chảy đi **từng cấp một**: L2 -> L3 -> L4 -> L5. Ba bước đẩy xuống.
    //
    // Việc không nhảy cóc từ L3 thẳng xuống L5 là cố ý: mỗi cấp trên đường đi
    // đều phải có cơ hội quyết định, kể cả khi chính sách của cấp đó được
    // kế thừa từ tổ tiên.
    let buoc_day = dong_chay
        .buoc
        .iter()
        .filter(|b| matches!(b, Buoc::DayXuong { .. }))
        .count();
    assert_eq!(
        buoc_day, 3,
        "phải có ba bước đẩy xuống: L2→L3, L3→L4, L4→L5"
    );

    // Bước đầu đi từ L2 (nút có chính sách cao nhất), không phải từ nút của
    // người tạo lead.
    let Buoc::DayXuong { tu_nut, .. } = &dong_chay.buoc[0] else {
        panic!("bước đầu phải là đẩy xuống");
    };
    assert_eq!(*tu_nut, cay.gd_node);

    // Các bước sau đi xuống đúng một cấp mỗi lần.
    for (i, buoc) in dong_chay
        .buoc
        .iter()
        .filter(|b| matches!(b, Buoc::DayXuong { .. }))
        .enumerate()
    {
        let Buoc::DayXuong { cap_nhan, .. } = buoc else {
            panic!("bước phải là đẩy xuống");
        };
        assert_eq!(*cap_nhan, lv(3 + i as u8), "bước {i} phải nhận cấp kế tiếp");
    }

    // Kết thúc ở một nhóm L5.
    let KetThucDongChay::Het { node_id, cap } = dong_chay.ket_thuc else {
        panic!(
            "kỳ vọng kết thúc bằng giao cho quản lý, nhận {:?}",
            dong_chay.ket_thuc
        );
    };
    assert!(cay.nhom.contains(&node_id), "phải kết thúc ở một nhóm L5");
    assert_eq!(cap, lv(5));
}

/// Chính sách MANUAL ở L2 giữ data lại ngay tại L2, không đẩy xuống L3.
#[tokio::test]
async fn dong_chay_dung_lai_ngay_tai_cap_bat_tay() {
    let iam = ket_noi_db().await;
    let mut valkey = ket_noi_valkey().await;
    let cay = dung_cay(&iam).await;
    let nguon = nguon_rieng();

    tao_chinh_sach_tai(&iam, &cay, cay.gd_node, "t1.d2", Some(nguon), "MANUAL", 3).await;

    let dong_chay = route(&iam, &mut valkey, actor_gd(&cay), nguon)
        .await
        .expect("dòng chảy thành công");

    let KetThucDongChay::DungLai { node_id, cap } = dong_chay.ket_thuc else {
        panic!("kỳ vọng dừng lại, nhận {:?}", dong_chay.ket_thuc);
    };
    assert_eq!(node_id, cay.gd_node);
    assert_eq!(cap, lv(2));
    // Không có bước đẩy xuống nào.
    assert!(
        dong_chay
            .buoc
            .iter()
            .all(|b| !matches!(b, Buoc::DayXuong { .. })),
        "cấp bật tay không được đẩy data xuống dưới"
    );
}

/// Chính sách ở L1 (gốc cây) được áp dụng cho lead mà nhân viên sâu trong cây
/// tạo ra: dòng chảy bắt đầu từ gốc, không phải từ nút của người tạo.
#[tokio::test]
async fn chinh_sach_o_goc_cay_dung_duoc_khi_nhan_vien_sau_trong_cay_tao_lead() {
    let iam = ket_noi_db().await;
    let mut valkey = ket_noi_valkey().await;
    let cay = dung_cay(&iam).await;
    let nguon = nguon_rieng();

    let ceo_node: i64 =
        sqlx::query_scalar("SELECT id FROM org_nodes WHERE tree_id = $1 AND org_path::text = 't1'")
            .bind(cay.tree_id)
            .fetch_one(&iam)
            .await
            .expect("tìm nút gốc");
    tao_chinh_sach_tai(
        &iam,
        &cay,
        ceo_node,
        "t1",
        Some(nguon),
        "AUTO_ROUND_ROBIN",
        5,
    )
    .await;

    // Nhân viên L4 tạo lead, nhưng dòng chảy bắt đầu từ L1.
    let phong_node: i64 = sqlx::query_scalar(
        "SELECT id FROM org_nodes WHERE tree_id = $1 AND org_path::text = 't1.d2.b3.p4'",
    )
    .bind(cay.tree_id)
    .fetch_one(&iam)
    .await
    .expect("tìm nút phòng");
    let actor = Actor {
        tree_id: cay.tree_id,
        node_id: phong_node,
        path: "t1.d2.b3.p4",
        level: lv(4),
    };
    let dong_chay = route(&iam, &mut valkey, actor, nguon)
        .await
        .expect("dòng chảy thành công");

    let Buoc::DayXuong { tu_nut, .. } = &dong_chay.buoc[0] else {
        panic!("bước đầu phải là đẩy xuống");
    };
    assert_eq!(
        *tu_nut, ceo_node,
        "dòng chảy phải bắt đầu từ nút gốc có chính sách"
    );
}

/// Tạo chính sách cho phép chia tới tận nhân sự cấp 6.
///
/// `allow_subordinate_auto_mode = TRUE` là cờ cho phép cấp trên đẩy data tới
/// tận nhân viên, và `target_level = 6` nói rõ cấp đích là nhân viên.
async fn tao_chinh_sach_den_nhan_su(
    pool: &PgPool,
    cay: &Cay,
    scope_node: i64,
    scope_path: &str,
    nguon: i64,
) -> i64 {
    sqlx::query_scalar(
        "INSERT INTO distribution_policies
         (tree_id, scope_org_node_id, scope_org_path, source_id, defined_by_user_id,
          defined_by_level, routing_mode, target_level, locked_levels, allow_subordinate_auto_mode)
         VALUES ($1, $2, $3::text::ltree, $4, gen_random_uuid(), 1, 'AUTO_ROUND_ROBIN', 6, '{}', TRUE)
         RETURNING id",
    )
    .bind(cay.tree_id)
    .bind(scope_node)
    .bind(scope_path)
    .bind(nguon)
    .fetch_one(pool)
    .await
    .expect("tạo chính sách tới nhân sự")
}

/// Đường dẫn ltree của một nút nhóm trong cây kiểm thử.
///
/// Cây kiểm thử có ba nhóm L5: `g5a`, `g5b`, `g5c`.
fn duong_dan_nhom(vi_tri: usize) -> &'static str {
    match vi_tri {
        0 => "t1.d2.b3.p4.g5a",
        1 => "t1.d2.b3.p4.g5b",
        _ => "t1.d2.b3.p4.g5c",
    }
}

/// Chứng minh dòng chảy đi tới một NHÂN SỰ cụ thể khi cấp trên cho phép.
///
/// Đây là điểm mấu chốt của yêu cầu: data phải kết thúc trong tay nhân viên
/// cấp 6, không phải trong tay quản lý nhóm.
#[tokio::test]
async fn dong_chay_ket_thuc_o_nhan_su_khi_cap_tren_cho_phep() {
    let iam = ket_noi_db().await;
    let mut valkey = ket_noi_valkey().await;
    let cay = dung_cay(&iam).await;
    let nguon = nguon_rieng();

    // GĐ Khối cho phép chia tới tận nhân viên cấp 6.
    tao_chinh_sach_den_nhan_su(&iam, &cay, cay.gd_node, "t1.d2", nguon).await;

    // Nhân sự phải có ở MỌI nhóm, vì vòng quay ở cấp nhóm có thể rơi vào bất
    // kỳ nhóm nào. Nếu chỉ một nhóm có nhân sự thì các lượt rơi vào nhóm
    // trống sẽ dừng ở cấp quản lý.
    let mut tat_ca = Vec::new();
    for vi_tri in 0..cay.nhom.len() {
        tat_ca.push(
            tao_nhan_su(
                &iam,
                cay.tree_id,
                cay.nhom[vi_tri],
                duong_dan_nhom(vi_tri),
                true,
            )
            .await,
        );
    }

    let dong_chay = route(&iam, &mut valkey, actor_gd(&cay), nguon)
        .await
        .expect("dòng chảy thành công");

    let KetThucDongChay::GiaoNhanSu {
        node_id, user_id, ..
    } = &dong_chay.ket_thuc
    else {
        panic!(
            "kỳ vọng giao cho nhân sự, thực tế: {:?}",
            dong_chay.ket_thuc
        );
    };
    assert!(
        cay.nhom.contains(node_id),
        "nút nhận phải là một nhóm của cây"
    );
    assert!(
        tat_ca.iter().any(|id| id == user_id),
        "phải chọn một nhân sự trong nhóm, thực tế: {user_id}"
    );
}

/// Chia đều data giữa các nhân sự cấp 6 trong cùng một nhóm.
///
/// Vòng quay phải là SWRR thật (lưu trên Valkey), nên mỗi nhân sự nhận
/// đúng một phần bằng nhau sau đủ nhiều lượt.
#[tokio::test]
async fn chia_deu_data_giua_cac_nhan_su_trong_nhom() {
    let iam = ket_noi_db().await;
    let mut valkey = ket_noi_valkey().await;
    let cay = dung_cay(&iam).await;
    let nguon = nguon_rieng();

    tao_chinh_sach_den_nhan_su(&iam, &cay, cay.gd_node, "t1.d2", nguon).await;

    // Hai nhân sự trong MỌI nhóm. Mỗi nhóm có vòng quay riêng nên tổng số
    // lead chia đều ra cả ba nhóm trước, rồi mới chia đều trong từng nhóm.
    let mut nhan_su = Vec::new();
    for vi_tri in 0..cay.nhom.len() {
        for _ in 0..2 {
            nhan_su.push(
                tao_nhan_su(
                    &iam,
                    cay.tree_id,
                    cay.nhom[vi_tri],
                    duong_dan_nhom(vi_tri),
                    true,
                )
                .await,
            );
        }
    }
    assert_eq!(nhan_su.len(), 6, "sáu nhân sự trong ba nhóm");

    let mut dem = std::collections::HashMap::new();
    for _ in 0..18 {
        let dong_chay = route(&iam, &mut valkey, actor_gd(&cay), nguon)
            .await
            .expect("dòng chảy thành công");
        let KetThucDongChay::GiaoNhanSu { user_id, .. } = &dong_chay.ket_thuc else {
            panic!("kỳ vọng giao cho nhân sự");
        };
        *dem.entry(user_id.clone()).or_insert(0u32) += 1;
    }
    for id in &nhan_su {
        assert_eq!(
            dem.get(id),
            Some(&3),
            "mỗi nhân sự phải nhận đúng 3 lead, thực tế: {dem:?}"
        );
    }
}

/// Nhân sự đã nghỉ việc không được nhận data.
#[tokio::test]
async fn nhan_su_nghi_viec_khong_duoc_nhan_data() {
    let iam = ket_noi_db().await;
    let mut valkey = ket_noi_valkey().await;
    let cay = dung_cay(&iam).await;
    let nguon = nguon_rieng();

    tao_chinh_sach_den_nhan_su(&iam, &cay, cay.gd_node, "t1.d2", nguon).await;

    // Mỗi nhóm có một nhân sự nghỉ việc và một nhân sự đang làm việc.
    let mut dang_lam = Vec::new();
    for vi_tri in 0..cay.nhom.len() {
        tao_nhan_su(
            &iam,
            cay.tree_id,
            cay.nhom[vi_tri],
            duong_dan_nhom(vi_tri),
            false,
        )
        .await;
        dang_lam.push(
            tao_nhan_su(
                &iam,
                cay.tree_id,
                cay.nhom[vi_tri],
                duong_dan_nhom(vi_tri),
                true,
            )
            .await,
        );
    }

    for _ in 0..12 {
        let dong_chay = route(&iam, &mut valkey, actor_gd(&cay), nguon)
            .await
            .expect("dòng chảy thành công");
        let KetThucDongChay::GiaoNhanSu { user_id, .. } = &dong_chay.ket_thuc else {
            panic!("kỳ vọng giao cho nhân sự");
        };
        assert!(
            dang_lam.contains(user_id),
            "chỉ nhân sự đang làm việc được nhận data, thực tế: {user_id}"
        );
    }
}

/// Khi cấp trên KHÔNG cho phép, data dừng ở cấp quản lý như trước.
#[tokio::test]
async fn khong_cho_phep_thi_data_dung_o_cap_quan_ly() {
    let iam = ket_noi_db().await;
    let mut valkey = ket_noi_valkey().await;
    let cay = dung_cay(&iam).await;
    let nguon = nguon_rieng();

    // Chính sách thường: `allow_subordinate_auto_mode = FALSE` (mặc định).
    tao_chinh_sach(
        &iam,
        &cay,
        cay.gd_node,
        "t1.d2",
        Some(nguon),
        "AUTO_ROUND_ROBIN",
        5,
        &[],
    )
    .await;

    for vi_tri in 0..cay.nhom.len() {
        tao_nhan_su(
            &iam,
            cay.tree_id,
            cay.nhom[vi_tri],
            duong_dan_nhom(vi_tri),
            true,
        )
        .await;
    }

    let dong_chay = route(&iam, &mut valkey, actor_gd(&cay), nguon)
        .await
        .expect("dòng chảy thành công");

    assert!(
        matches!(dong_chay.ket_thuc, KetThucDongChay::Het { .. }),
        "không cho phép thì phải dừng ở cấp quản lý, thực tế: {:?}",
        dong_chay.ket_thuc
    );
}

/// Phân bổ thật: lead phải nằm trong tay nhân sự, và sự kiện outbox phải trỏ
/// đúng người nhận để thông báo "bạn vừa nhận được 1 data mới" tới đúng sale.
#[tokio::test]
async fn phan_bo_giao_thang_cho_nhan_su_cap_6() {
    let iam = ket_noi_db().await;
    let leads = ket_noi_db_leads("nhan-su").await;
    let mut valkey = ket_noi_valkey().await;
    let cay = dung_cay(&iam).await;
    let nguon = nguon_rieng();

    tao_chinh_sach_den_nhan_su(&iam, &cay, cay.gd_node, "t1.d2", nguon).await;

    // Một nhân sự trong mỗi nhóm, để nhánh nào được chọn thì cũng có người nhận.
    let mut tat_ca = Vec::new();
    for vi_tri in 0..cay.nhom.len() {
        tat_ca.push(
            tao_nhan_su(
                &iam,
                cay.tree_id,
                cay.nhom[vi_tri],
                duong_dan_nhom(vi_tri),
                true,
            )
            .await,
        );
    }

    let nguoi_so_huu = tao_nguoi_dung(&iam, true).await;
    let lead_id = tao_lead(&leads, cay.tree_id, &nguoi_so_huu, cay.gd_node, "t1.d2").await;

    let ket_qua = phan_bo_lead(&iam, &leads, &mut valkey, &lead_id, Some(nguon))
        .await
        .expect("phân bổ thành công");

    let KetQuaPhanBo::DaGiaoChoNhanSu {
        node_id,
        nhan_su_user_id,
        phien_ban_moi,
        so_buoc,
    } = &ket_qua
    else {
        panic!("kỳ vọng giao cho nhân sự, thực tế: {ket_qua:?}");
    };
    assert!(
        cay.nhom.contains(node_id),
        "nút nhận phải là một nhóm của cây"
    );
    assert!(
        tat_ca.iter().any(|id| id == nhan_su_user_id),
        "chủ sở hữu phải là một nhân sự cấp 6"
    );
    assert_eq!(*phien_ban_moi, 2, "version tăng đúng một lần");
    assert_eq!(*so_buoc, 3, "dòng chảy đi qua L2, L3, L4 rồi tới nhóm L5");

    // Chủ sở hữu trong DB phải là chính nhân sự, không phải quản lý nhóm.
    let (owner, node, version) = doc_lead_db(&leads, &lead_id).await;
    assert_eq!(&owner, nhan_su_user_id, "chủ sở hữu phải là nhân sự cấp 6");
    assert_eq!(node, *node_id, "nút nhận vẫn là nút nhóm");
    assert_eq!(version, 2);

    // Sự kiện outbox phải trỏ đúng nhân sự nhận, để thông báo tới đúng sale.
    //
    // Cột `payload` của `outbox_events` chứa cả phong bì, nên phần nghiệp vụ
    // nằm ở khoá con `payload`.
    let nguoi_nhan: Option<(String, String)> = sqlx::query_as(
        "SELECT payload->'payload'->>'recipient_user_id', payload->'payload'->>'owner_user_id'
         FROM outbox_events WHERE partition_key = $1 AND event_type = 'crm.leads.distributed'",
    )
    .bind(&lead_id)
    .fetch_optional(&leads)
    .await
    .expect("đọc sự kiện outbox");
    let (recipient, owner_event) = nguoi_nhan.expect("phải có sự kiện phân bổ");
    assert_eq!(
        recipient, *nhan_su_user_id,
        "thông báo phải tới đúng nhân sự"
    );
    assert_eq!(owner_event, *nhan_su_user_id);
}
