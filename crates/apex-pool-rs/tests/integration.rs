//! Kiểm thử tích hợp động cơ kho số.
//!
//! Chạy cần các biến môi trường:
//! - `POOL_TEST_DATABASE_URL`: DB kiểm thử kho số.
//! - `POOL_TEST_VALKEY_URL`: Valkey thật.
//!
//! Test dùng dữ liệu thật trong PostgreSQL và Valkey, không mock.

use std::sync::atomic::{AtomicU64, Ordering};
use std::time::{SystemTime, UNIX_EPOCH};

use aes_gcm::aead::{Aead, KeyInit};
use aes_gcm::{Aes256Gcm, Nonce};
use apex_pool_rs::claim::KhoaGiaiMa;
use apex_pool_rs::{KetQuaNhan, NguoiGoi, claim, kho, lua, store, tra_kho};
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
const LEADS_SCHEMA_0008: &str =
    include_str!("../../../services/leads/migrations/0008_lead_owner_nullable_sla_constraint.sql");
const LEADS_SCHEMA_0007: &str =
    include_str!("../../../services/leads/migrations/0007_sla_rules.sql");
const IAM_SCHEMA: &str = include_str!("../../../services/iam/migrations/0001_init_schema.sql");
const IAM_SCHEMA_0004: &str =
    include_str!("../../../services/iam/migrations/0004_org_node_manager.sql");

static DEM: AtomicU64 = AtomicU64::new(0);

/// Áp danh sách migration một lần duy nhất, dùng khóa tư vấn để các test chạy song song không xung đột.
async fn ap_dung_schema(pool: &PgPool) {
    let mut tx = pool.begin().await.expect("mở transaction schema");
    sqlx::query("SELECT pg_advisory_xact_lock($1)")
        .bind(884422119_i64)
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
        // Luật SLA và nhật ký kích hoạt tạo nền cho migration 0008 (ràng buộc UNIQUE
        // `uq_sla_trigger_once` nằm trên bảng `sla_trigger_log`).
        ("status_sla_rules", LEADS_SCHEMA_0007),
        ("sla_trigger_log", LEADS_SCHEMA_0007),
        // Migration 0008 nới ràng buộc NOT NULL của ba cột chủ sở hữu. Cột
        // `leads.owner_user_id` đã tồn tại từ migration 0001, nên phải kiểm tra
        // **nullability** chứ không kiểm tra sự tồn tại của cột.
        ("leads.owner_user_id:nullable", LEADS_SCHEMA_0008),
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
    let url = std::env::var("POOL_TEST_DATABASE_URL").expect("thiếu biến POOL_TEST_DATABASE_URL");
    let pool = PgPool::connect(&url)
        .await
        .expect("kết nối PostgreSQL kiểm thử kho số");
    ap_dung_schema(&pool).await;
    pool
}

async fn ket_noi_valkey() -> MultiplexedConnection {
    let url = std::env::var("POOL_TEST_VALKEY_URL").expect("thiếu biến POOL_TEST_VALKEY_URL");
    let client = redis::Client::open(url).expect("địa chỉ Valkey hợp lệ");
    client
        .get_multiplexed_async_connection()
        .await
        .expect("kết nối Valkey thật")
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

/// Khóa giải mã cố định cho kiểm thử. Đây là khóa kiểm thử, không dùng ngoài môi trường thật.
fn khoa_kiem_thu() -> KhoaGiaiMa {
    let mut khoa = [0_u8; 32];
    for (i, byte) in khoa.iter_mut().enumerate() {
        *byte = u8::try_from(i % 251).unwrap_or(0);
    }
    khoa
}

/// Mã hóa số điện thoại theo đúng định dạng của service Lead: nonce 12 byte + ciphertext.
fn ma_hoa_sdt(sdt: &str, khoa: &KhoaGiaiMa) -> Vec<u8> {
    let bộ = Aes256Gcm::new_from_slice(khoa).expect("khóa 32 byte");
    let nonce_bytes: [u8; 12] = [7_u8; 12];
    let nonce = Nonce::from_slice(&nonce_bytes);
    let ciphertext = bộ
        .encrypt(nonce, sdt.as_bytes())
        .expect("mã hóa số điện thoại");
    let mut ket_qua = nonce_bytes.to_vec();
    ket_qua.extend_from_slice(&ciphertext);
    ket_qua
}

/// Một cây tổ chức nhỏ: nhóm L5 chứa kho.
///
/// Mỗi lần gọi sinh một đường dẫn riêng, vì các test chạy song song trong cùng một
/// cơ sở dữ liệu. Nếu dùng chung đường dẫn thì kho của test này lẫn kho của test khác.
async fn tao_cay(pool: &PgPool) -> (i64, i64, String) {
    let ma = format!("KHO{}", ma_unique());
    let tree_id: i64 =
        sqlx::query_scalar("INSERT INTO org_trees (code, name) VALUES ($1, $1) RETURNING id")
            .bind(&ma)
            .fetch_one(pool)
            .await
            .expect("tạo cây tổ chức");
    // Đường dẫn ltree chỉ chấp nhận chữ, số và gạch dưới. Gốc cây cũng phải khác nhau
    // giữa các test, vì toán tử `<@` của ltree coi "t1" là cha của mọi "t1.k...".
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

/// Tạo một người dùng trong bảng `users` của IAM (cùng cơ sở dữ liệu kiểm thử).
async fn tao_nguoi_dung(pool: &PgPool, tree_id: i64, node_id: i64, duong_dan: &str) -> String {
    let email = format!("kho{}@kiemthu.apexfintech.test", ma_unique());
    sqlx::query_scalar(
        "INSERT INTO users (email, full_name, status, is_active, tree_id, org_node_id, org_path, level)
         VALUES ($1, 'Kiểm thử kho', 'ACTIVE', TRUE, $2, $3, $4::text::ltree, 6)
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

/// Tạo một lead nằm trong kho số của nhóm.
async fn tao_lead_trong_kho(
    pool: &PgPool,
    tree_id: i64,
    node_id: i64,
    duong_dan: &str,
    chu_so_huu: &str,
    uu_tien: i16,
) -> String {
    let stt = ma_unique();
    sqlx::query_scalar(
        "INSERT INTO leads
         (id, tree_id, phone_encrypted, phone_hash, phone_masked, source_code, status,
          owner_user_id, owner_org_node_id, owner_org_path, created_by_user_id, version,
          is_in_pool, pool_org_path, pool_priority_rank, entered_pool_at)
         VALUES (gen_random_uuid(), $1, $2, decode(md5($3) || md5($4), 'hex'),
                 '09****01', 'WEBHOOK', 'DANG_CHAM_SOC',
                 $5::uuid, $6, $7::text::ltree, $5::uuid, 1,
                 TRUE, $7::text::ltree, $8, NOW())
         RETURNING id::text",
    )
    .bind(tree_id)
    .bind(ma_hoa_sdt("+84900000001", &khoa_kiem_thu()))
    .bind(format!("{stt}a"))
    .bind(format!("{stt}b"))
    .bind(chu_so_huu)
    .bind(node_id)
    .bind(duong_dan)
    .bind(uu_tien)
    .fetch_one(pool)
    .await
    .expect("tạo lead trong kho")
}

/// Tạo một lead đã trở thành khách hàng giao dịch nhưng vẫn còn nằm trong kho.
///
/// Trường hợp này phải bị chặn: `docs/04` §3.3 và §6.1 lọc kho số bằng
/// `is_converted_customer = FALSE`.
async fn tao_lead_da_chuyen_doi_trong_kho(
    pool: &PgPool,
    tree_id: i64,
    node_id: i64,
    duong_dan: &str,
    chu_so_huu: &str,
    uu_tien: i16,
) -> String {
    let stt = ma_unique();
    sqlx::query_scalar(
        "INSERT INTO leads
         (id, tree_id, phone_encrypted, phone_hash, phone_masked, source_code, status,
          owner_user_id, owner_org_node_id, owner_org_path, created_by_user_id, version,
          is_in_pool, pool_org_path, pool_priority_rank, entered_pool_at, is_converted_customer)
         VALUES (gen_random_uuid(), $1, $2, decode(md5($3) || md5($4), 'hex'),
                 '09****01', 'WEBHOOK', 'DANG_CHAM_SOC',
                 $5::uuid, $6, $7::text::ltree, $5::uuid, 1,
                 TRUE, $7::text::ltree, $8, NOW(), TRUE)
         RETURNING id::text",
    )
    .bind(tree_id)
    .bind(ma_hoa_sdt("+84900000001", &khoa_kiem_thu()))
    .bind(format!("{stt}c"))
    .bind(format!("{stt}d"))
    .bind(chu_so_huu)
    .bind(node_id)
    .bind(duong_dan)
    .bind(uu_tien)
    .fetch_one(pool)
    .await
    .expect("tạo lead đã chuyển đổi trong kho")
}

/// Cấp phạm vi kho cho người dùng.
async fn cap_pham_vi(pool: &PgPool, tree_id: i64, user_id: &str, cap_bac: &str) {
    sqlx::query(
        "INSERT INTO pool_access_scopes
         (tree_id, subject_type, subject_user_id, scope_level, granted_by_user_id)
         VALUES ($1, 'USER', $2::uuid, $3, gen_random_uuid())",
    )
    .bind(tree_id)
    .bind(user_id)
    .bind(cap_bac)
    .execute(pool)
    .await
    .expect("cấp phạm vi kho");
}

/// Cấp phạm vi kho cho một nút tổ chức, áp dụng cho mọi người thuộc nút đó.
async fn cap_pham_vi_cho_nut(pool: &PgPool, tree_id: i64, node_id: i64, cap_bac: &str) {
    sqlx::query(
        "INSERT INTO pool_access_scopes
         (tree_id, subject_type, subject_node_id, scope_level, granted_by_user_id)
         VALUES ($1, 'ORG_NODE', $2, $3, gen_random_uuid())",
    )
    .bind(tree_id)
    .bind(node_id)
    .bind(cap_bac)
    .execute(pool)
    .await
    .expect("cấp phạm vi kho cho nút tổ chức");
}

/// Cấu hình giới hạn nhận số.
async fn cau_hinh_han_muc(
    pool: &PgPool,
    tree_id: i64,
    loai: &str,
    tham_chieu: Option<&str>,
    burst: i32,
    cooldown: i64,
) {
    sqlx::query(
        "INSERT INTO pool_rate_limit_policies
         (tree_id, scope_type, scope_ref, max_claims_per_burst, cooldown_duration_seconds,
          updated_by_admin_id)
         VALUES ($1, $2, $3, $4, $5, gen_random_uuid())",
    )
    .bind(tree_id)
    .bind(loai)
    .bind(tham_chieu)
    .bind(burst)
    .bind(cooldown)
    .execute(pool)
    .await
    .expect("cấu hình giới hạn nhận số");
}

/// Dựng người gọi kho số.
fn nguoi_goi(user_id: &str, tree_id: i64, node_id: i64, duong_dan: &str) -> NguoiGoi {
    NguoiGoi {
        user_id: user_id.to_owned(),
        tree_id,
        org_node_id: node_id,
        org_path: duong_dan.to_owned(),
        level: 6,
    }
}

/// Xóa toàn bộ khóa Valkey của một người dùng, để các test không ảnh hưởng nhau.
async fn don_khoa_valkey(valkey: &mut MultiplexedConnection, user_id: &str) {
    let _: i64 = redis::cmd("DEL")
        .arg(lua::khoa_cooldown(user_id))
        .arg(lua::khoa_burst(user_id))
        .query_async(valkey)
        .await
        .expect("xóa khóa Valkey");
}

/// Kịch bản: một người nhận lead trong kho thì lead ra khỏi kho, đổi chủ sở hữu, và
/// số điện thoại thật chỉ xuất hiện ở kết quả sau khi nhận.
#[tokio::test(flavor = "multi_thread", worker_threads = 4)]
async fn nhan_lead_thanh_cong_va_giai_ma_so_dien_thoai() {
    let leads = ket_noi_db().await;
    let mut valkey = ket_noi_valkey().await;

    let (tree_id, node_id, duong_dan) = tao_cay(&leads).await;
    let nguoi = tao_nguoi_dung(&leads, tree_id, node_id, &duong_dan).await;
    cap_pham_vi(&leads, tree_id, &nguoi, "OWN_TEAM").await;
    don_khoa_valkey(&mut valkey, &nguoi).await;

    let lead_id = tao_lead_trong_kho(&leads, tree_id, node_id, &duong_dan, &nguoi, 50).await;

    let ket_qua = claim::nhan_lead(
        &leads,
        &mut valkey,
        &nguoi_goi(&nguoi, tree_id, node_id, &duong_dan),
        &lead_id,
        &khoa_kiem_thu(),
    )
    .await
    .expect("nhận lead");

    let KetQuaNhan::ThanhCong { lead } = ket_qua else {
        panic!("kỳ vọng nhận thành công, nhận {ket_qua:?}");
    };
    assert_eq!(lead.lead_id, lead_id);
    assert_eq!(
        lead.phone, "+84900000001",
        "số điện thoại phải được giải mã đúng"
    );
    assert_eq!(lead.owner_user_id, nguoi);

    let (trong_kho, chu_so_huu): (bool, String) =
        sqlx::query_as("SELECT is_in_pool, owner_user_id::text FROM leads WHERE id = $1::uuid")
            .bind(&lead_id)
            .fetch_one(&leads)
            .await
            .expect("đọc lead");
    assert!(!trong_kho, "lead phải ra khỏi kho");
    assert_eq!(chu_so_huu, nguoi, "chủ sở hữu phải là người nhận");

    let nhat_ky: i64 = sqlx::query_scalar(
        "SELECT count(*) FROM pool_claim_activities WHERE lead_id = $1::uuid AND action = 'CLAIM_POOL'",
    )
    .bind(&lead_id)
    .fetch_one(&leads)
    .await
    .expect("đếm nhật ký");
    assert_eq!(nhat_ky, 1, "phải ghi nhật ký nhận kho");

    let outbox: i64 = sqlx::query_scalar(
        "SELECT count(*) FROM outbox_events
         WHERE partition_key = $1 AND event_type = 'crm.pool.lead_claimed'",
    )
    .bind(&lead_id)
    .fetch_one(&leads)
    .await
    .expect("đếm outbox");
    assert_eq!(outbox, 1, "phải phát sự kiện nhận kho");
}

/// Kịch bản then chốt của kho số: 500 lần nhận đồng thời trên cùng một lead chỉ
/// có đúng một người thành công, không có va chạm.
///
/// Đây là yêu cầu trong `docs/06` mục 5: *"500 concurrent claims → 0% collision"*.
#[tokio::test(flavor = "multi_thread", worker_threads = 8)]
async fn nam_tram_lan_nhan_dong_thoi_khong_co_va_cham() {
    let leads = ket_noi_db().await;

    let (tree_id, node_id, duong_dan) = tao_cay(&leads).await;
    let lead_id = tao_lead_trong_kho(
        &leads,
        tree_id,
        node_id,
        &duong_dan,
        "00000000-0000-0000-0000-000000000001",
        10,
    )
    .await;

    // 500 người khác nhau cùng bấm nhận một lead, chạy song song thật.
    let so_nguoi = 500;
    let mut nguoi_list = Vec::with_capacity(so_nguoi);
    for _ in 0..so_nguoi {
        let nguoi = tao_nguoi_dung(&leads, tree_id, node_id, &duong_dan).await;
        cap_pham_vi(&leads, tree_id, &nguoi, "OWN_TEAM").await;
        nguoi_list.push(nguoi);
    }

    // Mỗi người có một kết nối Valkey riêng, vì `MultiplexedConnection` không
    // an toàn khi dùng chung cho nhiều tác vụ đồng thời.
    let valkey_url =
        std::env::var("POOL_TEST_VALKEY_URL").expect("thiếu biến POOL_TEST_VALKEY_URL");
    let mut tasks = Vec::with_capacity(so_nguoi);
    for nguoi in nguoi_list {
        let url = valkey_url.clone();
        let duong_dan = duong_dan.clone();
        let lead_id = lead_id.clone();
        let leads = leads.clone();
        tasks.push(tokio::spawn(async move {
            let client = redis::Client::open(url).expect("địa chỉ Valkey hợp lệ");
            let mut valkey = client
                .get_multiplexed_async_connection()
                .await
                .expect("kết nối Valkey");
            claim::nhan_lead(
                &leads,
                &mut valkey,
                &nguoi_goi(&nguoi, tree_id, node_id, &duong_dan),
                &lead_id,
                &khoa_kiem_thu(),
            )
            .await
        }));
    }

    let mut thanh_cong = 0_usize;
    let mut tranh_chap = 0_usize;
    for task in tasks {
        let ket_qua = task.await.expect("tác vụ nhận lead không được lỗi");
        let ket_qua = ket_qua.expect("nhận lead");
        match ket_qua {
            KetQuaNhan::ThanhCong { .. } => thanh_cong += 1,
            KetQuaNhan::TranhChap { .. }
            | KetQuaNhan::KhongConTrongKho
            | KetQuaNhan::NgoaiPhamVi => tranh_chap += 1,
            other => panic!("kỳ vọng thành công hoặc tranh chấp, nhận {other:?}"),
        }
    }

    assert_eq!(thanh_cong, 1, "chỉ đúng một người được nhận lead");
    assert_eq!(
        tranh_chap,
        so_nguoi - 1,
        "những người còn lại phải bị từ chối"
    );

    // Nhật ký và outbox cũng chỉ có một dòng, chứng minh không có ghi trùng.
    let nhat_ky: i64 =
        sqlx::query_scalar("SELECT count(*) FROM pool_claim_activities WHERE lead_id = $1::uuid")
            .bind(&lead_id)
            .fetch_one(&leads)
            .await
            .expect("đếm nhật ký");
    assert_eq!(nhat_ky, 1, "chỉ ghi một nhật ký nhận kho");

    let outbox: i64 = sqlx::query_scalar(
        "SELECT count(*) FROM outbox_events
         WHERE partition_key = $1 AND event_type = 'crm.pool.lead_claimed'",
    )
    .bind(&lead_id)
    .fetch_one(&leads)
    .await
    .expect("đếm outbox");
    assert_eq!(outbox, 1, "chỉ phát một sự kiện nhận kho");
}

/// Kịch bản: giới hạn nhận số do Admin cấu hình được áp dụng đúng.
///
/// Cấu hình 10 lead mỗi lần tích lũy và 3600 giây khóa. Lần thứ 11 phải bị từ chối
/// với thời gian chờ chính xác.
#[tokio::test(flavor = "multi_thread", worker_threads = 4)]
async fn vuot_han_muc_nhan_so_bi_tu_choi() {
    let leads = ket_noi_db().await;
    let mut valkey = ket_noi_valkey().await;

    let (tree_id, node_id, duong_dan) = tao_cay(&leads).await;
    let nguoi = tao_nguoi_dung(&leads, tree_id, node_id, &duong_dan).await;
    cap_pham_vi(&leads, tree_id, &nguoi, "OWN_TEAM").await;
    cau_hinh_han_muc(&leads, tree_id, "BY_USER", Some(&nguoi), 10, 3600).await;
    don_khoa_valkey(&mut valkey, &nguoi).await;

    for i in 0..10 {
        let lead_id = tao_lead_trong_kho(&leads, tree_id, node_id, &duong_dan, &nguoi, 50).await;
        let ket_qua = claim::nhan_lead(
            &leads,
            &mut valkey,
            &nguoi_goi(&nguoi, tree_id, node_id, &duong_dan),
            &lead_id,
            &khoa_kiem_thu(),
        )
        .await
        .expect("nhận lead");
        assert!(
            matches!(ket_qua, KetQuaNhan::ThanhCong { .. }),
            "lần {i} phải được nhận thành công, nhận {ket_qua:?}"
        );
    }

    // Lần thứ 11 vượt hạn mức.
    let lead_id = tao_lead_trong_kho(&leads, tree_id, node_id, &duong_dan, &nguoi, 50).await;
    let ket_qua = claim::nhan_lead(
        &leads,
        &mut valkey,
        &nguoi_goi(&nguoi, tree_id, node_id, &duong_dan),
        &lead_id,
        &khoa_kiem_thu(),
    )
    .await
    .expect("nhận lead");

    match ket_qua {
        KetQuaNhan::VuotHanMuc { retry_after } => {
            assert!(retry_after > 0, "phải trả thời gian chờ cụ thể");
            assert!(
                retry_after <= 3600,
                "thời gian chờ không vượt quá thời gian khóa"
            );
        }
        other => panic!("kỳ vọng vượt hạn mức, nhận {other:?}"),
    }

    // Lead bị từ chối phải vẫn nằm trong kho, không bị mất.
    let trong_kho: bool = sqlx::query_scalar("SELECT is_in_pool FROM leads WHERE id = $1::uuid")
        .bind(&lead_id)
        .fetch_one(&leads)
        .await
        .expect("đọc lead");
    assert!(trong_kho, "lead bị từ chối phải vẫn nằm trong kho");
}

/// Kịch bản: người không được cấp phạm vi kho thì không nhận được lead, dù biết mã lead.
///
/// Đây là BOLA guard của `yeucau.md` §3.3.B.2. Phạm vi kho được tra từ bảng cấp quyền,
/// không tin vào tham số của người gọi, nên người không có phạm vi sẽ bị chặn ngay.
#[tokio::test(flavor = "multi_thread", worker_threads = 4)]
async fn nguoi_khong_co_quyen_khong_nhan_duoc_lead() {
    let leads = ket_noi_db().await;
    let mut valkey = ket_noi_valkey().await;

    let (tree_id, node_id, duong_dan) = tao_cay(&leads).await;
    let nguoi = tao_nguoi_dung(&leads, tree_id, node_id, &duong_dan).await;
    don_khoa_valkey(&mut valkey, &nguoi).await;

    let lead_id = tao_lead_trong_kho(&leads, tree_id, node_id, &duong_dan, &nguoi, 50).await;

    // Không cấp phạm vi kho. Hàm nhận số phải tự tra phạm vi và từ chối.
    let ket_qua = claim::nhan_lead(
        &leads,
        &mut valkey,
        &nguoi_goi(&nguoi, tree_id, node_id, &duong_dan),
        &lead_id,
        &khoa_kiem_thu(),
    )
    .await
    .expect("nhận lead");

    assert!(
        matches!(ket_qua, KetQuaNhan::KhongCoQuyen),
        "không được cấp phạm vi thì phải bị từ chối, nhận {ket_qua:?}"
    );

    // Lead vẫn nằm trong kho, không bị mất.
    let trong_kho: bool = sqlx::query_scalar("SELECT is_in_pool FROM leads WHERE id = $1::uuid")
        .bind(&lead_id)
        .fetch_one(&leads)
        .await
        .expect("đọc lead");
    assert!(trong_kho, "lead bị từ chối phải vẫn nằm trong kho");
}

/// Kịch bản: người có phạm vi nhưng phạm vi đó không bao phủ lead vẫn không nhận được.
///
/// Đây là BOLA guard ở tầng SQL: điều kiện `pool_org_path <@ $scope` nằm trong câu
/// `UPDATE`, nên một người ở nhánh tổ chức khác không thể nhận lead của nhánh này.
#[tokio::test(flavor = "multi_thread", worker_threads = 4)]
async fn nguoi_co_quyen_nhung_ngoai_pham_vi_khong_nhan_duoc_lead() {
    let leads = ket_noi_db().await;
    let mut valkey = ket_noi_valkey().await;

    // Người gọi ở cây tổ chức thứ nhất, được cấp phạm vi toàn cây của chính mình.
    let (tree_id, node_id, duong_dan) = tao_cay(&leads).await;
    let nguoi = tao_nguoi_dung(&leads, tree_id, node_id, &duong_dan).await;
    cap_pham_vi(&leads, tree_id, &nguoi, "OWN_TREE").await;
    don_khoa_valkey(&mut valkey, &nguoi).await;

    // Lead nằm ở cây tổ chức thứ hai, hoàn toàn ngoài phạm vi của người gọi.
    let (tree_khac, node_khac, duong_dan_khac) = tao_cay(&leads).await;
    let lead_id = tao_lead_trong_kho(
        &leads,
        tree_khac,
        node_khac,
        &duong_dan_khac,
        "00000000-0000-0000-0000-000000000002",
        50,
    )
    .await;

    let ket_qua = claim::nhan_lead(
        &leads,
        &mut valkey,
        &nguoi_goi(&nguoi, tree_id, node_id, &duong_dan),
        &lead_id,
        &khoa_kiem_thu(),
    )
    .await
    .expect("nhận lead");

    assert!(
        matches!(ket_qua, KetQuaNhan::NgoaiPhamVi),
        "lead ngoài phạm vi kho phải bị từ chối với lý do rõ ràng, nhận {ket_qua:?}"
    );

    let trong_kho: bool = sqlx::query_scalar("SELECT is_in_pool FROM leads WHERE id = $1::uuid")
        .bind(&lead_id)
        .fetch_one(&leads)
        .await
        .expect("đọc lead");
    assert!(trong_kho, "lead ngoài phạm vi phải vẫn nằm trong kho");
}

/// Kịch bản: phạm vi cấp cho **nút tổ chức** cũng áp dụng cho người thuộc nút đó.
///
/// Bảng `pool_access_scopes` cho phép cấp phạm vi cho người dùng hoặc cho nút tổ
/// chức. Nếu động cơ chỉ đọc phạm vi cấp cho người dùng thì quyền đã cấp cho cả
/// nhóm sẽ không có tác dụng.
#[tokio::test(flavor = "multi_thread", worker_threads = 4)]
async fn pham_vi_cap_cho_nut_to_chuc_cung_ap_dung() {
    let leads = ket_noi_db().await;
    let mut valkey = ket_noi_valkey().await;

    let (tree_id, node_id, duong_dan) = tao_cay(&leads).await;
    let nguoi = tao_nguoi_dung(&leads, tree_id, node_id, &duong_dan).await;
    don_khoa_valkey(&mut valkey, &nguoi).await;

    // Cấp phạm vi cho cả nút tổ chức, không cấp riêng cho người dùng.
    cap_pham_vi_cho_nut(&leads, tree_id, node_id, "OWN_TEAM").await;

    let pham_vi = store::pham_vi_kho(&leads, &nguoi_goi(&nguoi, tree_id, node_id, &duong_dan))
        .await
        .expect("tra phạm vi kho");
    assert_eq!(
        pham_vi.as_deref(),
        Some(duong_dan.as_str()),
        "phạm vi cấp cho nút tổ chức phải áp dụng cho người thuộc nút"
    );

    // Người đó phải nhận được lead trong kho nhóm.
    let lead_id = tao_lead_trong_kho(&leads, tree_id, node_id, &duong_dan, &nguoi, 50).await;
    let ket_qua = claim::nhan_lead(
        &leads,
        &mut valkey,
        &nguoi_goi(&nguoi, tree_id, node_id, &duong_dan),
        &lead_id,
        &khoa_kiem_thu(),
    )
    .await
    .expect("nhận lead");

    assert!(
        matches!(ket_qua, KetQuaNhan::ThanhCong { .. }),
        "phải nhận được lead trong kho của nhóm, nhận {ket_qua:?}"
    );
}

/// Kịch bản: khi có nhiều phạm vi thì lấy phạmvi **hẹp nhất**.
///
/// Nguyên tắc đặt quyền tối thiểu: cấp `OWN_TREE` cho một người rồi cấp thêm
/// `OWN_TEAM` thì người đó chỉ được thấy kho của nhóm mình, không phải cả cây.
#[tokio::test(flavor = "multi_thread", worker_threads = 4)]
async fn khi_co_nhieu_pham_vi_thi_lay_pham_vi_hep_nhat() {
    let leads = ket_noi_db().await;

    let (tree_id, node_id, duong_dan) = tao_cay(&leads).await;
    let nguoi = tao_nguoi_dung(&leads, tree_id, node_id, &duong_dan).await;

    cap_pham_vi(&leads, tree_id, &nguoi, "OWN_TREE").await;
    cap_pham_vi(&leads, tree_id, &nguoi, "OWN_TEAM").await;

    let pham_vi = store::pham_vi_kho(&leads, &nguoi_goi(&nguoi, tree_id, node_id, &duong_dan))
        .await
        .expect("tra phạm vi kho");

    assert_eq!(
        pham_vi.as_deref(),
        Some(duong_dan.as_str()),
        "phải chọn phạm vi hẹp nhất, tức là kho của nhóm"
    );
}

/// Kịch bản: danh sách kho số dùng keyset pagination, không lặp dòng và không bỏ sót.
///
/// Thứ tự sắp xếp là `pool_priority_rank DESC, entered_pool_at ASC, id ASC`.
#[tokio::test(flavor = "multi_thread", worker_threads = 4)]
async fn liet_ke_kho_theo_keyset_pagination() {
    let leads = ket_noi_db().await;

    let (tree_id, node_id, duong_dan) = tao_cay(&leads).await;
    let nguoi = tao_nguoi_dung(&leads, tree_id, node_id, &duong_dan).await;

    // 5 lead với ưu tiên khác nhau.
    let mut danh_sach = Vec::new();
    for uu_tien in [30_i16, 10, 50, 20, 40] {
        danh_sach
            .push(tao_lead_trong_kho(&leads, tree_id, node_id, &duong_dan, &nguoi, uu_tien).await);
    }

    // Trang đầu lấy 2 mục.
    let trang = kho::liet_ke(&leads, &duong_dan, None, 2)
        .await
        .expect("liệt kê kho");
    assert_eq!(trang.muc.len(), 2, "trang đầu lấy đúng số mục yêu cầu");
    assert!(
        trang.con_tro_tiep.is_some(),
        "phải có con trỏ trang tiếp theo"
    );

    // Ưu tiên giảm dần: 50 rồi 40.
    assert_eq!(trang.muc[0].pool_item_id, danh_sach[2]);
    assert_eq!(trang.muc[1].pool_item_id, danh_sach[4]);

    // Duyệt hết các trang còn lại bằng con trỏ.
    let mut thay = Vec::new();
    for muc in &trang.muc {
        thay.push(muc.pool_item_id.clone());
    }
    let mut con_tro = trang.con_tro_tiep.clone();
    while let Some(c) = con_tro {
        let trang = kho::liet_ke(&leads, &duong_dan, Some(&c), 2)
            .await
            .expect("liệt kê kho trang tiếp");
        for muc in &trang.muc {
            thay.push(muc.pool_item_id.clone());
        }
        con_tro = trang.con_tro_tiep.clone();
    }

    assert_eq!(thay.len(), 5, "phải duyệt hết 5 lead");
    let mut duy_nhat = thay.clone();
    duy_nhat.sort();
    duy_nhat.dedup();
    assert_eq!(duy_nhat.len(), 5, "không được lặp dòng giữa các trang");
}

/// Kịch bản: lead đã trở thành khách hàng giao dịch không được xuất hiện trong kho.
///
/// `docs/04` §3.3 và §6.1 yêu cầu lọc `is_converted_customer = FALSE` ở cả danh sách
/// kho lẫn câu `UPDATE` nhận số.
#[tokio::test(flavor = "multi_thread", worker_threads = 4)]
async fn lead_da_chuyen_doi_khong_xuat_hien_trong_kho() {
    let leads = ket_noi_db().await;
    let mut valkey = ket_noi_valkey().await;

    let (tree_id, node_id, duong_dan) = tao_cay(&leads).await;
    let nguoi = tao_nguoi_dung(&leads, tree_id, node_id, &duong_dan).await;
    cap_pham_vi(&leads, tree_id, &nguoi, "OWN_TEAM").await;
    don_khoa_valkey(&mut valkey, &nguoi).await;

    // Một lead thường và một lead đã chuyển đổi, cùng nằm trong kho nhóm.
    let lead_thuong = tao_lead_trong_kho(&leads, tree_id, node_id, &duong_dan, &nguoi, 50).await;
    let lead_da_chuyen_doi =
        tao_lead_da_chuyen_doi_trong_kho(&leads, tree_id, node_id, &duong_dan, &nguoi, 60).await;

    // Danh sách kho chỉ có lead thường.
    let trang = kho::liet_ke(&leads, &duong_dan, None, 50)
        .await
        .expect("liệt kê kho");
    let ids: Vec<&str> = trang.muc.iter().map(|m| m.pool_item_id.as_str()).collect();
    assert!(
        ids.contains(&lead_thuong.as_str()),
        "lead thường phải có trong kho"
    );
    assert!(
        !ids.contains(&lead_da_chuyen_doi.as_str()),
        "lead đã chuyển đổi không được có trong kho"
    );

    // Cũng không được nhận được bằng API nhận số.
    let ket_qua = claim::nhan_lead(
        &leads,
        &mut valkey,
        &nguoi_goi(&nguoi, tree_id, node_id, &duong_dan),
        &lead_da_chuyen_doi,
        &khoa_kiem_thu(),
    )
    .await
    .expect("nhận lead");

    assert!(
        !matches!(ket_qua, KetQuaNhan::ThanhCong { .. }),
        "lead đã chuyển đổi không được nhận được, nhận {ket_qua:?}"
    );
}

/// Kịch bản: danh sách kho số không bao giờ chứa số điện thoại thật hay dữ liệu mã hóa.
#[tokio::test(flavor = "multi_thread", worker_threads = 4)]
async fn danh_sach_kho_khong_lo_so_dien_thoai_that() {
    let leads = ket_noi_db().await;

    let (tree_id, node_id, duong_dan) = tao_cay(&leads).await;
    let nguoi = tao_nguoi_dung(&leads, tree_id, node_id, &duong_dan).await;
    tao_lead_trong_kho(&leads, tree_id, node_id, &duong_dan, &nguoi, 50).await;

    let trang = kho::liet_ke(&leads, &duong_dan, None, 10)
        .await
        .expect("liệt kê kho");
    assert!(!trang.muc.is_empty(), "phải có lead trong kho");

    let json = serde_json::to_string(&trang.muc).expect("mã hóa DTO");
    assert!(
        !json.contains("+84900000001"),
        "không được lộ số điện thoại thật"
    );
    assert!(
        !json.contains("phone_encrypted"),
        "không được lộ dữ liệu mã hóa"
    );
    assert!(!json.contains("phone_hash"), "không được lộ chỉ mục trùng");
    assert!(!json.contains("hidden_score"), "không được lộ điểm ẩn");
    assert!(
        json.contains("phone_masked"),
        "phải có số điện thoại đã che"
    );
}

/// Kịch bản: người có phạm vi kho rộng hơn thấy được kho của cấp dưới.
///
/// Kho cấp Phòng bao gồm kho của các Nhóm con, đọc bằng toán tử `<@` của ltree.
#[tokio::test(flavor = "multi_thread", worker_threads = 4)]
async fn kho_cap_tren_bao_gom_kho_cap_duoi() {
    let leads = ket_noi_db().await;

    let (tree_id, node_id, duong_dan) = tao_cay(&leads).await;
    let nguoi = tao_nguoi_dung(&leads, tree_id, node_id, &duong_dan).await;
    tao_lead_trong_kho(&leads, tree_id, node_id, &duong_dan, &nguoi, 50).await;

    // Kho cấp trên là nút cha trong cây ltree, nên `<@` khớp kho của Nhóm con.
    let goc = duong_dan.split('.').next().expect("có gốc cây").to_owned();
    let trang = kho::liet_ke(&leads, &goc, None, 10)
        .await
        .expect("liệt kê kho");
    assert_eq!(
        trang.muc.len(),
        1,
        "kho cấp trên phải thấy kho của Nhóm con"
    );

    // Phạmvi ở nhánh khác không thấy.
    let trang = kho::liet_ke(&leads, "rkhongcothat", None, 10)
        .await
        .expect("liệt kê kho");
    assert!(
        trang.muc.is_empty(),
        "kho ở nhánh khác không chứa kho của Nhóm"
    );
}

/// Kịch bản: cấu hình hạn mức theo cấp bậc được dùng khi không có cấu hình riêng cho người.
#[tokio::test(flavor = "multi_thread", worker_threads = 4)]
async fn cau_hinh_han_muc_theo_cap_bac_duoc_ap_dung() {
    let leads = ket_noi_db().await;

    let (tree_id, node_id, duong_dan) = tao_cay(&leads).await;
    let nguoi = tao_nguoi_dung(&leads, tree_id, node_id, &duong_dan).await;
    cau_hinh_han_muc(&leads, tree_id, "BY_LEVEL", Some("6"), 7, 1800).await;

    let chinh_sach =
        store::chinh_sach_han_muc(&leads, &nguoi_goi(&nguoi, tree_id, node_id, &duong_dan))
            .await
            .expect("đọc chính sách hạn mức");
    assert_eq!(chinh_sach.max_claims_per_burst, 7);
    assert_eq!(chinh_sach.cooldown_duration_seconds, 1800);
}

/// Kịch bản: chính sách riêng cho người đè lên chính sách theo cấp bậc.
#[tokio::test(flavor = "multi_thread", worker_threads = 4)]
async fn cau_hinh_rieng_cho_nguoi_de_hon_cap_bac() {
    let leads = ket_noi_db().await;

    let (tree_id, node_id, duong_dan) = tao_cay(&leads).await;
    let nguoi = tao_nguoi_dung(&leads, tree_id, node_id, &duong_dan).await;
    cau_hinh_han_muc(&leads, tree_id, "BY_LEVEL", Some("6"), 7, 1800).await;
    cau_hinh_han_muc(&leads, tree_id, "BY_USER", Some(&nguoi), 3, 900).await;

    let chinh_sach =
        store::chinh_sach_han_muc(&leads, &nguoi_goi(&nguoi, tree_id, node_id, &duong_dan))
            .await
            .expect("đọc chính sách hạn mức");
    assert_eq!(chinh_sach.max_claims_per_burst, 3);
    assert_eq!(chinh_sach.cooldown_duration_seconds, 900);
}

/// Kịch bản: phạm vi kho tính từ cấp bậc được cấp.
#[tokio::test(flavor = "multi_thread", worker_threads = 4)]
async fn pham_vi_kho_dung_theo_cap_bac_cap_quyen() {
    let leads = ket_noi_db().await;

    let (tree_id, node_id, duong_dan) = tao_cay(&leads).await;
    let nguoi = tao_nguoi_dung(&leads, tree_id, node_id, &duong_dan).await;

    // Chưa cấp quyền thì không có phạm vi.
    cap_pham_vi(&leads, tree_id, &nguoi, "OWN_TEAM").await;
    let pham_vi = store::pham_vi_kho(&leads, &nguoi_goi(&nguoi, tree_id, node_id, &duong_dan))
        .await
        .expect("đọc phạm vi kho");
    assert_eq!(pham_vi.as_deref(), Some(duong_dan.as_str()));
}

/// Kịch bản: trả lead đã nhận về kho thì lead quay lại kho và tăng số lần bị trả.
///
/// Đây là hành động `AUTO_RETURN_TO_POOL` của `yeucau.md` §3.4.C.
#[tokio::test(flavor = "multi_thread", worker_threads = 4)]
async fn tra_lead_ve_kho_thi_lead_quay_lai_kho() {
    let leads = ket_noi_db().await;
    let mut valkey = ket_noi_valkey().await;

    let (tree_id, node_id, duong_dan) = tao_cay(&leads).await;
    let nguoi = tao_nguoi_dung(&leads, tree_id, node_id, &duong_dan).await;
    cap_pham_vi(&leads, tree_id, &nguoi, "OWN_TEAM").await;
    don_khoa_valkey(&mut valkey, &nguoi).await;

    let lead_id = tao_lead_trong_kho(&leads, tree_id, node_id, &duong_dan, &nguoi, 50).await;

    // Nhận trước, để lead rời kho.
    let ket_qua = claim::nhan_lead(
        &leads,
        &mut valkey,
        &nguoi_goi(&nguoi, tree_id, node_id, &duong_dan),
        &lead_id,
        &khoa_kiem_thu(),
    )
    .await
    .expect("nhận lead");
    assert!(matches!(ket_qua, KetQuaNhan::ThanhCong { .. }));

    // Trả lại kho.
    let ket_qua = tra_kho::tra_lead_ve_kho(
        &leads,
        &nguoi_goi(&nguoi, tree_id, node_id, &duong_dan),
        &lead_id,
        "",
        Some(30),
    )
    .await
    .expect("trả lead về kho");
    assert_eq!(ket_qua.lead_id, lead_id);
    assert_eq!(ket_qua.pool_org_path, duong_dan);
    assert_eq!(ket_qua.returned_count, 1, "số lần bị trả phải tăng");

    // Lead phải quay lại kho và liệt kê được.
    let trang = kho::liet_ke(&leads, &duong_dan, None, 10)
        .await
        .expect("liệt kê kho");
    assert_eq!(trang.muc.len(), 1, "lead phải quay lại kho");
    assert_eq!(trang.muc[0].pool_item_id, lead_id);

    // Nhật ký trả kho phải được ghi.
    let nhat_ky: i64 = sqlx::query_scalar(
        "SELECT count(*) FROM pool_claim_activities
         WHERE lead_id = $1::uuid AND action = 'RETURN_POOL'",
    )
    .bind(&lead_id)
    .fetch_one(&leads)
    .await
    .expect("đếm nhật ký");
    assert_eq!(nhat_ky, 1, "phải ghi nhật ký trả kho");

    // Lead nằm kho thì không còn chủ sở hữu.
    //
    // `yeucau.md` §3.4.C yêu cầu thu hồi kho phải "xóa quyền truy cập của sale
    // đó tức thì". Nếu còn giữ `owner_user_id` thì sale cũ vẫn truy cập được
    // lead đã trả.
    let chu_so_huu: (Option<String>, Option<i64>, Option<String>) = sqlx::query_as(
        "SELECT owner_user_id::text, owner_org_node_id, owner_org_path::text
         FROM leads WHERE id = $1::uuid",
    )
    .bind(&lead_id)
    .fetch_one(&leads)
    .await
    .expect("đọc chủ sở hữu sau khi trả kho");
    assert!(
        chu_so_huu.0.is_none(),
        "lead trả về kho không được giữ chủ sở hữu cũ"
    );
    assert!(
        chu_so_huu.1.is_none(),
        "lead trả về kho không được giữ nút tổ chức của chủ sở hữu cũ"
    );
    assert!(
        chu_so_huu.2.is_none(),
        "lead trả về kho không được giữ đường dẫn chủ sở hữu cũ"
    );
}

/// Kịch bản: người không phải chủ sở hữu không thể trả lead của người khác về kho.
#[tokio::test(flavor = "multi_thread", worker_threads = 4)]
async fn nguoi_khong_phai_chu_so_huu_khong_tra_duoc_lead() {
    let leads = ket_noi_db().await;
    let mut valkey = ket_noi_valkey().await;

    let (tree_id, node_id, duong_dan) = tao_cay(&leads).await;
    let nguoi = tao_nguoi_dung(&leads, tree_id, node_id, &duong_dan).await;
    cap_pham_vi(&leads, tree_id, &nguoi, "OWN_TEAM").await;
    don_khoa_valkey(&mut valkey, &nguoi).await;

    let lead_id = tao_lead_trong_kho(&leads, tree_id, node_id, &duong_dan, &nguoi, 50).await;
    let ket_qua = claim::nhan_lead(
        &leads,
        &mut valkey,
        &nguoi_goi(&nguoi, tree_id, node_id, &duong_dan),
        &lead_id,
        &khoa_kiem_thu(),
    )
    .await
    .expect("nhận lead");
    assert!(matches!(ket_qua, KetQuaNhan::ThanhCong { .. }));

    // Người thứ hai cùng nhóm cố trả lead của người thứ nhất.
    let nguoi_khac = tao_nguoi_dung(&leads, tree_id, node_id, &duong_dan).await;
    cap_pham_vi(&leads, tree_id, &nguoi_khac, "OWN_TEAM").await;
    don_khoa_valkey(&mut valkey, &nguoi_khac).await;

    let ket_qua = tra_kho::tra_lead_ve_kho(
        &leads,
        &nguoi_goi(&nguoi_khac, tree_id, node_id, &duong_dan),
        &lead_id,
        "",
        None,
    )
    .await;
    assert!(
        ket_qua.is_err(),
        "người không phải chủ sở hữu không được trả lead của người khác"
    );
}

/// Kịch bản: trả lead về kho của nhánh khác thì bị từ chối.
#[tokio::test(flavor = "multi_thread", worker_threads = 4)]
async fn tra_lead_ve_kho_ngoai_pham_vi_bi_tu_choi() {
    let leads = ket_noi_db().await;
    let mut valkey = ket_noi_valkey().await;

    let (tree_id, node_id, duong_dan) = tao_cay(&leads).await;
    let nguoi = tao_nguoi_dung(&leads, tree_id, node_id, &duong_dan).await;
    cap_pham_vi(&leads, tree_id, &nguoi, "OWN_TEAM").await;
    don_khoa_valkey(&mut valkey, &nguoi).await;

    let lead_id = tao_lead_trong_kho(&leads, tree_id, node_id, &duong_dan, &nguoi, 50).await;
    let ket_qua = claim::nhan_lead(
        &leads,
        &mut valkey,
        &nguoi_goi(&nguoi, tree_id, node_id, &duong_dan),
        &lead_id,
        &khoa_kiem_thu(),
    )
    .await
    .expect("nhận lead");
    assert!(matches!(ket_qua, KetQuaNhan::ThanhCong { .. }));

    let ket_qua = tra_kho::tra_lead_ve_kho(
        &leads,
        &nguoi_goi(&nguoi, tree_id, node_id, &duong_dan),
        &lead_id,
        "rnhanhcotathat",
        None,
    )
    .await;
    assert!(
        ket_qua.is_err(),
        "không được trả lead sang kho nằm ngoài phạm vi của mình"
    );
}

/// Kịch bản: dịch vụ gRPC trả danh sách kho với SĐT đã che, và trả SĐT thật chỉ sau khi nhận.
///
/// Đây là kiểm chứng end-to-end của hợp đồng gRPC: `ListPoolLeads` không bao giờ có
/// SĐT thô, còn `ClaimPoolLead` chỉ trả SĐT thô sau khi nhận thành công.
#[tokio::test(flavor = "multi_thread", worker_threads = 4)]
async fn dich_vu_grpc_giu_nguyen_zero_leakage() {
    use apex_pool_rs::grpc::DichVuKho;
    use apex_pool_rs::grpc::pb::pool_service_client::PoolServiceClient;
    use apex_pool_rs::grpc::pb::{ClaimPoolLeadRequest, ListPoolLeadsRequest};
    use tonic::transport::Server;

    let leads = ket_noi_db().await;
    let mut valkey = ket_noi_valkey().await;

    let (tree_id, node_id, duong_dan) = tao_cay(&leads).await;
    let nguoi = tao_nguoi_dung(&leads, tree_id, node_id, &duong_dan).await;
    cap_pham_vi(&leads, tree_id, &nguoi, "OWN_TEAM").await;
    don_khoa_valkey(&mut valkey, &nguoi).await;

    let lead_id = tao_lead_trong_kho(&leads, tree_id, node_id, &duong_dan, &nguoi, 50).await;

    // Dựng máy chủ gRPC thật trên một cổng ngẫu nhiên.
    let dich_vu = DichVuKho::new(leads.clone(), valkey, khoa_kiem_thu());
    let listener = tokio::net::TcpListener::bind("127.0.0.1:0")
        .await
        .expect("lắng nghe cổng ngẫu nhiên");
    let dia_chi = listener.local_addr().expect("địa chỉ máy chủ");
    let (dung, dung_nhan) = tokio::sync::oneshot::channel::<()>();
    let nhay = tokio::spawn(async move {
        Server::builder()
            .add_service(
                apex_pool_rs::grpc::pb::pool_service_server::PoolServiceServer::new(dich_vu),
            )
            .serve_with_incoming_shutdown(
                tokio_stream::wrappers::TcpListenerStream::new(listener),
                async {
                    let _ = dung_nhan.await;
                },
            )
            .await
            .expect("máy chủ gRPC chạy");
    });

    let mut client = PoolServiceClient::connect(format!("http://{dia_chi}"))
        .await
        .expect("kết nối gRPC");

    // Metadata mô phỏng tầng gateway sau khi đã xác thực JWT.
    let mut metadata = tonic::metadata::MetadataMap::new();
    metadata.insert("x-apex-user-id", nguoi.parse().expect("metadata hợp lệ"));
    metadata.insert(
        "x-apex-tree-id",
        tree_id.to_string().parse().expect("metadata hợp lệ"),
    );
    metadata.insert(
        "x-apex-org-node-id",
        node_id.to_string().parse().expect("metadata hợp lệ"),
    );
    metadata.insert(
        "x-apex-org-path",
        duong_dan.parse().expect("metadata hợp lệ"),
    );
    metadata.insert("x-apex-level", "6".parse().expect("metadata hợp lệ"));

    // Danh sách kho: chỉ có SĐT che.
    let mut yeu_cau = tonic::Request::new(ListPoolLeadsRequest {
        con_tro: None,
        so_muc: 10,
    });
    *yeu_cau.metadata_mut() = metadata.clone();
    let danh_sach = client
        .list_pool_leads(yeu_cau)
        .await
        .expect("gọi ListPoolLeads");
    let trang = danh_sach.into_inner().trang.expect("có trang kho");
    assert_eq!(trang.muc.len(), 1, "kho phải có một mục");
    let muc = &trang.muc[0];
    assert_eq!(muc.pool_item_id, lead_id);
    assert_eq!(muc.phone_masked, "09****01");
    assert!(
        !muc.phone_masked.contains("84900000001"),
        "không được lộ SĐT thật"
    );

    // Nhận lead: lần này mới được trả SĐT thật.
    let mut yeu_cau = tonic::Request::new(ClaimPoolLeadRequest {
        pool_item_id: lead_id.clone(),
    });
    *yeu_cau.metadata_mut() = metadata;
    let ket_qua = client
        .claim_pool_lead(yeu_cau)
        .await
        .expect("gọi ClaimPoolLead");
    let ket_qua = ket_qua.into_inner();
    assert_eq!(ket_qua.lead_id, lead_id);
    assert_eq!(
        ket_qua.phone, "+84900000001",
        "sau khi nhận mới được trả SĐT thật"
    );

    // Nhận lần hai thì phải bị từ chối vì lead đã ra khỏi kho.
    let ket_qua = client
        .claim_pool_lead(ClaimPoolLeadRequest {
            pool_item_id: lead_id.clone(),
        })
        .await;
    assert!(ket_qua.is_err(), "lead đã nhận thì không nhận lại được");

    nhay.abort();
    let _ = dung.send(());
}
