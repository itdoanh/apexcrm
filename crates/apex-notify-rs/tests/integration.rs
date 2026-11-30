//! Kiểm thử tích hợp động cơ thông báo đa tầng.
//!
//! Chạy cần biến môi trường:
//! - `NOTIFY_TEST_DATABASE_URL`: DB kiểm thử thông báo.
//!
//! Test dùng PostgreSQL thật, không mock. Schema lấy trực tiếp từ file
//! migration `services/notify/migrations/0001_notification.sql`, nên test kiểm
//! chứng đúng cấu trúc bảng mà service thật dùng.
//!
//! **Cô lập giữa các test**: mỗi test dùng một mã sự kiện riêng
//! (`<TÊN_TEST>_<MÃ>`) và một đường dẫn tổ chức riêng, nên chính sách của
//! test này không ảnh hưởng test khác. Các test vẫn chạy song song an toàn.

use std::sync::atomic::{AtomicU64, Ordering};
use std::time::{SystemTime, UNIX_EPOCH};

use apex_notify_rs::chinh_sach::{self, CheDoGiao, PhamVi};
use apex_notify_rs::consumer::{self, SuKienNguon};
use apex_notify_rs::giao_ngay;
use apex_notify_rs::gom_tin;
use chrono::{DateTime, Duration, Utc};
use sqlx::PgPool;

const NOTIFY_SCHEMA: &str =
    include_str!("../../../services/notify/migrations/0001_notification.sql");

static DEM: AtomicU64 = AtomicU64::new(0);

/// Mã số thứ tự duy nhất cho mỗi lần chạy, tránh trùng tên.
fn ma_unique() -> u64 {
    let nano = SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .expect("đồng hồ hệ thống")
        .as_nanos();
    let stt = DEM.fetch_add(1, Ordering::SeqCst);
    u64::try_from(nano ^ (u128::from(stt) << 32)).unwrap_or(nano as u64)
}

/// Đường dẫn tổ chức riêng cho mỗi test, để chính sách tầng 2 không lẫn nhau.
fn duong_dan_to_chuc() -> String {
    format!("n{}.n{}", ma_unique(), ma_unique())
}

/// Mã sự kiện riêng cho mỗi test. Mã sự kiện là danh mục cấu hình, nên mỗi test
/// dùng một mã riêng để không ảnh hưởng test khác.
fn ma_su_kien(ten: &str) -> String {
    format!("{ten}_{}", ma_unique())
}

/// Áp dụng schema thông báo vào database kiểm thử.
async fn ap_dung_schema(pool: &PgPool) {
    let mut tx = pool.begin().await.expect("mở transaction schema");
    sqlx::query("SELECT pg_advisory_xact_lock($1)")
        .bind(884422121_i64)
        .execute(&mut *tx)
        .await
        .expect("khóa schema");
    let da_co: bool = sqlx::query_scalar("SELECT to_regclass('user_notifications') IS NOT NULL")
        .fetch_one(&mut *tx)
        .await
        .expect("kiểm tra schema");
    if !da_co {
        sqlx::raw_sql(sqlx::AssertSqlSafe(NOTIFY_SCHEMA))
            .execute(&mut *tx)
            .await
            .expect("áp dụng schema thông báo");
    }
    tx.commit().await.expect("hoàn tất schema");
}

async fn ket_noi_db() -> PgPool {
    let url =
        std::env::var("NOTIFY_TEST_DATABASE_URL").expect("thiếu biến NOTIFY_TEST_DATABASE_URL");
    let pool = PgPool::connect(&url)
        .await
        .expect("kết nối PostgreSQL kiểm thử thông báo");
    ap_dung_schema(&pool).await;
    pool
}

/// Một người dùng giả lập. Bảng `user_notifications` không có khoá ngoại tới IAM
/// nên chỉ cần mã UUID hợp lệ.
fn nguoi_dung() -> String {
    uuid::Uuid::new_v4().to_string()
}

/// Chèn một dòng chính sách thông báo.
///
/// Số tham số nhiều vì mỗi tầng chính sách có bộ thuộc tính riêng; gom vào
/// struct sẽ làm cuộc gọi trong test khó đọc hơn.
#[allow(clippy::too_many_arguments)]
async fn dat_chinh_sach(
    pool: &PgPool,
    pham_vi: PhamVi,
    ma: &str,
    nguoi_dat: &str,
    cap: i32,
    duong_dan: &str,
    nguoi_nhan: Option<&str>,
    che_do: CheDoGiao,
    bat: bool,
    khoa_cap_duoi: bool,
) {
    let kenh = serde_json::json!({
        "in_app": true, "sound": true, "vibration": true,
        "web_push": false, "mobile_push": false
    });
    sqlx::query(
        r#"
        INSERT INTO notification_policies
            (scope_type, event_code, defined_by_actor_id, defined_by_level,
             target_org_path, target_user_id, is_enabled, delivery_mode, channels,
             lock_subordinate_override, created_at, updated_at)
        VALUES ($1, $2, $3::uuid, $4, NULLIF($5, '')::text::ltree, NULLIF($6, '')::uuid,
                $7, $8, $9::jsonb, $10, NOW(), NOW())
        "#,
    )
    .bind(pham_vi.as_str())
    .bind(ma)
    .bind(nguoi_dat)
    .bind(cap)
    .bind(duong_dan)
    .bind(nguoi_nhan.unwrap_or(""))
    .bind(bat)
    .bind(che_do.as_str())
    .bind(kenh.to_string())
    .bind(khoa_cap_duoi)
    .execute(pool)
    .await
    .expect("ghi chính sách");
}

/// Chèn một sự kiện vào bảng đếm `notification_events`.
async fn chen_su_kien(
    pool: &PgPool,
    ma: &str,
    nguoi: &str,
    duong_dan: &str,
    du_lieu: serde_json::Value,
) {
    sqlx::query(
        r#"
        INSERT INTO notification_events (event_code, user_id, org_path, event_data, event_timestamp)
        VALUES ($1, $2::uuid, NULLIF($3, '')::text::ltree, $4::jsonb, NOW())
        "#,
    )
    .bind(ma)
    .bind(nguoi)
    .bind(duong_dan)
    .bind(du_lieu.to_string())
    .execute(pool)
    .await
    .expect("ghi sự kiện");
}

/// Đếm số thông báo cá nhân của một người dùng.
async fn dem_thong_bao(pool: &PgPool, nguoi: &str) -> i64 {
    sqlx::query_scalar("SELECT COUNT(*) FROM user_notifications WHERE recipient_user_id = $1::uuid")
        .bind(nguoi)
        .fetch_one(pool)
        .await
        .expect("đếm thông báo")
}

/// Đọc tiêu đề thông báo mới nhất của một người dùng.
async fn tieu_de_moi_nhat(pool: &PgPool, nguoi: &str) -> String {
    sqlx::query_scalar(
        "SELECT title FROM user_notifications WHERE recipient_user_id = $1::uuid
         ORDER BY created_at DESC, id DESC LIMIT 1",
    )
    .bind(nguoi)
    .fetch_one(pool)
    .await
    .expect("đọc tiêu đề thông báo")
}

#[tokio::test]
async fn chinh_sach_ca_nhan_duoc_uu_tien_khi_tang_tren_khong_khoa() {
    let pool = ket_noi_db().await;
    let ma = ma_su_kien("UU_TIEN_CA_NHAN");
    let duong_dan = duong_dan_to_chuc();
    let nguoi = nguoi_dung();

    // Tầng 2: cấp trên đặt chính sách nhưng không khóa.
    dat_chinh_sach(
        &pool,
        PhamVi::TocNgu,
        &ma,
        &nguoi_dung(),
        3,
        &duong_dan,
        None,
        CheDoGiao::Gom5Phut,
        true,
        false,
    )
    .await;
    // Tầng 3: chính sách cá nhân.
    dat_chinh_sach(
        &pool,
        PhamVi::CaNhan,
        &ma,
        &nguoi,
        6,
        "",
        Some(&nguoi),
        CheDoGiao::Gom1Gio,
        true,
        false,
    )
    .await;

    let hieu_luc = chinh_sach::phan_giai(&pool, &ma, &nguoi, &duong_dan)
        .await
        .expect("phân giải chính sách");
    assert_eq!(hieu_luc.che_do, CheDoGiao::Gom1Gio);
    assert_eq!(hieu_luc.tang_quyet_dinh, PhamVi::CaNhan);
}

#[tokio::test]
async fn chinh_sach_cap_tren_khoa_thi_bo_qua_chinh_sach_ca_nhan() {
    let pool = ket_noi_db().await;
    let ma = ma_su_kien("KHOA_CAP_TREN");
    let duong_dan = duong_dan_to_chuc();
    let nguoi = nguoi_dung();

    dat_chinh_sach(
        &pool,
        PhamVi::TocNgu,
        &ma,
        &nguoi_dung(),
        3,
        &duong_dan,
        None,
        CheDoGiao::Gom5Phut,
        true,
        true,
    )
    .await;
    dat_chinh_sach(
        &pool,
        PhamVi::CaNhan,
        &ma,
        &nguoi,
        6,
        "",
        Some(&nguoi),
        CheDoGiao::Gom1Gio,
        true,
        false,
    )
    .await;

    let hieu_luc = chinh_sach::phan_giai(&pool, &ma, &nguoi, &duong_dan)
        .await
        .expect("phân giải chính sách");
    assert_eq!(hieu_luc.che_do, CheDoGiao::Gom5Phut);
    assert_eq!(hieu_luc.tang_quyet_dinh, PhamVi::TocNgu);
}

#[tokio::test]
async fn chinh_sach_toan_he_thong_khoa_thi_bo_qua_hoi_ca_nhan() {
    let pool = ket_noi_db().await;
    let ma = ma_su_kien("KHOA_TOAN_HE_THONG");
    let duong_dan = duong_dan_to_chuc();
    let nguoi = nguoi_dung();

    dat_chinh_sach(
        &pool,
        PhamVi::QuanLyToanCuc,
        &ma,
        &nguoi_dung(),
        1,
        "",
        None,
        CheDoGiao::Gom15Phut,
        true,
        true,
    )
    .await;
    dat_chinh_sach(
        &pool,
        PhamVi::CaNhan,
        &ma,
        &nguoi,
        6,
        "",
        Some(&nguoi),
        CheDoGiao::Gom1Gio,
        true,
        false,
    )
    .await;

    let hieu_luc = chinh_sach::phan_giai(&pool, &ma, &nguoi, &duong_dan)
        .await
        .expect("phân giải chính sách");
    assert_eq!(hieu_luc.che_do, CheDoGiao::Gom15Phut);
    assert_eq!(hieu_luc.tang_quyet_dinh, PhamVi::QuanLyToanCuc);
}

#[tokio::test]
async fn su_kien_bat_buoc_khong_bao_gi_tat_duoc() {
    let pool = ket_noi_db().await;
    // Mã sự kiện bắt buộc phải đúng tên trong danh mục, nên dùng mã thật.
    let ma = chinh_sach::SU_KIEN_BAT_BUOC[0].to_owned();
    let nguoi = nguoi_dung();

    dat_chinh_sach(
        &pool,
        PhamVi::CaNhan,
        &ma,
        &nguoi,
        6,
        "",
        Some(&nguoi),
        CheDoGiao::Tat,
        false,
        false,
    )
    .await;

    let hieu_luc = chinh_sach::phan_giai(&pool, &ma, &nguoi, "")
        .await
        .expect("phân giải chính sách");
    // Sự kiện bắt buộc được nâng lên giao tức thời và không tắt được.
    assert!(hieu_luc.co_thong_bao);
    assert_eq!(hieu_luc.che_do, CheDoGiao::ThucThi);
}

#[tokio::test]
async fn gom_tin_gom_nhieu_su_kien_thanh_mot_thong_bao() {
    let pool = ket_noi_db().await;
    let ma = ma_su_kien("GOM_NHIEU");
    let duong_dan = duong_dan_to_chuc();
    let nguoi = nguoi_dung();

    dat_chinh_sach(
        &pool,
        PhamVi::CaNhan,
        &ma,
        &nguoi,
        6,
        "",
        Some(&nguoi),
        CheDoGiao::Gom5Phut,
        true,
        false,
    )
    .await;

    for _ in 0..12 {
        chen_su_kien(
            &pool,
            &ma,
            &nguoi,
            &duong_dan,
            serde_json::json!({"lead_id": "l1", "source_name": "Facebook"}),
        )
        .await;
    }

    let tom_tat = gom_tin::quet_mot_vong_theo_ma_su_kien(&pool, Utc::now(), &ma)
        .await
        .expect("chạy một vòng gom");
    assert_eq!(tom_tat.so_thong_bao, 1);
    assert_eq!(dem_thong_bao(&pool, &nguoi).await, 1);

    let tieu_de = tieu_de_moi_nhat(&pool, &nguoi).await;
    assert!(
        tieu_de.contains("12"),
        "tiêu đề phải nêu số lượng: {tieu_de}"
    );

    // Vòng gom thứ hai không tạo thêm thông báo, vì sự kiện đã đánh dấu gom.
    let tom_tat_2 = gom_tin::quet_mot_vong_theo_ma_su_kien(&pool, Utc::now(), &ma)
        .await
        .expect("chạy vòng gom thứ hai");
    assert_eq!(tom_tat_2.so_thong_bao, 0);
    assert_eq!(dem_thong_bao(&pool, &nguoi).await, 1);
}

#[tokio::test]
async fn gom_tin_bo_qua_su_kien_khi_che_do_giao_tat() {
    let pool = ket_noi_db().await;
    let ma = ma_su_kien("CHE_DO_TAT");
    let duong_dan = duong_dan_to_chuc();
    let nguoi = nguoi_dung();

    dat_chinh_sach(
        &pool,
        PhamVi::CaNhan,
        &ma,
        &nguoi,
        6,
        "",
        Some(&nguoi),
        CheDoGiao::Tat,
        false,
        false,
    )
    .await;
    chen_su_kien(&pool, &ma, &nguoi, &duong_dan, serde_json::json!({})).await;

    let tom_tat = gom_tin::quet_mot_vong_theo_ma_su_kien(&pool, Utc::now(), &ma)
        .await
        .expect("chạy một vòng gom");
    assert_eq!(tom_tat.so_thong_bao, 0);
    assert_eq!(dem_thong_bao(&pool, &nguoi).await, 0);

    // Sự kiện phải được đánh dấu bỏ qua, để không quét lại vô hạn.
    let con_lai: i64 = sqlx::query_scalar(
        "SELECT COUNT(*) FROM notification_events
          WHERE user_id = $1::uuid AND discarded_at IS NULL",
    )
    .bind(&nguoi)
    .fetch_one(&pool)
    .await
    .expect("đếm sự kiện chưa xử lý");
    assert_eq!(con_lai, 0);
}

#[tokio::test]
async fn gom_tin_bat_su_kien_mo_coi_qua_han_cua_so() {
    let pool = ket_noi_db().await;
    let ma = ma_su_kien("SU_KIEN_CO_COI");
    let duong_dan = duong_dan_to_chuc();
    let nguoi = nguoi_dung();

    dat_chinh_sach(
        &pool,
        PhamVi::CaNhan,
        &ma,
        &nguoi,
        6,
        "",
        Some(&nguoi),
        CheDoGiao::Gom5Phut,
        true,
        false,
    )
    .await;

    // Sự kiện đã cũ hơn cửa sổ gom 5 phút, nhưng vẫn trong cửa sổ quét tối
    // thiểu 2 giờ. Bộ gom phải gom ngay với số lượng thật.
    let thoi_diem_cu = Utc::now() - Duration::minutes(30);
    sqlx::query(
        r#"
        INSERT INTO notification_events (event_code, user_id, org_path, event_data, event_timestamp)
        VALUES ($1, $2::uuid, NULLIF($3, '')::text::ltree, $4::jsonb, $5)
        "#,
    )
    .bind(&ma)
    .bind(&nguoi)
    .bind(&duong_dan)
    .bind(serde_json::json!({"lead_id": "l1"}).to_string())
    .bind(thoi_diem_cu)
    .execute(&pool)
    .await
    .expect("ghi sự kiện cũ");

    let tom_tat = gom_tin::quet_mot_vong_theo_ma_su_kien(&pool, Utc::now(), &ma)
        .await
        .expect("chạy một vòng gom");
    assert_eq!(tom_tat.so_thong_bao, 1);
    assert_eq!(dem_thong_bao(&pool, &nguoi).await, 1);
}

#[tokio::test]
async fn giao_tuc_thoi_tao_thong_bao_va_khong_ghi_vao_bang_dem() {
    let pool = ket_noi_db().await;
    let ma = ma_su_kien("TUC_THOI");
    let nguoi = nguoi_dung();

    dat_chinh_sach(
        &pool,
        PhamVi::CaNhan,
        &ma,
        &nguoi,
        6,
        "",
        Some(&nguoi),
        CheDoGiao::ThucThi,
        true,
        false,
    )
    .await;

    let ket_qua = giao_ngay::giao_tuc_thoi(
        &pool,
        &ma,
        &nguoi,
        "",
        &serde_json::json!({"lead_id": "l1"}),
        Utc::now(),
    )
    .await
    .expect("giao tức thời")
    .expect("phải tạo thông báo");

    assert_eq!(dem_thong_bao(&pool, &nguoi).await, 1);

    // Sự kiện giao tức thời không được ghi vào bảng đếm, tránh thông báo trùng.
    let trong_bang_dem: i64 =
        sqlx::query_scalar("SELECT COUNT(*) FROM notification_events WHERE user_id = $1::uuid")
            .bind(&nguoi)
            .fetch_one(&pool)
            .await
            .expect("đếm sự kiện");
    assert_eq!(trong_bang_dem, 0);

    // Sự kiện outbox phải được ghi để frontend theo dõi.
    let co_outbox: bool =
        sqlx::query_scalar("SELECT EXISTS (SELECT 1 FROM outbox_events WHERE event_id = $1::uuid)")
            .bind(ket_qua.id_su_kien.to_string())
            .fetch_one(&pool)
            .await
            .expect("kiểm tra outbox");
    assert!(co_outbox);
}

#[tokio::test]
async fn xu_ly_su_kien_tuc_thoi_khong_ghi_vao_bang_dem() {
    let pool = ket_noi_db().await;
    let ma = ma_su_kien("XU_LY_TUC_THOI");
    let nguoi = nguoi_dung();

    dat_chinh_sach(
        &pool,
        PhamVi::CaNhan,
        &ma,
        &nguoi,
        6,
        "",
        Some(&nguoi),
        CheDoGiao::ThucThi,
        true,
        false,
    )
    .await;

    let su_kien = SuKienNguon {
        loai: "crm.leads.distributed".to_owned(),
        nguoi_nhan: nguoi.clone(),
        duong_dan_to_chuc: String::new(),
        ma_su_kien: ma.clone(),
        du_lieu: serde_json::json!({"lead_id": "l1"}),
    };

    let da_xu_ly = consumer::xu_ly_su_kien(&pool, &su_kien, Utc::now())
        .await
        .expect("xử lý sự kiện");
    assert!(da_xu_ly);
    assert_eq!(dem_thong_bao(&pool, &nguoi).await, 1);

    let trong_bang_dem: i64 =
        sqlx::query_scalar("SELECT COUNT(*) FROM notification_events WHERE user_id = $1::uuid")
            .bind(&nguoi)
            .fetch_one(&pool)
            .await
            .expect("đếm sự kiện");
    assert_eq!(trong_bang_dem, 0);
}

#[tokio::test]
async fn xu_ly_su_kien_gom_tin_ghi_vao_bang_dem() {
    let pool = ket_noi_db().await;
    let ma = ma_su_kien("XU_LY_GOM_TIN");
    let duong_dan = duong_dan_to_chuc();
    let nguoi = nguoi_dung();

    dat_chinh_sach(
        &pool,
        PhamVi::CaNhan,
        &ma,
        &nguoi,
        6,
        "",
        Some(&nguoi),
        CheDoGiao::Gom15Phut,
        true,
        false,
    )
    .await;

    let su_kien = SuKienNguon {
        loai: "crm.leads.lead_created".to_owned(),
        nguoi_nhan: nguoi.clone(),
        duong_dan_to_chuc: duong_dan.clone(),
        ma_su_kien: ma.clone(),
        du_lieu: serde_json::json!({"lead_id": "l1", "source_name": "Facebook"}),
    };

    let da_xu_ly = consumer::xu_ly_su_kien(&pool, &su_kien, Utc::now())
        .await
        .expect("xử lý sự kiện");
    assert!(!da_xu_ly, "sự kiện gom tin không phải xử lý tức thời");

    let trong_bang_dem: i64 =
        sqlx::query_scalar("SELECT COUNT(*) FROM notification_events WHERE user_id = $1::uuid")
            .bind(&nguoi)
            .fetch_one(&pool)
            .await
            .expect("đếm sự kiện");
    assert_eq!(trong_bang_dem, 1);
    assert_eq!(dem_thong_bao(&pool, &nguoi).await, 0);
}

#[tokio::test]
async fn dem_chua_doc_tang_khi_tao_thong_bao() {
    let pool = ket_noi_db().await;
    // Dùng mã sự kiện thật để kiểm tra đúng cột đếm theo danh mục.
    let ma = "MANUAL_DATA_ARRIVED".to_owned();
    let duong_dan = duong_dan_to_chuc();
    let nguoi = nguoi_dung();

    dat_chinh_sach(
        &pool,
        PhamVi::CaNhan,
        &ma,
        &nguoi,
        6,
        "",
        Some(&nguoi),
        CheDoGiao::Gom5Phut,
        true,
        false,
    )
    .await;
    chen_su_kien(&pool, &ma, &nguoi, &duong_dan, serde_json::json!({})).await;

    gom_tin::quet_mot_vong_theo_ma_su_kien(&pool, Utc::now(), &ma)
        .await
        .expect("chạy một vòng gom");

    let (tong, data): (i32, i32) = sqlx::query_as(
        "SELECT total_unread, data_unread FROM user_notification_unread_counts WHERE user_id = $1::uuid",
    )
    .bind(&nguoi)
    .fetch_one(&pool)
    .await
    .expect("đọc bộ đếm chưa đọc");
    assert_eq!(tong, 1);
    assert_eq!(data, 1);
}

#[tokio::test]
async fn thong_bao_da_gom_khong_bi_quet_lai() {
    let pool = ket_noi_db().await;
    let ma = ma_su_kien("KHONG_QUET_LAI");
    let duong_dan = duong_dan_to_chuc();
    let nguoi = nguoi_dung();

    dat_chinh_sach(
        &pool,
        PhamVi::CaNhan,
        &ma,
        &nguoi,
        6,
        "",
        Some(&nguoi),
        CheDoGiao::Gom5Phut,
        true,
        false,
    )
    .await;
    chen_su_kien(&pool, &ma, &nguoi, &duong_dan, serde_json::json!({})).await;

    gom_tin::quet_mot_vong_theo_ma_su_kien(&pool, Utc::now(), &ma)
        .await
        .expect("vòng gom đầu");

    // Quay lại cửa sổ gom để chứng minh sự kiện đã gom không bị lấy lại.
    let thoi_diem_cu: DateTime<Utc> = Utc::now() - Duration::minutes(10);
    let tom_tat = gom_tin::quet_mot_vong_theo_ma_su_kien(&pool, thoi_diem_cu, &ma)
        .await
        .expect("vòng gom thứ hai");
    assert_eq!(tom_tat.so_thong_bao, 0);
    assert_eq!(dem_thong_bao(&pool, &nguoi).await, 1);
}
