//! Kiểm thử tích hợp của động cơ phân bổ với PostgreSQL và Valkey thật.
//!
//! Chạy cần hai biến môi trường (không có giá trị mặc định chứa mật khẩu):
//! - `ROUTING_TEST_DATABASE_URL`: DB kiểm thử riêng (ví dụ `apexcrm_routing_test`).
//! - `ROUTING_TEST_VALKEY_URL`: Valkey thật (ví dụ `redis://127.0.0.1:56379`).
//!
//! Schema `org_nodes` lấy từ migration IAM thật, không tự viết lại.

use std::sync::atomic::{AtomicU64, Ordering};
use std::time::{SystemTime, UNIX_EPOCH};

use apex_domain_rs::{DomainError, Level};
use apex_routing_rs::{Actor, Decision, Error, route};
use redis::aio::MultiplexedConnection;
use sqlx::PgPool;

const IAM_SCHEMA: &str = include_str!("../../../services/iam/migrations/0001_init_schema.sql");
const ROUTING_SCHEMA: &str = include_str!("../migrations/0001_distribution_policies.sql");
const ROUTING_BLOCKS: &str = include_str!("../migrations/0002_distribution_node_blocks.sql");

static DEM_CAY: AtomicU64 = AtomicU64::new(0);

fn lv(v: u8) -> Level {
    Level::new(v).expect("cấp kiểm thử hợp lệ")
}

/// Kết nối DB kiểm thử, áp dụng schema IAM và schema phân bổ nếu chưa có.
async fn ket_noi_db() -> PgPool {
    let url =
        std::env::var("ROUTING_TEST_DATABASE_URL").expect("thiếu biến ROUTING_TEST_DATABASE_URL");
    let pool = PgPool::connect(&url)
        .await
        .expect("kết nối PostgreSQL thật");
    ap_dung_schema_mot_lan(&pool).await;
    pool
}

/// Áp schema một lần duy nhất, giữ advisory lock để các test song song không đua nhau `CREATE`.
/// Bỏ qua nếu bảng `org_trees` đã có (lần chạy trước đã áp schema).
async fn ap_dung_schema_mot_lan(pool: &PgPool) {
    let mut tx = pool.begin().await.expect("mở transaction schema");
    sqlx::query("SELECT pg_advisory_xact_lock(884422117)")
        .execute(&mut *tx)
        .await
        .expect("khóa schema kiểm thử");
    // Mỗi migration có một bảng đánh dấu; chỉ áp khi bảng đó chưa tồn tại.
    for (ten, bang_danh_dau, sql) in [
        ("IAM", "org_trees", IAM_SCHEMA),
        ("phân bổ", "distribution_policies", ROUTING_SCHEMA),
        ("khóa nút", "distribution_node_blocks", ROUTING_BLOCKS),
    ] {
        let da_co: Option<String> = sqlx::query_scalar("SELECT to_regclass($1)::text")
            .bind(bang_danh_dau)
            .fetch_one(&mut *tx)
            .await
            .expect("kiểm tra schema");
        if da_co.is_none() {
            sqlx::raw_sql(sql)
                .execute(&mut *tx)
                .await
                .unwrap_or_else(|e| panic!("áp dụng schema {ten}: {e}"));
        }
    }
    tx.commit().await.expect("hoàn tất schema kiểm thử");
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
        let quyet = route(&pool, &mut valkey, actor_gd(&cay), nguon)
            .await
            .expect("phân bổ thành công");
        match quyet {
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
        let Decision::Assign { node_id } = route(&pool, &mut valkey, actor_gd(&cay), nguon)
            .await
            .expect("phân bổ thành công")
        else {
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
        let Decision::Assign { node_id } = route(&pool, &mut valkey, actor_gd(&cay), nguon)
            .await
            .expect("phân bổ thành công")
        else {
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

    let quyet = route(&pool, &mut valkey, actor_gd(&cay), nguon)
        .await
        .expect("phân bổ thành công");
    assert_eq!(
        quyet,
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
        let Decision::Assign { node_id } = t
            .await
            .expect("tác vụ không panic")
            .expect("phân bổ thành công")
        else {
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
